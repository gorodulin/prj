package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/format"
	"github.com/gorodulin/prj/internal/linktree"
	"github.com/gorodulin/prj/internal/platform"
	"github.com/gorodulin/prj/internal/project"
	"github.com/gorodulin/prj/internal/text"
)

// Link-specific error codes. Shared codes live in cmd/bulkids.go.
const (
	errInvalidLinkKind   = "invalid_link_kind"
	errProjectScanFailed = "project_scan_failed"
	errLinksScanFailed   = "links_scan_failed"
	errApplyFailed       = "apply_failed"
)

// Action words used in the JSON output of `prj link`.
const (
	linkActionCreated   = "created"
	linkActionRemoved   = "removed"
	linkActionReplaced  = "replaced"
	linkActionConflict  = "conflict"
	linkActionUnchanged = "unchanged"
)

// linkEntry is one link of a project in the JSON output.
type linkEntry struct {
	Path   string `json:"path"` // relative to links_folder, slash-separated
	Action string `json:"action"`
	Detail string `json:"detail,omitempty"`
}

// linkResult groups the links of one project in the JSON output.
type linkResult struct {
	ID     string      `json:"id"`
	Placed bool        `json:"placed"`
	Links  []linkEntry `json:"links"`
}

// linkSummary counts actions over the whole run.
type linkSummary struct {
	Created   int `json:"created"`
	Removed   int `json:"removed"`
	Replaced  int `json:"replaced"`
	Conflicts int `json:"conflicts"`
	Unchanged int `json:"unchanged"`
}

// linkEnvelope is the `prj link --json` document: the shared bulk-IDs
// envelope (see Envelope in bulkids.go) plus a run summary.
type linkEnvelope struct {
	Error   *TopError    `json:"error"`
	DryRun  bool         `json:"dry_run,omitempty"`
	Results []linkResult `json:"results"`
	Errors  []IDError    `json:"errors"`
	Summary linkSummary  `json:"summary"`
}

var linkCmd = &cobra.Command{
	Use:   "link [<project-id>...]",
	Short: "Sync project links in the links folder",
	Long: `Sync the tree of links in links_folder with the projects' current tags.

You organise links_folder as a tree of ordinary folders; prj fills it with
links to project folders. Every folder name becomes one or more tags: the
name is split on " & ", lowercased, and spaces turn into underscores, so
"Photo & Video" stands for the tags photo and video, and "ACME Inc" for
acme_inc.

A project is linked in every branch that matches its tags. Starting at the
top, prj follows the folders that share at least one tag with the project
and puts the link in the deepest such folder of each branch. A folder is
only reached through matching parents: with folders Programming/golang and
Work/cli, a project tagged programming, golang, work and cli gets a link in
both, while one tagged only golang matches no branch.

If link_sink_name is set (e.g. "_misc"), a folder with that name catches the
rest: inside a matched folder it receives the projects that match none of
the sibling subfolders, and at the top of links_folder it receives the
projects that match no branch at all, including projects without tags.

Tags listed in link_exclusive_tags (e.g. "archived") make their folders
exclusive: when a project carries such a tag and one of its links would be
in or below a folder named after it, the project is linked only there and
nowhere else. Without such a folder in the tree, placement is unchanged.

With no project IDs all projects are synced; with IDs only those projects
are. "current" stands for the project containing the working directory and
must be the only ID. Missing links are created, links that no longer match
are removed. Only links created by prj (links pointing into projects_folder)
are ever touched; other files and folders are left alone and reported as
conflicts when they are in the way.

Use --dry-run to preview, and --json or --jsonl for machine-readable
output grouped by project.

` + idListHelp,
	Args: cobra.ArbitraryArgs,
	RunE: runLink,
}

