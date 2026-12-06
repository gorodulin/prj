package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/project"
	"github.com/gorodulin/prj/internal/text"
)

var listCmd = &cobra.Command{
	Use:   "list [<query-term>...]",
	Short: "List local projects",
	Long: `List local projects, optionally filtered by query terms.

Query terms are matched as case-insensitive substrings against project ID,
title, and tags; a project is shown if any term matches (OR logic). Use "--"
before terms that start with a dash (e.g. prj list -- -foo).

Projects tagged with any tag in the list_hide_tags config are hidden; --no-hide
or --all shows them, and --tags lifts hiding for the tags it names (e.g.
--tags archived shows archived projects).

Use --last <N> to keep only the N most recent projects that are left after
hiding and filtering (e.g. prj list --tags wip --last 3). Recency is the
creation order encoded in project IDs, and the output stays oldest first.
"prj last <N>" is a shorthand for "prj list --last <N>".`,
	Args: cobra.ArbitraryArgs,
	RunE: runList,
}

func init() {
	rootCmd.AddCommand(listCmd)
	addScopeFlags(listCmd)
	listCmd.Flags().StringP("query", "q", "", "additional query term (same matching as positional terms)")
	listCmd.Flags().String("tags", "", "filter by tags (comma-separated, AND logic)")
	addLastFlag(listCmd)
	addOutputFormatFlags(listCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	last, err := resolveLastFlag(cmd)
	if err != nil {
		return err
	}

	terms := append([]string{}, args...)
	if query, _ := cmd.Flags().GetString("query"); query != "" {
		terms = append(terms, query)
	}
	tagsRaw, _ := cmd.Flags().GetString("tags")

	return runProjectList(cmd, listRequest{
		defaultPresence: presenceLocal,
		terms:           terms,
		tags:            text.ParseTags(tagsRaw),
		last:            last,
		noMatchMessage:  "No projects match the given filter.",
	})
}

// listRequest describes one run of the project-list pipeline shared by
// list, find and last.
type listRequest struct {
	defaultPresence presence // applies when no --local/--missing/--all is given
	terms           []string // query terms (OR); empty matches everything
	tags            []string // required tags (AND); also lift hiding for the tags named
	last            int      // keep only the N most recent matches; 0 keeps all
	noMatchMessage  string   // printed when terms or tags were given and nothing matched
}

// addLastFlag registers --last on a project-list command; resolveLastFlag
// reads it.
func addLastFlag(cmd *cobra.Command) {
	cmd.Flags().Int("last", 0, "show only the N most recent matching projects")
}

// resolveLastFlag returns the --last value, or 0 when the flag is absent.
// An explicit value must be positive.
func resolveLastFlag(cmd *cobra.Command) (int, error) {
	if !cmd.Flags().Changed("last") {
		return 0, nil
	}
	n, _ := cmd.Flags().GetInt("last")
	if n <= 0 {
		return 0, fmt.Errorf("--last must be a positive integer, got %d", n)
	}
	return n, nil
}

// runProjectList runs the pipeline behind list, find and last: collect IDs,
// select by presence, hide by list_hide_tags, filter, optionally keep the
// last N, and print.
func runProjectList(cmd *cobra.Command, req listRequest) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	printConfigWarnings(cfg)

	scope := resolveScope(cmd, req.defaultPresence)
	formatStr := resolveOutputFormat(cmd, cfg)

	if err := requireConfig(cfg, "projects_folder"); err != nil {
		return err
	}

	ids, err := collectIDs(cfg)
	if err != nil {
		return err
	}

	resolve := func(id string) project.Project { return resolveProject(id, cfg, ids.localSet[id]) }
	projects, hiddenCount := selectProjects(ids.byPresence(scope.presence), resolve, scope.activeHideTags(cfg.ListHideTags), req)

	if len(projects) == 0 && (formatStr == "json" || formatStr == "jsonl") {
		// Machine-readable output stays parseable: an empty list, no prose.
		if err := writeProjectList([]project.Project{}, formatStr, cfg); err != nil {
			return err
		}
		printHiddenHint(os.Stderr, hiddenCount)
		return nil
	}
	if len(projects) == 0 {
		if len(req.terms) > 0 || len(req.tags) > 0 {
			fmt.Println(req.noMatchMessage)
			printHiddenHint(os.Stderr, hiddenCount)
		} else {
			printNoProjects(ids, scope, hiddenCount)
		}
		return nil
	}

	if err := writeProjectList(projects, formatStr, cfg); err != nil {
		return err
	}
	printHiddenHint(os.Stderr, hiddenCount)
	return nil
}

// selectProjects resolves candidate IDs (creation order) and returns the
// projects that are neither hidden by hideTags nor rejected by the request's
// terms and tags, oldest first, plus how many hidden projects were dropped.
// Hiding comes before filtering, and tags named in the request lift hiding
// for themselves. With req.last set, only the newest req.last survivors are
// returned and candidates are resolved newest first only until those are
// found, so the hidden count covers just the projects walked.
func selectProjects(candidates []string, resolve func(id string) project.Project, hideTags []string, req listRequest) ([]project.Project, int) {
	matches := projectMatcher(req.terms, req.tags)
	if req.last > 0 {
		return lastNMatching(candidates, req.last, resolve, func(p project.Project) (bool, bool) {
			if isHiddenByTags(p, hideTags, req.tags) {
				return false, true
			}
			return matches(p), false
		})
	}

	projects := make([]project.Project, 0, len(candidates))
	for _, id := range candidates {
		projects = append(projects, resolve(id))
	}
	projects, hiddenCount := partitionHidden(projects, hideTags, req.tags)
	return filterProjects(projects, req.terms, req.tags), hiddenCount
}

// printNoProjects explains an empty, unfiltered project list.
func printNoProjects(ids idSets, scope listScope, hiddenCount int) {
	switch {
	case hiddenCount > 0:
		fmt.Printf("No visible projects. %d hidden by list_hide_tags; use --no-hide.\n", hiddenCount)
	case scope.presence == presenceMissing:
		fmt.Println("No metadata-only projects found. All projects are available locally.")
	case scope.presence == presenceLocal && len(ids.all) > 0:
		fmt.Println("No local projects found. Use --all to include metadata-only projects.")
	default:
		fmt.Println("No projects found.")
	}
}
