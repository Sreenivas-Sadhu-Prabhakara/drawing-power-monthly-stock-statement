package dp

import (
	"strings"
	"testing"
	"time"
)

// Hazard 5: a typed number misread. A comma is a thousands separator only.
func TestParseRupeesAcceptsBothGroupings(t *testing.T) {
	cases := map[string]int64{
		"100000":         10000000,
		"1,00,000":       10000000,
		"100,000":        10000000,
		"12,34,567.89":   123456789,
		"1,234,567.8":    123456780,
		"₹ 1,000":        100000,
		"Rs. 2,50,000":   25000000,
		"INR 500.05":     50005,
		"0.5":            50,
		".75":            75,
		"  42  ":         4200,
		"1,000":          100000,
		"10,00,00,000":   10000000000,
		"99,99,999.99":   999999999,
		"100000000000":   10000000000000,
		"0":              0,
		"000123":         12300,
		"5,000.00":       500000,
		"rs 7":           700,
		"1000000000000":  100000000000000,
		"1,00,00,00,000": 100000000000,
	}
	for in, want := range cases {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestParseRupeesRefusesMalformedCommasAndPrecision(t *testing.T) {
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1,0000", ",100", "100,", "12,5", "1.234", "1.2.3", "-500", "(500)", "", "abc", "1 000", "1.", "10000000000001", "1e5"} {
		if v, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) = %d; want an error", in, v)
		}
	}
	_, err := ParseRupees("80,50")
	if err == nil || !strings.Contains(err.Error(), "80,50") || !strings.Contains(err.Error(), "point") {
		t.Errorf("the error should quote what was typed and say to use a point: %v", err)
	}
}

func TestParsePercent(t *testing.T) {
	ok := map[string]int64{"25": 2500, "25.5": 2550, "25.25%": 2525, "0": 0, "100": 10000, " 40 % ": 4000, ".5": 50}
	for in, want := range ok {
		if got, err := ParsePercent(in); err != nil || got != want {
			t.Errorf("ParsePercent(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"12,5", "100.01", "101", "-5", "25.125", "", "x", "1000"} {
		if v, err := ParsePercent(in); err == nil {
			t.Errorf("ParsePercent(%q) = %d; want an error", in, v)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", 100000: "1,000.00", 10000000: "1,00,000.00", 123456789: "12,34,567.89", -150: "-1.50"}
	for in, want := range cases {
		if got := Rupees(in); got != want {
			t.Errorf("Rupees(%d) = %q; want %q", in, got, want)
		}
	}
	for in, want := range map[int64]string{2500: "25%", 2550: "25.5%", 2525: "25.25%", 0: "0%", 10000: "100%", 5: "0.05%"} {
		if got := Percent(in); got != want {
			t.Errorf("Percent(%d) = %q; want %q", in, got, want)
		}
	}
}

// Rounding never shows more drawing power than the margin allows.
func TestAfterMarginRoundsDown(t *testing.T) {
	// 333 paise at 25% margin = 249.75 paise of DP -> 249, never 250.
	if got := afterMargin(333, 2500); got != 249 {
		t.Errorf("afterMargin(333, 25%%) = %d; want 249", got)
	}
	if got := afterMargin(100000000000000, 2550); got != 74500000000000 {
		t.Errorf("large exact amount: %d", got)
	}
	if got := afterMargin(-5, 2500); got != 0 {
		t.Errorf("negative base: %d", got)
	}
	if got := afterMargin(1000, 10000); got != 0 {
		t.Errorf("100%% margin leaves %d", got)
	}
	// 100.001% utilisation reads above 100%, never as exactly 100%.
	if got := ratioBP(100001, 100000); got != 10001 {
		t.Errorf("ratioBP rounds up: %d", got)
	}
}

func TestDates(t *testing.T) {
	for in, want := range map[string]string{"2026-11-30": "2026-11-30", "30/11/2026": "2026-11-30", "03-04-2026": "2026-04-03", "3/4/2026": "2026-04-03"} {
		d, err := ParseDate(in)
		if err != nil || ISO(d) != want {
			t.Errorf("ParseDate(%q) = %s, %v; want %s", in, ISO(d), err, want)
		}
	}
	for _, in := range []string{"11/30/2026", "2026-02-30", "", "yesterday", "1900-01-01"} {
		if _, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) should fail", in)
		}
	}
	d := func(s string) time.Time { x, _ := ParseDate(s); return x }
	if got := ISO(AddMonths(d("2026-11-30"), 3)); got != "2027-02-28" {
		t.Errorf("30 Nov + 3 months = %s; want 2027-02-28", got)
	}
	if got := ISO(AddMonths(d("2027-11-30"), 3)); got != "2028-02-29" {
		t.Errorf("leap year: %s", got)
	}
	if got := DaysBetween(d("2026-09-01"), d("2026-11-30")); got != 90 {
		t.Errorf("days 1 Sep to 30 Nov = %d; want 90", got)
	}
}
