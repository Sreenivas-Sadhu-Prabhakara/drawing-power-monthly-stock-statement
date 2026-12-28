package dp

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// MaxImportRows bounds one import; a monthly statement of a small business is
// far smaller.
const MaxImportRows = 5000

// Columns each section's CSV must carry (by header name, any order, any case).
// Optional columns may be left out.
var csvColumns = map[string]struct{ required, optional []string }{
	SecStock:     {[]string{"category", "description", "value"}, []string{"quantity", "unit", "excluded", "note"}},
	SecDebtors:   {[]string{"party", "invoice", "invoice_date", "amount"}, []string{"excluded", "note"}},
	SecCreditors: {[]string{"party", "amount"}, []string{"ref"}},
}

// CSVHeader is the header line the import expects for a section.
func CSVHeader(section string) string {
	c := csvColumns[section]
	return strings.Join(append(append([]string{}, c.required...), c.optional...), ",")
}

// ParseCSV reads a whole section from CSV. It is all or nothing: if any row is
// wrong, nothing is imported and every wrong row is named with its line
// number, so a half-read file can never look like a complete statement.
func ParseCSV(section string, raw []byte, asOf time.Time) ([]StockLine, []Debtor, []Creditor, error) {
	cols, ok := csvColumns[section]
	if !ok {
		return nil, nil, nil, fmt.Errorf("%q is not a section: use stock, debtors or creditors", section)
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // spreadsheet byte-order mark
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil, nil, errors.New("the file is empty: nothing was imported")
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("could not read the header line: %w", err)
	}
	at := map[string]int{}
	for i, h := range header {
		k := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(h)), " ", "_")
		if _, dup := at[k]; dup {
			return nil, nil, nil, fmt.Errorf("the column %q appears twice in the header", h)
		}
		at[k] = i
	}
	var missing []string
	for _, c := range cols.required {
		if _, ok := at[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, nil, nil, fmt.Errorf("the header lacks %s; the expected header is: %s", strings.Join(missing, ", "), CSVHeader(section))
	}

	var stock []StockLine
	var debtors []Debtor
	var creditors []Creditor
	var problems []string
	rows := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			problems = append(problems, err.Error())
			break
		}
		line, _ := r.FieldPos(0)
		get := func(c string) string {
			if i, ok := at[c]; ok && i < len(rec) {
				return rec[i]
			}
			return ""
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		rows++
		if len(rec) != len(header) {
			// An unquoted 2,50,000 splits into three cells and would read as Rs 2.
			problems = append(problems, fmt.Sprintf("line %d: %d cells where the header has %d; an amount with commas must be in quotes, as in \"2,50,000\" (a spreadsheet saves it that way)", line, len(rec), len(header)))
			continue
		}
		if rows > MaxImportRows {
			return nil, nil, nil, fmt.Errorf("more than %d rows: split the file", MaxImportRows)
		}
		var perr error
		switch section {
		case SecStock:
			var l StockLine
			l, perr = StockInput{get("category"), get("description"), get("quantity"), get("unit"), get("value"), get("excluded"), get("note")}.Parse()
			stock = append(stock, l)
		case SecDebtors:
			var d Debtor
			d, perr = DebtorInput{get("party"), get("invoice"), get("invoice_date"), get("amount"), get("excluded"), get("note")}.Parse(asOf)
			debtors = append(debtors, d)
		case SecCreditors:
			var c Creditor
			c, perr = CreditorInput{get("party"), get("ref"), get("amount")}.Parse()
			creditors = append(creditors, c)
		}
		if perr != nil {
			problems = append(problems, fmt.Sprintf("line %d: %v", line, perr))
		}
	}
	if n := len(problems); n > 0 {
		if n > 20 {
			problems = append(problems[:20], fmt.Sprintf("…and %d more", n-20))
		}
		return nil, nil, nil, fmt.Errorf("nothing was imported, because %d row(s) are wrong:\n%s", n, strings.Join(problems, "\n"))
	}
	if rows == 0 {
		return nil, nil, nil, errors.New("the file has a header but no rows: nothing was imported")
	}
	return stock, debtors, creditors, nil
}
