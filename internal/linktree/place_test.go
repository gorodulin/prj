package linktree

import (
	"sort"
	"testing"
)

func buildTree(children ...*Folder) *Folder {
	r := rootDir(children...)
	assignPaths(r, nil)
	return r
}

// pathsOf extracts sorted path slices from placement results for comparison.
func pathsOf(folders []*Folder) []string {
	var paths []string
	for _, f := range folders {
		p := f.Name
		if len(f.Path) > 0 {
			p = ""
			for i, c := range f.Path {
				if i > 0 {
					p += "/"
				}
				p += c
			}
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func TestFindPlacements(t *testing.T) {
	tests := []struct {
		name      string
		root      *Folder
		tags      []string
		sinkName  string
		exclusive []string
		want      []string
	}{
		// --- Basic placement ---
		{
			name: "single branch single match",
			root: buildTree(
				dir("Programming", dir("python"), dir("golang")),
			),
			tags: []string{"programming", "golang"},
			want: []string{"Programming/golang"},
		},
		{
			name: "single branch no deeper match stops at parent",
			root: buildTree(
				dir("Programming", dir("python"), dir("golang")),
			),
			tags: []string{"programming"},
			want: []string{"Programming"},
		},
		{
			name: "multi branch placement",
			root: buildTree(
				dir("Programming", dir("golang")),
				dir("Work", dir("cli")),
			),
			tags: []string{"programming", "golang", "work", "cli"},
			want: []string{"Programming/golang", "Work/cli"},
		},
		{
			name: "no match no sink returns empty",
			root: buildTree(
				dir("Programming", dir("python")),
			),
			tags: []string{"music"},
			want: nil,
		},
		{
			name: "tagless project no sink returns empty",
			root: buildTree(
				dir("Programming"),
			),
			tags: nil,
			want: nil,
		},

		// --- Deepest match ---
		{
			name: "three levels deep matches all goes deepest",
			root: buildTree(
				dir("Programming",
					dir("python",
						dir("ml"),
					),
				),
			),
			tags: []string{"programming", "python", "ml"},
			want: []string{"Programming/python/ml"},
		},
		{
			name: "matches parent but not child stops at parent",
			root: buildTree(
				dir("Programming", dir("python")),
			),
			tags: []string{"programming"},
			want: []string{"Programming"},
		},
		{
			name: "matches child tag but not parent is inaccessible",
			root: buildTree(
				dir("Programming", dir("python")),
			),
			tags: []string{"python"},
			want: nil,
		},
		{
			name: "nested folders with identical tags goes deepest",
			root: buildTree(
				dir("work",
					dir("work",
						dir("work"),
					),
				),
			),
			tags: []string{"work"},
			want: []string{"work/work/work"},
		},

		// --- Multi-tag / OR semantics ---
		{
			name: "folder with multiple tags project matches one",
			root: buildTree(
				dir("Photo & Video"),
			),
			tags: []string{"photo"},
			want: []string{"Photo & Video"},
		},
		{
			name: "folder with multiple tags project matches all same result",
			root: buildTree(
				dir("Photo & Video"),
			),
			tags: []string{"photo", "video"},
			want: []string{"Photo & Video"},
		},
		{
			name: "many project tags one matching branch",
			root: buildTree(
				dir("Programming", dir("python")),
			),
			tags: []string{"programming", "python", "ml", "data", "science"},
			want: []string{"Programming/python"},
		},

		// --- Sink enabled ---
		{
			name:     "branch sink redirects when no children match",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming",
					dir("python"),
					sink("_misc"),
				),
			),
			tags: []string{"programming"},
			want: []string{"Programming/_misc"},
		},
		{
			name:     "branch sink ignored when children match",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming",
					dir("python"),
					sink("_misc"),
				),
			),
			tags: []string{"programming", "python"},
			want: []string{"Programming/python"},
		},
		{
			name:     "root sink catches unmatched",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming"),
				sink("_misc"),
			),
			tags: []string{"music"},
			want: []string{"_misc"},
		},
		{
			name:     "root sink catches tagless project",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming"),
				sink("_misc"),
			),
			tags: nil,
			want: []string{"_misc"},
		},
		{
			name:     "sink tag stripped from project tags",
			sinkName: "_misc",
			root: buildTree(
				dir("_misc"),
				dir("Programming"),
			),
			tags: []string{"_misc", "programming"},
			want: []string{"Programming"},
		},
		{
			name:     "multiple sink levels redirect at each depth",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming",
					dir("python",
						dir("web"),
						sink("_misc"),
					),
					sink("_misc"),
				),
			),
			tags: []string{"programming", "python"},
			want: []string{"Programming/python/_misc"},
		},

		// --- Sink disabled ---
		{
			name:     "sink disabled folder itself is target",
			sinkName: "",
			root: buildTree(
				dir("Programming",
					dir("python"),
					sink("_misc"),
				),
			),
			tags: []string{"programming"},
			want: []string{"Programming"},
		},
		{
			name:     "sink disabled no match returns empty",
			sinkName: "",
			root: buildTree(
				dir("Programming"),
				sink("_misc"),
			),
			tags: []string{"music"},
			want: nil,
		},
		{
			name:     "sink disabled sink-named folder has tags and matches",
			sinkName: "",
			root: buildTree(
				dir("_misc"),
			),
			tags: []string{"_misc"},
			want: []string{"_misc"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FindPlacements(tt.root, tt.tags, PlaceOptions{SinkName: tt.sinkName, ExclusiveTags: tt.exclusive})
			gotPaths := pathsOf(got)
			if !strSliceEqual(gotPaths, tt.want) {
				t.Errorf("FindPlacements = %v, want %v", gotPaths, tt.want)
			}
		})
	}
}

