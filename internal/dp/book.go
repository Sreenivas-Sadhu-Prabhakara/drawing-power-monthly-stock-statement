package dp

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// A finalised statement is what was given to the bank. It is never edited or
// deleted: a correction is a revision, a new statement that names the one it
// supersedes, and the original stays on file marked as superseded.

// ErrFinal is returned by every edit of a finalised statement.
var ErrFinal = errors.New("this statement is finalised and cannot be changed: use Revise to prepare a corrected one")

func New() *Book { b := &Book{}; b.Normalise(); return b }

func (b *Book) Find(id int) (*Statement, error) {
	for i := range b.Statements {
		if b.Statements[i].ID == id {
			return &b.Statements[i], nil
		}
	}
	return nil, fmt.Errorf("there is no statement number %d", id)
}

func (b *Book) draft(id int) (*Statement, error) {
	s, err := b.Find(id)
	if err != nil {
		return nil, err
	}
	if s.Status != Draft {
		return nil, ErrFinal
	}
	return s, nil
}

// Latest is the statement with the latest date that has not been superseded,
// or nil.
func (b *Book) Latest() *Statement {
	var best *Statement
	for i := range b.Statements {
		s := &b.Statements[i]
		if s.SupersededBy != 0 || s.Revises != 0 && s.Status == Draft {
			continue
		}
		if best == nil || s.AsOf > best.AsOf || (s.AsOf == best.AsOf && s.ID > best.ID) {
			best = s
		}
	}
	return best
}

// Create opens a new draft statement as on asOf. The sanction terms are copied
// from the latest statement so they need not be typed again, but the
// confirmation is not: a renewed sanction may have changed them. Stock, debts
// and creditors are never copied, because last month's figures are not this
// month's.
func (b *Book) Create(asOfText string, now time.Time) (*Statement, error) {
	asOf, err := ParseDate(asOfText)
	if err != nil {
		return nil, fieldErr("statement date", err)
	}
	if asOf.After(DayOf(now)) {
		return nil, fmt.Errorf("the statement date %s is in the future: a stock statement is as on a day that has passed", ISO(asOf))
	}
	for _, s := range b.Statements {
		if s.AsOf == ISO(asOf) && s.SupersededBy == 0 {
			return nil, fmt.Errorf("there is already a statement as on %s (number %d): open it, or revise it if it is finalised", s.AsOf, s.ID)
		}
	}
	s := Statement{ID: b.NextID, AsOf: ISO(asOf), CreatedAt: now.UTC().Format(time.RFC3339), Status: Draft, NextLine: 1,
		Stock: []StockLine{}, Debtors: []Debtor{}, Creditors: []Creditor{}}
	if prev := b.Latest(); prev != nil {
		s.Terms = prev.Terms
		s.Terms.Confirmed, s.Terms.ConfirmedAt = false, ""
	}
	b.NextID++
	b.Statements = append(b.Statements, s)
	return &b.Statements[len(b.Statements)-1], nil
}

// SetTerms replaces the sanction terms of a draft. A change to any figure
// clears an earlier confirmation, whatever the form sent: a confirmation is of
// particular numbers.
func (b *Book) SetTerms(id int, in TermsInput, now time.Time) error {
	s, err := b.draft(id)
	if err != nil {
		return err
	}
	t, err := in.Parse()
	if err != nil {
		return err
	}
	switch {
	case !t.Confirmed:
	case s.Terms.Confirmed && !s.Terms.SameFigures(t):
		t.Confirmed = false
	case s.Terms.Confirmed:
		t.ConfirmedAt = s.Terms.ConfirmedAt
	default:
		t.ConfirmedAt = now.UTC().Format(time.RFC3339)
	}
	s.Terms = t
	return nil
}

func (b *Book) SetPosition(id int, in PositionInput) error {
	s, err := b.draft(id)
	if err != nil {
		return err
	}
	p, err := in.Parse()
	if err != nil {
		return err
	}
	s.Position = p
	return nil
}

