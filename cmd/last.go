package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/project"
)

var lastCmd = &cobra.Command{
	Use:   "last [<N>]",
	Short: "List the N most recent projects",
	Long: `List the N most recent projects (default 1), oldest first.

This is a shorthand for "prj list --last <N>": same scope and output flags,
same results. To combine recency with query terms or --tags, use
"prj list --last <N>" or "prj find --last <N>".

Recency is the creation order encoded in project IDs, so "prj last 5" shows
the same projects as "prj list | tail -n 5" in any output format. Only local
projects are considered unless --missing or --all is given.

Projects tagged with any tag in the list_hide_tags config are skipped, so the N
most recent visible projects are shown; --no-hide or --all includes them.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runLast,
}

func init() {
	rootCmd.AddCommand(lastCmd)
	addScopeFlags(lastCmd)
	addOutputFormatFlags(lastCmd)
}

func runLast(cmd *cobra.Command, args []string) error {
	n, err := parseLastCount(args)
	if err != nil {
		return err
	}
	return runProjectList(cmd, listRequest{defaultPresence: presenceLocal, last: n})
}

// parseLastCount returns the N argument of "prj last", defaulting to 1.
func parseLastCount(args []string) (int, error) {
	if len(args) == 0 {
		return 1, nil
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("N must be a positive integer, got %q", args[0])
	}
	return n, nil
}

// lastNMatching walks ids newest to oldest, resolving one at a time, until
// n projects accepted by check are collected. check reports whether to keep
// the project and, when it does not, whether that is because the project is
// hidden. It returns the kept projects oldest first, plus how many hidden
// projects were skipped along the way. Projects older than the n-th kept one
// are not resolved or counted.
func lastNMatching(ids []string, n int, resolve func(id string) project.Project, check func(p project.Project) (keep, hidden bool)) ([]project.Project, int) {
	var newestFirst []project.Project
	hiddenCount := 0
	for i := len(ids) - 1; i >= 0 && len(newestFirst) < n; i-- {
		p := resolve(ids[i])
		keep, hidden := check(p)
		if hidden {
			hiddenCount++
		}
		if keep && !hidden {
			newestFirst = append(newestFirst, p)
		}
	}

	oldestFirst := make([]project.Project, len(newestFirst))
	for i, p := range newestFirst {
		oldestFirst[len(newestFirst)-1-i] = p
	}
	return oldestFirst, hiddenCount
}
