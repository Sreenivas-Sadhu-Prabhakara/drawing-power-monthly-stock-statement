package dp

import (
	"fmt"
	"time"
)

// This file is the ONLY place the printed stock statement is laid out.
//
// No format for a stock and book-debt statement is prescribed by RBI: each
// bank prints its own form. The layout below is THIS TOOL'S OWN working
// layout. It carries the figures a bank's form asks for, but it is not any
// bank's form; the operator copies the figures onto their bank's form, or asks
// the branch whether it accepts this one.

// LayoutNotice is printed on every statement and shown beside the print view.
const LayoutNotice = "This is the Open MSME tool's own working layout, not your bank's prescribed form. Banks each use their own stock-statement form: copy these figures onto it, or ask your branch whether it accepts this layout."

type Doc struct {
	Title    string      `json:"title"`
	Stamp    string      `json:"stamp"` // empty only for a finalised, current statement
	Notice   string      `json:"notice"`
	Header   [][2]string `json:"header"`
	Sections []DocTable  `json:"sections"`
	Summary  [][2]string `json:"summary"`
	Notes    []string    `json:"notes"`
	Sign     []string    `json:"sign"`
}

type DocTable struct {
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Num     []bool     `json:"num"` // which columns are amounts, for right-alignment
	Rows    [][]string `json:"rows"`
	Total   []string   `json:"total"`
	Empty   string     `json:"empty"`
}

func rs(p int64) string { return "₹" + Rupees(p) }