// Sections a line can belong to.
const (
	SecStock     = "stock"
	SecDebtors   = "debtors"
	SecCreditors = "creditors"
)

// PutStock adds a line (lineID 0) or replaces one.
func (b *Book) PutStock(id, lineID int, in StockInput) (int, error) {
	s, err := b.draft(id)
	if err != nil {
		return 0, err
	}
	l, err := in.Parse()
	if err != nil {
		return 0, err
	}
	if lineID == 0 {
		l.ID = s.take()
		s.Stock = append(s.Stock, l)
		return l.ID, nil
	}
	for i := range s.Stock {
		if s.Stock[i].ID == lineID {
			l.ID = lineID
			s.Stock[i] = l
			return lineID, nil
		}
	}
	return 0, fmt.Errorf("there is no stock line %d", lineID)
}

func (b *Book) PutDebtor(id, lineID int, in DebtorInput) (int, error) {
	s, err := b.draft(id)
	if err != nil {
		return 0, err
	}
	asOf, err := ParseDate(s.AsOf)
	if err != nil {
		return 0, err
	}
	d, err := in.Parse(asOf)
	if err != nil {
		return 0, err
	}
	if lineID == 0 {
		d.ID = s.take()
		s.Debtors = append(s.Debtors, d)
		return d.ID, nil
	}
	for i := range s.Debtors {
		if s.Debtors[i].ID == lineID {
			d.ID = lineID
			s.Debtors[i] = d
			return lineID, nil
		}
	}
	return 0, fmt.Errorf("there is no book-debt line %d", lineID)
}

func (b *Book) PutCreditor(id, lineID int, in CreditorInput) (int, error) {
	s, err := b.draft(id)
	if err != nil {
		return 0, err
	}
	c, err := in.Parse()
	if err != nil {
		return 0, err
	}
	if lineID == 0 {
		c.ID = s.take()
		s.Creditors = append(s.Creditors, c)
		return c.ID, nil
	}
	for i := range s.Creditors {
		if s.Creditors[i].ID == lineID {
			c.ID = lineID
			s.Creditors[i] = c
			return lineID, nil
		}
	}
	return 0, fmt.Errorf("there is no creditor line %d", lineID)
}

// DeleteLine removes a line from a draft. Finalised statements refuse.
func (b *Book) DeleteLine(id int, section string, lineID int) error {
	s, err := b.draft(id)
	if err != nil {
		return err
	}
	found := false
	switch section {
	case SecStock:
		s.Stock, found = without(s.Stock, func(l StockLine) bool { return l.ID == lineID })
	case SecDebtors:
		s.Debtors, found = without(s.Debtors, func(l Debtor) bool { return l.ID == lineID })
	case SecCreditors:
		s.Creditors, found = without(s.Creditors, func(l Creditor) bool { return l.ID == lineID })
	default:
		return fmt.Errorf("%q is not a section: use stock, debtors or creditors", section)
	}
	if !found {
		return fmt.Errorf("there is no line %d in %s", lineID, section)
	}
	return nil
}

func without[T any](xs []T, match func(T) bool) ([]T, bool) {
	out := xs[:0:0]
	found := false
	for _, x := range xs {
		if match(x) {
			found = true
			continue
		}
		out = append(out, x)
	}
	return out, found
}

func (s *Statement) take() int {
	if s.NextLine < 1 {
		s.NextLine = 1
	}
	for _, l := range s.Stock {
		s.NextLine = max(s.NextLine, l.ID+1)
	}
	for _, l := range s.Debtors {
		s.NextLine = max(s.NextLine, l.ID+1)
	}
	for _, l := range s.Creditors {
		s.NextLine = max(s.NextLine, l.ID+1)
	}
	n := s.NextLine
	s.NextLine++
	return n
}

