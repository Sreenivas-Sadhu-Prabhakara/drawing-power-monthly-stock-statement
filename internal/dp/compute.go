package dp

import (
	"fmt"
	"sort"
	"time"
)

// The drawing-power method this tool uses. RBI's directions require drawing
// power to rest on a current stock statement but do not set margins, the age
// limit for book debts, or the order of deductions: those come from each
// bank's sanction letter. This is one common method, stated in full so the
// operator can see where their bank differs:
//
//  1. Stock counted = stock value less the lines the operator left out.
//  2. Paid stock = stock counted less unpaid creditors. If creditors are more
//     than the stock, paid stock is nil and the EXCESS is taken off eligible
//     book debts too, rather than dropped (dropping it would overstate DP).
//  3. Eligible book debts = debts no older than the age limit, counted from
//     invoice date to statement date, less the lines left out.
//  4. DP on each = amount less its margin, rounded down to the paisa.
//  5. Drawing power = DP on stock + DP on book debts; the amount the account
//     may be drawn to is the lesser of that and the sanctioned limit.

type Issue struct {
	Level string `json:"level"` // "block": statement cannot be relied on or finalised; "warn": read it
	Text  string `json:"text"`
}

type DebtorRow struct {
	Debtor
	AgeDays int    `json:"ageDays"`
	Status  string `json:"status"` // eligible | over-age | left-out | invalid | pending
	Why     string `json:"why"`
}

type StockRow struct {
	StockLine
	Counted bool   `json:"counted"`
	Why     string `json:"why"`
}

type Bucket struct {
	Label  string `json:"label"`
	Count  int    `json:"count"`
	Amount int64  `json:"amount"`
}

type Verdict struct {
	Level string `json:"level"` // ok | warn | bad | unknown
	Head  string `json:"head"`
	Text  string `json:"text"`
}

type Result struct {
	Missing []string `json:"missing"`
	Issues  []Issue  `json:"issues"`
	Draft   bool     `json:"draft"` // the sanction figures have not been confirmed

	StockRows      []StockRow `json:"stockRows"`
	StockTotal     int64      `json:"stockTotal"`
	StockLeftOut   int64      `json:"stockLeftOut"`
	StockCounted   int64      `json:"stockCounted"`
	CreditorsTotal int64      `json:"creditorsTotal"`
	PaidStock      int64      `json:"paidStock"`
	ExcessCredit   int64      `json:"excessCredit"` // creditors beyond stock, taken off book debts
	StockMargin    int64      `json:"stockMargin"`  // the amount
	StockDP        int64      `json:"stockDP"`

	DebtorRows     []DebtorRow `json:"debtorRows"`
	Buckets        []Bucket    `json:"buckets"`
	DebtorsTotal   int64       `json:"debtorsTotal"`
	DebtorsOverAge int64       `json:"debtorsOverAge"`
	DebtorsLeftOut int64       `json:"debtorsLeftOut"`
	DebtorsInvalid int64       `json:"debtorsInvalid"`
	DebtorsElig    int64       `json:"debtorsEligible"`
	DebtorsNet     int64       `json:"debtorsNet"` // eligible less excess creditors
	DebtorMargin   int64       `json:"debtorMargin"`
	DebtorDP       int64       `json:"debtorDP"`

	ComputedDP  int64 `json:"computedDP"`
	Limit       int64 `json:"limit"`
	AvailableDP int64 `json:"availableDP"` // lesser of computed DP and limit
	LimitBinds  bool  `json:"limitBinds"`

	HasOutstanding bool  `json:"hasOutstanding"`
	Outstanding    int64 `json:"outstanding"`
	Planned        int64 `json:"planned"`
	Headroom       int64 `json:"headroom"`      // available DP less outstanding; negative when irregular
	AfterPlanned   int64 `json:"afterPlanned"`  // headroom after the planned drawal
	UtilisationBP  int64 `json:"utilisationBP"` // outstanding / available DP, rounded up
	ExcessOverDP   int64 `json:"excessOverDP"`  // outstanding beyond available DP today
	ExcessPlanned  int64 `json:"excessPlanned"` // beyond available DP once the planned drawal is made
	ExcessOverLim  int64 `json:"excessOverLimit"`

	StaleAfter string  `json:"staleAfter"` // last day this statement is within three months
	Stale      bool    `json:"stale"`
	Verdict    Verdict `json:"verdict"`
}

