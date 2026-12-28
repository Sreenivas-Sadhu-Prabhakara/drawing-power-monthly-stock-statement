package dp

import (
	"strings"
	"testing"
	"time"
)

var (
	now   = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	today = DayOf(now)
)

func p64(v int64) *int64 { return &v }
func pint(v int) *int    { return &v }

const lakh = 100000 * 100 // one lakh rupees in paise

func terms() Terms {
	return Terms{Limit: p64(50 * lakh), StockMargin: p64(2500), DebtorMargin: p64(4000), CutoffDays: pint(90), Confirmed: true, ConfirmedAt: "x"}
}

// The worked example (made up), checked by hand:
//
//	stock 20L RM + 15L FG + 2L slow FG (left out)  -> counted 35L
//	creditors 8L + 2L                              -> 10L
//	paid stock 25L, margin 25% = 6.25L             -> DP on stock 18.75L
//	debts: 6L at 20 days, 4L at 90 days (counted),
//	       3L at 91 days (over age), 1.5L associate (left out)
//	eligible 10L, margin 40% = 4L                  -> DP on debts 6L
//	drawing power 24.75L, under the 50L limit.
func example() Statement {
	return Statement{ID: 1, AsOf: "2026-11-30", Status: Draft, Terms: terms(),
		Stock: []StockLine{
			{ID: 1, Category: "raw", Description: "Steel coil", Value: 20 * lakh},
			{ID: 2, Category: "finished", Description: "Brackets", Value: 15 * lakh},
			{ID: 3, Category: "finished", Description: "Old brackets", Value: 2 * lakh, Exclude: "slow"},
		},
		Creditors: []Creditor{{ID: 4, Party: "Coil Co", Ref: "B1", Amount: 8 * lakh}, {ID: 5, Party: "Paint Co", Ref: "B2", Amount: 2 * lakh}},
		Debtors: []Debtor{
			{ID: 6, Party: "Asha Motors", Invoice: "101", InvoiceDate: "2026-11-10", Amount: 6 * lakh},
			{ID: 7, Party: "Bharat Fab", Invoice: "88", InvoiceDate: "2026-09-01", Amount: 4 * lakh},
			{ID: 8, Party: "Chetan Works", Invoice: "75", InvoiceDate: "2026-08-31", Amount: 3 * lakh},
			{ID: 9, Party: "Sister Unit", Invoice: "99", InvoiceDate: "2026-11-01", Amount: 150000 * 100, Exclude: "associate"},
		},
		Position: Position{Outstanding: p64(26 * lakh)},
	}
}

func TestWorkedExample(t *testing.T) {
	r := Compute(example(), today)
	checks := []struct {
		name      string
		got, want int64
	}{
		{"stock counted", r.StockCounted, 35 * lakh},
		{"stock left out", r.StockLeftOut, 2 * lakh},
		{"creditors", r.CreditorsTotal, 10 * lakh},
		{"paid stock", r.PaidStock, 25 * lakh},
		{"stock margin", r.StockMargin, 625000 * 100},
		{"stock DP", r.StockDP, 1875000 * 100},
		{"debts eligible", r.DebtorsElig, 10 * lakh},
		{"debts over age", r.DebtorsOverAge, 3 * lakh},
		{"debts left out", r.DebtorsLeftOut, 150000 * 100},
		{"debtor DP", r.DebtorDP, 6 * lakh},
		{"computed DP", r.ComputedDP, 2475000 * 100},
		{"available DP", r.AvailableDP, 2475000 * 100},
		{"excess over DP", r.ExcessOverDP, 125000 * 100},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = ₹%s; want ₹%s", c.name, Rupees(c.got), Rupees(c.want))
		}
	}
	if r.Verdict.Level != "bad" || !strings.Contains(r.Verdict.Text, "1,25,000.00") {
		t.Errorf("26L drawn against 24.75L must read irregular by 1.25L: %+v", r.Verdict)
	}
	if r.UtilisationBP != 10506 { // 26 / 24.75 = 105.0505..% rounded up
		t.Errorf("utilisation = %d bp", r.UtilisationBP)
	}
}