func init() {
	rootCmd.AddCommand(linkCmd)
	linkCmd.Flags().Bool("dry-run", false, "show changes without applying")
	linkCmd.Flags().Bool("verbose", false, "include unchanged links in output")
	linkCmd.Flags().String("kind", "", "override link kind (symlink, finder-alias, junction)")
	linkCmd.Flags().Bool("warn-unplaced", false, "list projects with no placement")
	linkCmd.Flags().BoolP("all", "a", false, "include metadata-only projects (not present locally)")
	linkCmd.Flags().Bool("json", false, "output as JSON envelope")
	linkCmd.Flags().Bool("jsonl", false, "output as JSON Lines (one project per line)")
	linkCmd.MarkFlagsMutuallyExclusive("json", "jsonl")
}

// linkOptions carries the flags of one `prj link` invocation.
type linkOptions struct {
	dryRun       bool
	verbose      bool
	warnUnplaced bool
	showAll      bool
	kind         string // --kind override, empty = config / OS default
}

// linkPlan is the outcome of planLink: what a run would do, before
// anything is applied.
type linkPlan struct {
	actions  []linktree.Action
	linkKind string

	requested []string        // valid explicitly requested IDs, argument order
	placed    map[string]bool // projects with at least one desired placement
	unplaced  []string        // processed projects without any placement
	idErrors  []IDError       // per-ID failures among the requested IDs

	// noValidIDs is set when IDs were requested but none was usable.
	// Nothing was planned then (in particular: no fall back to "all").
	noValidIDs bool

	commentByID map[string][]byte
}

func runLink(cmd *cobra.Command, args []string) error {
	jsonOut, _ := cmd.Flags().GetBool("json")
	jsonlOut, _ := cmd.Flags().GetBool("jsonl")

	var opts linkOptions
	opts.dryRun, _ = cmd.Flags().GetBool("dry-run")
	opts.verbose, _ = cmd.Flags().GetBool("verbose")
	opts.warnUnplaced, _ = cmd.Flags().GetBool("warn-unplaced")
	opts.showAll, _ = cmd.Flags().GetBool("all")
	opts.kind = flagString(cmd, "kind")

	fail := func(e *TopError) error {
		return linkError(jsonOut, jsonlOut, opts.dryRun, e)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fail(&TopError{Code: errConfigLoadFailed, Reason: fmt.Errorf("load config: %w", err).Error()})
	}

	if err := requireConfig(cfg, "links_folder", "projects_folder"); err != nil {
		return fail(&TopError{Code: errConfigLoadFailed, Reason: err.Error()})
	}

	plan, topErr := planLink(cfg, args, opts)
	if topErr != nil {
		return fail(topErr)
	}

	if jsonOut || jsonlOut {
		if !opts.dryRun {
			if topErr := applyLinkPlan(plan); topErr != nil {
				return fail(topErr)
			}
		}
		results, summary := buildLinkResults(plan, cfg.LinksFolder, opts)
		if jsonOut {
			err = writeLinkEnvelope(os.Stdout, linkEnvelope{
				DryRun:  opts.dryRun,
				Results: results,
				Errors:  plan.idErrors,
				Summary: summary,
			})
		} else {
			err = writeJSONLines(results, plan.idErrors)
		}
		if err != nil {
			return err
		}
		exitOnPartialFailure(len(plan.idErrors))
		return nil
	}

	if !plan.noValidIDs {
		counts := printActions(plan.actions, cfg.LinksFolder, opts.verbose)

		if opts.warnUnplaced && len(plan.unplaced) > 0 {
			fmt.Fprintln(os.Stderr, "\nUnplaced projects:")
			for _, id := range plan.unplaced {
				fmt.Fprintf(os.Stderr, "  %s\n", id)
			}
		}

		if !opts.dryRun {
			if topErr := applyLinkPlan(plan); topErr != nil {
				return errors.New(topErr.Reason)
			}
		}

		printSummary(counts, opts.dryRun)
	}

	for _, e := range plan.idErrors {
		fmt.Fprintf(os.Stderr, "Error: %s: %s\n", e.ID, e.Reason)
	}
	exitOnPartialFailure(len(plan.idErrors))
	return nil
}

