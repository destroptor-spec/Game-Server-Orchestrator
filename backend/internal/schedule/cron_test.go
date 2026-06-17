package schedule

import (
	"testing"
	"time"
)

func TestParseRejectsBadExpressions(t *testing.T) {
	for _, expr := range []string{"", "* * * *", "60 * * * *", "* * * * 9", "*/0 * * * *", "a * * * *"} {
		if _, err := Parse(expr); err == nil {
			t.Errorf("expected error for %q", expr)
		}
	}
}

func TestMatchesStep(t *testing.T) {
	c, err := Parse("*/5 * * * *")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if !c.Matches(base) {
		t.Error("expected match at minute 0")
	}
	if c.Matches(base.Add(time.Minute)) {
		t.Error("did not expect match at minute 1")
	}
	if !c.Matches(base.Add(5 * time.Minute)) {
		t.Error("expected match at minute 5")
	}
}

func TestNext(t *testing.T) {
	c, _ := Parse("0 3 * * *")
	from := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC) // already past 03:00
	next, err := c.Next(from)
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	want := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next, want)
	}
}

func TestNextQuarterHour(t *testing.T) {
	c, _ := Parse("*/15 * * * *")
	from := time.Date(2026, 1, 1, 12, 7, 0, 0, time.UTC)
	next, _ := c.Next(from)
	want := time.Date(2026, 1, 1, 12, 15, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next, want)
	}
}

func TestDayOfWeekOrSemantics(t *testing.T) {
	// "1st of month OR Monday" — both fields restricted means OR.
	c, _ := Parse("0 0 1 * 1")
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC) // Monday, not the 1st
	first := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)  // 1st, a Sunday
	if !c.Matches(monday) {
		t.Error("expected Monday to match")
	}
	if !c.Matches(first) {
		t.Error("expected 1st of month to match")
	}
}

func TestDayOfWeekSevenIsSunday(t *testing.T) {
	c, _ := Parse("0 0 * * 7")
	sunday := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	if !c.Matches(sunday) {
		t.Error("expected weekday 7 to match Sunday")
	}
}

func TestWithinWindow(t *testing.T) {
	sunday0400 := time.Date(2026, 1, 4, 4, 0, 0, 0, time.UTC)
	sunday0600 := time.Date(2026, 1, 4, 6, 0, 0, 0, time.UTC)
	monday0400 := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)

	cases := []struct {
		window     string
		now        time.Time
		within     bool
		configured bool
	}{
		{"", sunday0400, true, false},
		{"Sun 03:00-05:00", sunday0400, true, true},
		{"Sun 03:00-05:00", sunday0600, false, true},
		{"Sun 03:00-05:00", monday0400, false, true},
		{"03:00-05:00", monday0400, true, true},                                   // daily window
		{"23:00-01:00", sunday0400, false, true},                                  // wrap, outside
		{"23:00-01:00", time.Date(2026, 1, 4, 0, 30, 0, 0, time.UTC), true, true}, // wrap, inside
	}
	for _, tc := range cases {
		within, configured := WithinWindow(tc.window, tc.now)
		if within != tc.within || configured != tc.configured {
			t.Errorf("WithinWindow(%q,%v) = (%v,%v), want (%v,%v)", tc.window, tc.now, within, configured, tc.within, tc.configured)
		}
	}
}
