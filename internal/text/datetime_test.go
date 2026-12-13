package text

import (
	"testing"
	"time"
)

func TestParseDateTime(t *testing.T) {
	loc := time.FixedZone("", 3*3600)
	plus2 := time.FixedZone("", 2*3600)

	tests := []struct {
		in      string
		want    time.Time
		hasTime bool
	}{
		{"2019-03-14", time.Date(2019, 3, 14, 12, 0, 0, 0, loc), false},
		{"20190314", time.Date(2019, 3, 14, 12, 0, 0, 0, loc), false},
		{" 2019-03-14 ", time.Date(2019, 3, 14, 12, 0, 0, 0, loc), false},
		{"2019-03-14 15:30", time.Date(2019, 3, 14, 15, 30, 0, 0, loc), true},
		{"2019-03-14T15:30", time.Date(2019, 3, 14, 15, 30, 0, 0, loc), true},
		{"2019-03-14 15:30:45", time.Date(2019, 3, 14, 15, 30, 45, 0, loc), true},
		{"2019-03-14T15:30:45", time.Date(2019, 3, 14, 15, 30, 45, 0, loc), true},
		{"2019-03-14T15:30Z", time.Date(2019, 3, 14, 15, 30, 0, 0, time.UTC), true},
		{"2019-03-14T15:30:45+02:00", time.Date(2019, 3, 14, 15, 30, 45, 0, plus2), true},
		{"2019-03-14 00:00", time.Date(2019, 3, 14, 0, 0, 0, 0, loc), true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, hasTime, err := ParseDateTime(tt.in, loc)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(tt.want) || hasTime != tt.hasTime {
				t.Errorf("got %v (hasTime %v), want %v (hasTime %v)", got, hasTime, tt.want, tt.hasTime)
			}
		})
	}

	t.Run("an offset keeps the typed date", func(t *testing.T) {
		got, _, err := ParseDateTime("2019-03-14T23:30+14:00", loc)
		if err != nil {
			t.Fatal(err)
		}
		if date := got.Format("2006-01-02"); date != "2019-03-14" {
			t.Errorf("date = %s, want the typed 2019-03-14", date)
		}
	})

	t.Run("a date whose local midnight is skipped by DST", func(t *testing.T) {
		sp, err := time.LoadLocation("America/Sao_Paulo")
		if err != nil {
			t.Skipf("time zone not available: %v", err)
		}
		got, _, err := ParseDateTime("2018-11-04", sp)
		if err != nil {
			t.Fatal(err)
		}
		if date := got.Format("2006-01-02"); date != "2018-11-04" {
			t.Errorf("date = %s, want 2018-11-04", date)
		}
	})

	for _, in := range []string{"", "2019", "2019-03", "14.03.2019", "03/14/2019", "yesterday", "2019-02-30", "2019-03-14 25:00", "2019-03-14 15"} {
		t.Run("rejects "+in, func(t *testing.T) {
			if got, _, err := ParseDateTime(in, loc); err == nil {
				t.Errorf("ParseDateTime(%q) = %v, want an error", in, got)
			}
		})
	}
}
