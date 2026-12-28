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

// Review: the reader took rows of any length, so an unquoted 2,50,000 split
// into "2", "50" and "000" and a Rs 2,50,000 creditor imported as Rs 2,
// overstating paid stock and drawing power with no error.
func TestCSVRowWithTheWrongNumberOfCellsIsRefused(t *testing.T) {
	asOf, _ := ParseDate("2026-11-30")
	for name, c := range map[string]struct{ section, raw string }{
		"creditor, unquoted lakh": {SecCreditors, "party,amount,ref\nSteel Supplier,2,50,000,B-17\nPaint Co,15000,P-2\n"},
		"debtor, unquoted lakh":   {SecDebtors, "party,invoice,invoice_date,amount\nAsha Motors,101,2026-11-10,6,00,000\n"},
		"short row":               {SecCreditors, "party,amount,ref\nPaint Co,15000\n"},
	} {
		_, _, cr, err := ParseCSV(c.section, []byte(c.raw), asOf)
		if err == nil || cr != nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "quotes") {
			t.Errorf("%s: want the row refused by line with a word about quotes, got %v %+v", name, err, cr)
		}
	}
	_, _, cr, err := ParseCSV(SecCreditors, []byte("party,amount,ref\nSteel Supplier,\"2,50,000\",B-17\n"), asOf)
	if err != nil || len(cr) != 1 || cr[0].Amount != 250000*100 {
		t.Errorf("a quoted amount must still import: %v %+v", err, cr)
	}
}