// Hazard 1: a debt past the cut-off counted, or aged against the wrong day.
func TestAgeLimitBoundaryAndStatementDate(t *testing.T) {
	r := Compute(example(), today)
	status := map[int]string{}
	ages := map[int]int{}
	for _, d := range r.DebtorRows {
		status[d.ID], ages[d.ID] = d.Status, d.AgeDays
	}
	if ages[7] != 90 || status[7] != "eligible" {
		t.Errorf("a debt exactly 90 days old on a 90-day limit is counted: %d %s", ages[7], status[7])
	}
	if ages[8] != 91 || status[8] != "over-age" {
		t.Errorf("a debt 91 days old is left out: %d %s", ages[8], status[8])
	}
	// The same statement computed months later must not age its debts further.
	later := Compute(example(), today.AddDate(1, 0, 0))
	if later.DebtorsElig != r.DebtorsElig {
		t.Errorf("ageing must be to the statement date, not to today: %d vs %d", later.DebtorsElig, r.DebtorsElig)
	}
	// An over-age debt that is also marked left out is counted once, as over age.
	s := example()
	s.Debtors[2].Exclude = "disputed"
	r2 := Compute(s, today)
	if r2.DebtorsOverAge+r2.DebtorsLeftOut+r2.DebtorsElig != r2.DebtorsTotal {
		t.Errorf("every rupee of debts lands in exactly one place")
	}
}

func TestInvoiceAfterStatementDateIsRefusedAndBlocks(t *testing.T) {
	asOf, _ := ParseDate("2026-11-30")
	if _, err := (DebtorInput{"X", "1", "2026-12-01", "100", "", ""}).Parse(asOf); err == nil {
		t.Fatal("an invoice dated after the statement date must be refused")
	}
	s := example()
	s.Debtors = append(s.Debtors, Debtor{ID: 20, Party: "Late", Invoice: "9", InvoiceDate: "2026-12-02", Amount: 10 * lakh})
	r := Compute(s, today)
	if !r.Blocked() || r.DebtorsElig != 10*lakh || r.Verdict.Level != "unknown" {
		t.Errorf("a future invoice in the file must block, not be counted: elig=%d %+v", r.DebtorsElig, r.Verdict)
	}
}

// Hazard 2: creditors larger than the stock silently floored at nil.
func TestCreditorsBeyondStockComeOffDebts(t *testing.T) {
	s := example()
	s.Stock = []StockLine{{ID: 1, Category: "raw", Description: "x", Value: 5 * lakh}}
	s.Creditors = []Creditor{{ID: 2, Party: "C", Amount: 7 * lakh}}
	r := Compute(s, today)
	if r.PaidStock != 0 || r.ExcessCredit != 2*lakh || r.DebtorsNet != 8*lakh {
		t.Fatalf("paid=%d excess=%d net=%d", r.PaidStock, r.ExcessCredit, r.DebtorsNet)
	}
	if r.ComputedDP != 480000*100 { // 8L less 40%
		t.Errorf("DP = ₹%s; want ₹4,80,000.00", Rupees(r.ComputedDP))
	}
	found := false
	for _, i := range r.Issues {
		found = found || strings.Contains(i.Text, "excess")
	}
	if !found {
		t.Error("the excess must be said, not just taken")
	}
	// Creditors beyond stock AND debts: DP is nil, never negative.
	s.Creditors[0].Amount = 100 * lakh
	if r := Compute(s, today); r.ComputedDP != 0 || r.DebtorsNet != 0 {
		t.Errorf("DP floors at nil: %d", r.ComputedDP)
	}
}

// Hazard 3: guessed or unconfirmed terms shown as a clean answer.
func TestMissingTermsGiveNoVerdict(t *testing.T) {
	s := example()
	s.Terms = Terms{}
	r := Compute(s, today)
	if r.Verdict.Level != "unknown" || len(r.Missing) < 4 {
		t.Fatalf("no terms, no verdict: %+v %v", r.Verdict, r.Missing)
	}
	if r.DebtorsElig != 0 {
		t.Error("without an age limit no debt can be called eligible")
	}
	s.Terms = terms()
	s.Terms.Confirmed = false
	s.Position.Outstanding = p64(10 * lakh)
	r = Compute(s, today)
	if r.Verdict.Level != "warn" || !strings.Contains(r.Verdict.Text, "DRAFT") || !r.Draft {
		t.Errorf("unconfirmed terms must read as a draft, never a clean ok: %+v", r.Verdict)
	}
}

func TestStaleStatement(t *testing.T) {
	s := example()
	s.Position.Outstanding = p64(10 * lakh)
	if r := Compute(s, DayOf(time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC))); r.Stale || r.Verdict.Level != "ok" {
		t.Errorf("on the last day of three months the statement still holds: %+v", r.Verdict)
	}
	r := Compute(s, DayOf(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)))
	if !r.Stale || r.Verdict.Level != "bad" || !strings.Contains(r.Verdict.Text, "three months") {
		t.Errorf("the day after, it is stale: %+v", r.Verdict)
	}
}

