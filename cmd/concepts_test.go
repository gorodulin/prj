package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/project"
)

// writeHelpTestConfig writes raw config JSON to a temp file and returns
// its path.
func writeHelpTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

// helpIDCases covers every project ID format plus configs that cannot be
// used, which must fall back to the built-in default format's sample.
var helpIDCases = []struct {
	name   string
	config string // raw config JSON; "" means a config path that does not exist
	wantID string
}{
	{name: "aYYYYMMDDb prefix p", config: `{"project_id_type":"aYYYYMMDDb","project_id_prefix":"p"}`, wantID: "p20001231a"},
	{name: "aYYYYMMDDb default prefix", config: `{"project_id_type":"aYYYYMMDDb"}`, wantID: "prj20001231a"},
	{name: "aYYYYMMDDb prefix with separator", config: `{"project_id_type":"aYYYYMMDDb","project_id_prefix":"work-"}`, wantID: "work-20001231a"},
	{name: "ULID", config: `{"project_id_type":"ULID"}`, wantID: sampleULID},
	{name: "UUIDv7", config: `{"project_id_type":"UUIDv7"}`, wantID: sampleUUIDv7},
	{name: "KSUID", config: `{"project_id_type":"KSUID"}`, wantID: sampleKSUID},
	{name: "no ID type configured", config: `{}`, wantID: sampleULID},
	{name: "malformed JSON", config: `{not json`, wantID: sampleULID},
	{name: "invalid ID type", config: `{"project_id_type":"nope"}`, wantID: sampleULID},
	{name: "missing config file", config: "", wantID: sampleULID},
}

func helpIDCaseConfigPath(t *testing.T, content string) string {
	t.Helper()
	if content == "" {
		return filepath.Join(t.TempDir(), "does-not-exist.json")
	}
	return writeHelpTestConfig(t, content)
}

func assertMaxWidth(t *testing.T, text string, width int) {
	t.Helper()
	for i, line := range strings.Split(text, "\n") {
		if n := len([]rune(line)); n > width {
			t.Errorf("line %d is %d columns wide (max %d): %q", i+1, n, width, line)
		}
	}
}

func TestSampleProjectID_ValidForFormat(t *testing.T) {
	sampleDate := time.Date(2000, 12, 31, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		idType   string
		prefix   string
		wantDate bool // sample encodes 2000-12-31
	}{
		{idType: project.FormatAYMDb, prefix: "p", wantDate: true},
		{idType: project.FormatAYMDb, prefix: "prj", wantDate: true},
		{idType: project.FormatULID, wantDate: true},
		{idType: project.FormatUUIDv7, wantDate: true},
		{idType: project.FormatKSUID},
	}
	for _, tt := range tests {
		t.Run(tt.idType+" "+tt.prefix, func(t *testing.T) {
			id := sampleProjectID(tt.idType, tt.prefix)
			if !project.IsValidID(id, tt.idType, tt.prefix) {
				t.Fatalf("sample %q is not a valid %s ID", id, tt.idType)
			}
			if again := sampleProjectID(tt.idType, tt.prefix); again != id {
				t.Errorf("sample is not deterministic: %q then %q", id, again)
			}
			if !tt.wantDate {
				return
			}
			got, ok := project.ParseIDTime(id)
			if !ok {
				t.Fatalf("ParseIDTime(%q) failed", id)
			}
			// A calendar date reads the same everywhere; an instant is checked in UTC.
			if tt.idType != project.FormatAYMDb {
				got = got.UTC()
			}
			if y, m, d := got.Date(); y != 2000 || m != time.December || d != 31 {
				t.Errorf("sample %q encodes %s, want %s", id, got.Format("2006-01-02"), sampleDate.Format("2006-01-02"))
			}
		})
	}
}

func TestSampleProjectID_Fallback(t *testing.T) {
	tests := []struct {
		name   string
		idType string
		prefix string
	}{
		{name: "empty type", idType: ""},
		{name: "unknown type", idType: "nope"},
		{name: "invalid aYYYYMMDDb prefix", idType: project.FormatAYMDb, prefix: "Not Valid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sampleProjectID(tt.idType, tt.prefix)
			if !project.IsValidID(got, config.DefaultProjectIDType, config.DefaultProjectIDPrefix) {
				t.Errorf("fallback sample %q is not a valid %s ID", got, config.DefaultProjectIDType)
			}
		})
	}
}

