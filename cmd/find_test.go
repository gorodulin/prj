package cmd

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorodulin/prj/internal/config"
)

// newFindTestConfig builds a fixture with two local projects and one
// metadata-only project (p20260103c has metadata but no folder).
func newFindTestConfig(t *testing.T) (config.Config, string) {
	t.Helper()
	cfg, tmp := newEditTestCfg(t)
	for _, id := range []string{"p20260101a", "p20260102b"} {
		mustMkProjectDir(t, cfg, id)
	}
	mustSeedSnapshot(t, cfg, "p20260103c", []string{"moto"})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfg, cfgPath
}

// runFindCommand invokes the find command and captures stdout.
func runFindCommand(t *testing.T, args []string) (string, error) {
	t.Helper()
	stdout, _, err := runCommandCapture(t, findCmd, args)
	return stdout, err
}

// runFindBoth invokes the find command and captures stdout and stderr.
func runFindBoth(t *testing.T, args []string) (stdout, stderr string) {
	t.Helper()
	stdout, stderr, err := runCommandCapture(t, findCmd, args)
	if err != nil {
		t.Fatalf("find %v: %v", args, err)
	}
	return stdout, stderr
}

// expectNoMatch checks that a run printed nothing to stdout and the
// no-match message to stderr.
func expectNoMatch(t *testing.T, stdout, stderr string) {
	t.Helper()
	if stdout != "" {
		t.Errorf("stdout must stay empty when nothing matches, got %q", stdout)
	}
	if !strings.Contains(stderr, "No projects match.") {
		t.Errorf("expected no-match message on stderr, got %q", stderr)
	}
}

func TestFind_RequiresQueryTerm(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	_, err := runFindCommand(t, []string{"find", "--config", cfgPath})
	if err == nil {
		t.Fatal("expected error for find without query terms, got nil")
	}
	if !strings.Contains(err.Error(), "requires at least one search word or --tags") {
		t.Errorf("unexpected error: %q", err.Error())
	}
}

func TestFind_EmptyTagsRejected(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	_, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--tags", " , "})
	if err == nil {
		t.Fatal("expected error for find with blank --tags and no query terms, got nil")
	}
}

func TestFind_TagsOnly(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	out, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "--tags", "moto"})
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if !strings.Contains(out, "p20260103c") {
		t.Errorf("output missing tagged project p20260103c: %q", out)
	}
	if strings.Contains(out, "p20260101a") || strings.Contains(out, "p20260102b") {
		t.Errorf("--tags alone must filter to tagged projects, got: %q", out)
	}
}

func TestFind_IncludesMetadataOnly(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	out, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026"})
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	for _, id := range []string{"p20260101a", "p20260102b", "p20260103c"} {
		if !strings.Contains(out, id) {
			t.Errorf("output missing %s (metadata-only projects must be searched): %q", id, out)
		}
	}
}

func TestFind_WordsNarrow(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	stdout, stderr := runFindBoth(t, []string{"find", "--config", cfgPath, "--no-color", "-f", "{{.ID}}", "p2026", "0103"})
	if got := strings.Fields(stdout); !reflect.DeepEqual(got, []string{"p20260103c"}) {
		t.Errorf("two words must both match, got %v", got)
	}
	if stderr != "" {
		t.Errorf("hints must not be printed on a pipe when there are results, got %q", stderr)
	}
}