// placeOptions maps the link-related config onto placement options.
func placeOptions(cfg config.Config) linktree.PlaceOptions {
	return linktree.PlaceOptions{
		SinkName:      cfg.LinkSinkName,
		ExclusiveTags: cfg.LinkExclusiveTags,
	}
}

// planLink computes the reconcile actions for the given IDs (none = all
// projects) without touching the links folder. Failures of the invocation
// as a whole are returned as a *TopError; failures of single IDs are
// collected in the plan and do not stop the other IDs.
func planLink(cfg config.Config, args []string, opts linkOptions) (*linkPlan, *TopError) {
	linkKind := cfg.LinkKind
	if opts.kind != "" {
		linkKind = opts.kind
	}
	if linkKind == "" {
		linkKind = platform.DefaultLinkKind()
	}
	if !config.IsValidLinkKind(linkKind) {
		return nil, &TopError{
			Code:   errInvalidLinkKind,
			Reason: fmt.Sprintf("unknown link kind %q (use %s)", linkKind, config.JoinQuoted(config.ValidLinkKinds)),
		}
	}

	titleFormat := cfg.LinkTitleFormat
	if titleFormat == "" {
		titleFormat = config.DefaultLinkTitleFormat
	}

	// "current" is resolved only when it is the single requested ID.
	rawIDs := parseIDArgs(args)
	if len(rawIDs) == 1 && rawIDs[0] == "current" {
		id, err := expandProjectID(rawIDs[0], cfg)
		if err != nil {
			return nil, &TopError{Code: errUnknownID, Reason: err.Error()}
		}
		rawIDs[0] = id
	}

	// Collect all project IDs (project folders + metadata).
	ids, err := collectIDs(cfg)
	if err != nil {
		return nil, &TopError{Code: errProjectScanFailed, Reason: err.Error()}
	}

	plan := &linkPlan{linkKind: linkKind, placed: make(map[string]bool)}

	// Project filter: nil means all projects.
	var filter map[string]bool
	if len(rawIDs) > 0 {
		known := make(map[string]bool, len(ids.all))
		for _, id := range ids.all {
			known[id] = true
		}
		filter = make(map[string]bool, len(rawIDs))
		for _, id := range rawIDs {
			if idErr := checkLinkID(id, cfg, known); idErr != nil {
				plan.idErrors = append(plan.idErrors, *idErr)
				continue
			}
			if !filter[id] {
				filter[id] = true
				plan.requested = append(plan.requested, id)
			}
		}
		if len(filter) == 0 {
			plan.noValidIDs = true
			return plan, nil
		}
	}

	// 1. Build tree from links folder.
	tree, err := linktree.BuildTree(cfg.LinksFolder)
	if err != nil {
		return nil, &TopError{Code: errLinksScanFailed, Reason: fmt.Errorf("build link tree: %w", err).Error()}
	}

	// 2. Resolve projects and compute placements.
	type projectPlacement struct {
		entry   linktree.ProjectEntry
		folders []*linktree.Folder
	}

	var placements []projectPlacement
	// TODO(finder-comments): disabled until performance is resolved. See docs/finder-comments.md.
	setComments := false && cfg.LinkCommentFormat != ""
	if setComments {
		plan.commentByID = make(map[string][]byte)
	}

	placeOpts := placeOptions(cfg)
	// Placement covers every project, also in a run limited to some IDs:
	// link names depend on which other projects share a folder (colliding
	// titles get an ID suffix), so resolving names over the requested IDs
	// alone would rename their links and collide with their neighbours'.
	inRun := func(id string) bool { return filter == nil || filter[id] }
	for _, id := range ids.all {
		if !opts.showAll && !ids.localSet[id] {
			continue // skip metadata-only projects
		}

		p := resolveProject(id, cfg, ids.localSet[id])
		tags := text.NormalizeTags(p.Tags)

		folders := linktree.FindPlacements(tree, tags, placeOpts)
		if len(folders) == 0 {
			if inRun(id) {
				plan.unplaced = append(plan.unplaced, id)
			}
			continue
		}

		if inRun(id) {
			plan.placed[id] = true
		}
		placements = append(placements, projectPlacement{
			entry:   linktree.ProjectEntry{ID: p.ID, Title: p.Title},
			folders: folders,
		})

		if setComments && inRun(id) {
			plan.commentByID[p.ID] = platform.EncodeBplistString(formatFinderComment(tags))
		}
	}

	// 3. Resolve link names per folder (handle collisions).
	//    Build desired state: linkPath → DesiredLink.
	folderProjects := make(map[string][]linktree.ProjectEntry) // folderPath → projects
	folderTargets := make(map[string]map[string]string)        // folderPath → (projectID → projectFolderPath)

	for _, pp := range placements {
		target := filepath.Join(cfg.ProjectsFolder, pp.entry.ID)
		for _, f := range pp.folders {
			fp := f.FullPath(cfg.LinksFolder)
			folderProjects[fp] = append(folderProjects[fp], pp.entry)
			if folderTargets[fp] == nil {
				folderTargets[fp] = make(map[string]string)
			}
			folderTargets[fp][pp.entry.ID] = target
		}
	}

	desired := make(map[string]linktree.DesiredLink)
	for fp, entries := range folderProjects {
		names := linktree.ResolveNames(entries, titleFormat, format.FuncMap(false))
		for _, e := range entries {
			if !inRun(e.ID) {
				continue // named for collision purposes only
			}
			linkPath := filepath.Join(fp, names[e.ID])
			desired[linkPath] = linktree.DesiredLink{
				Target: folderTargets[fp][e.ID],
				ID:     e.ID,
			}
		}
	}

	// 4. Scan actual state.
	actual, err := linktree.ScanManagedLinks(cfg.LinksFolder, cfg.ProjectsFolder, cfg.ProjectIDType, cfg.ProjectIDPrefix, filter)
	if err != nil {
		return nil, &TopError{Code: errLinksScanFailed, Reason: fmt.Errorf("scan links: %w", err).Error()}
	}

	// 5. Reconcile.
	plan.actions = linktree.Reconcile(desired, actual, linkKind, cfg.ProjectsFolder)
	return plan, nil
}