// Finalise locks a draft. It refuses while any figure is missing, while a
// problem makes the figures unreliable, or while the sanction terms are
// unconfirmed. A revision, once finalised, marks the statement it revises as
// superseded.
func (b *Book) Finalise(id int, now time.Time) error {
	s, err := b.draft(id)
	if err != nil {
		return err
	}
	r := Compute(*s, DayOf(now))
	if len(r.Missing) > 0 {
		return errors.New("cannot finalise yet: enter " + join(r.Missing))
	}
	if r.Blocked() {
		return errors.New("cannot finalise while the statement has problems that overstate or garble drawing power: see the Drawing power tab")
	}
	if !s.Terms.Confirmed {
		return errors.New("cannot finalise until the sanction figures are confirmed against the sanction letter")
	}
	if len(s.Stock) == 0 && len(s.Debtors) == 0 {
		return errors.New("cannot finalise a statement with no stock and no book debts")
	}
	s.Status = Final
	s.FinalisedAt = now.UTC().Format(time.RFC3339)
	if s.Revises != 0 {
		if orig, err := b.Find(s.Revises); err == nil {
			orig.SupersededBy = s.ID
		}
	}
	return nil
}

// Revise opens a draft copy of a finalised statement to correct it.
func (b *Book) Revise(id int, now time.Time) (*Statement, error) {
	orig, err := b.Find(id)
	if err != nil {
		return nil, err
	}
	if orig.Status != Final {
		return nil, errors.New("only a finalised statement is revised; a draft is simply edited")
	}
	if orig.SupersededBy != 0 {
		return nil, fmt.Errorf("statement %d is already superseded by statement %d: revise that one", orig.ID, orig.SupersededBy)
	}
	for _, s := range b.Statements {
		if s.Revises == id && s.Status == Draft {
			return nil, fmt.Errorf("statement %d already has a revision in draft (number %d)", id, s.ID)
		}
	}
	c := *orig
	c.ID = b.NextID
	c.CreatedAt = now.UTC().Format(time.RFC3339)
	c.Status, c.FinalisedAt, c.Revises, c.SupersededBy = Draft, "", orig.ID, 0
	c.Stock = append([]StockLine{}, orig.Stock...)
	c.Debtors = append([]Debtor{}, orig.Debtors...)
	c.Creditors = append([]Creditor{}, orig.Creditors...)
	c.Terms.Confirmed, c.Terms.ConfirmedAt = false, ""
	b.NextID++
	b.Statements = append(b.Statements, c)
	return &b.Statements[len(b.Statements)-1], nil
}

// Delete removes a draft. A finalised statement is never deleted.
func (b *Book) Delete(id int) error {
	if _, err := b.draft(id); err != nil {
		return err
	}
	b.Statements, _ = without(b.Statements, func(s Statement) bool { return s.ID == id })
	return nil
}

// Replace swaps one section of a draft for imported lines, giving them fresh
// line numbers.
func (b *Book) Replace(id int, section string, stock []StockLine, debtors []Debtor, creditors []Creditor) error {
	s, err := b.draft(id)
	if err != nil {
		return err
	}
	switch section {
	case SecStock:
		s.Stock = []StockLine{}
		for _, l := range stock {
			l.ID = s.take()
			s.Stock = append(s.Stock, l)
		}
	case SecDebtors:
		s.Debtors = []Debtor{}
		for _, l := range debtors {
			l.ID = s.take()
			s.Debtors = append(s.Debtors, l)
		}
	case SecCreditors:
		s.Creditors = []Creditor{}
		for _, l := range creditors {
			l.ID = s.take()
			s.Creditors = append(s.Creditors, l)
		}
	default:
		return fmt.Errorf("%q is not a section: use stock, debtors or creditors", section)
	}
	return nil
}

// Sorted lists statements latest date first.
func (b *Book) Sorted() []Statement {
	out := append([]Statement{}, b.Statements...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AsOf != out[j].AsOf {
			return out[i].AsOf > out[j].AsOf
		}
		return out[i].ID > out[j].ID
	})
	return out
}
