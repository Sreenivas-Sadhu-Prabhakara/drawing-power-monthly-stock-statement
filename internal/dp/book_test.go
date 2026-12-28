package dp

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func confirmedTerms() TermsInput {
	return TermsInput{Borrower: "Test Pvt Ltd", Limit: "50,00,000", StockMargin: "25", DebtorMargin: "40", CutoffDays: "90", Confirmed: true}
}

func fill(t *testing.T, b *Book, id int) {
	t.Helper()
	if err := b.SetTerms(id, confirmedTerms(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutStock(id, 0, StockInput{Category: "raw", Description: "Coil", Value: "20,00,000"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutDebtor(id, 0, DebtorInput{Party: "A", Invoice: "1", InvoiceDate: "10/10/2026", Amount: "6,00,000"}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetPosition(id, PositionInput{Outstanding: "10,00,000"}); err != nil {
		t.Fatal(err)
	}
}

// Hazard 3: a margin edited later rewrites a statement already given to the
// bank. Each statement carries its own terms, and a finalised one is frozen.
func TestFinalisedStatementIsFrozenAndKeepsItsTerms(t *testing.T) {
	b := New()
	s, err := b.Create("2026-10-31", now)
	if err != nil {
		t.Fatal(err)
	}
	fill(t, b, s.ID)
	if err := b.Finalise(s.ID, now); err != nil {
		t.Fatal(err)
	}
	before := Compute(*mustFind(t, b, 1), today).ComputedDP

	for name, err := range map[string]error{
		"terms":    b.SetTerms(1, TermsInput{StockMargin: "10"}, now),
		"position": b.SetPosition(1, PositionInput{Outstanding: "1"}),
		"delete":   b.Delete(1),
		"line":     b.DeleteLine(1, SecStock, 1),
		"import":   b.Replace(1, SecStock, nil, nil, nil),
	} {
		if !errors.Is(err, ErrFinal) {
			t.Errorf("%s on a finalised statement: %v", name, err)
		}
	}
	if _, err := b.PutStock(1, 0, StockInput{Category: "raw", Description: "x", Value: "1"}); !errors.Is(err, ErrFinal) {
		t.Errorf("adding stock to a finalised statement: %v", err)
	}

	next, err := b.Create("2026-11-30", now)
	if err != nil {
		t.Fatal(err)
	}
	if next.Terms.Confirmed || next.Terms.Limit == nil || *next.Terms.StockMargin != 2500 {
		t.Errorf("terms are copied but must be confirmed again: %+v", next.Terms)
	}
	if len(next.Stock) != 0 || len(next.Debtors) != 0 || next.Position.Outstanding != nil {
		t.Error("last month's stock, debts and balance must not be carried into this month")
	}
	if err := b.SetTerms(next.ID, TermsInput{Limit: "50,00,000", StockMargin: "40", DebtorMargin: "40", CutoffDays: "60"}, now); err != nil {
		t.Fatal(err)
	}
	if after := Compute(*mustFind(t, b, 1), today).ComputedDP; after != before {
		t.Errorf("changing next month's margin changed a finalised statement: %d -> %d", before, after)
	}
}

func TestChangingAFigureClearsConfirmation(t *testing.T) {
	b := New()
	s, _ := b.Create("2026-11-30", now)
	if err := b.SetTerms(s.ID, confirmedTerms(), now); err != nil {
		t.Fatal(err)
	}
	changed := confirmedTerms()
	changed.StockMargin = "20" // the form still has the box ticked
	if err := b.SetTerms(s.ID, changed, now); err != nil {
		t.Fatal(err)
	}
	if mustFind(t, b, s.ID).Terms.Confirmed {
		t.Error("a confirmation is of particular figures; changing one must clear it")
	}
	if err := b.SetTerms(s.ID, TermsInput{Limit: "1", Confirmed: true}, now); err == nil {
		t.Error("confirming with figures missing must be refused")
	}
}

func TestFinaliseRefusesUntilComplete(t *testing.T) {
	b := New()
	s, _ := b.Create("2026-11-30", now)
	if err := b.Finalise(s.ID, now); err == nil {
		t.Fatal("an empty draft must not finalise")
	}
	fill(t, b, s.ID)
	in := confirmedTerms()
	in.Confirmed = false
	_ = b.SetTerms(s.ID, in, now)
	if err := b.Finalise(s.ID, now); err == nil || !strings.Contains(err.Error(), "confirmed") {
		t.Errorf("unconfirmed terms: %v", err)
	}
}

func TestCreateRefusesFutureAndDuplicateDates(t *testing.T) {
	b := New()
	if _, err := b.Create("2026-12-06", now); err == nil {
		t.Error("a statement dated tomorrow must be refused")
	}
	if _, err := b.Create("2026-12-05", now); err != nil {
		t.Errorf("today is allowed: %v", err)
	}
	if _, err := b.Create("05/12/2026", now); err == nil {
		t.Error("a second statement for the same date must be refused")
	}
}

// A correction is a new statement naming the one it replaces; the original
// stays on file.
func TestReviseSupersedes(t *testing.T) {
	b := New()
	s, _ := b.Create("2026-11-30", now)
	fill(t, b, s.ID)
	if err := b.Finalise(s.ID, now); err != nil {
		t.Fatal(err)
	}
	rev, err := b.Revise(1, now)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Revises != 1 || rev.Status != Draft || len(rev.Stock) != 1 || rev.Terms.Confirmed {
		t.Fatalf("revision: %+v", rev)
	}
	revID := rev.ID
	if _, err := b.Revise(1, now); err == nil {
		t.Error("only one open revision at a time")
	}
	if _, err := b.PutStock(revID, 1, StockInput{Category: "raw", Description: "Coil", Value: "18,00,000"}); err != nil {
		t.Fatal(err)
	}
	if mustFind(t, b, 1).Stock[0].Value != 20*lakh {
		t.Fatal("editing the revision changed the original's lines")
	}
	if l := b.Latest(); l.ID != 1 {
		t.Errorf("until the revision is finalised the original stands: %d", l.ID)
	}
	if err := b.SetTerms(revID, confirmedTerms(), now); err != nil {
		t.Fatal(err)
	}
	if err := b.Finalise(revID, now); err != nil {
		t.Fatal(err)
	}
	if mustFind(t, b, 1).SupersededBy != revID || b.Latest().ID != revID {
		t.Error("the finalised revision supersedes the original")
	}
	doc := Layout(*mustFind(t, b, 1), Compute(*mustFind(t, b, 1), today))
	if !strings.Contains(doc.Stamp, "SUPERSEDED") {
		t.Errorf("a superseded statement prints as superseded: %q", doc.Stamp)
	}
}

func TestLayoutStampsDraftAndNamesItself(t *testing.T) {
	s := example()
	s.Terms.Confirmed = false
	doc := Layout(s, Compute(s, today))
	if !strings.Contains(doc.Stamp, "DRAFT") || !strings.Contains(doc.Stamp, "not confirmed") {
		t.Errorf("stamp: %q", doc.Stamp)
	}
	if !strings.Contains(doc.Notice, "not your bank's prescribed form") {
		t.Errorf("the layout must say it is the tool's own: %q", doc.Notice)
	}
	s.Status = Final
	s.Terms.Confirmed = true
	if doc := Layout(s, Compute(s, today)); doc.Stamp != "" {
		t.Errorf("a finalised current statement prints clean: %q", doc.Stamp)
	}
}

func TestDeleteLineAndUnknownSection(t *testing.T) {
	b := New()
	s, _ := b.Create("2026-11-30", now)
	id, _ := b.PutStock(s.ID, 0, StockInput{Category: "raw", Description: "x", Value: "5"})
	if err := b.DeleteLine(s.ID, "bogus", id); err == nil {
		t.Error("unknown section")
	}
	if err := b.DeleteLine(s.ID, SecStock, id); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteLine(s.ID, SecStock, id); err == nil {
		t.Error("deleting twice")
	}
	id2, _ := b.PutStock(s.ID, 0, StockInput{Category: "raw", Description: "y", Value: "5"})
	if id2 == id {
		t.Error("line numbers are not reused")
	}
}

func TestInputValidation(t *testing.T) {
	bad := []StockInput{
		{Category: "gold", Description: "x", Value: "1"},
		{Category: "raw", Description: "", Value: "1"},
		{Category: "raw", Description: "x", Value: "1,5"},
		{Category: "raw", Description: "x", Value: "1", Quantity: "1,000"},
		{Category: "raw", Description: "x", Value: "1", Exclude: "nope"},
		{Category: "raw", Description: "x", Value: "1", Exclude: "other"},
	}
	for _, in := range bad {
		if _, err := in.Parse(); err == nil {
			t.Errorf("should refuse %+v", in)
		}
	}
	asOf, _ := ParseDate("2026-11-30")
	if _, err := (DebtorInput{Party: "A", InvoiceDate: "2026-11-01", Amount: "5"}).Parse(asOf); err == nil {
		t.Error("an invoice number is required so duplicates can be caught")
	}
	if _, err := (DebtorInput{Party: "A", Invoice: "1", InvoiceDate: "2026-11-01", Amount: "0"}).Parse(asOf); err == nil {
		t.Error("a nil debt is refused")
	}
	if _, err := (TermsInput{CutoffDays: "0"}).Parse(); err == nil {
		t.Error("an age limit of 0 days")
	}
	if _, err := (TermsInput{StockMargin: "12,5"}).Parse(); err == nil {
		t.Error("a decimal-comma margin")
	}
}

func mustFind(t *testing.T, b *Book, id int) *Statement {
	t.Helper()
	s, err := b.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Review: recording times were written in UTC, so a statement finalised at
// 02:00 in India printed "Finalised (recorded) 2026-11-30T20:30:00Z", the day
// before. They are now local time with the offset.
func TestRecordingTimesPrintTheLocalDay(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	at := time.Date(2026, 12, 1, 2, 0, 0, 0, ist)
	b := New()
	st, err := b.Create("2026-11-30", at)
	if err != nil {
		t.Fatal(err)
	}
	fill(t, b, st.ID)
	if err := b.SetTerms(st.ID, confirmedTerms(), at); err != nil {
		t.Fatal(err)
	}
	if err := b.Finalise(st.ID, at); err != nil {
		t.Fatal(err)
	}
	got := mustFind(t, b, st.ID)
	for name, v := range map[string]string{"created": got.CreatedAt, "finalised": got.FinalisedAt} {
		if !strings.HasPrefix(v, "2026-12-01T02:00:00+05:30") {
			t.Errorf("%s recorded as %q, want the local day and time", name, v)
		}
	}
}
