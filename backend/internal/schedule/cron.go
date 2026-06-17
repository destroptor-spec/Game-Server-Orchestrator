// Package schedule evaluates cron expressions and reconciles stored schedules,
// enqueuing the configured action when each schedule becomes due.
package schedule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron is a parsed standard 5-field cron expression
// (minute hour day-of-month month day-of-week).
type Cron struct {
	minute  [60]bool
	hour    [24]bool
	dom     [32]bool // days 1-31
	month   [13]bool // months 1-12
	dow     [7]bool  // weekdays 0-6, Sunday = 0
	domStar bool
	dowStar bool
}

// Parse compiles a 5-field cron expression. Supported syntax per field: "*",
// single values, ranges "a-b", lists "a,b", and steps "*/n" or "a-b/n".
func Parse(expr string) (Cron, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return Cron{}, fmt.Errorf("cron: expected 5 fields, got %d", len(fields))
	}
	var c Cron
	if err := fillField(c.minute[:], fields[0], 0, 59); err != nil {
		return Cron{}, fmt.Errorf("cron minute: %w", err)
	}
	if err := fillField(c.hour[:], fields[1], 0, 23); err != nil {
		return Cron{}, fmt.Errorf("cron hour: %w", err)
	}
	if err := fillField(c.dom[:], fields[2], 1, 31); err != nil {
		return Cron{}, fmt.Errorf("cron day-of-month: %w", err)
	}
	if err := fillField(c.month[:], fields[3], 1, 12); err != nil {
		return Cron{}, fmt.Errorf("cron month: %w", err)
	}
	if err := fillDOW(c.dow[:], fields[4]); err != nil {
		return Cron{}, fmt.Errorf("cron day-of-week: %w", err)
	}
	c.domStar = strings.TrimSpace(fields[2]) == "*"
	c.dowStar = strings.TrimSpace(fields[4]) == "*"
	return c, nil
}

// Matches reports whether t (in its own location) satisfies the expression.
func (c Cron) Matches(t time.Time) bool {
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	domMatch := c.dom[t.Day()]
	dowMatch := c.dow[int(t.Weekday())]
	switch {
	case c.domStar && c.dowStar:
		return true
	case c.domStar:
		return dowMatch
	case c.dowStar:
		return domMatch
	default:
		// Standard cron semantics: when both fields are restricted, a match in
		// either one fires.
		return domMatch || dowMatch
	}
}

// Next returns the first minute strictly after `after` that matches.
func (c Cron) Next(after time.Time) (time.Time, error) {
	t := after.Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 366*24*60; i++ {
		if c.Matches(t) {
			return t, nil
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("cron: no matching time within a year")
}

func fillField(set []bool, field string, min, max int) error {
	for _, part := range strings.Split(field, ",") {
		step := 1
		rng := part
		if i := strings.Index(part, "/"); i >= 0 {
			s, err := strconv.Atoi(part[i+1:])
			if err != nil || s < 1 {
				return fmt.Errorf("invalid step %q", part)
			}
			step = s
			rng = part[:i]
		}
		lo, hi := min, max
		switch {
		case rng == "*":
			// full range
		case strings.Contains(rng, "-"):
			bounds := strings.SplitN(rng, "-", 2)
			a, err1 := strconv.Atoi(bounds[0])
			b, err2 := strconv.Atoi(bounds[1])
			if err1 != nil || err2 != nil {
				return fmt.Errorf("invalid range %q", rng)
			}
			lo, hi = a, b
		default:
			v, err := strconv.Atoi(rng)
			if err != nil {
				return fmt.Errorf("invalid value %q", rng)
			}
			lo, hi = v, v
		}
		if lo < min || hi > max || lo > hi {
			return fmt.Errorf("value out of range in %q", part)
		}
		for v := lo; v <= hi; v += step {
			set[v] = true
		}
	}
	return nil
}

// fillDOW fills the weekday set, accepting 0-7 where both 0 and 7 mean Sunday.
func fillDOW(set []bool, field string) error {
	expanded := make([]bool, 8)
	if err := fillField(expanded, field, 0, 7); err != nil {
		return err
	}
	for d := 0; d <= 6; d++ {
		set[d] = expanded[d]
	}
	if expanded[7] {
		set[0] = true
	}
	return nil
}
