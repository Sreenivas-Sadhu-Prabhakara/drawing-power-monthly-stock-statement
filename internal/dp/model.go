package dp

import (
	"fmt"
	"strings"
	"unicode"
)

// Terms are the figures the bank's sanction letter sets for the account. They
// live inside each statement, so a margin changed for next month can never
// rewrite the drawing power of a statement already given to the bank.
// A nil number is "not entered", which is never the same as zero.
type Terms struct {
	Borrower     string `json:"borrower"`
	Bank         string `json:"bank"`
	Branch       string `json:"branch"`
	AccountRef   string `json:"accountRef"`
	SanctionRef  string `json:"sanctionRef"`
	SanctionDate string `json:"sanctionDate"`

	Limit        *int64 `json:"limit"`        // sanctioned limit, paise
	StockMargin  *int64 `json:"stockMargin"`  // basis points
	DebtorMargin *int64 `json:"debtorMargin"` // basis points
	CutoffDays   *int   `json:"cutoffDays"`   // book debts older than this are left out

	// Confirmed is the operator saying "I have read each figure above against
	// the sanction letter". Until then every output is stamped DRAFT and the
	// statement cannot be finalised. Changing any figure clears it.
	Confirmed   bool   `json:"confirmed"`
	ConfirmedAt string `json:"confirmedAt,omitempty"` // recording time, not a sanction date
}

// Stock categories a stock statement is usually split into.
var StockCategories = []struct{ Code, Label string }{
	{"raw", "Raw material"},
	{"wip", "Work in progress"},
	{"finished", "Finished goods"},
	{"stores", "Stores and spares"},
	{"other", "Other stock"},
}

// Reasons a line is left out of drawing power by the operator. "other" needs
// a note saying what the reason is.
var StockExclusions = []struct{ Code, Label string }{
	{"slow", "Slow-moving or obsolete"},
	{"damaged", "Damaged or unsaleable"},
	{"not-owned", "Not ours: held for others or on job work"},
	{"other", "Other reason (see note)"},
}

var DebtorExclusions = []struct{ Code, Label string }{
	{"associate", "Associate or group concern"},
	{"disputed", "Disputed"},
	{"doubtful", "Doubtful of recovery"},
	{"other", "Other reason (see note)"},
}

type StockLine struct {
	ID          int    `json:"id"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Quantity    string `json:"quantity"` // as typed, printed as is; drawing power uses Value only
	Unit        string `json:"unit"`
	Value       int64  `json:"value"` // paise
	Exclude     string `json:"exclude"`
	Note        string `json:"note"`
}

type Debtor struct {
	ID          int    `json:"id"`
	Party       string `json:"party"`
	Invoice     string `json:"invoice"`
	InvoiceDate string `json:"invoiceDate"`
	Amount      int64  `json:"amount"` // paise, still outstanding on the statement date
	Exclude     string `json:"exclude"`
	Note        string `json:"note"`
}

type Creditor struct {
	ID     int    `json:"id"`
	Party  string `json:"party"`
	Ref    string `json:"ref"`
	Amount int64  `json:"amount"` // paise, unpaid on the statement date
}

// Position is the account balance the drawing power is compared with.
type Position struct {
	Outstanding *int64 `json:"outstanding"` // debit balance on the statement date, paise; nil = not entered
	Planned     int64  `json:"planned"`     // further drawal the operator intends, paise
}

const (
	Draft = "draft"
	Final = "final"
)

// Statement is one month's stock and book-debt statement.
type Statement struct {
	ID           int    `json:"id"`
	AsOf         string `json:"asOf"`      // the date the figures are as on, user-asserted
	CreatedAt    string `json:"createdAt"` // recording time
	Status       string `json:"status"`
	FinalisedAt  string `json:"finalisedAt,omitempty"`
	Revises      int    `json:"revises,omitempty"`
	SupersededBy int    `json:"supersededBy,omitempty"`

	Terms     Terms       `json:"terms"`
	Stock     []StockLine `json:"stock"`
	Debtors   []Debtor    `json:"debtors"`
	Creditors []Creditor  `json:"creditors"`
	Position  Position    `json:"position"`
	NextLine  int         `json:"nextLine"`
}

// Book is everything in the data file.
type Book struct {
	Version    int         `json:"version"`
	NextID     int         `json:"nextId"`
	Statements []Statement `json:"statements"`
}

// Normalise fills empty slices so a loaded file and a fresh one look alike.
func (b *Book) Normalise() {
	if b.Version == 0 {
		b.Version = 1
	}
	if b.Statements == nil {
		b.Statements = []Statement{}
	}
	for i := range b.Statements {
		s := &b.Statements[i]
		if s.Stock == nil {
			s.Stock = []StockLine{}
		}
		if s.Debtors == nil {
			s.Debtors = []Debtor{}
		}
		if s.Creditors == nil {
			s.Creditors = []Creditor{}
		}
		if b.NextID <= s.ID {
			b.NextID = s.ID + 1
		}
	}
	if b.NextID == 0 {
		b.NextID = 1
	}
}

func codeIn(code string, list []struct{ Code, Label string }) bool {
	for _, c := range list {
		if c.Code == code {
			return true
		}
	}
	return false
}

func labelOf(code string, list []struct{ Code, Label string }) string {
	for _, c := range list {
		if c.Code == code {
			return c.Label
		}
	}
	return code
}

func codes(list []struct{ Code, Label string }) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Code)
	}
	return strings.Join(out, ", ")
}

// Key folds case, spaces and punctuation away so "A.B.C. Traders" and
// "abc traders" are recognised as one party.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func clean(s string, max int) (string, error) {
	t := strings.Join(strings.Fields(s), " ")
	if len([]rune(t)) > max {
		return "", fmt.Errorf("%q is longer than %d characters", truncate(t, 30), max)
	}
	return t, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