func TestFindPlacements_ExclusiveTags(t *testing.T) {
	archived := []string{"archived"}

	tests := []struct {
		name      string
		root      *Folder
		tags      []string
		sinkName  string
		exclusive []string
		want      []string
	}{
		{
			name: "exclusive top-level folder wins over other branches",
			root: buildTree(
				dir("Archived"),
				dir("Programming", dir("golang")),
			),
			tags:      []string{"archived", "programming", "golang"},
			exclusive: archived,
			want:      []string{"Archived"},
		},
		{
			name: "target below exclusive folder wins",
			root: buildTree(
				dir("Archived", dir("golang")),
				dir("Programming", dir("golang")),
			),
			tags:      []string{"archived", "programming", "golang"},
			exclusive: archived,
			want:      []string{"Archived/golang"},
		},
		{
			name: "exclusive folder deep in a branch wins",
			root: buildTree(
				dir("Programming", dir("golang", dir("archived"))),
				dir("Work", dir("cli")),
			),
			tags:      []string{"archived", "programming", "golang", "work", "cli"},
			exclusive: archived,
			want:      []string{"Programming/golang/archived"},
		},
		{
			name: "no exclusive folder in tree leaves placement unchanged",
			root: buildTree(
				dir("Programming", dir("golang")),
				dir("Work", dir("cli")),
			),
			tags:      []string{"archived", "programming", "golang", "work", "cli"},
			exclusive: archived,
			want:      []string{"Programming/golang", "Work/cli"},
		},
		{
			name: "exclusive tag not on project has no effect",
			root: buildTree(
				dir("Archived"),
				dir("Programming", dir("golang")),
			),
			tags:      []string{"programming", "golang"},
			exclusive: archived,
			want:      []string{"Programming/golang"},
		},
		{
			name: "exclusive folder not reachable has no effect",
			root: buildTree(
				dir("Old", dir("archived")),
				dir("Programming", dir("golang")),
			),
			tags:      []string{"archived", "programming", "golang"},
			exclusive: archived,
			want:      []string{"Programming/golang"},
		},
		{
			name: "several targets through exclusive folders are all kept",
			root: buildTree(
				dir("Archived", dir("golang"), dir("cli")),
				dir("Programming", dir("golang", dir("archived"))),
				dir("Work", dir("cli")),
			),
			tags:      []string{"archived", "programming", "golang", "work", "cli"},
			exclusive: archived,
			want:      []string{"Archived/cli", "Archived/golang", "Programming/golang/archived"},
		},
		{
			name:     "sink below exclusive folder counts",
			sinkName: "_misc",
			root: buildTree(
				dir("Archived", dir("python"), sink("_misc")),
				dir("Programming", dir("golang")),
			),
			tags:      []string{"archived", "programming", "golang"},
			exclusive: archived,
			want:      []string{"Archived/_misc"},
		},
		{
			name:     "sink below exclusive ancestor deeper in branch counts",
			sinkName: "_misc",
			root: buildTree(
				dir("Archived", dir("golang", dir("web"), sink("_misc"))),
				dir("Work", dir("cli", sink("_misc"))),
			),
			tags:      []string{"archived", "golang", "work", "cli"},
			exclusive: archived,
			want:      []string{"Archived/golang/_misc"},
		},
		{
			name: "multi-tag folder is exclusive through any of its tags",
			root: buildTree(
				dir("Archived & Done"),
				dir("Programming"),
			),
			tags:      []string{"archived", "programming"},
			exclusive: archived,
			want:      []string{"Archived & Done"},
		},
		{
			name: "multi-tag folder matched by another tag is not exclusive",
			root: buildTree(
				dir("Archived & Done"),
				dir("Programming"),
			),
			tags:      []string{"done", "programming"},
			exclusive: archived,
			want:      []string{"Archived & Done", "Programming"},
		},
		{
			name: "several exclusive tags only those on the project apply",
			root: buildTree(
				dir("Archived"),
				dir("Private"),
				dir("Programming"),
			),
			tags:      []string{"private", "programming"},
			exclusive: []string{"archived", "private"},
			want:      []string{"Private"},
		},
		{
			name: "several exclusive tags all on the project keep every exclusive target",
			root: buildTree(
				dir("Archived"),
				dir("Private"),
				dir("Programming"),
			),
			tags:      []string{"archived", "private", "programming"},
			exclusive: []string{"archived", "private"},
			want:      []string{"Archived", "Private"},
		},
		{
			name:     "root sink fallback unaffected",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming"),
				sink("_misc"),
			),
			tags:      []string{"archived"},
			exclusive: archived,
			want:      []string{"_misc"},
		},
		{
			name:     "exclusive tag equal to sink name is ignored",
			sinkName: "_misc",
			root: buildTree(
				dir("Programming", sink("_misc")),
				dir("Work"),
			),
			tags:      []string{"_misc", "programming", "work"},
			exclusive: []string{"_misc"},
			want:      []string{"Programming/_misc", "Work"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := PlaceOptions{SinkName: tt.sinkName, ExclusiveTags: tt.exclusive}
			got := pathsOf(FindPlacements(tt.root, tt.tags, opts))
			if !strSliceEqual(got, tt.want) {
				t.Errorf("FindPlacements = %v, want %v", got, tt.want)
			}
			// Deterministic: a second run yields the same placements.
			again := pathsOf(FindPlacements(tt.root, tt.tags, opts))
			if !strSliceEqual(got, again) {
				t.Errorf("not deterministic: %v then %v", got, again)
			}
		})
	}
}
