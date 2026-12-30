package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/format"
	"github.com/gorodulin/prj/internal/project"
	"github.com/gorodulin/prj/internal/text"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all projects, except hidden ones",
	Long: `List every known project: those with a folder on this machine and those
known only from metadata. To search by words, use "prj find".

` + listFlagsHelp + `

"prj last <N>" is a shorthand for "prj list --last <N>".`,
	Args: cobra.ArbitraryArgs,
	RunE: runList,
}

// The long help of list, find and last is assembled from these parts.
const (
	scopeFlagsHelp = `Use --local or --missing to keep only projects with or without a folder on
this machine. Projects tagged with any tag in the list_hide_tags config are
hidden; --no-hide shows them, --all shows everything, and --tags lifts
hiding for the tags it names (e.g. --tags archived).

Use --tags to keep projects carrying all the given tags and --exclude-tags
to drop projects carrying any of them; both compare whole tags.`

	lastFlagHelp = `Use --last <N> to keep only the N most recent of the projects left.
Recency is the creation order encoded in project IDs, and the output stays
oldest first.`

	jsonOutputHelp = `With --json the output is an object:

  results  the projects
  matched  how many projects matched, before the cut to the N most recent
  more     what one change to the command would add, such as
           {"change": "add --no-hide", "extra": 2}. Each entry counts a
           single change; the changes are "add --no-hide",
           "remove --local", "remove --missing" and "join terms with OR".
           An empty list does not prove that nothing else exists: tag
           filters are never suggested for removal.
  error    null, or {"code", "reason"} with exit status 1

--jsonl and templates print the projects only.`

	// listFlagsHelp describes the flags shared by list and find.
	listFlagsHelp = scopeFlagsHelp + "\n\n" + lastFlagHelp + "\n\n" + jsonOutputHelp
)

func init() {
	rootCmd.AddCommand(listCmd)
	addScopeFlags(listCmd)
	addFilterFlags(listCmd)
	addLastFlag(listCmd)
	addOutputFormatFlags(listCmd)

	// -q/--query filtered the list before "prj find" took over searching.
	// It stays registered, hidden, so that it fails with a pointer to find.
	listCmd.Flags().StringP("query", "q", "", "removed: use prj find")
	_ = listCmd.Flags().MarkHidden("query")
}

func runList(cmd *cobra.Command, args []string) error {
	fail := listFailer(cmd)

	words := append([]string{}, args...)
	if q, _ := cmd.Flags().GetString("query"); cmd.Flags().Changed("query") {
		words = append(words, q)
	}
	if len(words) > 0 {
		example := strings.TrimSpace(strings.Join(words, " "))
		if example == "" {
			example = "<word>"
		}
		return fail(errInvalidQuery, fmt.Sprintf(
			`prj list takes no search words; use "prj find %s"`, example))
	}

	req, err := filterRequest(cmd)
	if err != nil {
		return fail(errInvalidArgument, err.Error())
	}
	return runProjectList(cmd, req)
}

// listRequest describes one run of the project-list pipeline shared by
// list, find and last.
type listRequest struct {
	query       query    // search words; the zero query matches everything
	tags        []string // required tags (all); also lift hiding for the tags named
	excludeTags []string // forbidden tags (any)
	last        int      // keep only the N most recent matches; 0 keeps all
}

// isFiltered reports whether the request narrows the list by words or tags.
func (r listRequest) isFiltered() bool {
	return !r.query.isEmpty() || len(r.tags) > 0 || len(r.excludeTags) > 0
}

// addFilterFlags registers --tags and --exclude-tags on a project-list
// command; filterRequest reads them.
func addFilterFlags(cmd *cobra.Command) {
	cmd.Flags().String("tags", "", "keep projects that have all of these tags (comma-separated)")
	cmd.Flags().String("exclude-tags", "", "drop projects that have any of these tags (comma-separated)")
}

// addLastFlag registers --last on a project-list command; filterRequest
// reads it.
func addLastFlag(cmd *cobra.Command) {
	cmd.Flags().Int("last", 0, "show only the N most recent matching projects")
}

