package cmd

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gorodulin/prj/internal/project"
)

func TestParseQuery(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    [][]string
		wantErr string
	}{
		{"no arguments", nil, nil, ""},
		{"one word", []string{"moto"}, [][]string{{"moto"}}, ""},
		{"words are lower-cased", []string{"MoTo"}, [][]string{{"moto"}}, ""},
		{"adjacent words", []string{"python", "gps"}, [][]string{{"python", "gps"}}, ""},
		{"phrase stays one word", []string{"GPS tracker"}, [][]string{{"gps tracker"}}, ""},
		{"explicit and", []string{"python", "AND", "gps"}, [][]string{{"python", "gps"}}, ""},
		{"lower-case and", []string{"python", "and", "gps"}, [][]string{{"python", "gps"}}, ""},
		{"or", []string{"moto", "OR", "bike"}, [][]string{{"moto"}, {"bike"}}, ""},
		{"lower-case or", []string{"moto", "or", "bike"}, [][]string{{"moto"}, {"bike"}}, ""},
		{"and binds tighter than or", []string{"python", "gps", "OR", "php", "glonass"},
			[][]string{{"python", "gps"}, {"php", "glonass"}}, ""},
		{"operator inside a phrase is literal", []string{"trick or treat"}, [][]string{{"trick or treat"}}, ""},
		{"comma and plus are literal", []string{"a,b", "+", "c++"}, [][]string{{"a,b", "+", "c++"}}, ""},
		{"stray and is ignored", []string{"moto", "and"}, [][]string{{"moto"}}, ""},
		{"dangling or", []string{"moto", "OR"}, nil, "OR needs words on both sides"},
		{"leading or", []string{"OR", "moto"}, nil, "OR needs words on both sides"},
		{"doubled or", []string{"a", "OR", "OR", "b"}, nil, "OR needs words on both sides"},
		{"and does not fill a side", []string{"a", "OR", "and"}, nil, "OR needs words on both sides"},
		{"only and", []string{"and"}, nil, "no search words given"},
		{"empty word", []string{""}, nil, "empty search word"},
		{"blank word", []string{"a", " \t"}, nil, "empty search word"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseQuery(tt.args)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got error %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got.alternatives, tt.want) {
				t.Errorf("alternatives = %v, want %v", got.alternatives, tt.want)
			}
		})
	}
}

func TestQueryMatches(t *testing.T) {
	p := project.Project{
		ID:    "p20260402a",
		Title: "My Cool GPS Tracker",
		Tags:  []string{"cli", "raspberry-pi", "golang", "experiments"},
	}

	tests := []struct {
		name string
		args []string
		want bool
	}{
		{"empty query matches all", nil, true},
		{"matches ID", []string{"p2026"}, true},
		{"matches title", []string{"cool"}, true},
		{"matches a whole tag", []string{"cli"}, true},
		{"matches inside a tag", []string{"experiment"}, true},
		{"no match", []string{"python"}, false},
		{"all words must match", []string{"cool", "golang"}, true},
		{"one missing word fails", []string{"cool", "python"}, false},
		{"either alternative", []string{"python", "OR", "cool"}, true},
		{"no alternative", []string{"python", "OR", "rust"}, false},
		{"an alternative needs all its words", []string{"python", "cool", "OR", "rust"}, false},
		{"phrase in the title", []string{"gps tracker"}, true},
		{"phrase must be contiguous", []string{"cool tracker"}, false},
		{"phrase does not span fields", []string{"tracker cli"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := parseQuery(tt.args)
			if err != nil {
				t.Fatalf("parseQuery(%v): %v", tt.args, err)
			}
			if got := q.matches(p); got != tt.want {
				t.Errorf("matches(%v) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func TestQueryJoinsWordsAndAnyWord(t *testing.T) {
	tests := []struct {
		args      []string
		wantJoins bool
		wantAny   [][]string
	}{
		{nil, false, nil},
		{[]string{"a"}, false, [][]string{{"a"}}},
		{[]string{"a", "OR", "b"}, false, [][]string{{"a"}, {"b"}}},
		{[]string{"a", "b"}, true, [][]string{{"a"}, {"b"}}},
		{[]string{"a", "b", "OR", "c"}, true, [][]string{{"a"}, {"b"}, {"c"}}},
	}
	for _, tt := range tests {
		q, err := parseQuery(tt.args)
		if err != nil {
			t.Fatalf("parseQuery(%v): %v", tt.args, err)
		}
		if got := q.joinsWords(); got != tt.wantJoins {
			t.Errorf("joinsWords(%v) = %v, want %v", tt.args, got, tt.wantJoins)
		}
		if got := q.anyWord().alternatives; !reflect.DeepEqual(got, tt.wantAny) {
			t.Errorf("anyWord(%v) = %v, want %v", tt.args, got, tt.wantAny)
		}
	}
}