// Hazard 4: a blank balance read as nothing drawn, the limit ignored, the
// planned drawal ignored.
func TestBlankOutstandingIsNotZero(t *testing.T) {
	s := example()
	s.Position.Outstanding = nil
	r := Compute(s, today)
	if r.Verdict.Level == "ok" || r.Verdict.Level != "unknown" {
		t.Errorf("no balance entered must not read as within DP: %+v", r.Verdict)
	}
}

func TestLimitCapsDrawingPower(t *testing.T) {
	s := example()
	s.Terms.Limit = p64(20 * lakh)
	s.Position.Outstanding = p64(22 * lakh)
	r := Compute(s, today)
	if !r.LimitBinds || r.AvailableDP != 20*lakh || r.ExcessOverDP != 2*lakh || r.ExcessOverLim != 2*lakh {
		t.Fatalf("binds=%v avail=%d excess=%d", r.LimitBinds, r.AvailableDP, r.ExcessOverDP)
	}
	if r.Verdict.Level != "bad" || !strings.Contains(r.Verdict.Text, "sanctioned limit") {
		t.Errorf("%+v", r.Verdict)
	}
}

func TestPlannedDrawalWarns(t *testing.T) {
	s := example()
	s.Position = Position{Outstanding: p64(22 * lakh), Planned: 3 * lakh}
	r := Compute(s, today)
	if r.Verdict.Level != "warn" || r.ExcessPlanned != 25000*100 || r.Headroom != 275000*100 {
		t.Fatalf("%+v excess=%d headroom=%d", r.Verdict, r.ExcessPlanned, r.Headroom)
	}
	if !strings.Contains(r.Verdict.Text, "2,75,000.00") {
		t.Errorf("say how much can be drawn: %s", r.Verdict.Text)
	}
	s.Position.Planned = 275000 * 100 // exactly the headroom: allowed
	if r := Compute(s, today); r.Verdict.Level != "ok" || r.AfterPlanned != 0 {
		t.Errorf("drawing exactly to DP is within it: %+v", r.Verdict)
	}
}

// Hazard 6: one bill counted twice, or one customer typed two ways.
func TestDuplicateInvoiceBlocks(t *testing.T) {
	s := example()
	s.Debtors = append(s.Debtors, Debtor{ID: 30, Party: "ASHA MOTORS.", Invoice: " 101", InvoiceDate: "2026-11-10", Amount: 6 * lakh})
	r := Compute(s, today)
	if !r.Blocked() || r.Verdict.Level != "unknown" {
		t.Fatalf("a duplicate bill must block: %+v", r.Verdict)
	}
	b := &Book{Statements: []Statement{s}}
	b.Normalise()
	if err := b.Finalise(1, now); err == nil {
		t.Error("a statement with a duplicate bill must not finalise")
	}
}

func TestLookAlikeCustomersAreNamed(t *testing.T) {
	s := example()
	s.Debtors = append(s.Debtors, Debtor{ID: 31, Party: "SisterUnit", Invoice: "100", InvoiceDate: "2026-11-02", Amount: lakh})
	r := Compute(s, today)
	var look, mixed bool
	for _, i := range r.Issues {
		look = look || strings.Contains(i.Text, "typed differently")
		mixed = mixed || strings.Contains(i.Text, "left out and some are counted")
	}
	if !look || !mixed {
		t.Errorf("look-alike and mixed exclusion warnings: %v", r.Issues)
	}
}

// Review: a stale statement with a planned drawal stayed "warn" and headlined
// "You can draw at most ...". Para 15(4) deems the whole balance irregular, so
// staleness outranks the planned-drawal warning.
func TestStaleOutranksPlannedDrawal(t *testing.T) {
	s := example()
	s.Position = Position{Outstanding: p64(22 * lakh), Planned: 3 * lakh} // a planned breach, as in TestPlannedDrawalWarns
	r := Compute(s, DayOf(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)))
	if !r.Stale || r.Verdict.Level != "bad" || r.Verdict.Head != "Statement too old to support drawing power" {
		t.Errorf("a stale statement must not read as a mere warning: %+v", r.Verdict)
	}
	if strings.Contains(r.Verdict.Text, "draw at most") || strings.Contains(r.Verdict.Text, "can still be drawn") {
		t.Errorf("a stale statement must not say how much can be drawn: %s", r.Verdict.Text)
	}
}