// Compute works out one statement as on its own date. today decides only
// whether the statement has gone stale.
func Compute(s Statement, today time.Time) Result {
	r := Result{Missing: []string{}, Issues: []Issue{}, StockRows: []StockRow{}, DebtorRows: []DebtorRow{}}
	asOf, err := ParseDate(s.AsOf)
	if err != nil {
		r.Missing = append(r.Missing, "a valid statement date")
		r.Verdict = Verdict{"unknown", "Cannot work out drawing power", "The statement has no valid date."}
		return r
	}
	t := s.Terms
	r.Missing = append(r.Missing, t.MissingFigures()...)
	r.Draft = !t.Confirmed
	var stockM, debtM int64
	cutoff := -1
	if t.StockMargin != nil {
		stockM = *t.StockMargin
	}
	if t.DebtorMargin != nil {
		debtM = *t.DebtorMargin
	}
	if t.CutoffDays != nil {
		cutoff = *t.CutoffDays
	}
	if t.Limit != nil {
		r.Limit = *t.Limit
	}

	// Stock.
	for _, l := range s.Stock {
		row := StockRow{StockLine: l, Counted: l.Exclude == ""}
		r.StockTotal += l.Value
		if row.Counted {
			r.StockCounted += l.Value
		} else {
			r.StockLeftOut += l.Value
			row.Why = labelOf(l.Exclude, StockExclusions)
		}
		r.StockRows = append(r.StockRows, row)
	}
	for _, c := range s.Creditors {
		r.CreditorsTotal += c.Amount
	}
	r.PaidStock = r.StockCounted - r.CreditorsTotal
	if r.PaidStock < 0 {
		r.ExcessCredit = -r.PaidStock
		r.PaidStock = 0
	}

	// Book debts.
	r.Buckets = []Bucket{{Label: "0–30 days"}, {Label: "31–60 days"}, {Label: "61–90 days"}, {Label: "91–180 days"}, {Label: "Over 180 days"}}
	for _, d := range s.Debtors {
		row := DebtorRow{Debtor: d}
		r.DebtorsTotal += d.Amount
		inv, err := ParseDate(d.InvoiceDate)
		switch {
		case err != nil || inv.After(asOf):
			row.Status, row.Why = "invalid", "invoice date is missing or after the statement date"
			r.DebtorsInvalid += d.Amount
			r.Issues = append(r.Issues, Issue{"block", fmt.Sprintf("Book debt %s / %s has an invoice date (%s) that is not on or before the statement date. It is not counted. Correct the line.", d.Party, d.Invoice, d.InvoiceDate)})
		default:
			row.AgeDays = DaysBetween(inv, asOf)
			b := 4
			switch {
			case row.AgeDays <= 30:
				b = 0
			case row.AgeDays <= 60:
				b = 1
			case row.AgeDays <= 90:
				b = 2
			case row.AgeDays <= 180:
				b = 3
			}
			r.Buckets[b].Count++
			r.Buckets[b].Amount += d.Amount
			switch {
			case cutoff >= 0 && row.AgeDays > cutoff:
				row.Status, row.Why = "over-age", fmt.Sprintf("%d days old, over the %d-day limit", row.AgeDays, cutoff)
				r.DebtorsOverAge += d.Amount
			case d.Exclude != "":
				row.Status, row.Why = "left-out", labelOf(d.Exclude, DebtorExclusions)
				r.DebtorsLeftOut += d.Amount
			case cutoff < 0:
				row.Status, row.Why = "pending", "age limit not entered yet: not counted"
			default:
				row.Status = "eligible"
				r.DebtorsElig += d.Amount
			}
		}
		r.DebtorRows = append(r.DebtorRows, row)
	}
	r.DebtorsNet = r.DebtorsElig - r.ExcessCredit
	if r.DebtorsNet < 0 {
		r.DebtorsNet = 0
	}
	if r.ExcessCredit > 0 {
		r.Issues = append(r.Issues, Issue{"warn", fmt.Sprintf("Unpaid creditors (₹%s) are more than the stock counted (₹%s). Paid stock is nil, and the ₹%s excess is taken off eligible book debts as well. If your sanction letter deducts creditors differently, the bank's figure will differ.", Rupees(r.CreditorsTotal), Rupees(r.StockCounted), Rupees(r.ExcessCredit))})
	}
	addDuplicateIssues(&r, s)

	r.StockDP = afterMargin(r.PaidStock, stockM)
	r.StockMargin = r.PaidStock - r.StockDP
	r.DebtorDP = afterMargin(r.DebtorsNet, debtM)
	r.DebtorMargin = r.DebtorsNet - r.DebtorDP
	r.ComputedDP = r.StockDP + r.DebtorDP
	r.AvailableDP = r.ComputedDP
	if t.Limit != nil && r.Limit < r.ComputedDP {
		r.AvailableDP, r.LimitBinds = r.Limit, true
	}

	if s.Position.Outstanding == nil {
		r.Missing = append(r.Missing, "outstanding balance in the account on the statement date")
	} else {
		r.HasOutstanding = true
		r.Outstanding = *s.Position.Outstanding
	}
	r.Planned = s.Position.Planned
	r.Headroom = r.AvailableDP - r.Outstanding
	r.AfterPlanned = r.Headroom - r.Planned
	if r.Headroom < 0 {
		r.ExcessOverDP = -r.Headroom
	}
	if r.AfterPlanned < 0 {
		r.ExcessPlanned = -r.AfterPlanned
	}
	if t.Limit != nil && r.Outstanding > r.Limit {
		r.ExcessOverLim = r.Outstanding - r.Limit
	}
	r.UtilisationBP = ratioBP(r.Outstanding, r.AvailableDP)

	stale := AddMonths(asOf, 3)
	r.StaleAfter = ISO(stale)
	r.Stale = today.After(stale)

	r.Verdict = verdict(r)
	return r
}

