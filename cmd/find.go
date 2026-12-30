package cmd

import (
	"github.com/spf13/cobra"
)

var findCmd = &cobra.Command{
	Use:   "find <word>... [--tags <tags>]",
	Short: "Search all projects by words, except hidden ones",
	Long: `Search every known project by words: "prj list" plus a query.

A word matches if it appears anywhere in a project's ID, title or tags,
whatever the letter case. Quote several words to match them as one phrase.

  prj find moto                    one word
  prj find python gps              both words (more words narrow)
  prj find "gps tracker"           the exact phrase
  prj find moto OR bike            either word
  prj find python gps OR php glonass
                                   python and gps, or php and glonass

OR separates whole searches, and "and" may be written between words but
changes nothing; both work in any letter case. The word "or" or "and" itself
can only be searched as part of a longer quoted phrase ("trick or treat").
There are no parentheses.
Use "--" before a word that starts with a dash (prj find -- -foo).

At least one word or --tags is required.

` + listFlagsHelp,
	Args: cobra.ArbitraryArgs,
	RunE: runFind,
}

func init() {
	rootCmd.AddCommand(findCmd)
	addScopeFlags(findCmd)
	addFilterFlags(findCmd)
	addLastFlag(findCmd)
	addOutputFormatFlags(findCmd)
}

func runFind(cmd *cobra.Command, args []string) error {
	fail := listFailer(cmd)

	req, err := filterRequest(cmd)
	if err != nil {
		return fail(errInvalidArgument, err.Error())
	}
	req.query, err = parseQuery(args)
	if err != nil {
		return fail(errInvalidQuery, err.Error())
	}
	if req.query.isEmpty() && len(req.tags) == 0 {
		return fail(errInvalidQuery, "requires at least one search word or --tags")
	}
	return runProjectList(cmd, req)
}
