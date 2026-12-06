package linktree

// PlaceOptions tunes FindPlacements.
type PlaceOptions struct {
	// SinkName is the name of sink folders. Empty disables sink behavior.
	SinkName string
	// ExclusiveTags are normalized tags whose folders claim a project for
	// themselves: when at least one placement target passes through a
	// folder carrying such a tag (and the project has that tag), all
	// targets that do not pass through one are dropped.
	ExclusiveTags []string
}

// placement is a target folder plus whether the path from the links root
// down to it (inclusive) crosses an exclusive folder.
type placement struct {
	folder    *Folder
	exclusive bool
}

// FindPlacements returns target folders where a project's link should be placed.
func FindPlacements(root *Folder, projectTags []string, opts PlaceOptions) []*Folder {
	tags := toSet(projectTags)
	if opts.SinkName != "" {
		delete(tags, opts.SinkName)
	}

	// Only exclusive tags the project actually has can claim it.
	exclusive := make(map[string]bool)
	for _, t := range opts.ExclusiveTags {
		if tags[t] {
			exclusive[t] = true
		}
	}

	var found []placement
	for _, child := range root.Children {
		if matchesAny(child.Tags, tags) {
			found = append(found, descend(child, tags, exclusive, false, opts.SinkName)...)
		}
	}

	if len(found) > 0 {
		return applyExclusive(found)
	}

	// Root sink fallback: catches unmatched and tagless projects.
	if opts.SinkName != "" {
		if sink := findChild(root, opts.SinkName); sink != nil {
			return []*Folder{sink}
		}
	}

	return nil
}

// applyExclusive keeps only the targets that pass through an exclusive
// folder when at least one does; otherwise all targets are kept. Order is
// preserved.
func applyExclusive(found []placement) []*Folder {
	anyExclusive := false
	for _, p := range found {
		if p.exclusive {
			anyExclusive = true
			break
		}
	}

	targets := make([]*Folder, 0, len(found))
	for _, p := range found {
		if anyExclusive && !p.exclusive {
			continue
		}
		targets = append(targets, p.folder)
	}
	return targets
}

// descend recursively finds the deepest matching folders in a branch.
// crossed reports whether an ancestor of folder is an exclusive folder.
func descend(folder *Folder, tags, exclusive map[string]bool, crossed bool, sinkName string) []placement {
	crossed = crossed || matchesAny(folder.Tags, exclusive)

	var reachable []*Folder
	for _, child := range folder.Children {
		if matchesAny(child.Tags, tags) {
			reachable = append(reachable, child)
		}
	}

	if len(reachable) > 0 {
		var targets []placement
		for _, child := range reachable {
			targets = append(targets, descend(child, tags, exclusive, crossed, sinkName)...)
		}
		return targets
	}

	// No children match. Redirect to sink if present, otherwise self.
	if sinkName != "" {
		if sink := findChild(folder, sinkName); sink != nil {
			return []placement{{folder: sink, exclusive: crossed}}
		}
	}

	return []placement{{folder: folder, exclusive: crossed}}
}

// matchesAny reports whether any folder tag is in the project tag set.
func matchesAny(folderTags []string, projectTags map[string]bool) bool {
	for _, t := range folderTags {
		if projectTags[t] {
			return true
		}
	}
	return false
}

// findChild returns the direct child with the given name, or nil.
func findChild(folder *Folder, name string) *Folder {
	for _, c := range folder.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func toSet(tags []string) map[string]bool {
	s := make(map[string]bool, len(tags))
	for _, t := range tags {
		s[t] = true
	}
	return s
}
