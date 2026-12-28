package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/drawing-power-monthly-stock-statement/internal/dp"
)

// maxBodyBytes caps every request body; a CSV of a month's debtors is far
// smaller.
const maxBodyBytes = 4 << 20

// Server wires the embedded interface and the JSON API over one Store. All of
// it is same-origin on the loopback address.
type Server struct {
	store   *Store
	handler http.Handler
	now     func() time.Time // the clock; tests replace it
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, now: time.Now}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(ui))
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/print", s.handlePrint)
	mux.HandleFunc("POST /api/statements", s.handleCreate)
	mux.HandleFunc("PUT /api/terms", s.handleTerms)
	mux.HandleFunc("PUT /api/position", s.handlePosition)
	mux.HandleFunc("PUT /api/line", s.handlePutLine)
	mux.HandleFunc("DELETE /api/line", s.handleDeleteLine)
	mux.HandleFunc("POST /api/finalise", s.handleFinalise)
	mux.HandleFunc("POST /api/revise", s.handleRevise)
	mux.HandleFunc("DELETE /api/statement", s.handleDelete)
	mux.HandleFunc("POST /api/import", s.handleImport)
	// A page on another site in the same browser must not be able to write here.
	s.handler = http.NewCrossOriginProtection().Handler(mux)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.handler.ServeHTTP(w, r)
}

type option struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

func options(list []struct{ Code, Label string }) []option {
	out := []option{}
	for _, c := range list {
		out = append(out, option{c.Code, c.Label})
	}
	return out
}

type statementView struct {
	Statement dp.Statement `json:"statement"`
	Result    dp.Result    `json:"result"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := dp.DayOf(s.now())
	out := struct {
		Today            string            `json:"today"`
		DataFile         string            `json:"dataFile"`
		LatestID         int               `json:"latestId"`
		Statements       []statementView   `json:"statements"`
		Categories       []option          `json:"categories"`
		StockExclusions  []option          `json:"stockExclusions"`
		DebtorExclusions []option          `json:"debtorExclusions"`
		CSVHeaders       map[string]string `json:"csvHeaders"`
		LayoutNotice     string            `json:"layoutNotice"`
	}{
		Today: dp.ISO(today), DataFile: s.store.Path(), Statements: []statementView{},
		Categories: options(dp.StockCategories), StockExclusions: options(dp.StockExclusions), DebtorExclusions: options(dp.DebtorExclusions),
		CSVHeaders:   map[string]string{dp.SecStock: dp.CSVHeader(dp.SecStock), dp.SecDebtors: dp.CSVHeader(dp.SecDebtors), dp.SecCreditors: dp.CSVHeader(dp.SecCreditors)},
		LayoutNotice: dp.LayoutNotice,
	}
	s.store.Read(func(b *dp.Book) {
		if l := b.Latest(); l != nil {
			out.LatestID = l.ID
		}
		for _, st := range b.Sorted() {
			out.Statements = append(out.Statements, statementView{st, dp.Compute(st, today)})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePrint(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var doc dp.Doc
	s.store.Read(func(b *dp.Book) {
		var st *dp.Statement
		if st, err = b.Find(id); err == nil {
			doc = dp.Layout(*st, dp.Compute(*st, dp.DayOf(s.now())))
		}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AsOf string `json:"asOf"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var id int
	err := s.store.Write(func(b *dp.Book) error {
		st, err := b.Create(in.AsOf, s.now())
		if err == nil {
			id = st.ID
		}
		return err
	})
	s.answer(w, err, map[string]int{"id": id})
}

func (s *Server) handleTerms(w http.ResponseWriter, r *http.Request) {
	var in dp.TermsInput
	s.withID(w, r, &in, func(b *dp.Book, id int) error { return b.SetTerms(id, in, s.now()) })
}

