package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/linktree"
)

// newLinkTestCfg returns a config with empty projects, metadata and links
// folders. Projects have no title, so link names equal project IDs.
func newLinkTestCfg(t *testing.T) config.Config {
	t.Helper()
	cfg, tmp := newEditTestCfg(t)
	cfg.LinksFolder = filepath.Join(tmp, "Links")
	cfg.LinkKind = config.LinkKindSymlink
	if err := os.MkdirAll(cfg.LinksFolder, 0o755); err != nil {
		t.Fatalf("mkdir Links: %v", err)
	}
	return cfg
}

// mustMkLinkFolders creates folders (slash-separated) inside links_folder.
func mustMkLinkFolders(t *testing.T, cfg config.Config, folders ...string) {
	t.Helper()
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(cfg.LinksFolder, filepath.FromSlash(f)), 0o755); err != nil {
			t.Fatalf("mkdir link folder %s: %v", f, err)
		}
	}
}

// mustMkTaggedProject creates a local project folder with tags in metadata.
func mustMkTaggedProject(t *testing.T, cfg config.Config, id string, tags ...string) {
	t.Helper()
	mustMkProjectDir(t, cfg, id)
	mustSeedSnapshot(t, cfg, id, tags)
}

// mustSymlinkProject creates a managed link at rel (slash-separated,
// relative to links_folder) pointing to the project folder of id.
func mustSymlinkProject(t *testing.T, cfg config.Config, rel, id string) {
	t.Helper()
	path := filepath.Join(cfg.LinksFolder, filepath.FromSlash(rel))
	if err := os.Symlink(filepath.Join(cfg.ProjectsFolder, id), path); err != nil {
		t.Fatalf("symlink %s: %v", rel, err)
	}
}

// linkJSON runs the JSON flow of `prj link` (plan, apply unless dry-run,
// envelope) and returns the emitted document without the trailing newline.
func linkJSON(t *testing.T, cfg config.Config, args []string, opts linkOptions) string {
	t.Helper()
	plan, topErr := planLink(cfg, args, opts)
	if topErr != nil {
		t.Fatalf("planLink: %+v", topErr)
	}
	if !opts.dryRun {
		if topErr := applyLinkPlan(plan); topErr != nil {
			t.Fatalf("applyLinkPlan: %+v", topErr)
		}
	}
	results, summary := buildLinkResults(plan, cfg.LinksFolder, opts)
	var buf bytes.Buffer
	err := writeLinkEnvelope(&buf, linkEnvelope{
		DryRun:  opts.dryRun,
		Results: results,
		Errors:  plan.idErrors,
		Summary: summary,
	})
	if err != nil {
		t.Fatalf("writeLinkEnvelope: %v", err)
	}
	return compactJSON(t, buf.Bytes())
}

// compactJSON strips the indentation of the envelope so tests can compare
// its content against one-line literals.
func compactJSON(t *testing.T, data []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, data); err != nil {
		t.Fatalf("compact: %v\n%s", err, data)
	}
	return buf.String()
}

