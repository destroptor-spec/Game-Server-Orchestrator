package schedule

import (
	"strconv"
	"strings"
	"time"
)

var weekdayAbbr = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// WithinWindow reports whether now falls inside a maintenance window such as
// "Sun 03:00-05:00" or a daily "03:00-05:00". The second return value is false
// when no usable window is configured (callers should treat that as "allowed").
func WithinWindow(window string, now time.Time) (within bool, configured bool) {
	window = strings.TrimSpace(window)
	if window == "" {
		return true, false
	}
	fields := strings.Fields(window)
	var dayPart, rangePart string
	switch len(fields) {
	case 1:
		rangePart = fields[0]
	case 2:
		dayPart, rangePart = fields[0], fields[1]
	default:
		return true, false
	}

	startMin, endMin, ok := parseRange(rangePart)
	if !ok {
		return true, false
	}
	if dayPart != "" {
		weekday, ok := weekdayAbbr[strings.ToLower(dayPart)[:min(3, len(dayPart))]]
		if !ok {
			return true, false
		}
		if now.Weekday() != weekday {
			return false, true
		}
	}
	nowMin := now.Hour()*60 + now.Minute()
	if startMin <= endMin {
		return nowMin >= startMin && nowMin <= endMin, true
	}
	// Window wraps past midnight (e.g. 23:00-01:00).
	return nowMin >= startMin || nowMin <= endMin, true
}

func parseRange(rangePart string) (start, end int, ok bool) {
	bounds := strings.SplitN(rangePart, "-", 2)
	if len(bounds) != 2 {
		return 0, 0, false
	}
	start, ok = parseClock(bounds[0])
	if !ok {
		return 0, 0, false
	}
	end, ok = parseClock(bounds[1])
	if !ok {
		return 0, 0, false
	}
	return start, end, true
}

func parseClock(value string) (int, bool) {
	parts := strings.SplitN(strings.TrimSpace(value), ":", 2)
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