func TestFind_OR(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"either word", []string{"0101", "OR", "0103"}, []string{"p20260101a", "p20260103c"}},
		{"lower-case or", []string{"0101", "or", "0103"}, []string{"p20260101a", "p20260103c"}},
		{"and binds tighter", []string{"p2026", "0101", "OR", "moto", "0103"}, []string{"p20260101a", "p20260103c"}},
		{"explicit and", []string{"p2026", "AND", "0102"}, []string{"p20260102b"}},
		{"no duplicates", []string{"p2026", "OR", "0101"}, []string{"p20260101a", "p20260102b", "p20260103c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"find", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, _ := runFindBoth(t, args)
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFind_InvalidQuery(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"dangling OR", []string{"moto", "OR"}, "OR needs words on both sides"},
		{"leading OR", []string{"OR", "moto"}, "OR needs words on both sides"},
		{"doubled OR", []string{"moto", "OR", "OR", "bike"}, "OR needs words on both sides"},
		{"empty word", []string{""}, "empty search word"},
		{"blank word", []string{"moto", "  "}, "empty search word"},
		{"only and", []string{"and"}, "no search words given"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"find", "--config", cfgPath, "--"}, tt.args...)
			_, err := runFindCommand(t, args)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got error %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestFind_ExcludeTags(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"drops tagged projects", []string{"p2026", "--exclude-tags", "moto"}, []string{"p20260101a"}},
		{"any of several", []string{"p2026", "--no-hide", "--exclude-tags", "moto,done"}, []string{"p20260101a", "p20260102a", "p20260104a"}},
		{"combines with --tags", []string{"--tags", "archived", "--exclude-tags", "cli"}, []string{"p20260104a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"find", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, _ := runFindBoth(t, args)
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFind_TagsANDsWithQuery(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	out, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026", "--tags", "moto"})
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if !strings.Contains(out, "p20260103c") {
		t.Errorf("output missing tagged project p20260103c: %q", out)
	}
	if strings.Contains(out, "p20260101a") || strings.Contains(out, "p20260102b") {
		t.Errorf("--tags must AND with the query, got: %q", out)
	}
}

func TestFind_NoMatchMessage(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	stdout, stderr := runFindBoth(t, []string{"find", "--config", cfgPath, "--no-color", "zzz-no-such"})
	expectNoMatch(t, stdout, stderr)
}

func TestFind_MutuallyExclusive_JSONJSONL(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	_, err := runFindCommand(t, []string{"find", "--config", cfgPath, "x", "--json", "--jsonl"})
	if err == nil {
		t.Fatal("expected mutual-exclusion error, got nil")
	}
	if !strings.Contains(err.Error(), "none of the others can be") {
		t.Errorf("error %q is not cobra's mutual-exclusion error", err.Error())
	}
}

func TestFind_JSONAlias(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)

	aliasOut, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026", "--json"})
	if err != nil {
		t.Fatalf("--json: %v", err)
	}
	explicitOut, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026", "--format", "json"})
	if err != nil {
		t.Fatalf("--format json: %v", err)
	}
	if aliasOut != explicitOut {
		t.Errorf("--json output differs from --format json:\n  alias:    %q\n  explicit: %q", aliasOut, explicitOut)
	}
}

func TestFind_JSONLAlias(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)

	aliasOut, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026", "--jsonl"})
	if err != nil {
		t.Fatalf("--jsonl: %v", err)
	}
	explicitOut, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "p2026", "--format", "jsonl"})
	if err != nil {
		t.Fatalf("--format jsonl: %v", err)
	}
	if aliasOut != explicitOut {
		t.Errorf("--jsonl output differs from --format jsonl:\n  alias:    %q\n  explicit: %q", aliasOut, explicitOut)
	}
}

func TestFind_ConfigListFormatFallback(t *testing.T) {
	cfg, cfgPath := newFindTestConfig(t)
	cfg.ListFormat = "{{.ID}}!"
	cfgPath2 := filepath.Join(filepath.Dir(cfgPath), "config-listformat.json")
	if err := config.Save(cfg, cfgPath2); err != nil {
		t.Fatalf("save config: %v", err)
	}

	out, err := runFindCommand(t, []string{"find", "--config", cfgPath2, "--no-color", "0101"})
	if err != nil {
		t.Fatalf("find with list_format config: %v", err)
	}
	if !strings.Contains(out, "p20260101a!") {
		t.Errorf("list_format config should apply when --format is absent, got: %q", out)
	}

	out, err = runFindCommand(t, []string{"find", "--config", cfgPath2, "--no-color", "0101", "-f", "{{.ID}}?"})
	if err != nil {
		t.Fatalf("find with explicit --format: %v", err)
	}
	if !strings.Contains(out, "p20260101a?") || strings.Contains(out, "!") {
		t.Errorf("explicit --format should override list_format config, got: %q", out)
	}
}

