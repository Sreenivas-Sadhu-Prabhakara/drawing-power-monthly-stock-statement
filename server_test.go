package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/drawing-power-monthly-stock-statement/internal/dp"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dp-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local) }
	return s, path
}

func call(t *testing.T, s *Server, method, url, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestRoundTripThroughTheAPI(t *testing.T) {
	s, path := newTestServer(t)
	steps := []struct{ method, url, body string }{
		{"POST", "/api/statements", `{"asOf":"2026-11-30"}`},
		{"PUT", "/api/terms?id=1", `{"borrower":"Test","limit":"50,00,000","stockMargin":"25","debtorMargin":"40","cutoffDays":"90","confirmed":true}`},
		{"PUT", "/api/line?id=1&section=stock", `{"category":"raw","description":"Coil","value":"35,00,000"}`},
		{"PUT", "/api/line?id=1&section=creditors", `{"party":"Coil Co","amount":"10,00,000"}`},
		{"PUT", "/api/line?id=1&section=debtors", `{"party":"A","invoice":"1","invoiceDate":"2026-09-01","amount":"10,00,000"}`},
		{"PUT", "/api/position?id=1", `{"outstanding":"26,00,000"}`},
	}
	for _, st := range steps {
		if code, out := call(t, s, st.method, st.url, st.body); code != 200 {
			t.Fatalf("%s %s: %d %v", st.method, st.url, code, out)
		}
	}
	_, state := call(t, s, "GET", "/api/state", "")
	res := state["statements"].([]any)[0].(map[string]any)["result"].(map[string]any)
	if res["availableDP"].(float64) != 247500000 || res["verdict"].(map[string]any)["level"] != "bad" {
		t.Fatalf("DP %v verdict %v", res["availableDP"], res["verdict"])
	}
	if code, _ := call(t, s, "POST", "/api/finalise?id=1", ""); code != 200 {
		t.Fatal("finalise")
	}
	if code, out := call(t, s, "PUT", "/api/position?id=1", `{"outstanding":"1"}`); code != http.StatusConflict {
		t.Errorf("editing a finalised statement: %d %v", code, out)
	}
	if code, _ := call(t, s, "DELETE", "/api/statement?id=1", ""); code != http.StatusConflict {
		t.Error("deleting a finalised statement must be refused")
	}
	// The data survives a restart.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var status string
	store.Read(func(b *dp.Book) { status = b.Statements[0].Status })
	if status != "final" {
		t.Errorf("after reopening: %q", status)
	}
}

func TestBadInputIsRefusedWithAMessage(t *testing.T) {
	s, _ := newTestServer(t)
	call(t, s, "POST", "/api/statements", `{"asOf":"2026-11-30"}`)
	code, out := call(t, s, "PUT", "/api/line?id=1&section=stock", `{"category":"raw","description":"x","value":"1,5"}`)
	if code != 400 || !strings.Contains(out["error"].(string), "1,5") {
		t.Errorf("%d %v", code, out)
	}
	if code, _ := call(t, s, "PUT", "/api/line?id=1&section=bogus", `{}`); code != 400 {
		t.Error("unknown section")
	}
	if code, _ := call(t, s, "PUT", "/api/line?id=1&section=stock", `{"category":"raw","colour":"red"}`); code != 400 {
		t.Error("unknown fields are refused, not ignored")
	}
	code, out = call(t, s, "POST", "/api/import?id=1&section=debtors", "party,invoice,invoice_date,amount\nA,1,2026-11-01,\"80,50\"\n")
	if code != 400 || !strings.Contains(out["error"].(string), "line 2") {
		t.Errorf("import error: %d %v", code, out)
	}
	if code, out := call(t, s, "POST", "/api/import?id=1&section=debtors", "party,invoice,invoice_date,amount\nA,1,2026-11-01,\"80,500\"\n"); code != 200 || out["rows"].(float64) != 1 {
		t.Errorf("good import: %d %v", code, out)
	}
}

func TestCrossOriginWriteIsRefused(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest("POST", "/api/statements", strings.NewReader(`{"asOf":"2026-11-30"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("a write from another site: %d", rec.Code)
	}
}

func TestDamagedDataFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"empty": "", "cut": `{"version":1,"statements":[{"id":1,`, "null": "null", "other": `{"permits":[]}`} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s data file opened as if fine", name)
		}
	}
}

func TestFailedWriteLeavesMemoryAndDiskAlone(t *testing.T) {
	s, path := newTestServer(t)
	call(t, s, "POST", "/api/statements", `{"asOf":"2026-11-30"}`)
	before, _ := os.ReadFile(path)
	if code, _ := call(t, s, "PUT", "/api/terms?id=1", `{"stockMargin":"120"}`); code != 400 {
		t.Fatal("a 120% margin must be refused")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("a refused change must not touch the file")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the data file is readable by its owner only: %v", info.Mode())
	}
}

func TestInterfaceIsServed(t *testing.T) {
	s, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Drawing power") {
		t.Errorf("index: %d", rec.Code)
	}
}

// Review, checked in Chromium at 390px: a stale statement still showed a green
// "Can still be drawn" tile, and a refused save showed its reason only in the
// status line above the tabs, a screen away from the button on a phone.
func TestServedPageHidesStaleTilesAndShowsRefusals(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest("GET", "/assets/app.js", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	js := rec.Body.String()
	for _, want := range []string{`if (level !== "unknown" && !r.stale) {`, `flash(e.message, "bad"); $("flash").scrollIntoView(`} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js is missing %q", want)
		}
	}
}
