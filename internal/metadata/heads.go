package metadata

// Meta holds resolved title and tags for a project.
type Meta struct {
	Title string
	Tags  []string
}

// FindHeads returns snapshots that are not referenced as a parent by any other.
// These are the "leaf" nodes of the DAG — the current state(s).
func FindHeads(snapshots []Snapshot) []Snapshot {
	referenced := make(map[string]bool)
	for _, s := range snapshots {
		for _, parent := range s.BasedOn {
			referenced[parent] = true
		}
	}

	var heads []Snapshot
	for _, s := range snapshots {
		if !referenced[s.Filename] {
			heads = append(heads, s)
		}
	}
	return heads
}

// TagDeltas computes added and removed tags between old and new tag sets.
// Both inputs must be normalized (sorted, deduplicated, lowercase).
func TagDeltas(oldTags, newTags []string) (added, removed []string) {
	oldSet := make(map[string]bool, len(oldTags))
	for _, t := range oldTags {
		oldSet[t] = true
	}
	newSet := make(map[string]bool, len(newTags))
	for _, t := range newTags {
		newSet[t] = true
	}
	for _, t := range newTags {
		if !oldSet[t] {
			added = append(added, t)
		}
	}
	for _, t := range oldTags {
		if !newSet[t] {
			removed = append(removed, t)
		}
	}
	return added, removed
}

// LatestHead returns the Meta from the most recent head snapshot.
// With sorted snapshots, the latest head has the greatest filename.
// Returns zero Meta if snapshots is empty.
func LatestHead(snapshots []Snapshot) Meta {
	if len(snapshots) == 0 {
		return Meta{}
	}

	heads := FindHeads(snapshots)
	if len(heads) == 0 {
		// All snapshots reference each other (shouldn't happen).
		// Fall back to the last snapshot by timestamp.
		heads = snapshots[len(snapshots)-1:]
	}

	latest := heads[len(heads)-1]

	return Meta{
		Title: resolveTitle(snapshots, latest),
		Tags:  latest.Tags,
	}
}

// resolveTitle returns the current title. The most recent explicit title
// change (title_set) wins, wherever it was made: a later tag-only edit from
// another machine must not revert it. When no explicit change is left (the
// snapshot that made it was purged, or the title was never set), the title
// carried by the latest head is used, then any carried title.
func resolveTitle(snapshots []Snapshot, latest Snapshot) string {
	if latest.TitleSet != nil {
		return *latest.TitleSet
	}
	for i := len(snapshots) - 1; i >= 0; i-- {
		if snapshots[i].TitleSet != nil {
			return *snapshots[i].TitleSet
		}
	}
	if latest.Title != nil {
		return *latest.Title
	}
	for i := len(snapshots) - 1; i >= 0; i-- {
		if snapshots[i].Title != nil {
			return *snapshots[i].Title
		}
	}
	return ""
}