// filterRequest returns the request described by the --tags, --exclude-tags
// and --last flags, where registered. An explicit --last must be positive,
// and an explicit tag flag must name a tag.
func filterRequest(cmd *cobra.Command) (listRequest, error) {
	var req listRequest
	tagsRaw, _ := cmd.Flags().GetString("tags")
	excludeRaw, _ := cmd.Flags().GetString("exclude-tags")
	req.tags = text.ParseTags(tagsRaw)
	req.excludeTags = text.ParseTags(excludeRaw)
	// A flag that was given but names no tag is a mistake (an empty shell
	// variable, say), not a request for the unfiltered list.
	if cmd.Flags().Changed("tags") && len(req.tags) == 0 {
		return listRequest{}, fmt.Errorf("--tags needs at least one tag")
	}
	if cmd.Flags().Changed("exclude-tags") && len(req.excludeTags) == 0 {
		return listRequest{}, fmt.Errorf("--exclude-tags needs at least one tag")
	}

	if cmd.Flags().Changed("last") {
		n, _ := cmd.Flags().GetInt("last")
		if n <= 0 {
			return listRequest{}, fmt.Errorf("--last must be a positive integer, got %d", n)
		}
		req.last = n
	}
	return req, nil
}

// The fixed "change" strings of a "more" entry. They are part of the JSON
// interface: scripts match on them.
const (
	changeNoHide        = "add --no-hide"
	changeRemoveLocal   = "remove --local"
	changeRemoveMissing = "remove --missing"
	changeJoinOR        = "join terms with OR"
)

// moreEntry says how many further projects one change to the command would
// add to the matches.
type moreEntry struct {
	Change string `json:"change"`
	Extra  int    `json:"extra"`
}

// listEnvelope is the --json output of list, find and last.
type listEnvelope struct {
	Error   *TopError       `json:"error"`
	Matched int             `json:"matched"` // matches before --last
	Results []format.Record `json:"results"`
	More    []moreEntry     `json:"more"`
}

// selection is the outcome of one list request.
type selection struct {
	results []project.Project // the matches, cut to the newest req.last, oldest first
	matched int               // matches before the cut
	more    []moreEntry       // what single changes would add; counted before the cut
}

// runProjectList runs the pipeline behind list, find and last: collect IDs,
// resolve every project, select, and print.
func runProjectList(cmd *cobra.Command, req listRequest) error {
	fail := listFailer(cmd)

	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fail(errConfigLoadFailed, fmt.Errorf("load config: %w", err).Error())
	}

	printConfigWarnings(cfg)

	scope := resolveScope(cmd)
	formatStr := resolveOutputFormat(cmd, cfg)
	// From here on a failure is reported in the format the config asks
	// for, not only the one the flags name.
	fail = failerFor(formatStr)

	if err := requireConfig(cfg, "projects_folder"); err != nil {
		return fail(errConfigLoadFailed, err.Error())
	}

	ids, err := collectIDs(cfg)
	if err != nil {
		return fail(errScanFailed, err.Error())
	}

	// Every project is resolved, whatever the scope and --last, so that
	// "matched" and "more" count what the request leaves out.
	all := resolveProjects(ids.all, cfg, ids.localSet)
	sel := selectProjects(all, scope, scope.activeHideTags(cfg.ListHideTags), req)

	if formatStr == "json" {
		return format.WriteJSON(os.Stdout, listEnvelope{
			Matched: sel.matched,
			Results: format.Records(sel.results),
			More:    sel.more,
		})
	}

	if len(sel.results) == 0 {
		// Rendering no projects prints nothing, but still rejects a bad
		// format or template.
		if err := writeProjectList(nil, formatStr, cfg); err != nil {
			return err
		}
		// Nothing goes to stdout, so piped output stays clean. The reasons
		// are printed whatever stderr is: they explain the empty result.
		fmt.Fprintln(os.Stderr, emptyMessage(scope, req))
		printHints(os.Stderr, sel.more)
		return nil
	}

	if err := writeProjectList(sel.results, formatStr, cfg); err != nil {
		return err
	}
	if format.IsTTY(os.Stderr) {
		printHints(os.Stderr, sel.more)
	}
	return nil
}

