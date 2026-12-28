package dp

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The interface and the CSV import both send what the operator typed, as
// text. Every typed figure is read here, in one place, by the strict parsers.

type StockInput struct {
	Category    string `json:"category"`
	Description string `json:"description"`
	Quantity    string `json:"quantity"`
	Unit        string `json:"unit"`
	Value       string `json:"value"`
	Exclude     string `json:"exclude"`
	Note        string `json:"note"`
}

type DebtorInput struct {
	Party       string `json:"party"`
	Invoice     string `json:"invoice"`
	InvoiceDate string `json:"invoiceDate"`
	Amount      string `json:"amount"`
	Exclude     string `json:"exclude"`
	Note        string `json:"note"`
}

type CreditorInput struct {
	Party  string `json:"party"`
	Ref    string `json:"ref"`
	Amount string `json:"amount"`
}

type TermsInput struct {
	Borrower     string `json:"borrower"`
	Bank         string `json:"bank"`
	Branch       string `json:"branch"`
	AccountRef   string `json:"accountRef"`
	SanctionRef  string `json:"sanctionRef"`
	SanctionDate string `json:"sanctionDate"`
	Limit        string `json:"limit"`
	StockMargin  string `json:"stockMargin"`
	DebtorMargin string `json:"debtorMargin"`
	CutoffDays   string `json:"cutoffDays"`
	Confirmed    bool   `json:"confirmed"`
}

type PositionInput struct {
	Outstanding string `json:"outstanding"`
	Planned     string `json:"planned"`
}

