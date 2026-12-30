package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var lastCmd = &cobra.Command{
	Use:   "last [<N>]",
	Short: "List the N most recent projects",
	Long: `List the N most recent projects (default 1), oldest first.

This is a shorthand for "prj list --last <N>": the same results, and the
same flags apart from --last itself.
For the most recent projects matching some words, use
"prj find <word>... --last <N>".

Recency is the creation order encoded in project IDs. Projects without a
folder on this machine are included; use --local when you need a folder to
open.

` + scopeFlagsHelp + "\n\n" + jsonOutputHelp,
	Args: cobra.ArbitraryArgs,
	RunE: runLast,
}

func init() {
	rootCmd.AddCommand(lastCmd)
	addScopeFlags(lastCmd)
	addFilterFlags(lastCmd)
	addOutputFormatFlags(lastCmd)
}

func runLast(cmd *cobra.Command, args []string) error {
	fail := listFailer(cmd)

	if len(args) > 1 {
		return fail(errInvalidArgument, fmt.Sprintf("accepts at most 1 argument (N), got %d", len(args)))
	}
	n, err := parseLastCount(args)
	if err != nil {
		return fail(errInvalidArgument, err.Error())
	}
	req, err := filterRequest(cmd)
	if err != nil {
		return fail(errInvalidArgument, err.Error())
	}
	req.last = n
	return runProjectList(cmd, req)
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
