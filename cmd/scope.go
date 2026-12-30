package cmd

import (
	"slices"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/project"
)

// presence selects projects by whether they have a local project folder.
type presence int

const (
	presenceLocal   presence = iota // only projects with a local folder
	presenceMissing                 // only metadata-only projects
	presenceAll                     // both
)

// listScope is the resolved visibility choice for a project-list command
// (list, find, last): which projects it shows before word and tag filtering.
type listScope struct {
	presence   presence
	showHidden bool // true when --no-hide or --all lifts list_hide_tags filtering
}

// addScopeFlags registers --local, --missing, --all and --no-hide on a
// project-list command; resolveScope reads them.
func addScopeFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("local", false, "show only projects with a folder on this machine")
	cmd.Flags().Bool("missing", false, "show only metadata-only projects (no folder on this machine)")
	cmd.Flags().BoolP("all", "a", false, "show every project, hidden ones included (implies --no-hide)")
	cmd.Flags().Bool("no-hide", false, "show projects hidden by the list_hide_tags config")
	cmd.MarkFlagsMutuallyExclusive("local", "missing", "all")
}

// resolveScope returns the scope selected by the flags from addScopeFlags.
// With none of --local, --missing, --all given, projects are shown whether
// or not they have a local folder. --all implies --no-hide; --local and
// --missing never affect hiding.
func resolveScope(cmd *cobra.Command) listScope {
	local, _ := cmd.Flags().GetBool("local")
	missing, _ := cmd.Flags().GetBool("missing")
	all, _ := cmd.Flags().GetBool("all")
	noHide, _ := cmd.Flags().GetBool("no-hide")

	scope := listScope{presence: presenceAll, showHidden: noHide || all}
	switch {
	case local:
		scope.presence = presenceLocal
	case missing:
		scope.presence = presenceMissing
	}
	return scope
}

// includes reports whether a project with or without a local folder
// belongs to this presence.
func (pr presence) includes(p project.Project) bool {
	switch pr {
	case presenceLocal:
		return p.Local
	case presenceMissing:
		return !p.Local
	default:
		return true
	}
}

// activeHideTags returns the hide tags that apply under this scope: none
// when hiding is lifted, otherwise the configured ones.
func (s listScope) activeHideTags(configured []string) []string {
	if s.showHidden {
		return nil
	}
	return configured
}

// isHiddenByTags reports whether the project carries a hide tag that the
// user did not ask for explicitly via --tags. Tags are compared exactly;
// both sides are already normalized.
func isHiddenByTags(p project.Project, hideTags, explicitTags []string) bool {
	for _, hideTag := range hideTags {
		if slices.Contains(p.Tags, hideTag) && !slices.Contains(explicitTags, hideTag) {
			return true
		}
	}
	return false
}