// linkTreeEntries lists everything below links_folder that is not a
// directory, as sorted slash-separated relative paths.
func linkTreeEntries(t *testing.T, cfg config.Config) []string {
	t.Helper()
	var entries []string
	err := filepath.WalkDir(cfg.LinksFolder, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(cfg.LinksFolder, path)
		entries = append(entries, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk links: %v", err)
	}
	sort.Strings(entries)
	return entries
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestPlanLink_ShowAll(t *testing.T) {
	cfg := newLinkTestCfg(t)
	cfg.LinkSinkName = "_unsorted"
	mustMkLinkFolders(t, cfg, "_unsorted") // sink: every project gets placed

	mustMkProjectDir(t, cfg, "p20260101a")                  // local project
	mustSeedSnapshot(t, cfg, "p20260102b", []string{"any"}) // metadata-only project

	tests := []struct {
		name    string
		showAll bool
		want    []string
	}{
		{"without --all skips metadata-only", false, []string{"p20260101a"}},
		{"with --all includes metadata-only", true, []string{"p20260101a", "p20260102b"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, topErr := planLink(cfg, nil, linkOptions{showAll: tt.showAll})
			if topErr != nil {
				t.Fatalf("planLink: %+v", topErr)
			}
			if got := sortedKeys(plan.placed); !sliceEqual(got, tt.want) {
				t.Errorf("placed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlanLink_IDs(t *testing.T) {
	cfg := newLinkTestCfg(t)
	mustMkLinkFolders(t, cfg, "Work")
	mustMkTaggedProject(t, cfg, "p20260101a", "work")
	mustMkTaggedProject(t, cfg, "p20260102b", "work")
	mustMkTaggedProject(t, cfg, "p20260103c", "work")
	mustSeedSnapshot(t, cfg, "p20260104d", []string{"work"}) // metadata-only

	type idErr struct{ id, code string }

	tests := []struct {
		name          string
		args          []string
		wantRequested []string
		wantCreated   []string // project IDs with a planned create
		wantErrors    []idErr
		wantNoValid   bool
	}{
		{
			name:        "no IDs syncs all local projects",
			wantCreated: []string{"p20260101a", "p20260102b", "p20260103c"},
		},
		{
			name:          "single ID",
			args:          []string{"p20260102b"},
			wantRequested: []string{"p20260102b"},
			wantCreated:   []string{"p20260102b"},
		},
		{
			name:          "comma-separated IDs",
			args:          []string{"p20260103c,p20260101a"},
			wantRequested: []string{"p20260103c", "p20260101a"},
			wantCreated:   []string{"p20260101a", "p20260103c"},
		},
		{
			name:          "several IDs",
			args:          []string{"p20260103c", "p20260101a"},
			wantRequested: []string{"p20260103c", "p20260101a"},
			wantCreated:   []string{"p20260101a", "p20260103c"},
		},
		{
			name:          "duplicates are deduped",
			args:          []string{"p20260101a", "p20260101a", "p20260102b"},
			wantRequested: []string{"p20260101a", "p20260102b"},
			wantCreated:   []string{"p20260101a", "p20260102b"},
		},
		{
			name:          "invalid format is a per-ID error, others still processed",
			args:          []string{"nope", "p20260101a"},
			wantRequested: []string{"p20260101a"},
			wantCreated:   []string{"p20260101a"},
			wantErrors:    []idErr{{"nope", errInvalidIDFormat}},
		},
		{
			name:          "unknown ID is a per-ID error, others still processed",
			args:          []string{"p20260101a", "p20251231z", "p20260103c"},
			wantRequested: []string{"p20260101a", "p20260103c"},
			wantCreated:   []string{"p20260101a", "p20260103c"},
			wantErrors:    []idErr{{"p20251231z", errUnknownID}},
		},
		{
			name:          "current among several IDs is a per-ID error",
			args:          []string{"current", "p20260101a"},
			wantRequested: []string{"p20260101a"},
			wantCreated:   []string{"p20260101a"},
			wantErrors:    []idErr{{"current", errCurrentUnsupportedBulk}},
		},
		{
			name:        "only failing IDs never falls back to all",
			args:        []string{"nope", "p20251231z"},
			wantErrors:  []idErr{{"nope", errInvalidIDFormat}, {"p20251231z", errUnknownID}},
			wantNoValid: true,
		},
		{
			name:          "metadata-only ID is known but not linked without --all",
			args:          []string{"p20260104d"},
			wantRequested: []string{"p20260104d"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, topErr := planLink(cfg, tt.args, linkOptions{dryRun: true})
			if topErr != nil {
				t.Fatalf("planLink: %+v", topErr)
			}

			if !sliceEqual(plan.requested, tt.wantRequested) {
				t.Errorf("requested = %v, want %v", plan.requested, tt.wantRequested)
			}
			if plan.noValidIDs != tt.wantNoValid {
				t.Errorf("noValidIDs = %v, want %v", plan.noValidIDs, tt.wantNoValid)
			}

			var created []string
			for _, a := range plan.actions {
				if a.Kind != linktree.ActionCreate {
					t.Errorf("unexpected action %+v", a)
					continue
				}
				created = append(created, a.ID)
			}
			sort.Strings(created)
			if !sliceEqual(created, tt.wantCreated) {
				t.Errorf("created for = %v, want %v", created, tt.wantCreated)
			}

			var gotErrors []idErr
			for _, e := range plan.idErrors {
				if e.Reason == "" {
					t.Errorf("error for %s has no reason", e.ID)
				}
				gotErrors = append(gotErrors, idErr{e.ID, e.Code})
			}
			if len(gotErrors) != len(tt.wantErrors) {
				t.Fatalf("errors = %v, want %v", gotErrors, tt.wantErrors)
			}
			for i := range gotErrors {
				if gotErrors[i] != tt.wantErrors[i] {
					t.Errorf("errors[%d] = %v, want %v", i, gotErrors[i], tt.wantErrors[i])
				}
			}
		})
	}
}

func TestPlanLink_StaleLinksOnlyForRequestedIDs(t *testing.T) {
	cfg := newLinkTestCfg(t)
	mustMkLinkFolders(t, cfg, "Work", "Old")
	mustMkTaggedProject(t, cfg, "p20260101a", "work")
	mustMkTaggedProject(t, cfg, "p20260102b", "work")
	mustMkTaggedProject(t, cfg, "p20260103c", "work")
	for _, id := range []string{"p20260101a", "p20260102b", "p20260103c"} {
		mustSymlinkProject(t, cfg, "Old/"+id, id) // stale for all three
	}

	plan, topErr := planLink(cfg, []string{"p20260101a", "p20260103c"}, linkOptions{})
	if topErr != nil {
		t.Fatalf("planLink: %+v", topErr)
	}
	if topErr := applyLinkPlan(plan); topErr != nil {
		t.Fatalf("applyLinkPlan: %+v", topErr)
	}

	want := []string{"Old/p20260102b", "Work/p20260101a", "Work/p20260103c"}
	if got := linkTreeEntries(t, cfg); !sliceEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

func TestPlanLink_TopErrors(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(cfg *config.Config)
		args     []string
		opts     linkOptions
		wantCode string
	}{
		{
			name:     "bad --kind",
			opts:     linkOptions{kind: "hardlink"},
			wantCode: errInvalidLinkKind,
		},
		{
			name:     "bad link_kind in config",
			mutate:   func(cfg *config.Config) { cfg.LinkKind = "hardlink" },
			wantCode: errInvalidLinkKind,
		},
		{
			name:     "links folder missing",
			mutate:   func(cfg *config.Config) { cfg.LinksFolder = filepath.Join(cfg.LinksFolder, "missing") },
			wantCode: errLinksScanFailed,
		},
		{
			name:     "single current outside a project",
			args:     []string{"current"},
			wantCode: errUnknownID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newLinkTestCfg(t)
			if tt.mutate != nil {
				tt.mutate(&cfg)
			}
			plan, topErr := planLink(cfg, tt.args, tt.opts)
			if topErr == nil {
				t.Fatalf("expected top-level error, got plan %+v", plan)
			}
			if topErr.Code != tt.wantCode {
				t.Errorf("code = %q, want %q (reason: %s)", topErr.Code, tt.wantCode, topErr.Reason)
			}
			if topErr.Reason == "" {
				t.Error("empty reason")
			}
		})
	}
}

func TestPlanLink_ExclusiveTags(t *testing.T) {
	tests := []struct {
		name      string
		exclusive []string
		tags      []string
		want      []string
	}{
		{
			name: "without link_exclusive_tags linked in every branch",
			tags: []string{"archived", "programming", "golang"},
			want: []string{"Archived/p20260101a", "Programming/golang/p20260101a"},
		},
		{
			name:      "exclusive folder takes the project",
			exclusive: []string{"archived"},
			tags:      []string{"archived", "programming", "golang"},
			want:      []string{"Archived/p20260101a"},
		},
		{
			name:      "project without the exclusive tag is unaffected",
			exclusive: []string{"archived"},
			tags:      []string{"programming", "golang"},
			want:      []string{"Programming/golang/p20260101a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newLinkTestCfg(t)
			cfg.LinkExclusiveTags = tt.exclusive
			mustMkLinkFolders(t, cfg, "Archived", "Programming/golang")
			mustMkTaggedProject(t, cfg, "p20260101a", tt.tags...)

			plan, topErr := planLink(cfg, nil, linkOptions{})
			if topErr != nil {
				t.Fatalf("planLink: %+v", topErr)
			}
			if topErr := applyLinkPlan(plan); topErr != nil {
				t.Fatalf("applyLinkPlan: %+v", topErr)
			}
			if got := linkTreeEntries(t, cfg); !sliceEqual(got, tt.want) {
				t.Errorf("links = %v, want %v", got, tt.want)
			}
		})
	}
}

// newLinkJSONFixture builds a tree that yields one action of each kind
// except replace:
//
//	p20260101a {programming, golang, work, cli}
//	  Programming/golang/  -> created
//	  Work/cli/            -> conflict (regular file in the way)
//	  Old/p20260101a       -> removed (stale)
//	p20260102b {old}
//	  Old/p20260102b       -> unchanged
//	p20260103c {music}     -> unplaced
func newLinkJSONFixture(t *testing.T) config.Config {
	t.Helper()
	cfg := newLinkTestCfg(t)
	mustMkLinkFolders(t, cfg, "Programming/golang", "Work/cli", "Old")
	mustMkTaggedProject(t, cfg, "p20260101a", "programming", "golang", "work", "cli")
	mustMkTaggedProject(t, cfg, "p20260102b", "old")
	mustMkTaggedProject(t, cfg, "p20260103c", "music")
	mustSymlinkProject(t, cfg, "Old/p20260101a", "p20260101a")
	mustSymlinkProject(t, cfg, "Old/p20260102b", "p20260102b")
	blocker := filepath.Join(cfg.LinksFolder, "Work", "cli", "p20260101a")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	return cfg
}

func TestLinkJSON_Shape(t *testing.T) {
	const (
		linksA = `{"path":"Old/p20260101a","action":"removed"},` +
			`{"path":"Programming/golang/p20260101a","action":"created"},` +
			`{"path":"Work/cli/p20260101a","action":"conflict","detail":"blocked by regular file"}`
		resultA  = `{"id":"p20260101a","placed":true,"links":[` + linksA + `]}`
		summary  = `"summary":{"created":1,"removed":1,"replaced":0,"conflicts":1,"unchanged":1}`
		unknownE = `{"id":"p20251231z","code":"unknown_id","reason":"project \"p20251231z\" not found"}`
	)

	tests := []struct {
		name string
		args []string
		opts linkOptions
		want string
	}{
		{
			name: "all projects, changes only",
			want: `{"error":null,"results":[` + resultA + `],"errors":[],` + summary + `}`,
		},
		{
			name: "dry run sets dry_run and keeps the action words",
			opts: linkOptions{dryRun: true},
			want: `{"error":null,"dry_run":true,"results":[` + resultA + `],"errors":[],` + summary + `}`,
		},
		{
			name: "verbose lists unchanged links",
			opts: linkOptions{dryRun: true, verbose: true},
			want: `{"error":null,"dry_run":true,"results":[` + resultA +
				`,{"id":"p20260102b","placed":true,"links":[{"path":"Old/p20260102b","action":"unchanged"}]}` +
				`],"errors":[],` + summary + `}`,
		},
		{
			name: "warn-unplaced adds unplaced projects",
			opts: linkOptions{dryRun: true, warnUnplaced: true},
			want: `{"error":null,"dry_run":true,"results":[` + resultA +
				`,{"id":"p20260103c","placed":false,"links":[]}` +
				`],"errors":[],` + summary + `}`,
		},
		{
			name: "requested IDs always get a result, sorted by ID",
			args: []string{"p20260103c", "p20260102b"},
			opts: linkOptions{dryRun: true},
			want: `{"error":null,"dry_run":true,"results":[` +
				`{"id":"p20260102b","placed":true,"links":[]},` +
				`{"id":"p20260103c","placed":false,"links":[]}` +
				`],"errors":[],"summary":{"created":0,"removed":0,"replaced":0,"conflicts":0,"unchanged":1}}`,
		},
		{
			name: "per-ID errors next to results",
			args: []string{"p20251231z", "p20260101a"},
			opts: linkOptions{dryRun: true},
			want: `{"error":null,"dry_run":true,"results":[` + resultA + `],"errors":[` + unknownE + `],` +
				`"summary":{"created":1,"removed":1,"replaced":0,"conflicts":1,"unchanged":0}}`,
		},
		{
			name: "only failing IDs",
			args: []string{"p20251231z"},
			want: `{"error":null,"results":[],"errors":[` + unknownE + `],` +
				`"summary":{"created":0,"removed":0,"replaced":0,"conflicts":0,"unchanged":0}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newLinkJSONFixture(t)
			if got := linkJSON(t, cfg, tt.args, tt.opts); got != tt.want {
				t.Errorf("JSON mismatch\n got: %s\nwant: %s", got, tt.want)
			}
		})
	}
}

func TestLinkJSON_DryRunTouchesNothing(t *testing.T) {
	cfg := newLinkJSONFixture(t)
	before := linkTreeEntries(t, cfg)

	dry := linkJSON(t, cfg, nil, linkOptions{dryRun: true})
	if got := linkTreeEntries(t, cfg); !sliceEqual(got, before) {
		t.Fatalf("dry run changed links: %v, want %v", got, before)
	}

	// A real run reports the same actions and then applies them.
	real := linkJSON(t, cfg, nil, linkOptions{})
	if want := strings.Replace(dry, `"dry_run":true,`, "", 1); real != want {
		t.Errorf("real run JSON\n got: %s\nwant: %s", real, want)
	}
	want := []string{"Old/p20260102b", "Programming/golang/p20260101a", "Work/cli/p20260101a"}
	if got := linkTreeEntries(t, cfg); !sliceEqual(got, want) {
		t.Errorf("links after run = %v, want %v", got, want)
	}

	// Idempotent: a second run only has the conflict left.
	again := linkJSON(t, cfg, nil, linkOptions{})
	wantAgain := `{"error":null,"results":[{"id":"p20260101a","placed":true,"links":[` +
		`{"path":"Work/cli/p20260101a","action":"conflict","detail":"blocked by regular file"}]}],"errors":[],` +
		`"summary":{"created":0,"removed":0,"replaced":0,"conflicts":1,"unchanged":2}}`
	if again != wantAgain {
		t.Errorf("second run JSON\n got: %s\nwant: %s", again, wantAgain)
	}
}

func TestLinkJSON_ReplaceAndStaleForeignProject(t *testing.T) {
	cfg := newLinkTestCfg(t)
	cfg.LinkTitleFormat = "{{.ID}} new"
	mustMkLinkFolders(t, cfg, "Work")
	mustMkTaggedProject(t, cfg, "p20260101a", "work")
	// Link under its old name: replaced, reported under the new path.
	mustSymlinkProject(t, cfg, "Work/p20260101a", "p20260101a")
	// Stale link of a project that is not part of the run at all.
	mustSymlinkProject(t, cfg, "Work/gone", "p20250505e")

	got := linkJSON(t, cfg, nil, linkOptions{dryRun: true})
	want := `{"error":null,"dry_run":true,"results":[` +
		`{"id":"p20250505e","placed":false,"links":[{"path":"Work/gone","action":"removed"}]},` +
		`{"id":"p20260101a","placed":true,"links":[{"path":"Work/p20260101a new","action":"replaced","detail":"renamed"}]}` +
		`],"errors":[],"summary":{"created":0,"removed":1,"replaced":1,"conflicts":0,"unchanged":0}}`
	if got != want {
		t.Errorf("JSON mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestLinkEnvelope_TopError(t *testing.T) {
	var buf bytes.Buffer
	err := writeLinkEnvelope(&buf, linkEnvelope{
		Error: &TopError{Code: errInvalidLinkKind, Reason: "unknown link kind"},
	})
	if err != nil {
		t.Fatalf("writeLinkEnvelope: %v", err)
	}
	want := `{"error":{"code":"invalid_link_kind","reason":"unknown link kind"},"results":[],"errors":[],` +
		`"summary":{"created":0,"removed":0,"replaced":0,"conflicts":0,"unchanged":0}}`
	if got := compactJSON(t, buf.Bytes()); got != want {
		t.Errorf("envelope = %s, want %s", got, want)
	}
}

func TestLinkJSONL(t *testing.T) {
	cfg := newLinkJSONFixture(t)
	opts := linkOptions{dryRun: true}

	plan, topErr := planLink(cfg, []string{"p20260102b", "nope", "p20260101a"}, opts)
	if topErr != nil {
		t.Fatalf("planLink: %+v", topErr)
	}
	results, _ := buildLinkResults(plan, cfg.LinksFolder, opts)

	var buf bytes.Buffer
	if err := writeJSONLinesTo(&buf, results, plan.idErrors); err != nil {
		t.Fatalf("writeJSONLinesTo: %v", err)
	}

	lines := splitNonEmpty(buf.String())
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3: %q", len(lines), buf.String())
	}

	var first linkResult
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("unmarshal line 1: %v", err)
	}
	if first.ID != "p20260101a" || !first.Placed || len(first.Links) != 3 {
		t.Errorf("line 1 = %+v, want p20260101a placed with 3 links", first)
	}

	if want := `{"id":"p20260102b","placed":true,"links":[]}`; lines[1] != want {
		t.Errorf("line 2 = %s, want %s", lines[1], want)
	}

	wantErr := `{"id":"nope","error":{"code":"invalid_id_format","reason":"\"nope\" is not a valid project ID (expected aYYYYMMDDb format)"}}`
	if lines[2] != wantErr {
		t.Errorf("line 3 = %s, want %s", lines[2], wantErr)
	}

	for _, l := range lines {
		if strings.Contains(l, "summary") || strings.Contains(l, "dry_run") {
			t.Errorf("JSONL line carries envelope fields: %s", l)
		}
	}
}

func TestLinkCmd_Flags(t *testing.T) {
	for _, name := range []string{"dry-run", "verbose", "kind", "warn-unplaced", "all", "json", "jsonl"} {
		if linkCmd.Flags().Lookup(name) == nil {
			t.Errorf("flag --%s not registered", name)
		}
	}
	if err := linkCmd.Args(linkCmd, []string{"p20260101a", "p20260102b", "p20260103c"}); err != nil {
		t.Errorf("several IDs rejected: %v", err)
	}
	for _, line := range strings.Split(linkCmd.Long, "\n") {
		if len(line) > 78 {
			t.Errorf("help line longer than 78 columns: %q", line)
		}
	}
}

// Colliding titles get an ID suffix. A run limited to one of the colliding
// projects must keep that name: names are resolved over all placed projects,
// not just the requested ones.
func TestPlanLink_IDsKeepCollisionNames(t *testing.T) {
	cfg := newLinkTestCfg(t)
	mustMkLinkFolders(t, cfg, "Work")
	for _, id := range []string{"p20260101a", "p20260102b"} {
		mustMkTaggedProject(t, cfg, id, "work")
		readme := filepath.Join(cfg.ProjectsFolder, id, "README.md")
		if err := os.WriteFile(readme, []byte("# Foo\n"), 0o644); err != nil {
			t.Fatalf("write README: %v", err)
		}
	}

	run := func(args ...string) {
		t.Helper()
		plan, topErr := planLink(cfg, args, linkOptions{})
		if topErr != nil {
			t.Fatalf("planLink %v: %+v", args, topErr)
		}
		if topErr := applyLinkPlan(plan); topErr != nil {
			t.Fatalf("applyLinkPlan %v: %+v", args, topErr)
		}
	}

	want := []string{"Work/Foo (p20260101a)", "Work/Foo (p20260102b)"}
	for _, args := range [][]string{nil, {"p20260101a"}, {"p20260102b"}, nil} {
		run(args...)
		if got := linkTreeEntries(t, cfg); !sliceEqual(got, want) {
			t.Fatalf("after prj link %v: links = %v, want %v", args, got, want)
		}
	}
}
