// Package dp works out the drawing power of a cash-credit account from a
// monthly statement of stock, book debts and creditors, and lays that
// statement out for printing.
//
// Every amount is whole paise in an int64. Margins are basis points (1% = 100)
// so that 25.5% is held exactly. Nothing in this package uses a float.
package dp

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// maxRupees bounds one typed amount at one lakh crore rupees: a sanity limit
// that keeps every sum and product far inside an int64, not a rule.
const maxRupees int64 = 100_000_00_00_000

var (
	indianGroups = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`) // 1,00,000 and 12,34,567
	intlGroups   = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)          // 100,000 and 1,234,567
	plainDigits  = regexp.MustCompile(`^[0-9]+$`)
)

// ParseRupees reads a rupee amount as typed by a person or written by a
// spreadsheet and returns whole paise. A comma is accepted only as a
// well-formed thousands separator in Indian (1,00,000) or international
// (100,000) grouping. Anything else ("1,5", "1,00,00", "80,50") is refused
// rather than guessed at, because stripping the comma turns 1,5 into 15. More
// than two decimal places is refused too: there is nothing finer than a paisa
// and rounding a typed figure silently would hide the mistake. Amounts in this
// tool are never negative.
func ParseRupees(s string) (int64, error) {
	t := strings.TrimSpace(s)
	for _, p := range []string{"₹", "INR", "Rs.", "Rs"} {
		if len(t) >= len(p) && strings.EqualFold(t[:len(p)], p) {
			t = strings.TrimSpace(t[len(p):])
			break
		}
	}
	if t == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(t, "-") || (strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")")) {
		return 0, fmt.Errorf("%q is negative: amounts here are never below zero (enter a credit balance or advance as its own line, or leave it out)", s)
	}
	whole, frac, hasPoint := strings.Cut(t, ".")
	if hasPoint && strings.Contains(frac, ".") {
		return 0, fmt.Errorf("%q has more than one decimal point", s)
	}
	if hasPoint && (frac == "" || !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%q is not an amount: after the decimal point only paise digits may follow", s)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places: amounts are in rupees and paise", s)
	}
	if whole == "" {
		whole = "0"
	}
	if strings.Contains(whole, ",") {
		if !indianGroups.MatchString(whole) && !intlGroups.MatchString(whole) {
			return 0, fmt.Errorf("%q: a comma is accepted only as a thousands separator, as in 1,00,000 or 100,000; for paise use a point, as in 80.50", s)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount", s)
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > 14 {
		return 0, fmt.Errorf("%q is too large to be an amount on this statement", s)
	}
	var rupees int64
	for _, c := range whole {
		rupees = rupees*10 + int64(c-'0')
	}
	if rupees > maxRupees {
		return 0, fmt.Errorf("%q is too large to be an amount on this statement", s)
	}
	paise := rupees * 100
	for i, c := range frac {
		if i == 0 {
			paise += int64(c-'0') * 10
		} else {
			paise += int64(c - '0')
		}
	}
	return paise, nil
}

// ParsePercent reads a margin such as "25", "25.5" or "25.25%" and returns
// basis points (25.5% = 2550). It accepts 0 to 100 with at most two decimals.
// A decimal comma ("12,5") is refused with a message, never read as 125.
func ParsePercent(s string) (int64, error) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	if t == "" {
		return 0, fmt.Errorf("no percentage was typed")
	}
	if strings.Contains(t, ",") {
		return 0, fmt.Errorf("%q: write a percentage with a decimal point, as in 12.5, not a comma", s)
	}
	whole, frac, hasPoint := strings.Cut(t, ".")
	if whole == "" {
		whole = "0"
	}
	if !plainDigits.MatchString(whole) || (hasPoint && !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%q is not a percentage between 0 and 100", s)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places", s)
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > 3 {
		return 0, fmt.Errorf("%q is more than 100%%", s)
	}
	var bp int64
	for _, c := range whole {
		bp = bp*10 + int64(c-'0')
	}
	bp *= 100
	for i, c := range frac {
		if i == 0 {
			bp += int64(c-'0') * 10
		} else {
			bp += int64(c - '0')
		}
	}
	if bp > 10000 {
		return 0, fmt.Errorf("%q is more than 100%%", s)
	}
	return bp, nil
}

// Rupees formats paise in Indian grouping with two decimals: 1234567890 paise
// is "1,23,45,678.90". A negative amount carries a leading minus.
func Rupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	digits := fmt.Sprintf("%d", paise/100)
	if len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		digits = strings.Join(parts, ",") + "," + tail
	}
	return fmt.Sprintf("%s%s.%02d", sign, digits, paise%100)
}

// Percent formats basis points as a percentage without trailing zeros:
// 2500 is "25%", 2550 is "25.5%", 2525 is "25.25%".
func Percent(bp int64) string {
	s := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + "%"
}

// afterMargin is the part of amount left after taking margin basis points off
// it, rounded DOWN to the paisa. Rounding down never shows more drawing power
// than the margin allows. Computed exactly in arbitrary precision.
func afterMargin(amount, marginBP int64) int64 {
	if amount <= 0 {
		return 0
	}
	x := new(big.Int).Mul(big.NewInt(amount), big.NewInt(10000-marginBP))
	return x.Quo(x, big.NewInt(10000)).Int64()
}

// ratioBP is num/den in basis points, rounded UP, so a utilisation of
// 100.001% reads 100.01% and never as a reassuring 100.00%.
func ratioBP(num, den int64) int64 {
	if den <= 0 {
		return 0
	}
	x := new(big.Int).Mul(big.NewInt(num), big.NewInt(10000))
	q, r := new(big.Int).QuoRem(x, big.NewInt(den), new(big.Int))
	if r.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64()
}