func addDuplicateIssues(r *Result, s Statement) {
	seen := map[string]Debtor{}
	names := map[string]map[string]bool{}
	leftOut := map[string]map[string]bool{}
	for _, d := range s.Debtors {
		k := Key(d.Party) + "|" + Key(d.Invoice)
		if first, ok := seen[k]; ok {
			r.Issues = append(r.Issues, Issue{"block", fmt.Sprintf("Invoice %q of %q appears more than once (also as %q of %q). A bill counted twice inflates drawing power. Delete the copy.", d.Invoice, d.Party, first.Invoice, first.Party)})
		} else {
			seen[k] = d
		}
		pk := Key(d.Party)
		if names[pk] == nil {
			names[pk], leftOut[pk] = map[string]bool{}, map[string]bool{}
		}
		names[pk][d.Party] = true
		leftOut[pk][d.Exclude] = true
	}
	var keys []string
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(names[k]) > 1 {
			var spell []string
			for n := range names[k] {
				spell = append(spell, fmt.Sprintf("%q", n))
			}
			sort.Strings(spell)
			r.Issues = append(r.Issues, Issue{"warn", fmt.Sprintf("These look like one customer typed differently: %v. Use one spelling so every bill of theirs is treated alike.", spell)})
		}
		if len(leftOut[k]) > 1 {
			r.Issues = append(r.Issues, Issue{"warn", fmt.Sprintf("Some bills of the same customer (%s) are left out and some are counted. An associate concern or a disputed customer is usually left out in full.", firstName(names[k]))})
		}
	}
	cseen := map[string]bool{}
	for _, c := range s.Creditors {
		if c.Ref == "" {
			continue
		}
		k := Key(c.Party) + "|" + Key(c.Ref)
		if cseen[k] {
			r.Issues = append(r.Issues, Issue{"warn", fmt.Sprintf("Creditor bill %q of %q appears more than once. That lowers drawing power; delete the copy if it is one bill.", c.Ref, c.Party)})
		}
		cseen[k] = true
	}
}

func firstName(m map[string]bool) string {
	var out []string
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return fmt.Sprintf("%q", out[0])
}

// Blocked reports whether something on the statement makes its figures
// unreliable.
func (r Result) Blocked() bool {
	for _, i := range r.Issues {
		if i.Level == "block" {
			return true
		}
	}
	return false
}

func verdict(r Result) Verdict {
	if len(r.Missing) > 0 {
		return Verdict{"unknown", "Cannot say yet", "Enter: " + join(r.Missing) + ". A blank figure is not treated as zero."}
	}
	if r.Blocked() {
		return Verdict{"unknown", "Not reliable until corrected", "Fix the problems listed below; until then this drawing power may be overstated."}
	}
	var v Verdict
	switch {
	case r.ExcessOverDP > 0:
		v = Verdict{"bad", "Irregular: drawn beyond drawing power", fmt.Sprintf("The account is ₹%s against drawing power of ₹%s: ₹%s over. Bring the balance down or add eligible stock and book debts.", Rupees(r.Outstanding), Rupees(r.AvailableDP), Rupees(r.ExcessOverDP))}
		if r.ExcessOverLim > 0 {
			v.Text += fmt.Sprintf(" It is also ₹%s over the sanctioned limit itself.", Rupees(r.ExcessOverLim))
		}
	case r.ExcessPlanned > 0:
		v = Verdict{"warn", "The planned drawal would breach drawing power", fmt.Sprintf("Drawing ₹%s more would take the account ₹%s over drawing power. You can draw at most ₹%s.", Rupees(r.Planned), Rupees(r.ExcessPlanned), Rupees(r.Headroom))}
	default:
		v = Verdict{"ok", "Within drawing power", fmt.Sprintf("₹%s drawn against ₹%s; ₹%s can still be drawn", Rupees(r.Outstanding), Rupees(r.AvailableDP), Rupees(r.AfterPlanned))}
		if r.Planned > 0 {
			v.Text += " after the planned drawal"
		}
		v.Text += ", on the figures entered."
	}
	if r.Stale {
		old := fmt.Sprintf("This statement is more than three months old (it ran to %s): RBI's directions deem the balance irregular when drawing power rests on a statement that old. Prepare a current statement.", r.StaleAfter)
		if v.Level != "bad" { // para 15(4): the whole balance is irregular, so no "you can draw" headline or text
			v = Verdict{"bad", "Statement too old to support drawing power", old}
		} else {
			v.Text += " " + old
		}
	}
	if r.Draft {
		v.Text += " DRAFT: the sanction figures have not been confirmed against the sanction letter."
		if v.Level == "ok" {
			v.Level = "warn"
		}
	}
	return v
}

func join(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}
