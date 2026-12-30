package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/format"
	"github.com/gorodulin/prj/internal/project"
)

func TestMatchesTags(t *testing.T) {
	p := project.Project{
		ID:   "p20260402a",
		Tags: []string{"cli", "golang", "raspberry-pi"},
	}

	tests := []struct {
		name string
		tags []string
		want bool
	}{
		{"empty tags matches all", nil, true},
		{"single tag present", []string{"cli"}, true},
		{"single tag absent", []string{"python"}, false},
		{"multiple tags all present", []string{"cli", "golang"}, true},
		{"multiple tags partial match", []string{"cli", "python"}, false},
		{"substring does not match", []string{"raspberry"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchesTags(p, tt.tags)
			if got != tt.want {
				t.Errorf("matchesTags(%v) = %v, want %v", tt.tags, got, tt.want)
			}
		})
	}
}

func newListTestConfig(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		ProjectsFolder:  filepath.Join(tmp, "Projects"),
		MetadataFolder:  filepath.Join(tmp, "Metadata"),
		MetadataSuffix:  ".meta",
		MachineID:       "test",
		MachineName:     "test",
		RetentionDays:   30,
		ProjectIDType:   project.FormatAYMDb,
		ProjectIDPrefix: "p",
	}
	if err := os.MkdirAll(cfg.ProjectsFolder, 0o755); err != nil {
		t.Fatalf("mkdir Projects: %v", err)
	}
	if err := os.MkdirAll(cfg.MetadataFolder, 0o755); err != nil {
		t.Fatalf("mkdir Metadata: %v", err)
	}
	for _, id := range []string{"p20260101a", "p20260102b"} {
		if err := os.MkdirAll(filepath.Join(cfg.ProjectsFolder, id), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", id, err)
		}
	}
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfgPath
}

// runCommandCapture invokes rootCmd with the given args, captures stdout and
// stderr, and resets globals plus the given command's flag state so
// successive calls don't bleed into each other.
func runCommandCapture(t *testing.T, cmd *cobra.Command, args []string) (stdout, stderr string, err error) {
	t.Helper()
	resetFlags := func(fs *pflag.FlagSet) {
		fs.VisitAll(func(f *pflag.Flag) {
			f.Changed = false
			_ = f.Value.Set(f.DefValue)
		})
	}
	resetFlags(rootCmd.PersistentFlags())
	resetFlags(cmd.Flags())
	cfgFile = ""
	noColor = false
	colorMode = ""

	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = wOut, wErr

	rootCmd.SetArgs(args)
	execErr := rootCmd.Execute()

	_ = wOut.Close()
	_ = wErr.Close()
	os.Stdout, os.Stderr = oldOut, oldErr

	outBuf, _ := io.ReadAll(rOut)
	errBuf, _ := io.ReadAll(rErr)
	return string(outBuf), string(errBuf), execErr
}

// runListCommand invokes the list command and captures stdout.
func runListCommand(t *testing.T, args []string) (string, error) {
	t.Helper()
	stdout, _, err := runCommandCapture(t, listCmd, args)
	return stdout, err
}

func TestList_JSONAlias(t *testing.T) {
	cfgPath := newListTestConfig(t)

	aliasOut, err := runListCommand(t, []string{"list", "--config", cfgPath, "--no-color", "--json"})
	if err != nil {
		t.Fatalf("--json: %v", err)
	}
	explicitOut, err := runListCommand(t, []string{"list", "--config", cfgPath, "--no-color", "--format", "json"})
	if err != nil {
		t.Fatalf("--format json: %v", err)
	}
	if aliasOut != explicitOut {
		t.Errorf("--json output differs from --format json:\n  alias:    %q\n  explicit: %q", aliasOut, explicitOut)
	}
}

