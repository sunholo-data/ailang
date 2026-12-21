package mission

import (
	"os"
	"testing"
	"time"
)

// Pace verdicts depend on the calendar the weekday rule is judged in; pin it to UTC so the
// suite means the same thing on the rig (CEST) and on CI.
func TestMain(m *testing.M) {
	paceLocation = time.UTC
	os.Exit(m.Run())
}

// Mark, attended 2026-09-30: "20% a day is fine assuming 5 day weeks ... having unused
// slack used up on weekends is good."
func TestWeekdayPacePercent(t *testing.T) {
	mon := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC) // a Monday
	for _, tc := range []struct {
		name       string
		start, now time.Time
		want       float64
	}{
		{"one weekday is 20%", mon, mon.Add(24 * time.Hour), 20},
		{"two weekdays are 40%", mon, mon.Add(2 * 24 * time.Hour), 40},
		{"five weekdays are 100%", mon, mon.Add(5 * 24 * time.Hour), 100},
		{"a full week clamps at 100", mon, mon.Add(7 * 24 * time.Hour), 100},
		{"now before start is 0", mon, mon.Add(-time.Hour), 0},
		{"half a Wednesday", mon.Add(2 * 24 * time.Hour), mon.Add(2*24*time.Hour + 12*time.Hour), 10},
		{"an hour into Monday is still under 1%", mon, mon.Add(time.Hour), 100.0 / 120},
		// The first-day floor (Mark, attended 2026-12-13): a window's first 24 hours accrue
		// like a weekday, so a weekend-start window is not dead until Monday.
		{"a Saturday window's first 12 hours earn 10%", mon.Add(5 * 24 * time.Hour), mon.Add(5*24*time.Hour + 12*time.Hour), 10},
		{"a weekend-only window earns one weekday, not 0", mon.Add(5 * 24 * time.Hour), mon.Add(7 * 24 * time.Hour), 20},
		// The live case: window opened Sat 07:08, read Sun 09:15. Was 0%.
		{"the 2026-12-12 Saturday anchor, read on Sunday", mon.Add(5*24*time.Hour + 7*time.Hour + 8*time.Minute), mon.Add(6*24*time.Hour + 9*time.Hour + 15*time.Minute), 20},
		// It spends Monday's share early: flat through Monday, rising from Tuesday.
		{"a Saturday-start window holds 20 through Monday", mon.Add(5*24*time.Hour + 17*time.Hour), mon.Add(7*24*time.Hour + 12*time.Hour), 20},
		{"and Tuesday noon is 30", mon.Add(5*24*time.Hour + 17*time.Hour), mon.Add(8*24*time.Hour + 12*time.Hour), 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := WeekdayPacePercent(tc.start, tc.now, time.UTC); got < tc.want-0.01 || got > tc.want+0.01 {
				t.Fatalf("pace = %.2f%%, want %.2f%%", got, tc.want)
			}
		})
	}
	// The calendar matters: 23:00 UTC Friday is already Saturday in UTC+2.
	// Measured past the first day, where the floor does not reach: Wednesday 00:00 UTC to
	// Friday 23:00 UTC is 71 weekday hours in UTC but 70 in CEST (Wed 02:00 to Sat 01:00).
	cest := time.FixedZone("CEST", 2*3600)
	wed := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	fri := time.Date(2026, 10, 2, 23, 0, 0, 0, time.UTC)
	if a, b := WeekdayPacePercent(wed, fri, time.UTC), WeekdayPacePercent(wed, fri, cest); a <= b {
		t.Fatalf("UTC pace %.2f should exceed CEST pace %.2f across the local midnight", a, b)
	}
}
