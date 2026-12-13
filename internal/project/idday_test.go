package project

import (
	"testing"
	"time"
)

// idsAt returns one ULID per given time.
func idsAt(t *testing.T, times ...time.Time) []string {
	t.Helper()
	var ids []string
	for _, at := range times {
		id, err := GenerateID(FormatULID, "", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestNextTimeOnDay(t *testing.T) {
	loc := time.FixedZone("", 3*3600)
	at := func(day, hour, min, sec, ms int) time.Time {
		return time.Date(2019, 3, day, hour, min, sec, ms*int(time.Millisecond), loc)
	}
	day := at(14, 12, 0, 0, 0)

	tests := []struct {
		name     string
		existing []time.Time
		want     time.Time
	}{
		{"empty day gives noon", nil, at(14, 12, 0, 0, 0)},
		{"one project: a second after it", []time.Time{at(14, 9, 0, 0, 0)}, at(14, 9, 0, 1, 0)},
		{
			"several projects: a second after the latest",
			[]time.Time{at(14, 18, 30, 0, 500), at(14, 9, 0, 0, 0), at(14, 13, 0, 0, 0)},
			at(14, 18, 30, 1, 500),
		},
		{
			"neighbouring days do not count",
			[]time.Time{at(13, 23, 59, 59, 0), at(15, 0, 0, 0, 0)},
			at(14, 12, 0, 0, 0),
		},
		{
			"stays within the day, after the latest",
			[]time.Time{at(14, 23, 59, 59, 400)},
			time.Date(2019, 3, 14, 23, 59, 59, 999_999_999, loc),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NextTimeOnDay(day, idsAt(t, tt.existing...))
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("the day is taken in the given location", func(t *testing.T) {
		// 01:00 on the 14th at +03:00 is 22:00 on the 13th in UTC.
		ids := idsAt(t, at(14, 1, 0, 0, 0))
		if got, want := NextTimeOnDay(day.UTC(), ids), time.Date(2019, 3, 14, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
			t.Errorf("UTC day: got %v, want %v", got, want)
		}
		if got, want := NextTimeOnDay(day, ids), at(14, 1, 0, 1, 0); !got.Equal(want) {
			t.Errorf("+03:00 day: got %v, want %v", got, want)
		}
	})

	t.Run("a day whose midnight is skipped by DST", func(t *testing.T) {
		sp, err := time.LoadLocation("America/Sao_Paulo")
		if err != nil {
			t.Skipf("time zone not available: %v", err)
		}
		// 2018-11-04 starts at 01:00 in Sao Paulo; 23:30 on the 3rd is not on it.
		ids := idsAt(t, time.Date(2018, 11, 3, 23, 30, 0, 0, sp))
		day := time.Date(2018, 11, 4, 12, 0, 0, 0, sp)
		if got := NextTimeOnDay(day, ids); !got.Equal(day) {
			t.Errorf("got %v, want noon of the 4th", got)
		}
	})

	t.Run("aYYYYMMDDb IDs keep the result on the day", func(t *testing.T) {
		local := time.Date(2019, 3, 14, 12, 0, 0, 0, time.Local)
		got := NextTimeOnDay(local, []string{"p20190314a", "p20190313b"})
		if date := got.Format("2006-01-02"); date != "2019-03-14" {
			t.Errorf("got %v, want a time on 2019-03-14", got)
		}
	})
}
