package dp

import (
	"fmt"
	"strings"
	"time"
)

// Dates are calendar days, held as "YYYY-MM-DD" strings in the data file and
// handled as UTC midnights here, so no time zone can move a day.

const isoDay = "2006-01-02"

// ParseDate reads a date as YYYY-MM-DD, or day first as DD/MM/YYYY or
// DD-MM-YYYY, which is how Indian accounting exports write it. Month-first
// dates are not accepted: 03/04/2026 is always 3 April.
func ParseDate(s string) (time.Time, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return time.Time{}, fmt.Errorf("no date was typed")
	}
	for _, layout := range []string{isoDay, "02/01/2006", "02-01-2006", "2/1/2006", "2-1-2006"} {
		if d, err := time.Parse(layout, t); err == nil {
			if d.Year() < 1950 || d.Year() > 2200 {
				return time.Time{}, fmt.Errorf("%q is not a date this tool will use", s)
			}
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a date: use YYYY-MM-DD or DD/MM/YYYY", s)
}

// ISO writes a day as YYYY-MM-DD.
func ISO(d time.Time) string { return d.Format(isoDay) }

// DaysBetween counts whole days from a to b (b later is positive).
func DaysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

// AddMonths moves a day forward by n calendar months, holding the day of the
// month but clamping to the month's last day: 30 November + 3 months is
// 28 (or 29) February, not 2 March.
func AddMonths(d time.Time, n int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	day := d.Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

// Today is the calendar day on this machine's clock, taken at the moment it is
// asked for so a page left open overnight does not keep yesterday.
func Today() time.Time { return DayOf(time.Now()) }

// DayOf is the calendar day of an instant on this machine's clock.
func DayOf(n time.Time) time.Time {
	n = n.Local()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}