var quantityRe = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,3})?$`)

// Fields that matter to a reader get named in every error so a CSV error can
// be traced to its cell.
func fieldErr(field string, err error) error { return fmt.Errorf("%s: %w", field, err) }

func (in StockInput) Parse() (StockLine, error) {
	var l StockLine
	var err error
	l.Category = strings.ToLower(strings.TrimSpace(in.Category))
	if !codeIn(l.Category, StockCategories) {
		return l, fieldErr("category", fmt.Errorf("%q is not one of %s", in.Category, codes(StockCategories)))
	}
	if l.Description, err = clean(in.Description, 120); err != nil {
		return l, fieldErr("description", err)
	}
	if l.Description == "" {
		return l, fieldErr("description", errors.New("say what the stock is"))
	}
	q := strings.TrimSpace(in.Quantity)
	if q != "" && !quantityRe.MatchString(q) {
		return l, fieldErr("quantity", fmt.Errorf("%q is not a quantity: digits with at most three decimals, no commas", in.Quantity))
	}
	l.Quantity = q
	if l.Unit, err = clean(in.Unit, 20); err != nil {
		return l, fieldErr("unit", err)
	}
	if l.Value, err = ParseRupees(in.Value); err != nil {
		return l, fieldErr("value", err)
	}
	if l.Exclude, l.Note, err = exclusion(in.Exclude, in.Note, StockExclusions); err != nil {
		return l, err
	}
	return l, nil
}

// Parse reads a book debt. asOf is the statement date: an invoice raised after
// it cannot be outstanding on it, and is refused.
func (in DebtorInput) Parse(asOf time.Time) (Debtor, error) {
	var d Debtor
	var err error
	if d.Party, err = clean(in.Party, 120); err != nil {
		return d, fieldErr("party", err)
	}
	if d.Party == "" {
		return d, fieldErr("party", errors.New("name the customer who owes it"))
	}
	if d.Invoice, err = clean(in.Invoice, 40); err != nil {
		return d, fieldErr("invoice", err)
	}
	if d.Invoice == "" {
		return d, fieldErr("invoice", errors.New("give the invoice number, so the same bill is not counted twice"))
	}
	date, err := ParseDate(in.InvoiceDate)
	if err != nil {
		return d, fieldErr("invoice date", err)
	}
	if date.After(asOf) {
		return d, fieldErr("invoice date", fmt.Errorf("%s is after the statement date %s: it cannot be owed on that date", ISO(date), ISO(asOf)))
	}
	d.InvoiceDate = ISO(date)
	if d.Amount, err = ParseRupees(in.Amount); err != nil {
		return d, fieldErr("amount", err)
	}
	if d.Amount == 0 {
		return d, fieldErr("amount", errors.New("a book debt of nothing is not a book debt: leave the line out"))
	}
	if d.Exclude, d.Note, err = exclusion(in.Exclude, in.Note, DebtorExclusions); err != nil {
		return d, err
	}
	return d, nil
}

func (in CreditorInput) Parse() (Creditor, error) {
	var c Creditor
	var err error
	if c.Party, err = clean(in.Party, 120); err != nil {
		return c, fieldErr("party", err)
	}
	if c.Party == "" {
		return c, fieldErr("party", errors.New("name the supplier who is owed"))
	}
	if c.Ref, err = clean(in.Ref, 40); err != nil {
		return c, fieldErr("bill", err)
	}
	if c.Amount, err = ParseRupees(in.Amount); err != nil {
		return c, fieldErr("amount", err)
	}
	if c.Amount == 0 {
		return c, fieldErr("amount", errors.New("leave out a supplier who is owed nothing"))
	}
	return c, nil
}

func exclusion(code, note string, list []struct{ Code, Label string }) (string, string, error) {
	c := strings.ToLower(strings.TrimSpace(code))
	n, err := clean(note, 200)
	if err != nil {
		return "", "", fieldErr("note", err)
	}
	if c != "" && !codeIn(c, list) {
		return "", "", fieldErr("left out because", fmt.Errorf("%q is not one of: blank (counted), %s", code, codes(list)))
	}
	if c == "other" && n == "" {
		return "", "", fieldErr("note", errors.New("say why the line is left out"))
	}
	return c, n, nil
}

// Parse reads the sanction terms. Blank figures stay blank (nil). Confirmed
// only sticks when every figure is present.
func (in TermsInput) Parse() (Terms, error) {
	var t Terms
	var err error
	texts := []struct {
		dst   *string
		src   string
		name  string
		limit int
	}{
		{&t.Borrower, in.Borrower, "borrower", 120},
		{&t.Bank, in.Bank, "bank", 80},
		{&t.Branch, in.Branch, "branch", 80},
		{&t.AccountRef, in.AccountRef, "account", 40},
		{&t.SanctionRef, in.SanctionRef, "sanction letter reference", 80},
	}
	for _, f := range texts {
		if *f.dst, err = clean(f.src, f.limit); err != nil {
			return t, fieldErr(f.name, err)
		}
	}
	if strings.TrimSpace(in.SanctionDate) != "" {
		d, err := ParseDate(in.SanctionDate)
		if err != nil {
			return t, fieldErr("sanction date", err)
		}
		t.SanctionDate = ISO(d)
	}
	if strings.TrimSpace(in.Limit) != "" {
		v, err := ParseRupees(in.Limit)
		if err != nil {
			return t, fieldErr("sanctioned limit", err)
		}
		if v == 0 {
			return t, fieldErr("sanctioned limit", errors.New("a limit of nothing allows no drawing"))
		}
		t.Limit = &v
	}
	for _, m := range []struct {
		dst  **int64
		src  string
		name string
	}{{&t.StockMargin, in.StockMargin, "margin on stock"}, {&t.DebtorMargin, in.DebtorMargin, "margin on book debts"}} {
		if strings.TrimSpace(m.src) == "" {
			continue
		}
		v, err := ParsePercent(m.src)
		if err != nil {
			return t, fieldErr(m.name, err)
		}
		*m.dst = &v
	}
	if c := strings.TrimSpace(in.CutoffDays); c != "" {
		v, err := strconv.Atoi(c)
		if err != nil || v < 1 || v > 3650 {
			return t, fieldErr("age limit for book debts", fmt.Errorf("%q is not a number of days between 1 and 3650", in.CutoffDays))
		}
		t.CutoffDays = &v
	}
	t.Confirmed = in.Confirmed
	if t.Confirmed && len(t.MissingFigures()) > 0 {
		return t, errors.New("enter every figure before confirming it against the sanction letter: " + strings.Join(t.MissingFigures(), ", "))
	}
	return t, nil
}

// MissingFigures names the sanction figures not yet entered.
func (t Terms) MissingFigures() []string {
	var out []string
	if t.Limit == nil {
		out = append(out, "sanctioned limit")
	}
	if t.StockMargin == nil {
		out = append(out, "margin on stock")
	}
	if t.DebtorMargin == nil {
		out = append(out, "margin on book debts")
	}
	if t.CutoffDays == nil {
		out = append(out, "age limit for book debts")
	}
	return out
}

// SameFigures reports whether two sets of terms carry the same numbers, which
// is what decides whether a confirmation still holds.
func (t Terms) SameFigures(o Terms) bool {
	eq := func(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	ei := func(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	return eq(t.Limit, o.Limit) && eq(t.StockMargin, o.StockMargin) && eq(t.DebtorMargin, o.DebtorMargin) && ei(t.CutoffDays, o.CutoffDays)
}

func (in PositionInput) Parse() (Position, error) {
	var p Position
	if strings.TrimSpace(in.Outstanding) != "" {
		v, err := ParseRupees(in.Outstanding)
		if err != nil {
			return p, fieldErr("outstanding balance", err)
		}
		p.Outstanding = &v
	}
	if strings.TrimSpace(in.Planned) != "" {
		v, err := ParseRupees(in.Planned)
		if err != nil {
			return p, fieldErr("planned drawal", err)
		}
		p.Planned = v
	}
	return p, nil
}
