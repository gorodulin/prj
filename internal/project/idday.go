package project

import "time"

// NextTimeOnDay returns a creation time for a project known only to have
// been created on the calendar day that contains day, in day's location:
// one second after the latest existing ID on that day, or noon if there is
// none. The result stays within the day.
func NextTimeOnDay(day time.Time, existing []string) time.Time {
	loc := day.Location()
	y, m, d := day.Date()

	var latest time.Time
	for _, id := range existing {
		t, ok := ParseIDTime(id)
		if !ok {
			continue
		}
		t = t.In(loc)
		if ty, tm, td := t.Date(); ty != y || tm != m || td != d {
			continue
		}
		if t.After(latest) {
			latest = t
		}
	}
	if latest.IsZero() {
		return noonOn(day, loc)
	}

	next := latest.Add(time.Second)
	if endOfDay := time.Date(y, m, d, 23, 59, 59, 999_999_999, loc); next.After(endOfDay) {
		return endOfDay
	}
	return next
}