// checkLinkID validates one explicitly requested ID: it must have a valid
// format and belong to a known project (project folder or metadata).
func checkLinkID(id string, cfg config.Config, known map[string]bool) *IDError {
	if id == "current" {
		return &IDError{
			ID:     id,
			Code:   errCurrentUnsupportedBulk,
			Reason: `the "current" virtual ID is not supported when linking multiple projects`,
		}
	}
	if cfg.ProjectIDType != "" && !project.IsValidID(id, cfg.ProjectIDType, cfg.ProjectIDPrefix) {
		return &IDError{
			ID:     id,
			Code:   errInvalidIDFormat,
			Reason: fmt.Sprintf("%q is not a valid project ID (expected %s format)", id, cfg.ProjectIDType),
		}
	}
	if !known[id] {
		return &IDError{
			ID:     id,
			Code:   errUnknownID,
			Reason: fmt.Sprintf("project %q not found", id),
		}
	}
	return nil
}

// applyLinkPlan executes the planned actions on the filesystem.
func applyLinkPlan(plan *linkPlan) *TopError {
	if err := linktree.Apply(plan.actions, plan.linkKind); err != nil {
		var spe *platform.SymlinkPrivilegeError
		if errors.As(err, &spe) {
			return &TopError{Code: errApplyFailed, Reason: formatPrivilegeError(spe).Error()}
		}
		return &TopError{Code: errApplyFailed, Reason: fmt.Errorf("apply link changes: %w", err).Error()}
	}

	if plan.commentByID != nil {
		updateLinkComments(plan.actions, plan.commentByID)
	}
	return nil
}

