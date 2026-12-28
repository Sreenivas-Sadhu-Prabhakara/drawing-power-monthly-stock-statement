package dp

import (
	"strings"
	"testing"
)

func TestCSVImportDebtors(t *testing.T) {
	asOf, _ := ParseDate("2026-11-30")
	raw := "\xef\xbb\xbfParty,Invoice,Invoice Date,Amount,Excluded,Note\nAsha Motors,101,10/11/2026,\"6,00,000\",,\nSister Unit,99,2026-11-01,150000.00,associate,\n"
	_, d, _, err := ParseCSV(SecDebtors, []byte(raw), asOf)
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != 2 || d[0].Amount != 6*lakh || d[0].InvoiceDate != "2026-11-10" || d[1].Exclude != "associate" {
		t.Errorf("%+v", d)
	}
}

// All or nothing: one bad row and nothing is imported, every bad row named.
func TestCSVImportIsAllOrNothing(t *testing.T) {
	asOf, _ := ParseDate("2026-11-30")
	raw := "party,invoice,invoice_date,amount\nA,1,2026-11-01,\"1,5\"\nB,2,2026-11-01,500\nC,3,2026-12-15,500\n"
	_, d, _, err := ParseCSV(SecDebtors, []byte(raw), asOf)
	if err == nil || d != nil {
		t.Fatalf("expected refusal, got %d rows", len(d))
	}
	if !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "line 4") || strings.Contains(err.Error(), "line 3") {
		t.Errorf("name the wrong rows by line: %v", err)
	}
	if !strings.Contains(err.Error(), "2 row(s)") {
		t.Errorf("count: %v", err)
	}
}

func TestCSVImportRefusesEmptyAndBadHeaders(t *testing.T) {
	asOf, _ := ParseDate("2026-11-30")
	for name, raw := range map[string]string{
		"empty":        "",
		"spaces":       "  \n ",
		"header only":  "category,description,value\n",
		"missing col":  "category,value\nraw,5\n",
		"dup col":      "category,description,value,value\nraw,x,5,6\n",
		"broken quote": "category,description,value\nraw,\"x,5\n",
	} {
		if _, _, _, err := ParseCSV(SecStock, []byte(raw), asOf); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
	if _, _, _, err := ParseCSV("bogus", []byte("a\n1\n"), asOf); err == nil {
		t.Error("unknown section")
	}
	s, _, _, err := ParseCSV(SecStock, []byte("category,description,quantity,unit,value\nraw,Coil,12.5,t,\"20,00,000\"\n"), asOf)
	if err != nil || len(s) != 1 || s[0].Value != 20*lakh || s[0].Quantity != "12.5" {
		t.Errorf("%v %+v", err, s)
	}
	_, _, c, err := ParseCSV(SecCreditors, []byte("party,amount\nCoil Co,800000\n"), asOf)
	if err != nil || len(c) != 1 || c[0].Amount != 8*lakh {
		t.Errorf("%v %+v", err, c)
	}
}