func TestFind_DashTermAfterDoubleDash(t *testing.T) {
	_, cfgPath := newFindTestConfig(t)
	stdout, stderr := runFindBoth(t, []string{"find", "--config", cfgPath, "--no-color", "--", "-foo"})
	// -foo after -- is a search word, and it matches nothing.
	expectNoMatch(t, stdout, stderr)
}

func TestFind_HideTags(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"hidden by default", []string{"p2026"}, []string{"p20260101a", "p20260105a"}},
		{"--no-hide shows hidden", []string{"p2026", "--no-hide"}, []string{"p20260101a", "p20260102a", "p20260103a", "p20260104a", "p20260105a"}},
		{"--all shows hidden", []string{"p2026", "--all"}, []string{"p20260101a", "p20260102a", "p20260103a", "p20260104a", "p20260105a"}},
		{"--local narrows to local", []string{"p2026", "--local"}, []string{"p20260101a"}},
		{"--local --no-hide", []string{"p2026", "--local", "--no-hide"}, []string{"p20260101a", "p20260102a", "p20260103a"}},
		{"--missing narrows to metadata-only", []string{"p2026", "--missing"}, []string{"p20260105a"}},
		{"--tags archived lifts hiding", []string{"--tags", "archived"}, []string{"p20260102a", "p20260104a"}},
		{"--tags cli does not un-hide archived", []string{"--tags", "cli"}, []string{"p20260101a"}},
		{"a word does not lift hiding", []string{"archived"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"find", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, stderr := runFindBoth(t, args)
			if tt.want == nil {
				expectNoMatch(t, stdout, stderr)
				return
			}
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFind_Last(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
		want []string // nil expects the no-match message
	}{
		{"newest visible match", []string{"p2026", "--last", "1"}, []string{"p20260105a"}},
		{"oldest first", []string{"p2026", "--last", "2"}, []string{"p20260101a", "p20260105a"}},
		{"N larger than match count", []string{"p2026", "--last", "9"}, []string{"p20260101a", "p20260105a"}},
		{"term narrows before trimming", []string{"cli", "--last", "1"}, []string{"p20260101a"}},
		{"OR", []string{"0101", "OR", "moto", "--last", "1"}, []string{"p20260105a"}},
		{"words narrow", []string{"p2026", "moto", "--last", "3"}, []string{"p20260105a"}},
		{"--no-hide", []string{"p2026", "--last", "2", "--no-hide"}, []string{"p20260104a", "p20260105a"}},
		{"--local", []string{"p2026", "--last", "2", "--local", "--no-hide"}, []string{"p20260102a", "p20260103a"}},
		{"--tags only", []string{"--tags", "cli", "--last", "1"}, []string{"p20260101a"}},
		{"--tags lifts hiding for its tag", []string{"--tags", "archived", "--last", "1"}, []string{"p20260104a"}},
		{"--tags and term", []string{"cli", "--tags", "archived", "--last", "3"}, []string{"p20260102a"}},
		{"a word does not lift hiding", []string{"archived", "--last", "1"}, nil},
		{"no match", []string{"zzz-no-such", "--last", "3"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"find", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, stderr := runFindBoth(t, args)
			if tt.want == nil {
				expectNoMatch(t, stdout, stderr)
				return
			}
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFind_LastInvalid(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name    string
		value   string
		wantErr string
	}{
		{"zero", "0", "--last must be a positive integer, got 0"},
		{"negative", "-2", "--last must be a positive integer, got -2"},
		{"not a number", "five", "invalid argument"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runFindCommand(t, []string{"find", "--config", cfgPath, "p2026", "--last=" + tt.value})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("--last=%s: got error %v, want one containing %q", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestFind_LastAloneStillRequiresQuery(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)
	_, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--last", "2"})
	if err == nil || !strings.Contains(err.Error(), "requires at least one search word or --tags") {
		t.Errorf("got error %v, want query-required error", err)
	}
}