// Layout builds the printable statement.
func Layout(s Statement, r Result) Doc {
	t := s.Terms
	d := Doc{Title: "Statement of stock and book debts as on " + longDate(s.AsOf), Notice: LayoutNotice}
	switch {
	case s.Status == Draft:
		d.Stamp = "DRAFT — not finalised"
		if r.Draft {
			d.Stamp += "; sanction figures not confirmed"
		}
		if len(r.Missing) > 0 || r.Blocked() {
			d.Stamp += "; figures incomplete or in error"
		}
	case s.SupersededBy != 0:
		d.Stamp = fmt.Sprintf("SUPERSEDED by statement no. %d", s.SupersededBy)
	}
	opt := func(v string) string {
		if v == "" {
			return "—"
		}
		return v
	}
	d.Header = [][2]string{
		{"Borrower", opt(t.Borrower)},
		{"Bank and branch", opt(joinNonEmpty(t.Bank, t.Branch))},
		{"Cash-credit account", opt(t.AccountRef)},
		{"Sanction letter", opt(joinNonEmpty(t.SanctionRef, longDate(t.SanctionDate)))},
		{"Statement no.", fmt.Sprintf("%d", s.ID)},
	}
	if s.Revises != 0 {
		d.Header = append(d.Header, [2]string{"Revises", fmt.Sprintf("statement no. %d", s.Revises)})
	}
	if s.FinalisedAt != "" {
		d.Header = append(d.Header, [2]string{"Finalised (recorded)", s.FinalisedAt})
	}

	stock := DocTable{Title: "A. Stock", Columns: []string{"Category", "Description", "Quantity", "Value", "Counted for DP"}, Num: []bool{false, false, true, true, false}, Empty: "No stock entered."}
	for _, row := range r.StockRows {
		counted := "Yes"
		if !row.Counted {
			counted = "No: " + row.Why
			if row.Note != "" {
				counted += " (" + row.Note + ")"
			}
		}
		qty := row.Quantity
		if row.Unit != "" && qty != "" {
			qty += " " + row.Unit
		}
		stock.Rows = append(stock.Rows, []string{labelOf(row.Category, StockCategories), row.Description, opt(qty), rs(row.Value), counted})
	}
	stock.Total = []string{"Total stock", "", "", rs(r.StockTotal), "counted " + rs(r.StockCounted)}

	debts := DocTable{Title: "B. Book debts (receivables)", Columns: []string{"Customer", "Invoice", "Date", "Age (days)", "Amount", "Counted for DP"}, Num: []bool{false, false, false, true, true, false}, Empty: "No book debts entered."}
	for _, row := range r.DebtorRows {
		counted := "Yes"
		if row.Status != "eligible" {
			counted = "No: " + row.Why
			if row.Note != "" {
				counted += " (" + row.Note + ")"
			}
		}
		debts.Rows = append(debts.Rows, []string{row.Party, row.Invoice, row.InvoiceDate, fmt.Sprintf("%d", row.AgeDays), rs(row.Amount), counted})
	}
	debts.Total = []string{"Total book debts", "", "", "", rs(r.DebtorsTotal), "eligible " + rs(r.DebtorsElig)}

	ages := DocTable{Title: "C. Age of book debts", Columns: []string{"Age", "Bills", "Amount"}, Num: []bool{false, true, true}}
	for _, b := range r.Buckets {
		ages.Rows = append(ages.Rows, []string{b.Label, fmt.Sprintf("%d", b.Count), rs(b.Amount)})
	}

	cred := DocTable{Title: "D. Sundry creditors for goods (unpaid)", Columns: []string{"Supplier", "Bill", "Amount"}, Num: []bool{false, false, true}, Empty: "No creditors entered."}
	for _, c := range s.Creditors {
		cred.Rows = append(cred.Rows, []string{c.Party, opt(c.Ref), rs(c.Amount)})
	}
	cred.Total = []string{"Total creditors", "", rs(r.CreditorsTotal)}
	d.Sections = []DocTable{stock, debts, ages, cred}

	pct := func(p *int64) string {
		if p == nil {
			return "not entered"
		}
		return Percent(*p)
	}
	cut := "not entered"
	if t.CutoffDays != nil {
		cut = fmt.Sprintf("%d days", *t.CutoffDays)
	}
	limit := "not entered"
	if t.Limit != nil {
		limit = rs(*t.Limit)
	}
	out := "not entered"
	if r.HasOutstanding {
		out = rs(r.Outstanding)
	}
	d.Summary = [][2]string{
		{"Stock counted", rs(r.StockCounted)},
		{"Less: sundry creditors for goods", rs(r.CreditorsTotal)},
		{"Paid stock", rs(r.PaidStock)},
		{"Less: margin on stock at " + pct(t.StockMargin), rs(r.StockMargin)},
		{"Drawing power on stock", rs(r.StockDP)},
		{"Book debts not older than " + cut + ", less those left out", rs(r.DebtorsElig)},
	}
	if r.ExcessCredit > 0 {
		d.Summary = append(d.Summary, [2]string{"Less: creditors in excess of stock", rs(r.ExcessCredit)})
	}
	d.Summary = append(d.Summary,
		[2]string{"Less: margin on book debts at " + pct(t.DebtorMargin), rs(r.DebtorMargin)},
		[2]string{"Drawing power on book debts", rs(r.DebtorDP)},
		[2]string{"Drawing power computed", rs(r.ComputedDP)},
		[2]string{"Sanctioned limit", limit},
		[2]string{"Drawing power available (lesser of the two)", rs(r.AvailableDP)},
		[2]string{"Balance outstanding on " + s.AsOf, out},
	)
	if r.HasOutstanding {
		if r.ExcessOverDP > 0 {
			d.Summary = append(d.Summary, [2]string{"Drawn in excess of drawing power", rs(r.ExcessOverDP)})
		} else {
			d.Summary = append(d.Summary, [2]string{"Drawing power not drawn", rs(r.Headroom)})
		}
	}
	d.Notes = []string{
		"Book-debt age is counted in days from the invoice date to the statement date. Margins and the age limit are those entered from the sanction letter.",
		"Amounts are rounded down to the paisa after the margin is taken off.",
	}
	if t.Confirmed {
		d.Notes = append(d.Notes, "Sanction figures confirmed against the sanction letter by the operator, recorded "+t.ConfirmedAt+".")
	}
	for _, i := range r.Issues {
		d.Notes = append(d.Notes, "Check: "+i.Text)
	}
	d.Sign = []string{"Certified that the above particulars are correct as per our books on the date shown.", "Signature and seal of the borrower", "Date"}
	return d
}

func joinNonEmpty(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += ", "
		}
		out += p
	}
	return out
}

func longDate(iso string) string {
	d, err := time.Parse(isoDay, iso)
	if err != nil {
		return iso
	}
	return d.Format("2 January 2006")
}