func (s *Server) handlePosition(w http.ResponseWriter, r *http.Request) {
	var in dp.PositionInput
	s.withID(w, r, &in, func(b *dp.Book, id int) error { return b.SetPosition(id, in) })
}

func (s *Server) handlePutLine(w http.ResponseWriter, r *http.Request) {
	line := 0
	if r.URL.Query().Get("line") != "" {
		var err error
		if line, err = intParam(r, "line"); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	switch section := r.URL.Query().Get("section"); section {
	case dp.SecStock:
		var in dp.StockInput
		s.withID(w, r, &in, func(b *dp.Book, id int) error { _, err := b.PutStock(id, line, in); return err })
	case dp.SecDebtors:
		var in dp.DebtorInput
		s.withID(w, r, &in, func(b *dp.Book, id int) error { _, err := b.PutDebtor(id, line, in); return err })
	case dp.SecCreditors:
		var in dp.CreditorInput
		s.withID(w, r, &in, func(b *dp.Book, id int) error { _, err := b.PutCreditor(id, line, in); return err })
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a section: use stock, debtors or creditors", section))
	}
}

func (s *Server) handleDeleteLine(w http.ResponseWriter, r *http.Request) {
	line, err := intParam(r, "line")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	section := r.URL.Query().Get("section")
	s.withID(w, r, nil, func(b *dp.Book, id int) error { return b.DeleteLine(id, section, line) })
}

func (s *Server) handleFinalise(w http.ResponseWriter, r *http.Request) {
	s.withID(w, r, nil, func(b *dp.Book, id int) error { return b.Finalise(id, s.now()) })
}

func (s *Server) handleRevise(w http.ResponseWriter, r *http.Request) {
	newID := 0
	s.withIDAnswer(w, r, nil, func(b *dp.Book, id int) error {
		st, err := b.Revise(id, s.now())
		if err == nil {
			newID = st.ID
		}
		return err
	}, func() any { return map[string]int{"id": newID} })
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	s.withID(w, r, nil, func(b *dp.Book, id int) error { return b.Delete(id) })
}

// handleImport replaces one section of a draft with the rows of a CSV file.
// The file is read in full before anything changes; one bad row and nothing
// is imported.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	section := r.URL.Query().Get("section")
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(raw) > maxBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("the file is larger than 4 MB: split it"))
		return
	}
	rows := 0
	err = s.store.Write(func(b *dp.Book) error {
		st, err := b.Find(id)
		if err != nil {
			return err
		}
		asOf, err := dp.ParseDate(st.AsOf)
		if err != nil {
			return err
		}
		stock, debtors, creditors, err := dp.ParseCSV(section, raw, asOf)
		if err != nil {
			return err
		}
		rows = len(stock) + len(debtors) + len(creditors)
		return b.Replace(id, section, stock, debtors, creditors)
	})
	s.answer(w, err, map[string]int{"rows": rows})
}

// ---------- plumbing ----------

func (s *Server) withID(w http.ResponseWriter, r *http.Request, body any, fn func(b *dp.Book, id int) error) {
	s.withIDAnswer(w, r, body, fn, func() any { return map[string]bool{"ok": true} })
}

func (s *Server) withIDAnswer(w http.ResponseWriter, r *http.Request, body any, fn func(b *dp.Book, id int) error, answer func() any) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body != nil {
		if err := decodeBody(r, body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	err = s.store.Write(func(b *dp.Book) error { return fn(b, id) })
	s.answer(w, err, answer())
}

func (s *Server) answer(w http.ResponseWriter, err error, ok any) {
	switch {
	case errors.Is(err, dp.ErrFinal):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadRequest, err)
	default:
		writeJSON(w, http.StatusOK, ok)
	}
}

func intParam(r *http.Request, name string) (int, error) {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || v < 1 {
		return 0, fmt.Errorf("%s %q is not a number", name, r.URL.Query().Get(name))
	}
	return v, nil
}

func decodeBody(r *http.Request, target any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
