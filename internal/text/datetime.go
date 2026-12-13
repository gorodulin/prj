package text

import (
	"fmt"
	"strings"
	"time"
)

// dateTimeLayouts are the forms ParseDateTime accepts, with a space between
// date and time already normalized to "T".
var dateTimeLayouts = []struct {
	layout  string
	hasTime bool
}{
	{"2006-01-02", false},
	{"20060102", false},
	{"2006-01-02T15:04", true},
	{"2006-01-02T15:04:05", true},
	{"2006-01-02T15:04Z07:00", true},
	{"2006-01-02T15:04:05Z07:00", true},
}

// ParseDateTime parses a date ("2019-03-14", "20190314") or a date with a
// time ("2019-03-14 15:30", "2019-03-14T15:30:45", optionally followed by Z
// or a +hh:mm offset). Values without an offset are read in loc. hasTime
// reports whether a time of day was given; a date alone is returned as noon
// of that date in loc, because local midnight does not exist on days when
// daylight saving time starts at midnight.
func ParseDateTime(s string, loc *time.Location) (t time.Time, hasTime bool, err error) {
	s = strings.TrimSpace(s)
	normalized := strings.Replace(s, " ", "T", 1)
	for _, l := range dateTimeLayouts {
		if !l.hasTime {
			date, err := time.Parse(l.layout, normalized)
			if err != nil {
				continue
			}
			y, m, d := date.Date()
			return time.Date(y, m, d, 12, 0, 0, 0, loc), false, nil
		}
		if t, err := time.ParseInLocation(l.layout, normalized, loc); err == nil {
			return t, true, nil
		}
	}
	return time.Time{}, false, fmt.Errorf(
		`invalid date %q: use YYYY-MM-DD, optionally with a time ("YYYY-MM-DD HH:MM[:SS]") and a UTC offset (Z or +hh:mm)`, s)
}
