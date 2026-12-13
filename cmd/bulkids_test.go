package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/gorodulin/prj/internal/config"
)

func TestEnvelope_RoundTrip_Empty(t *testing.T) {
	env := Envelope[int]{
		Results: []int{},
		Errors:  []IDError{},
	}
	got, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"error":null,"results":[],"errors":[]}`
	if string(got) != want {
		t.Errorf("marshal = %s, want %s", got, want)
	}
}

func TestEnvelope_DryRunTrue(t *testing.T) {
	env := Envelope[int]{
		DryRun:  true,
		Results: []int{},
		Errors:  []IDError{},
	}
	got, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"error":null,"dry_run":true,"results":[],"errors":[]}`
	if string(got) != want {
		t.Errorf("marshal = %s, want %s", got, want)
	}
}

func TestEnvelope_DryRunFalseOmitted(t *testing.T) {
	env := Envelope[int]{
		DryRun:  false,
		Results: []int{},
		Errors:  []IDError{},
	}
	got, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"error":null,"results":[],"errors":[]}`
	if string(got) != want {
		t.Errorf("marshal = %s, want %s (dry_run must be omitted)", got, want)
	}
}

func TestEnvelope_TopError(t *testing.T) {
	env := Envelope[int]{
		Error:   &TopError{Code: errNoFlagsProvided, Reason: "nothing to edit"},
		Results: []int{},
		Errors:  []IDError{},
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got Envelope[int]
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Error == nil || got.Error.Code != errNoFlagsProvided {
		t.Errorf("top error not preserved: %+v", got.Error)
	}
}

func TestParseIDArgs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{name: "no arguments", in: nil, want: []string{}},
		{name: "empty slice", in: []string{}, want: []string{}},
		{name: "single", in: []string{"x"}, want: []string{"x"}},
		{name: "space-separated", in: []string{"a", "b", "c"}, want: []string{"a", "b", "c"}},
		{name: "comma-separated", in: []string{"a,b,c"}, want: []string{"a", "b", "c"}},
		{name: "both forms mixed", in: []string{"a,b", "c"}, want: []string{"a", "b", "c"}},
		{name: "spaces around commas", in: []string{" a , b "}, want: []string{"a", "b"}},
		{name: "trailing, leading and doubled commas", in: []string{",a,,b,"}, want: []string{"a", "b"}},
		{name: "preserves first occurrence", in: []string{"a", "b", "a", "c", "b"}, want: []string{"a", "b", "c"}},
		{name: "duplicate within one argument", in: []string{"a,b,a"}, want: []string{"a", "b"}},
		{name: "duplicate across forms", in: []string{"b,a", "a", "c,b"}, want: []string{"b", "a", "c"}},
		{name: "all same", in: []string{"a", "a,a"}, want: []string{"a"}},
		{name: "empty argument is kept", in: []string{""}, want: []string{""}},
		{name: "argument of only commas is kept", in: []string{","}, want: []string{","}},
		{name: "empty argument next to IDs is kept", in: []string{"a", "", "b"}, want: []string{"a", "", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseIDArgs(tt.in)
			if got == nil || !sliceEqual(got, tt.want) {
				t.Errorf("parseIDArgs(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

type jsonlSample struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func TestWriteJSONLines_OnlyResults(t *testing.T) {
	var buf bytes.Buffer
	results := []jsonlSample{
		{ID: "a", Title: "Alpha"},
		{ID: "b", Title: "Beta"},
	}
	if err := writeJSONLinesTo(&buf, results, nil); err != nil {
		t.Fatalf("writeJSONLinesTo: %v", err)
	}
	lines := splitNonEmpty(buf.String())
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), buf.String())
	}
	var first jsonlSample
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("unmarshal line 1: %v", err)
	}
	if first.ID != "a" {
		t.Errorf("line 1 id = %q, want a", first.ID)
	}
}

func TestWriteJSONLines_MixedResultsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	results := []jsonlSample{{ID: "a", Title: "Alpha"}}
	errs := []IDError{{ID: "bogus", Code: errUnknownID, Reason: "unknown project bogus"}}
	if err := writeJSONLinesTo(&buf, results, errs); err != nil {
		t.Fatalf("writeJSONLinesTo: %v", err)
	}
	lines := splitNonEmpty(buf.String())
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), buf.String())
	}

	var ok jsonlSample
	if err := json.Unmarshal([]byte(lines[0]), &ok); err != nil {
		t.Fatalf("unmarshal success line: %v", err)
	}
	if ok.ID != "a" {
		t.Errorf("success line id = %q, want a", ok.ID)
	}

	var errLine struct {
		ID    string `json:"id"`
		Error struct {
			Code   string `json:"code"`
			Reason string `json:"reason"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &errLine); err != nil {
		t.Fatalf("unmarshal error line: %v", err)
	}
	if errLine.ID != "bogus" {
		t.Errorf("error line id = %q, want bogus", errLine.ID)
	}
	if errLine.Error.Code != errUnknownID {
		t.Errorf("error line code = %q, want %q", errLine.Error.Code, errUnknownID)
	}
}