// buildLinkResults groups the planned actions per project for the JSON
// output. Results are sorted by project ID (creation order), links by
// path. Unchanged links are listed only with --verbose but always counted.
func buildLinkResults(plan *linkPlan, linksRoot string, opts linkOptions) ([]linkResult, linkSummary) {
	var summary linkSummary
	byID := make(map[string]*linkResult)
	ensure := func(id string) *linkResult {
		r, ok := byID[id]
		if !ok {
			r = &linkResult{ID: id, Placed: plan.placed[id], Links: []linkEntry{}}
			byID[id] = r
		}
		return r
	}

	for _, a := range plan.actions {
		entry := linkEntry{Path: relLinkPath(linksRoot, a.Path), Detail: a.Detail}
		switch a.Kind {
		case linktree.ActionCreate:
			entry.Action = linkActionCreated
			summary.Created++
		case linktree.ActionRemove:
			entry.Action = linkActionRemoved
			summary.Removed++
		case linktree.ActionReplace:
			entry.Action = linkActionReplaced
			if a.NewPath != "" {
				entry.Path = relLinkPath(linksRoot, a.NewPath)
			}
			summary.Replaced++
		case linktree.ActionConflict:
			entry.Action = linkActionConflict
			summary.Conflicts++
		case linktree.ActionSkip:
			entry.Action = linkActionUnchanged
			summary.Unchanged++
			if !opts.verbose {
				continue
			}
		default:
			continue
		}
		r := ensure(a.ID)
		r.Links = append(r.Links, entry)
	}

	for _, id := range plan.requested {
		ensure(id)
	}
	if opts.warnUnplaced {
		for _, id := range plan.unplaced {
			ensure(id)
		}
	}

	results := make([]linkResult, 0, len(byID))
	for _, r := range byID {
		// Stable: a remove and a create on the same path keep that order.
		slices.SortStableFunc(r.Links, func(x, y linkEntry) int {
			return strings.Compare(x.Path, y.Path)
		})
		results = append(results, *r)
	}
	slices.SortFunc(results, func(x, y linkResult) int {
		return project.CompareIDs(x.ID, y.ID)
	})
	return results, summary
}

// relLinkPath returns path relative to the links folder, slash-separated.
func relLinkPath(linksRoot, path string) string {
	rel, err := filepath.Rel(linksRoot, path)
	if err != nil || rel == "" {
		rel = path
	}
	return filepath.ToSlash(rel)
}

// writeLinkEnvelope writes env to w as a single JSON document.
func writeLinkEnvelope(w io.Writer, env linkEnvelope) error {
	if env.Results == nil {
		env.Results = []linkResult{}
	}
	if env.Errors == nil {
		env.Errors = []IDError{}
	}
	return json.NewEncoder(w).Encode(env)
}

// linkError reports an invocation failure. In human mode it returns a Go
// error for cobra to print. In JSON mode it emits an error envelope, in
// JSONL mode a single error line; both then exit 1.
func linkError(jsonOut, jsonlOut, dryRun bool, e *TopError) error {
	if jsonOut {
		_ = writeLinkEnvelope(os.Stdout, linkEnvelope{Error: e, DryRun: dryRun})
		os.Exit(1)
		return nil
	}
	if jsonlOut {
		_ = writeJSONLines[linkResult](nil, []IDError{{Code: e.Code, Reason: e.Reason}})
		os.Exit(1)
		return nil
	}
	return errors.New(e.Reason)
}

type actionCounts struct {
	created   int
	removed   int
	replaced  int
	conflicts int
	skipped   int
}

func printActions(actions []linktree.Action, linksRoot string, verbose bool) actionCounts {
	var c actionCounts
	for _, a := range actions {
		rel, _ := filepath.Rel(linksRoot, a.Path)
		if rel == "" {
			rel = a.Path
		}

		switch a.Kind {
		case linktree.ActionCreate:
			fmt.Printf("+ %s\t→ %s\n", rel, a.ID)
			c.created++
		case linktree.ActionRemove:
			fmt.Printf("- %s\t(%s)\n", rel, a.ID)
			c.removed++
		case linktree.ActionReplace:
			if a.NewPath != "" {
				newRel, _ := filepath.Rel(linksRoot, a.NewPath)
				if newRel == "" {
					newRel = a.NewPath
				}
				fmt.Printf("~ %s\t→ %s (%s)\n", newRel, a.ID, a.Detail)
			} else {
				fmt.Printf("~ %s\t→ %s (%s)\n", rel, a.ID, a.Detail)
			}
			c.replaced++
		case linktree.ActionConflict:
			fmt.Fprintf(os.Stderr, "! %s\t%s\n", rel, a.Detail)
			c.conflicts++
		case linktree.ActionSkip:
			if verbose {
				fmt.Printf("  %s\t→ %s\n", rel, a.ID)
			}
			c.skipped++
		}
	}
	return c
}

