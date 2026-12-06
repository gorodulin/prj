package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/text"
)

var findCmd = &cobra.Command{
	Use:   "find [<query-term>...] [--tags <tags>]",
	Short: "Search all projects (local and metadata-only), except hidden ones",
	Long: `Search all known projects — local and metadata-only — by query terms.

Query terms are matched as case-insensitive substrings against project ID,
title, and tags; a project is shown if any term matches (OR logic). Use "--"
before terms that start with a dash (e.g. prj find -- -foo).

At least one query term or --tags is required; with --tags alone, every
project carrying all the given tags is shown.

Use --local or --missing to search only projects with or without a local
folder. Projects tagged with any tag in the list_hide_tags config are hidden;
--no-hide or --all shows them, and --tags lifts hiding for the tags it
names. Query terms do not lift hiding.

Use --last <N> to keep only the N most recent matches (e.g. prj find zfs
--last 1). Recency is the creation order encoded in project IDs, and the
output stays oldest first.`,
	Args: requireQueryOrTags,
	RunE: runFind,
}

func init() {
	rootCmd.AddCommand(findCmd)
	addScopeFlags(findCmd)
	findCmd.Flags().String("tags", "", "filter by tags (comma-separated, AND logic)")
	addLastFlag(findCmd)
	addOutputFormatFlags(findCmd)
}

// requireQueryOrTags rejects a bare "prj find", which would list everything.
func requireQueryOrTags(cmd *cobra.Command, args []string) error {
	tagsRaw, _ := cmd.Flags().GetString("tags")
	if len(args) == 0 && len(text.ParseTags(tagsRaw)) == 0 {
		return fmt.Errorf("requires at least one query term or --tags")
	}
	return nil
}

func runFind(cmd *cobra.Command, args []string) error {
	last, err := resolveLastFlag(cmd)
	if err != nil {
		return err
	}

	tagsRaw, _ := cmd.Flags().GetString("tags")

	return runProjectList(cmd, listRequest{
		defaultPresence: presenceAll,
		terms:           args,
		tags:            text.ParseTags(tagsRaw),
		last:            last,
		noMatchMessage:  "No projects match the given query.",
	})
}