func TestList_JSONLAlias(t *testing.T) {
	cfgPath := newListTestConfig(t)

	aliasOut, err := runListCommand(t, []string{"list", "--config", cfgPath, "--no-color", "--jsonl"})
	if err != nil {
		t.Fatalf("--jsonl: %v", err)
	}
	explicitOut, err := runListCommand(t, []string{"list", "--config", cfgPath, "--no-color", "--format", "jsonl"})
	if err != nil {
		t.Fatalf("--format jsonl: %v", err)
	}
	if aliasOut != explicitOut {
		t.Errorf("--jsonl output differs from --format jsonl:\n  alias:    %q\n  explicit: %q", aliasOut, explicitOut)
	}
}

func TestList_MutuallyExclusive_JSONFormat(t *testing.T) {
	cfgPath := newListTestConfig(t)
	_, err := runListCommand(t, []string{"list", "--config", cfgPath, "--json", "--format", "jsonl"})
	if err == nil {
		t.Fatal("expected mutual-exclusion error, got nil")
	}
	if !strings.Contains(err.Error(), "none of the others can be") {
		t.Errorf("error %q is not cobra's mutual-exclusion error", err.Error())
	}
}

func TestList_MutuallyExclusive_JSONJSONL(t *testing.T) {
	cfgPath := newListTestConfig(t)
	_, err := runListCommand(t, []string{"list", "--config", cfgPath, "--json", "--jsonl"})
	if err == nil {
		t.Fatal("expected mutual-exclusion error, got nil")
	}
	if !strings.Contains(err.Error(), "none of the others can be") {
		t.Errorf("error %q is not cobra's mutual-exclusion error", err.Error())
	}
}

func TestList_ColorAlwaysEmitsANSIOnPipe(t *testing.T) {
	cfgPath := newListTestConfig(t)

	out, err := runListCommand(t, []string{"list", "--config", cfgPath, "--color", "always"})
	if err != nil {
		t.Fatalf("--color always: %v", err)
	}
	if !strings.Contains(out, "\033[") {
		t.Errorf("--color always on a pipe should emit ANSI escapes, got %q", out)
	}
}

func TestList_ColorInvalid(t *testing.T) {
	cfgPath := newListTestConfig(t)

	for _, tt := range []struct{ name, value string }{
		{"bogus", "bogus"},
		{"explicit empty", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runListCommand(t, []string{"list", "--config", cfgPath, "--color=" + tt.value})
			if err == nil {
				t.Fatalf("--color=%q: expected error, got nil", tt.value)
			}
			if !strings.Contains(err.Error(), "is not recognized") {
				t.Errorf("--color=%q: error %q is not the not-recognized error", tt.value, err.Error())
			}
		})
	}
}