func TestFillExampleID(t *testing.T) {
	const tmpl = "Intro line.\n\n- First item stays as it is.\n- An ID (e.g. {{ID}}). Use it\n  everywhere.\n\nFind: {{ID}}"
	tests := []struct {
		name  string
		id    string
		width int
		want  string
	}{
		{
			name:  "fits: line breaks kept",
			id:    "p1",
			width: 44,
			want:  "Intro line.\n\n- First item stays as it is.\n- An ID (e.g. p1). Use it\n  everywhere.\n\nFind: p1",
		},
		{
			name:  "too wide: only that item is re-wrapped",
			id:    "0123456789012345678901234",
			width: 44,
			want:  "Intro line.\n\n- First item stays as it is.\n- An ID (e.g. 0123456789012345678901234).\n  Use it everywhere.\n\nFind: 0123456789012345678901234",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fillExampleID(tmpl, tt.id, tt.width); got != tt.want {
				t.Errorf("fillExampleID:\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

func TestHelpConcepts(t *testing.T) {
	for _, tt := range helpIDCases {
		t.Run(tt.name, func(t *testing.T) {
			cfgPath := helpIDCaseConfigPath(t, tt.config)
			out, errOut, err := runCommandCapture(t, rootCmd, []string{"help", "concepts", "--config", cfgPath})
			if err != nil {
				t.Fatalf("help concepts: %v", err)
			}
			if errOut != "" {
				t.Errorf("help concepts wrote to stderr: %q", errOut)
			}
			if !strings.Contains(out, "\n      "+tt.wantID+"\n") {
				t.Errorf("concepts lacks example ID %q:\n%s", tt.wantID, out)
			}
			if strings.Contains(out, exampleIDPlaceholder) {
				t.Error("concepts still contains the ID placeholder")
			}
			if strings.Contains(out, conceptsPointer) {
				t.Error("concepts topic must not point to itself")
			}
			if strings.Contains(out, "Usage:") {
				t.Error("concepts topic must not print a usage block")
			}
			assertMaxWidth(t, out, helpTextWidth)
		})
	}
}

func TestHelpConcepts_Content(t *testing.T) {
	cfgPath := writeHelpTestConfig(t, `{"project_id_type":"aYYYYMMDDb","project_id_prefix":"p"}`)
	viaHelp, _, err := runCommandCapture(t, rootCmd, []string{"help", "concepts", "--config", cfgPath})
	if err != nil {
		t.Fatalf("help concepts: %v", err)
	}
	viaFlag, _, err := runCommandCapture(t, conceptsCmd, []string{"concepts", "--help", "--config", cfgPath})
	if err != nil {
		t.Fatalf("concepts --help: %v", err)
	}
	if viaHelp != viaFlag {
		t.Errorf("`prj help concepts` and `prj concepts --help` differ")
	}

	for _, want := range []string{
		"PROJECT FOLDERS",
		"TITLES AND TAGS",
		"never nested, renamed or moved",
		"prj itself syncs nothing",
		"prj link --help",
		"GOOD HABITS",
		"list_hide_tags",
		"--no-hide",
		"FOR AI AGENTS",
		"prj link <id>",
		"--json",
	} {
		if !strings.Contains(viaHelp, want) {
			t.Errorf("concepts lacks %q", want)
		}
	}
	if n := strings.Count(strings.TrimRight(viaHelp, "\n"), "\n") + 1; n < 40 || n > 80 {
		t.Errorf("concepts is %d lines, want about 40-80", n)
	}
}

func TestConceptsListedAsHelpTopic(t *testing.T) {
	if conceptsCmd.Runnable() {
		t.Fatal("concepts must have no Run function so cobra treats it as a help topic")
	}
	cfgPath := writeHelpTestConfig(t, `{}`)
	out, _, err := runCommandCapture(t, rootCmd, []string{"--help", "--config", cfgPath})
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	i := strings.Index(out, "Additional help topics:")
	if i < 0 || !strings.Contains(out[i:], "prj concepts") {
		t.Errorf("root help does not list concepts under additional help topics:\n%s", out)
	}
}
