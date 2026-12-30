package project

import (
	"strings"
	"testing"
	"time"
)

func TestBase26Suffix(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "a"}, {1, "b"}, {25, "z"},
		{26, "aa"}, {27, "ab"}, {51, "az"},
		{52, "ba"}, {701, "zz"},
		{702, "aaa"},
	}

	for _, tt := range tests {
		got := base26Suffix(tt.n)
		if got != tt.want {
			t.Errorf("base26Suffix(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestGenerateID(t *testing.T) {
	at := time.Date(2019, 3, 14, 15, 30, 45, 0, time.UTC)
	today := "20190314"

	t.Run("first ID for the date", func(t *testing.T) {
		id, err := GenerateID(FormatAYMDb, "prj", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "prj" + today + "a"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("skips existing", func(t *testing.T) {
		existing := []string{
			"prj" + today + "a",
			"prj" + today + "b",
		}
		id, err := GenerateID(FormatAYMDb, "prj", existing, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "prj" + today + "c"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("suffix letters are never reused", func(t *testing.T) {
		existing := []string{
			"prj" + today + "a",
			"prj" + today + "c", // b is free, and stays free
		}
		id, err := GenerateID(FormatAYMDb, "prj", existing, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "prj" + today + "d"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("suffix grows a letter after z", func(t *testing.T) {
		existing := []string{"prj" + today + "b", "prj" + today + "z"}
		id, err := GenerateID(FormatAYMDb, "prj", existing, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "prj" + today + "aa"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("no ID after the last valid suffix", func(t *testing.T) {
		id, err := GenerateID(FormatAYMDb, "prj", []string{"prj" + today + "zzy"}, at)
		if err != nil {
			t.Fatal(err)
		}
		if want := "prj" + today + "zzz"; id != want {
			t.Errorf("got %q, want %q", id, want)
		}
		if id, err := GenerateID(FormatAYMDb, "prj", []string{id}, at); err == nil {
			t.Errorf("got %q after zzz, want an error", id)
		}
	})

	t.Run("other dates and prefixes do not count", func(t *testing.T) {
		existing := []string{"prj20190313f", "prj20190315c", "x" + today + "k"}
		id, err := GenerateID(FormatAYMDb, "prj", existing, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "prj" + today + "a"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("custom prefix", func(t *testing.T) {
		id, err := GenerateID(FormatAYMDb, "x", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		want := "x" + today + "a"
		if id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	t.Run("unsupported format", func(t *testing.T) {
		_, err := GenerateID("unknown", "", nil, at)
		if err == nil {
			t.Fatal("expected error for unsupported format")
		}
	})

	t.Run("UUIDv7 generates valid ID", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			id, err := GenerateID(FormatUUIDv7, "", nil, at)
			if err != nil {
				t.Fatal(err)
			}
			if !IsValidID(id, FormatUUIDv7, "") {
				t.Fatalf("generated UUIDv7 %q does not pass validation", id)
			}
		}
	})

	t.Run("UUIDv7 has version 7 and variant bits", func(t *testing.T) {
		id, err := GenerateID(FormatUUIDv7, "", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		// Format: xxxxxxxx-xxxx-7xxx-[89ab]xxx-xxxxxxxxxxxx
		if id[14] != '7' {
			t.Errorf("version nibble = %c, want '7'", id[14])
		}
		variant := id[19]
		if variant != '8' && variant != '9' && variant != 'a' && variant != 'b' {
			t.Errorf("variant nibble = %c, want [89ab]", variant)
		}
	})

	t.Run("ULID generates valid ID", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			id, err := GenerateID(FormatULID, "", nil, at)
			if err != nil {
				t.Fatal(err)
			}
			if !IsValidID(id, FormatULID, "") {
				t.Fatalf("generated ULID %q does not pass validation", id)
			}
		}
	})

	t.Run("ULID is 26 chars Crockford base32", func(t *testing.T) {
		id, err := GenerateID(FormatULID, "", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 26 {
			t.Errorf("len = %d, want 26", len(id))
		}
		// First char should be 0-7 (timestamp fits in 48 bits)
		if id[0] < '0' || id[0] > '7' {
			t.Errorf("first char = %c, want 0-7", id[0])
		}
	})

	t.Run("KSUID generates valid ID", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			id, err := GenerateID(FormatKSUID, "", nil, at)
			if err != nil {
				t.Fatal(err)
			}
			if !IsValidID(id, FormatKSUID, "") {
				t.Fatalf("generated KSUID %q does not pass validation", id)
			}
		}
	})

	t.Run("KSUID is 27 chars base62", func(t *testing.T) {
		id, err := GenerateID(FormatKSUID, "", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 27 {
			t.Errorf("len = %d, want 27", len(id))
		}
	})

	t.Run("generated IDs are unique", func(t *testing.T) {
		for _, format := range []string{FormatUUIDv7, FormatULID, FormatKSUID} {
			seen := make(map[string]bool)
			for i := 0; i < 50; i++ {
				id, err := GenerateID(format, "", nil, at)
				if err != nil {
					t.Fatal(err)
				}
				if seen[id] {
					t.Fatalf("%s: duplicate ID %q", format, id)
				}
				seen[id] = true
			}
		}
	})
}

func TestGenerateID_EncodesGivenTime(t *testing.T) {
	at := time.Date(2019, 3, 14, 15, 30, 45, 0, time.UTC)

	t.Run("aYYYYMMDDb takes the date in the time's own location", func(t *testing.T) {
		// 23:30 at +14:00 is still the 13th in UTC; the ID carries the 14th.
		east := time.Date(2019, 3, 14, 23, 30, 0, 0, time.FixedZone("", 14*3600))
		id, err := GenerateID(FormatAYMDb, "p", nil, east)
		if err != nil {
			t.Fatal(err)
		}
		if want := "p20190314a"; id != want {
			t.Errorf("got %q, want %q", id, want)
		}
	})

	for _, format := range []string{FormatULID, FormatUUIDv7, FormatKSUID} {
		t.Run(format+" round-trips through ParseIDTime", func(t *testing.T) {
			id, err := GenerateID(format, "", nil, at)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := ParseIDTime(id)
			if !ok || !got.Equal(at) {
				t.Errorf("ParseIDTime(%q) = %v, %v; want %v", id, got, ok, at)
			}
		})
	}
}

func TestGenerateID_RejectsTimeTheFormatCannotEncode(t *testing.T) {
	tests := []struct {
		format  string
		at      time.Time
		wantMsg string
	}{
		{FormatKSUID, time.Date(2014, 5, 13, 16, 53, 19, 0, time.UTC), "2014-05-13T16:53:20Z"},
		{FormatULID, time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC), "1970-01-01T00:00:00Z"},
		{FormatUUIDv7, time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC), "1970-01-01T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			_, err := GenerateID(tt.format, "", nil, tt.at)
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("err = %v, want one naming %s", err, tt.wantMsg)
			}
		})
	}

	t.Run("KSUID accepts its epoch", func(t *testing.T) {
		if _, err := GenerateID(FormatKSUID, "", nil, time.Unix(ksuidEpoch, 0)); err != nil {
			t.Fatal(err)
		}
	})
}