func TestWriteJSONLines_EmptyInputs(t *testing.T) {
	var buf bytes.Buffer
	if err := writeJSONLinesTo[jsonlSample](&buf, nil, nil); err != nil {
		t.Fatalf("writeJSONLinesTo: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("expected empty output, got %q", buf.String())
	}
}

func splitNonEmpty(s string) []string {
	raw := strings.Split(strings.TrimRight(s, "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// newTwoProjectFixture is newCurrentDefaultFixture plus a second project,
// p20260102b, tagged "cli" like the first.
func newTwoProjectFixture(t *testing.T) (cfgPath, projectDir string) {
	t.Helper()
	cfgPath, projectDir = newCurrentDefaultFixture(t)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	mustMkProjectDir(t, cfg, "p20260102b")
	mustSeedSnapshot(t, cfg, "p20260102b", []string{"cli"})
	return cfgPath, projectDir
}

func TestInfo_CommaSeparatedIDsMatchSpaceSeparated(t *testing.T) {
	cfgPath, _ := newTwoProjectFixture(t)

	spaced, _, err := runCommandCapture(t, infoCmd, []string{"info", "--config", cfgPath, "p20260101a", "p20260102b"})
	if err != nil {
		t.Fatalf("info a b: %v", err)
	}
	for _, arg := range []string{"p20260101a,p20260102b", "p20260101a, p20260102b", "p20260101a,p20260102b,"} {
		got, _, err := runCommandCapture(t, infoCmd, []string{"info", "--config", cfgPath, arg})
		if err != nil {
			t.Fatalf("info %q: %v", arg, err)
		}
		if got != spaced {
			t.Errorf("info %q printed:\n%s\nwant the output of the space-separated form:\n%s", arg, got, spaced)
		}
	}
	if !strings.Contains(spaced, "p20260101a") || !strings.Contains(spaced, "p20260102b") {
		t.Errorf("info output lacks a project:\n%s", spaced)
	}
}

func TestEdit_CommaSeparatedIDsEditEach(t *testing.T) {
	cfgPath, _ := newTwoProjectFixture(t)

	out, _, err := runCommandCapture(t, editCmd, []string{"edit", "--config", cfgPath, "p20260101a,p20260102b", "--add-tags", "x", "--json"})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	var env Envelope[editResult]
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout is not a JSON envelope: %v\n%s", err, out)
	}
	if len(env.Results) != 2 {
		t.Fatalf("results = %d, want 2: %s", len(env.Results), out)
	}
	for i, wantID := range []string{"p20260101a", "p20260102b"} {
		if r := env.Results[i]; r.ID != wantID || !sliceEqual(r.Tags, []string{"cli", "x"}) {
			t.Errorf("result %d = %s %v, want %s [cli x]", i, r.ID, r.Tags, wantID)
		}
	}
}

// --title is for a single project; two IDs in one argument are still two.
func TestEdit_CommaSeparatedIDsCountAsBulk(t *testing.T) {
	cfgPath, _ := newTwoProjectFixture(t)

	_, _, err := runCommandCapture(t, editCmd, []string{"edit", "--config", cfgPath, "p20260101a,p20260102b", "--title", "X"})
	if err == nil || !strings.Contains(err.Error(), "--title") {
		t.Fatalf("err = %v, want --title refused for several IDs", err)
	}
}

// No ID means the current project; an empty ID (say, from an unset shell
// variable) must fail instead.
func TestEdit_EmptyIDArgumentNeverMeansCurrent(t *testing.T) {
	cfgPath, projectDir := newTwoProjectFixture(t)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	chdir(t, projectDir)
	before := countSnapshotFiles(t, cfg.MetadataDir("p20260101a"))

	for _, arg := range []string{"", ",", " , "} {
		_, _, err := runCommandCapture(t, editCmd, []string{"edit", "--config", cfgPath, arg, "--add-tags", "x"})
		if err == nil || !strings.Contains(err.Error(), "invalid project ID") {
			t.Errorf("edit %q: err = %v, want an invalid ID error", arg, err)
		}
	}
	if after := countSnapshotFiles(t, cfg.MetadataDir("p20260101a")); after != before {
		t.Errorf("current project was edited: %d snapshots, want %d", after, before)
	}
}

func TestFixrefs_CommaSeparatedIDsMatchSpaceSeparated(t *testing.T) {
	cfgPath, _ := newTwoProjectFixture(t)

	spacedOut, spacedErr, err := runCommandCapture(t, fixrefsCmd, []string{"fixrefs", "--config", cfgPath, "p20260101a", "p20260102b"})
	if err != nil {
		t.Fatalf("fixrefs a b: %v", err)
	}
	gotOut, gotErr, err := runCommandCapture(t, fixrefsCmd, []string{"fixrefs", "--config", cfgPath, "p20260101a,p20260102b"})
	if err != nil {
		t.Fatalf("fixrefs a,b: %v", err)
	}
	if gotOut != spacedOut || gotErr != spacedErr {
		t.Errorf("fixrefs a,b printed %q / %q, want %q / %q", gotOut, gotErr, spacedOut, spacedErr)
	}
}

func TestPath_RejectsCommaSeparatedIDs(t *testing.T) {
	cfgPath, _ := newTwoProjectFixture(t)

	_, _, err := runCommandCapture(t, pathCmd, []string{"path", "--config", cfgPath, "p20260101a,p20260102b"})
	if err == nil || !strings.Contains(err.Error(), "not a valid project ID") {
		t.Fatalf("err = %v, want an invalid ID error", err)
	}
}

func TestHelp_MultiIDCommandsMentionCommas(t *testing.T) {
	for _, c := range []*cobra.Command{infoCmd, editCmd, linkCmd, fixrefsCmd} {
		out, _, err := runCommandCapture(t, c, []string{c.Name(), "--help"})
		if err != nil {
			t.Fatalf("%s --help: %v", c.Name(), err)
		}
		if !strings.Contains(out, idListHelp) {
			t.Errorf("%s help lacks %q", c.Name(), idListHelp)
		}
	}
	if out, _, _ := runCommandCapture(t, pathCmd, []string{"path", "--help"}); strings.Contains(out, idListHelp) {
		t.Errorf("path takes one ID; its help should not offer a list")
	}
}
