package report

import (
	"testing"
	"time"
)

func TestNext(t *testing.T) {
	for _, c := range []struct {
		every string
		onDay int
		from  string
		want  string
	}{
		{"day", 0, "2026-12-31", "2026-12-31"},
		// A Sunday.
		{"week", 7, "2026-12-27", "2026-12-27"},
		{"week", 1, "2026-12-27", "2026-12-28"},
		{"week", 1, "2026-12-28", "2026-12-28"},
		{"week", 1, "2026-12-29", "2027-01-04"},
		{"week", 7, "2026-12-28", "2027-01-03"},
		{"month", 1, "2026-12-01", "2026-12-01"},
		{"month", 1, "2026-12-02", "2027-01-01"},
		{"month", 31, "2027-01-31", "2027-01-31"},
		{"month", 31, "2027-02-01", "2027-02-28"},
		{"month", 30, "2028-02-01", "2028-02-29"},
		{"month", 30, "2027-03-01", "2027-03-30"},
		{"month", 31, "2027-04-30", "2027-04-30"},
	} {
		// Late in the evening, in a time zone where it is still the day before in UTC.
		from, err := time.ParseInLocation(time.DateTime, c.from+" 23:30:00", time.FixedZone("", 7*3600))
		if err != nil {
			t.Fatal(err)
		}
		if got := Next(c.every, c.onDay, from).Format(time.DateOnly); got != c.want {
			t.Errorf("every %s on %d from %s: %s, want %s", c.every, c.onDay, c.from, got, c.want)
		}
	}
}

func TestFileName(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	if got := FileName("Kho A/B: \"quá hạn\"?\t", "xlsx", now); got != "Kho A-B- -quá hạn--- 2027-01-04.xlsx" {
		t.Errorf("got %q", got)
	}
}