func formatFinderComment(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	parts := make([]string, len(tags))
	for i, t := range tags {
		parts[i] = "#" + t
	}
	return strings.Join(parts, " ")
}

func updateLinkComments(actions []linktree.Action, commentByID map[string][]byte) {
	var batch []platform.FinderComment

	for _, a := range actions {
		encoded := commentByID[a.ID]
		comment, _ := platform.DecodeBplistString(encoded)

		switch a.Kind {
		case linktree.ActionCreate, linktree.ActionReplace:
			commentPath := a.Path
			if a.NewPath != "" {
				commentPath = a.NewPath
			}
			batch = append(batch, platform.FinderComment{Path: commentPath, Comment: comment})
		case linktree.ActionSkip:
			changed, err := platform.FinderCommentChanged(a.Path, encoded)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Warning: read comment on %s: %v\n", a.Path, err)
				continue
			}
			if changed {
				batch = append(batch, platform.FinderComment{Path: a.Path, Comment: comment})
			}
		}
	}

	if len(batch) == 0 {
		return
	}
	if err := platform.SetFinderComments(batch); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
	}
}

// formatPrivilegeError renders a Windows ERROR_PRIVILEGE_NOT_HELD with
// guidance tailored to the situation. SymlinkPrivilegeError tells us
// whether we fell back from a junction (cross-volume case) or whether
// symlink was the user's explicit choice.
func formatPrivilegeError(e *platform.SymlinkPrivilegeError) error {
	if e.FellBackFromJunction {
		return fmt.Errorf(
			"cannot create symlink to %s at %s.\n"+
				"Junctions can't span volumes — links_folder is on %s while the project is on %s — "+
				"and symlinks need Developer Mode or admin privileges on Windows.\n"+
				"Options:\n"+
				"  (a) put links_folder on the same volume as your projects\n"+
				"  (b) enable Developer Mode (Settings → Privacy & security → For developers)\n"+
				"  (c) run from an admin shell",
			e.Target, e.LinkPath,
			filepath.VolumeName(e.LinkPath), filepath.VolumeName(e.Target),
		)
	}
	return fmt.Errorf(
		"cannot create symlink at %s.\n"+
			"Symlinks need Developer Mode or admin privileges on Windows.\n"+
			"Options:\n"+
			"  (a) switch to junctions: prj config set link_kind junction\n"+
			"  (b) enable Developer Mode (Settings → Privacy & security → For developers)\n"+
			"  (c) run from an admin shell",
		e.LinkPath,
	)
}

func printSummary(c actionCounts, dryRun bool) {
	prefix := ""
	if dryRun {
		prefix = "would: "
	}

	parts := []string{}
	if c.created > 0 {
		parts = append(parts, fmt.Sprintf("%d created", c.created))
	}
	if c.removed > 0 {
		parts = append(parts, fmt.Sprintf("%d removed", c.removed))
	}
	if c.replaced > 0 {
		parts = append(parts, fmt.Sprintf("%d replaced", c.replaced))
	}
	if c.conflicts > 0 {
		parts = append(parts, fmt.Sprintf("%d conflict(s)", c.conflicts))
	}

	if len(parts) == 0 {
		fmt.Printf("\n%sno changes\n", prefix)
		return
	}

	fmt.Printf("\n%s", prefix)
	for i, p := range parts {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Print(p)
	}
	fmt.Println()
}
