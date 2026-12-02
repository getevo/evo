package date

import (
	"testing"
	"time"
)

func TestCalculateRelative(t *testing.T) {
	loc := time.FixedZone("X", 3600)
	mar31 := time.Date(2025, 3, 31, 15, 4, 5, 0, loc)
	jan31 := time.Date(2025, 1, 31, 15, 4, 5, 0, loc)
	feb29 := time.Date(2024, 2, 29, 15, 4, 5, 0, loc)
	at := func(y int, m time.Month, d, h, min, s int) time.Time { return time.Date(y, m, d, h, min, s, 0, loc) }

	cases := []struct {
		base time.Time
		expr string
		want time.Time
	}{
		{mar31, "last month", at(2025, 2, 28, 15, 4, 5)},
		{mar31, "next month", at(2025, 4, 30, 15, 4, 5)},
		{jan31, "next month", at(2025, 2, 28, 15, 4, 5)},
		{mar31, "-1 month", at(2025, 2, 28, 15, 4, 5)},
		{mar31, "1 month before", at(2025, 2, 28, 15, 4, 5)},
		{mar31, "2 months after", at(2025, 5, 31, 15, 4, 5)},
		{mar31, "month start", at(2025, 3, 1, 0, 0, 0)},
		{mar31, "this month start", at(2025, 3, 1, 0, 0, 0)},
		{mar31, "this month", mar31},
		{mar31, "last month start", at(2025, 2, 1, 0, 0, 0)},
		{mar31, "next month start", at(2025, 4, 1, 0, 0, 0)},
		{feb29, "last year", at(2023, 2, 28, 15, 4, 5)},
		{feb29, "next year", at(2025, 2, 28, 15, 4, 5)},
		{feb29, "next year start", at(2025, 1, 1, 0, 0, 0)},
		{mar31, "last day", at(2025, 3, 30, 15, 4, 5)},
		{mar31, "next day", at(2025, 4, 1, 15, 4, 5)},
		{mar31, "last week", at(2025, 3, 24, 15, 4, 5)},
		{mar31, "last hour", at(2025, 3, 31, 14, 4, 5)},
		{mar31, "yesterday", at(2025, 3, 30, 15, 4, 5)},
		{mar31, "month end", time.Date(2025, 3, 31, 23, 59, 59, 999999999, loc)},
		{mar31, "this month end", time.Date(2025, 3, 31, 23, 59, 59, 999999999, loc)},
		{feb29, "month end", time.Date(2024, 2, 29, 23, 59, 59, 999999999, loc)},
		{mar31, "last month end", time.Date(2025, 2, 28, 23, 59, 59, 999999999, loc)},
		{jan31, "next month end", time.Date(2025, 2, 28, 23, 59, 59, 999999999, loc)},
	}
	for _, c := range cases {
		d := FromTime(c.base)
		if _, err := d.Calculate(c.expr); err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if !d.Base.Equal(c.want) || d.Base.Location() != loc {
			t.Errorf("%s from %s: got %s, want %s", c.expr, c.base, d.Base, c.want)
		}
	}
}

func TestCalculateUnknownStillErrors(t *testing.T) {
	for _, expr := range []string{"month", "week end", "foo bar"} {
		if _, err := FromTime(time.Now()).Calculate(expr); err == nil {
			t.Errorf("%q: expected error", expr)
		}
	}
}
