package cmd

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorodulin/prj/internal/config"
)

// newLastTestConfig builds a fixture with three local projects, one of
// them past suffix "z" to exercise creation order, plus the metadata-only
// project p20260103a, the newest overall.
func newLastTestConfig(t *testing.T) string {
	t.Helper()
	cfg, tmp := newEditTestCfg(t)
	for _, id := range []string{"p20260101a", "p20260102z", "p20260102aa"} {
		mustMkProjectDir(t, cfg, id)
	}
	mustSeedSnapshot(t, cfg, "p20260103a", []string{"moto"})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfgPath
}

// runLastIDs runs "prj last" with an ID-only template and returns the IDs.
func runLastIDs(t *testing.T, args ...string) []string {
	t.Helper()
	cfgPath := newLastTestConfig(t)
	full := append([]string{"last", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, args...)
	stdout, _, err := runCommandCapture(t, lastCmd, full)
	if err != nil {
		t.Fatalf("last %v: %v", args, err)
	}
	return strings.Fields(stdout)
}

func TestLast_DefaultsToOne(t *testing.T) {
	got := runLastIDs(t)
	if want := []string{"p20260103a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (the newest project, though it has no local folder)", got, want)
	}
}

func TestLast_N(t *testing.T) {
	got := runLastIDs(t, "3")
	if want := []string{"p20260102z", "p20260102aa", "p20260103a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (oldest first, z before aa)", got, want)
	}
}

func TestLast_NExceedsCount(t *testing.T) {
	got := runLastIDs(t, "10")
	if want := []string{"p20260101a", "p20260102z", "p20260102aa", "p20260103a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLast_LocalExcludesMetadataOnly(t *testing.T) {
	got := runLastIDs(t, "2", "--local")
	if want := []string{"p20260102z", "p20260102aa"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLast_Tags(t *testing.T) {
	if got, want := runLastIDs(t, "5", "--tags", "moto"), []string{"p20260103a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--tags: got %v, want %v", got, want)
	}
	if got, want := runLastIDs(t, "1", "--exclude-tags", "moto"), []string{"p20260102aa"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--exclude-tags: got %v, want %v", got, want)
	}
}

func TestLast_TooManyArguments(t *testing.T) {
	cfgPath := newLastTestConfig(t)
	_, _, err := runCommandCapture(t, lastCmd, []string{"last", "--config", cfgPath, "2", "3"})
	if err == nil || !strings.Contains(err.Error(), "accepts at most 1 argument") {
		t.Errorf("got error %v, want too-many-arguments error", err)
	}
}

func TestLast_InvalidN(t *testing.T) {
	cfgPath := newLastTestConfig(t)
	for _, arg := range []string{"0", "-1", "five"} {
		_, _, err := runCommandCapture(t, lastCmd, []string{"last", "--config", cfgPath, "--", arg})
		if err == nil || !strings.Contains(err.Error(), "N must be a positive integer") {
			t.Errorf("last %s: got error %v, want positive-integer error", arg, err)
		}
	}
}

func TestLast_JSONAlias(t *testing.T) {
	cfgPath := newLastTestConfig(t)
	stdout, _, err := runCommandCapture(t, lastCmd, []string{"last", "--config", cfgPath, "2", "--json"})
	if err != nil {
		t.Fatalf("last --json: %v", err)
	}
	var env listEnvelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(env.Results) != 2 {
		t.Errorf("got %d results, want 2", len(env.Results))
	}
	if env.Matched != 4 {
		t.Errorf("matched = %d, want 4 (every project, before the cut)", env.Matched)
	}
}

func TestParseLastCount(t *testing.T) {
	tests := []struct {
		args    []string
		want    int
		wantErr bool
	}{
		{nil, 1, false},
		{[]string{"3"}, 3, false},
		{[]string{"0"}, 0, true},
		{[]string{"-2"}, 0, true},
		{[]string{"x"}, 0, true},
	}
	for _, tt := range tests {
		got, err := parseLastCount(tt.args)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("parseLastCount(%v) = %d, %v; want %d, err=%v", tt.args, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestLast_HideTags(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"newest visible", nil, []string{"p20260105a"}},
		{"--local skips hidden newest", []string{"--local"}, []string{"p20260101a"}},
		{"--local --no-hide returns hidden newest", []string{"--local", "--no-hide"}, []string{"p20260103a"}},
		{"N exceeds visible count", []string{"5"}, []string{"p20260101a", "p20260105a"}},
		{"--no-hide N", []string{"2", "--no-hide"}, []string{"p20260104a", "p20260105a"}},
		{"--all includes hidden and metadata-only", []string{"2", "--all"}, []string{"p20260104a", "p20260105a"}},
		{"--missing still hides", []string{"2", "--missing"}, []string{"p20260105a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"last", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, _, err := runCommandCapture(t, lastCmd, args)
			if err != nil {
				t.Fatalf("last %v: %v", tt.args, err)
			}
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// TestLast_EqualsListLast checks that "prj last N" is an alias of
// "prj list --last N" for every scope and output flag.
func TestLast_EqualsListLast(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name  string
		n     string
		flags []string
	}{
		{"default scope", "1", nil},
		{"N exceeds visible", "5", nil},
		{"--no-hide", "2", []string{"--no-hide"}},
		{"--all", "3", []string{"--all"}},
		{"--missing", "2", []string{"--missing"}},
		{"--local --no-hide", "2", []string{"--local", "--no-hide"}},
		{"--json", "2", []string{"--all", "--json"}},
		{"--jsonl", "2", []string{"--all", "--jsonl"}},
		{"--format", "2", []string{"--all", "-f", "{{.ID}} {{.Tags}}"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := []string{"--config", cfgPath, "--no-color"}
			lastArgs := append(append([]string{"last", tt.n}, base...), tt.flags...)
			listArgs := append(append([]string{"list", "--last", tt.n}, base...), tt.flags...)

			lastOut, lastStderr, err := runCommandCapture(t, lastCmd, lastArgs)
			if err != nil {
				t.Fatalf("last: %v", err)
			}
			listOut, listStderr, err := runCommandCapture(t, listCmd, listArgs)
			if err != nil {
				t.Fatalf("list --last: %v", err)
			}
			if lastOut == "" {
				t.Fatal("last printed nothing")
			}
			if lastOut != listOut {
				t.Errorf("stdout differs:\n  last:        %q\n  list --last: %q", lastOut, listOut)
			}
			if lastStderr != listStderr {
				t.Errorf("stderr differs:\n  last:        %q\n  list --last: %q", lastStderr, listStderr)
			}
		})
	}
}