// selectProjects applies a request to every known project (creation order).
// A project matches when it is in the scope's presence, not hidden, carries
// the required tags and none of the excluded ones, and matches the query.
// Each "more" entry counts the projects that fail exactly one of those
// tests: presence, hiding, or the "and" between words. Tags named in the
// request lift hiding for themselves, and are never relaxed.
func selectProjects(all []project.Project, scope listScope, hideTags []string, req listRequest) selection {
	joins := req.query.joinsWords()
	widened := req.query.anyWord()

	matches := make([]project.Project, 0, len(all))
	var hidden, elsewhere, anyWord int
	for _, p := range all {
		if !matchesTags(p, req.tags) || hasAnyTag(p, req.excludeTags) {
			continue
		}
		inPresence := scope.presence.includes(p)
		isHidden := isHiddenByTags(p, hideTags, req.tags)
		hasWords := req.query.matches(p)
		switch {
		case inPresence && !isHidden && hasWords:
			matches = append(matches, p)
		case inPresence && isHidden && hasWords:
			hidden++
		case !inPresence && !isHidden && hasWords:
			elsewhere++
		case inPresence && !isHidden && joins && widened.matches(p):
			anyWord++
		}
	}

	sel := selection{results: matches, matched: len(matches), more: []moreEntry{}}
	if req.last > 0 && len(matches) > req.last {
		sel.results = matches[len(matches)-req.last:]
	}
	add := func(change string, extra int) {
		if extra > 0 {
			sel.more = append(sel.more, moreEntry{Change: change, Extra: extra})
		}
	}
	add(changeNoHide, hidden)
	switch scope.presence {
	case presenceLocal:
		add(changeRemoveLocal, elsewhere)
	case presenceMissing:
		add(changeRemoveMissing, elsewhere)
	}
	add(changeJoinOR, anyWord)
	return sel
}

// emptyMessage explains an empty result in one line.
func emptyMessage(scope listScope, req listRequest) string {
	switch {
	case req.isFiltered():
		return "No projects match."
	case scope.presence == presenceLocal:
		return "No local projects found."
	case scope.presence == presenceMissing:
		return "No metadata-only projects found."
	default:
		return "No projects found."
	}
}

// printHints writes one line per "more" entry, telling the user what the
// command left out and how to see it.
func printHints(w io.Writer, more []moreEntry) {
	for _, m := range more {
		switch m.Change {
		case changeNoHide:
			fmt.Fprintf(w, "%d project(s) hidden by list_hide_tags; use --no-hide to show them\n", m.Extra)
		case changeRemoveLocal:
			fmt.Fprintf(w, "%d more not on this machine; remove --local to show them\n", m.Extra)
		case changeRemoveMissing:
			fmt.Fprintf(w, "%d more on this machine; remove --missing to show them\n", m.Extra)
		case changeJoinOR:
			fmt.Fprintf(w, "%d more match only some of the words; write OR between words to show them\n", m.Extra)
		}
	}
}

// listFailer returns the function a project-list command reports a failed
// run with, for the output format named by the flags. The config, which can
// also name a format (list_format), may be what failed to load;
// runProjectList switches to failerFor once it has it.
func listFailer(cmd *cobra.Command) func(code, reason string) error {
	mode, _ := cmd.Flags().GetString("format")
	if jsonOut, _ := cmd.Flags().GetBool("json"); jsonOut {
		mode = "json"
	}
	if jsonlOut, _ := cmd.Flags().GetBool("jsonl"); jsonlOut {
		mode = "jsonl"
	}
	return failerFor(mode)
}

// failerFor returns the function that reports a failed run in the given
// output format: under "json" it prints the envelope with the error set and
// exits 1, under "jsonl" a single error line; otherwise it returns a Go
// error for cobra to print.
func failerFor(mode string) func(code, reason string) error {
	return func(code, reason string) error {
		switch mode {
		case "json":
			_ = writeListError(os.Stdout, code, reason)
			os.Exit(1)
		case "jsonl":
			_ = writeJSONLines[format.Record](nil, []IDError{{Code: code, Reason: reason}})
			os.Exit(1)
		}
		return fmt.Errorf("%s", reason)
	}
}

// writeListError writes the --json envelope of a failed run.
func writeListError(w io.Writer, code, reason string) error {
	return format.WriteJSON(w, listEnvelope{
		Error:   &TopError{Code: code, Reason: reason},
		Results: []format.Record{},
		More:    []moreEntry{},
	})
}