// TestList_TakesNoWords checks that "prj list" refuses search words and
// names the command that takes them.
func TestList_TakesNoWords(t *testing.T) {
	cfgPath := newListTestConfig(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"one word", []string{"zfs"}, `use "prj find zfs"`},
		{"several words", []string{"moto", "bike"}, `use "prj find moto bike"`},
		{"-q", []string{"-q", "zfs"}, `use "prj find zfs"`},
		{"dash word after --", []string{"--", "-foo"}, `use "prj find -foo"`},
		{"empty -q", []string{"-q", ""}, `use "prj find <word>"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"list", "--config", cfgPath}, tt.args...)
			_, err := runListCommand(t, args)
			if err == nil || !strings.Contains(err.Error(), "prj list takes no search words") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want one pointing to %s", err, tt.want)
			}
		})
	}
}

// TestFind_CyrillicWordMatchesTag exercises the full CLI path with metadata:
// a non-ASCII word must match a tag case-insensitively (bilingual tags are
// a motivating use case for word search).
func TestFind_CyrillicWordMatchesTag(t *testing.T) {
	cfg, tmp := newEditTestCfg(t)
	mustMkProjectDir(t, cfg, "p20260101a")
	mustMkProjectDir(t, cfg, "p20260102b")
	mustSeedSnapshot(t, cfg, "p20260101a", []string{"мотоцикл"})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	out, err := runFindCommand(t, []string{"find", "--config", cfgPath, "--no-color", "МОТОЦИКЛ"})
	if err != nil {
		t.Fatalf("find with cyrillic word: %v", err)
	}
	if !strings.Contains(out, "p20260101a") {
		t.Errorf("uppercase cyrillic word should match lowercase tag, got: %q", out)
	}
	if strings.Contains(out, "p20260102b") {
		t.Errorf("untagged project should not match, got: %q", out)
	}
}

func TestList_ConfigListFormatFallback(t *testing.T) {
	cfg, tmp := newEditTestCfg(t)
	mustMkProjectDir(t, cfg, "p20260101a")
	cfg.ListFormat = "{{.ID}}!"
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	out, err := runListCommand(t, []string{"list", "--config", cfgPath, "--no-color"})
	if err != nil {
		t.Fatalf("list with list_format config: %v", err)
	}
	if !strings.Contains(out, "p20260101a!") {
		t.Errorf("list_format config should apply when --format is absent, got: %q", out)
	}

	out, err = runListCommand(t, []string{"list", "--config", cfgPath, "--no-color", "-f", "{{.ID}}?"})
	if err != nil {
		t.Fatalf("list with explicit --format: %v", err)
	}
	if !strings.Contains(out, "p20260101a?") || strings.Contains(out, "!") {
		t.Errorf("explicit --format should override list_format config, got: %q", out)
	}
}

func TestList_HideTags(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"hidden by default", nil, []string{"p20260101a", "p20260105a"}},
		{"--local narrows to local", []string{"--local"}, []string{"p20260101a"}},
		{"--no-hide shows hidden", []string{"--no-hide"}, []string{"p20260101a", "p20260102a", "p20260103a", "p20260104a", "p20260105a"}},
		{"--local --no-hide", []string{"--local", "--no-hide"}, []string{"p20260101a", "p20260102a", "p20260103a"}},
		{"--all shows everything", []string{"--all"}, []string{"p20260101a", "p20260102a", "p20260103a", "p20260104a", "p20260105a"}},
		{"--missing still hides", []string{"--missing"}, []string{"p20260105a"}},
		{"--missing --no-hide", []string{"--missing", "--no-hide"}, []string{"p20260104a", "p20260105a"}},
		{"--tags archived lifts hiding", []string{"--tags", "archived"}, []string{"p20260102a", "p20260104a"}},
		{"--tags cli does not un-hide archived", []string{"--tags", "cli"}, []string{"p20260101a"}},
		{"--exclude-tags", []string{"--exclude-tags", "moto"}, []string{"p20260101a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"list", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, _, err := runCommandCapture(t, listCmd, args)
			if err != nil {
				t.Fatalf("list %v: %v", tt.args, err)
			}
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestList_ScopeFlagsMutuallyExclusive(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)
	for _, pair := range [][]string{{"--local", "--missing"}, {"--local", "--all"}, {"--missing", "--all"}} {
		args := append([]string{"list", "--config", cfgPath}, pair...)
		_, _, err := runCommandCapture(t, listCmd, args)
		if err == nil || !strings.Contains(err.Error(), "none of the others can be") {
			t.Errorf("list %v: got error %v, want mutual-exclusion error", pair, err)
		}
	}
}

// runListJSON runs a project-list command with --json and decodes the
// envelope. Nothing may be written to stderr: under --json every signal is
// in the object.
func runListJSON(t *testing.T, cmd *cobra.Command, args ...string) listEnvelope {
	t.Helper()
	stdout, stderr, err := runCommandCapture(t, cmd, append(args, "--json"))
	if err != nil {
		t.Fatalf("%v --json: %v", args, err)
	}
	var env listEnvelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("stdout is not the JSON envelope: %v\n%s", err, stdout)
	}
	if env.Results == nil || env.More == nil {
		t.Errorf("results and more must be arrays, never null:\n%s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty under --json, got %q", stderr)
	}
	return env
}

func recordIDs(records []format.Record) []string {
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	return ids
}

// TestList_JSONEnvelope checks "matched" and "more" against the hide-tags
// fixture (see newHideTagsTestConfig).
func TestList_JSONEnvelope(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)
	none := []moreEntry{}

	tests := []struct {
		name        string
		cmd         *cobra.Command
		args        []string
		wantIDs     []string
		wantMatched int
		wantMore    []moreEntry
	}{
		{"list reports hidden", listCmd, []string{"list"},
			[]string{"p20260101a", "p20260105a"}, 2, []moreEntry{{changeNoHide, 3}}},
		{"--all leaves nothing out", listCmd, []string{"list", "--all"},
			[]string{"p20260101a", "p20260102a", "p20260103a", "p20260104a", "p20260105a"}, 5, none},
		{"--local reports hidden and elsewhere", listCmd, []string{"list", "--local"},
			[]string{"p20260101a"}, 1, []moreEntry{{changeNoHide, 2}, {changeRemoveLocal, 1}}},
		{"--missing", listCmd, []string{"list", "--missing"},
			[]string{"p20260105a"}, 1, []moreEntry{{changeNoHide, 1}, {changeRemoveMissing, 1}}},
		{"--last cuts results, not counts", listCmd, []string{"list", "--last", "1"},
			[]string{"p20260105a"}, 2, []moreEntry{{changeNoHide, 3}}},
		{"last N", lastCmd, []string{"last", "1", "--local"},
			[]string{"p20260101a"}, 1, []moreEntry{{changeNoHide, 2}, {changeRemoveLocal, 1}}},
		{"--tags lifts hiding for its tag", listCmd, []string{"list", "--tags", "archived"},
			[]string{"p20260102a", "p20260104a"}, 2, none},
		{"hidden counts only matches", findCmd, []string{"find", "cli"},
			[]string{"p20260101a"}, 1, []moreEntry{{changeNoHide, 1}}},
		{"find a word that only hidden projects have", findCmd, []string{"find", "done"},
			[]string{}, 0, []moreEntry{{changeNoHide, 1}}},
		{"words narrow, OR would widen", findCmd, []string{"find", "cli", "moto"},
			[]string{}, 0, []moreEntry{{changeJoinOR, 2}}},
		{"one word has nothing to join", findCmd, []string{"find", "zzz-no-such"},
			[]string{}, 0, none},
		{"OR already written", findCmd, []string{"find", "cli", "OR", "moto"},
			[]string{"p20260101a", "p20260105a"}, 2, []moreEntry{{changeNoHide, 1}}},
		{"--exclude-tags is never relaxed", findCmd, []string{"find", "p2026", "--exclude-tags", "moto,archived,done"},
			[]string{"p20260101a"}, 1, none},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := runListJSON(t, tt.cmd, append(tt.args, "--config", cfgPath)...)
			if env.Error != nil {
				t.Errorf("error = %+v, want null", env.Error)
			}
			if got := recordIDs(env.Results); !reflect.DeepEqual(got, tt.wantIDs) {
				t.Errorf("results = %v, want %v", got, tt.wantIDs)
			}
			if env.Matched != tt.wantMatched {
				t.Errorf("matched = %d, want %d", env.Matched, tt.wantMatched)
			}
			if !reflect.DeepEqual(env.More, tt.wantMore) {
				t.Errorf("more = %+v, want %+v", env.More, tt.wantMore)
			}
		})
	}
}

// TestList_JSONRecord checks that list prints the same record as info.
func TestList_JSONRecord(t *testing.T) {
	cfg, tmp := newEditTestCfg(t)
	mustMkProjectDir(t, cfg, "p20260101a")
	mustSeedSnapshot(t, cfg, "p20260101a", []string{"cli"})
	if err := os.WriteFile(filepath.Join(cfg.ProjectsFolder, "p20260101a", "README.md"), []byte("# Hi\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	env := runListJSON(t, listCmd, "list", "--config", cfgPath)
	if len(env.Results) != 1 {
		t.Fatalf("got %d results, want 1", len(env.Results))
	}
	got := env.Results[0]
	want, idErr := infoProject("p20260101a", cfg)
	if idErr != nil {
		t.Fatalf("info: %v", idErr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("list record differs from info record:\n  list: %+v\n  info: %+v", got, want)
	}
	if !got.HasReadme || got.Date != "2026-01-01" || !got.Local {
		t.Errorf("record is missing fields: %+v", got)
	}
}

// TestList_EmptyGoesToStderr checks that an empty result leaves stdout
// empty and explains itself on stderr, hints included, even on a pipe.
func TestList_EmptyGoesToStderr(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)
	tests := []struct {
		name string
		cmd  *cobra.Command
		args []string
		want []string
	}{
		{"find, hidden match", findCmd, []string{"find", "done"},
			[]string{"No projects match.", "1 project(s) hidden by list_hide_tags; use --no-hide to show them"}},
		{"find, words too narrow", findCmd, []string{"find", "cli", "moto"},
			[]string{"No projects match.", "2 more match only some of the words; write OR between words to show them"}},
		{"list, tag nobody has", listCmd, []string{"list", "--tags", "nope"},
			[]string{"No projects match."}},
		{"list --last, tag nobody has", listCmd, []string{"list", "--last", "2", "--tags", "nope"},
			[]string{"No projects match."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(tt.args, "--config", cfgPath, "--no-color", "-f", "{{.ID}}")
			stdout, stderr, err := runCommandCapture(t, tt.cmd, args)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if stdout != "" {
				t.Errorf("stdout must stay empty, got %q", stdout)
			}
			if got := strings.Split(strings.TrimSpace(stderr), "\n"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("stderr = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestList_AllHiddenMessage(t *testing.T) {
	cfg, tmp := newEditTestCfg(t)
	cfg.ListHideTags = []string{"archived"}
	mustMkProjectDir(t, cfg, "p20260101a")
	mustSeedSnapshot(t, cfg, "p20260101a", []string{"archived"})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	for _, extra := range [][]string{nil, {"--last", "1"}} {
		args := append([]string{"list", "--config", cfgPath, "--no-color"}, extra...)
		stdout, stderr, err := runCommandCapture(t, listCmd, args)
		if err != nil {
			t.Fatalf("list %v: %v", extra, err)
		}
		if stdout != "" {
			t.Errorf("list %v: stdout must stay empty, got %q", extra, stdout)
		}
		want := "No projects found.\n1 project(s) hidden by list_hide_tags; use --no-hide to show them\n"
		if stderr != want {
			t.Errorf("list %v: stderr = %q, want %q", extra, stderr, want)
		}
	}
}

func TestList_Last(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"newest visible", []string{"--last", "1"}, []string{"p20260105a"}},
		{"--local skips hidden newest", []string{"--last", "1", "--local"}, []string{"p20260101a"}},
		{"N exceeds visible count", []string{"--last", "9"}, []string{"p20260101a", "p20260105a"}},
		{"--local --no-hide", []string{"--last", "2", "--local", "--no-hide"}, []string{"p20260102a", "p20260103a"}},
		{"--all, oldest first", []string{"--last", "3", "--all"}, []string{"p20260103a", "p20260104a", "p20260105a"}},
		{"--tags filters", []string{"--last", "1", "--all", "--tags", "cli"}, []string{"p20260102a"}},
		{"--tags lifts hiding for its tag", []string{"--last", "1", "--tags", "archived"}, []string{"p20260104a"}},
		{"--tags does not lift other hide tags", []string{"--last", "5", "--tags", "cli"}, []string{"p20260101a"}},
		{"N larger than match count", []string{"--last", "9", "--all", "--tags", "archived"}, []string{"p20260102a", "p20260104a"}},
		{"--exclude-tags", []string{"--last", "1", "--all", "--exclude-tags", "moto,archived"}, []string{"p20260103a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"list", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			stdout, err := runListCommand(t, args)
			if err != nil {
				t.Fatalf("list %v: %v", tt.args, err)
			}
			if got := strings.Fields(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// TestList_LastEqualsTail checks that --last N is the tail of the same
// command without --last, whatever the scope and filters.
func TestList_LastEqualsTail(t *testing.T) {
	cfgPath := newHideTagsTestConfig(t)

	tests := []struct {
		name string
		args []string
	}{
		{"default", nil},
		{"--no-hide", []string{"--no-hide"}},
		{"--all", []string{"--all"}},
		{"--local", []string{"--local"}},
		{"--all --tags archived", []string{"--all", "--tags", "archived"}},
		{"--tags archived", []string{"--tags", "archived"}},
		{"--all --exclude-tags cli", []string{"--all", "--exclude-tags", "cli"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := append([]string{"list", "--config", cfgPath, "--no-color", "-f", "{{.ID}}"}, tt.args...)
			fullOut, err := runListCommand(t, base)
			if err != nil {
				t.Fatalf("list %v: %v", tt.args, err)
			}
			full := strings.Fields(fullOut)
			for n := 1; n <= len(full)+1; n++ {
				out, err := runListCommand(t, append(append([]string{}, base...), "--last", strconv.Itoa(n)))
				if err != nil {
					t.Fatalf("list %v --last %d: %v", tt.args, n, err)
				}
				want := full
				if n < len(full) {
					want = full[len(full)-n:]
				}
				if got := strings.Fields(out); !reflect.DeepEqual(got, want) {
					t.Errorf("--last %d: got %v, want %v", n, got, want)
				}
			}
		})
	}
}

func TestList_LastInvalid(t *testing.T) {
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
			_, err := runListCommand(t, []string{"list", "--config", cfgPath, "--last=" + tt.value})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("--last=%s: got error %v, want one containing %q", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestList_TagFlagRemoved(t *testing.T) {
	cfgPath := newListTestConfig(t)
	_, err := runListCommand(t, []string{"list", "--config", cfgPath, "--tag", "wip"})
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --tag") {
		t.Errorf("got error %v, want unknown-flag error for the removed --tag", err)
	}
}

// With --jsonl an empty result prints nothing at all to stdout.
func TestList_EmptyJSONL(t *testing.T) {
	cfgPath := newListTestConfig(t)
	tests := []struct {
		cmd  *cobra.Command
		args []string
	}{
		{listCmd, []string{"list", "--tags", "nope", "--jsonl"}},
		{findCmd, []string{"find", "zzznomatch", "--jsonl"}},
	}
	for _, tt := range tests {
		stdout, _, err := runCommandCapture(t, tt.cmd, append(tt.args, "--config", cfgPath, "--no-color"))
		if err != nil {
			t.Fatalf("%v: %v", tt.args, err)
		}
		if stdout != "" {
			t.Errorf("%v: stdout = %q, want nothing", tt.args, stdout)
		}
	}
}

func TestWriteListError(t *testing.T) {
	var buf bytes.Buffer
	if err := writeListError(&buf, errInvalidQuery, "OR needs words on both sides"); err != nil {
		t.Fatalf("writeListError: %v", err)
	}
	var env listEnvelope
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if env.Error == nil || env.Error.Code != "invalid_query" || env.Error.Reason != "OR needs words on both sides" {
		t.Errorf("error = %+v, want invalid_query with the reason", env.Error)
	}
	if !strings.Contains(buf.String(), `"results": []`) || !strings.Contains(buf.String(), `"more": []`) {
		t.Errorf("results and more must be empty arrays:\n%s", buf.String())
	}
}

func TestSelectProjects(t *testing.T) {
	all := []project.Project{
		{ID: "p1", Local: true, Tags: []string{"cli", "go"}},
		{ID: "p2", Local: true, Tags: []string{"cli", "archived"}},
		{ID: "p3", Local: false, Tags: []string{"moto"}},
		{ID: "p4", Local: false, Tags: []string{"moto", "archived"}},
		{ID: "p5", Local: true, Tags: []string{"go"}},
	}
	hide := []string{"archived"}
	q := func(words ...string) query {
		parsed, err := parseQuery(words)
		if err != nil {
			t.Fatalf("parseQuery(%v): %v", words, err)
		}
		return parsed
	}

	tests := []struct {
		name        string
		scope       listScope
		hide        []string
		req         listRequest
		wantIDs     []string
		wantMatched int
		wantMore    []moreEntry
	}{
		{"everything visible", listScope{presence: presenceAll}, hide, listRequest{},
			[]string{"p1", "p3", "p5"}, 3, []moreEntry{{changeNoHide, 2}}},
		{"last cuts after counting", listScope{presence: presenceAll}, hide, listRequest{last: 1},
			[]string{"p5"}, 3, []moreEntry{{changeNoHide, 2}}},
		{"a project both hidden and elsewhere is in no entry", listScope{presence: presenceLocal}, hide, listRequest{query: q("moto")},
			[]string{}, 0, []moreEntry{{changeRemoveLocal, 1}}},
		{"no hide tags, nothing hidden", listScope{presence: presenceAll}, nil, listRequest{},
			[]string{"p1", "p2", "p3", "p4", "p5"}, 5, []moreEntry{}},
		{"join with OR keeps the tag filter", listScope{presence: presenceAll}, nil, listRequest{query: q("cli", "moto"), tags: []string{"archived"}},
			[]string{}, 0, []moreEntry{{changeJoinOR, 2}}},
		{"join with OR per alternative", listScope{presence: presenceAll}, nil, listRequest{query: q("cli", "go", "or", "moto", "zzz")},
			[]string{"p1"}, 1, []moreEntry{{changeJoinOR, 4}}},
		{"exclude drops before everything", listScope{presence: presenceAll}, hide, listRequest{excludeTags: []string{"archived", "go"}},
			[]string{"p3"}, 1, []moreEntry{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel := selectProjects(all, tt.scope, tt.hide, tt.req)
			if got := projectIDs(sel.results); !reflect.DeepEqual(got, tt.wantIDs) {
				t.Errorf("results = %v, want %v", got, tt.wantIDs)
			}
			if sel.matched != tt.wantMatched {
				t.Errorf("matched = %d, want %d", sel.matched, tt.wantMatched)
			}
			if !reflect.DeepEqual(sel.more, tt.wantMore) {
				t.Errorf("more = %+v, want %+v", sel.more, tt.wantMore)
			}
		})
	}
}

func TestList_EmptyTagFlagsRejected(t *testing.T) {
	cfgPath := newListTestConfig(t)
	tests := []struct {
		cmd  *cobra.Command
		args []string
		want string
	}{
		{listCmd, []string{"list", "--tags", ""}, "--tags needs at least one tag"},
		{listCmd, []string{"list", "--tags", " , "}, "--tags needs at least one tag"},
		{listCmd, []string{"list", "--exclude-tags", ""}, "--exclude-tags needs at least one tag"},
		{lastCmd, []string{"last", "--tags", ""}, "--tags needs at least one tag"},
		{findCmd, []string{"find", "x", "--exclude-tags", ","}, "--exclude-tags needs at least one tag"},
	}
	for _, tt := range tests {
		_, _, err := runCommandCapture(t, tt.cmd, append(tt.args, "--config", cfgPath))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%v: got error %v, want %q", tt.args, err, tt.want)
		}
	}
}

// A bad format is an error whether or not any project matches.
func TestList_BadFormatRejectedWhenEmpty(t *testing.T) {
	cfgPath := newListTestConfig(t)
	for _, f := range []string{"bogus", "{{.Nope"} {
		_, _, err := runCommandCapture(t, listCmd, []string{"list", "--config", cfgPath, "--tags", "nope", "-f", f})
		if err == nil {
			t.Errorf("-f %q with no matches: expected an error, got nil", f)
		}
	}
}

func TestLast_HasNoLastFlag(t *testing.T) {
	cfgPath := newListTestConfig(t)
	out, _, err := runCommandCapture(t, lastCmd, []string{"last", "--config", cfgPath, "--help"})
	if err != nil {
		t.Fatalf("last --help: %v", err)
	}
	// The help names "prj list --last <N>", but must not offer the flag or
	// the paragraph that explains it.
	if strings.Contains(out, "--last int") || strings.Contains(out, "Use --last") {
		t.Errorf("prj last has no --last flag, but its help offers one:\n%s", out)
	}
	if _, _, err := runCommandCapture(t, lastCmd, []string{"last", "--config", cfgPath, "--last", "2"}); err == nil {
		t.Error("prj last --last 2: expected an unknown-flag error, got nil")
	}
}
