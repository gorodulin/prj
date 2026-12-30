package cmd

import (
	"os"
	"slices"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/format"
	"github.com/gorodulin/prj/internal/project"
)

// addOutputFormatFlags registers --format, --json and --jsonl on a
// project-list command; resolveOutputFormat reads them.
func addOutputFormatFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("format", "f", "", `output format: json, jsonl, or Go template (e.g. "{{.ID}}\t{{.Title}}")`)
	cmd.Flags().Bool("json", false, "shorthand for --format json")
	cmd.Flags().Bool("jsonl", false, "shorthand for --format jsonl")
	cmd.MarkFlagsMutuallyExclusive("format", "json", "jsonl")
}

// resolveOutputFormat returns the output format string for a project-list
// command. Priority: --json/--jsonl shorthands > explicit --format flag >
// list_format config > empty (format.DefaultFormat applies downstream).
func resolveOutputFormat(cmd *cobra.Command, cfg config.Config) string {
	formatStr, _ := cmd.Flags().GetString("format")
	if !cmd.Flags().Changed("format") && cfg.ListFormat != "" {
		formatStr = cfg.ListFormat
	}
	if jsonOut, _ := cmd.Flags().GetBool("json"); jsonOut {
		formatStr = "json"
	}
	if jsonlOut, _ := cmd.Flags().GetBool("jsonl"); jsonlOut {
		formatStr = "jsonl"
	}
	return formatStr
}

// writeProjectList renders projects to stdout in the given format.
func writeProjectList(projects []project.Project, formatStr string, cfg config.Config) error {
	opts := format.Options{
		Color: format.ResolveColor(os.Stdout, noColor, colorMode, cfg.Color),
	}
	return format.Format(os.Stdout, projects, formatStr, opts)
}

// matchesTags reports whether the project has every required tag (exact
// match). No required tags match every project.
func matchesTags(p project.Project, tags []string) bool {
	for _, required := range tags {
		if !slices.Contains(p.Tags, required) {
			return false
		}
	}
	return true
}

// hasAnyTag reports whether the project carries at least one of tags
// (exact match).
func hasAnyTag(p project.Project, tags []string) bool {
	for _, t := range tags {
		if slices.Contains(p.Tags, t) {
			return true
		}
	}
	return false
}
