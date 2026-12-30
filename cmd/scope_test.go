package cmd

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/spf13/cobra"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/project"
)

// newHideTagsTestConfig builds a fixture with list_hide_tags = archived,done:
//
//	p20260101a  local          cli            visible
//	p20260102a  local          archived, cli  hidden
//	p20260103a  local          done           hidden (newest local)
//	p20260104a  metadata-only  archived       hidden
//	p20260105a  metadata-only  moto           visible (newest overall)
func newHideTagsTestConfig(t *testing.T) string {
	t.Helper()
	cfg, tmp := newEditTestCfg(t)
	cfg.ListHideTags = []string{"archived", "done"}
	for _, id := range []string{"p20260101a", "p20260102a", "p20260103a"} {
		mustMkProjectDir(t, cfg, id)
	}
	mustSeedSnapshot(t, cfg, "p20260101a", []string{"cli"})
	mustSeedSnapshot(t, cfg, "p20260102a", []string{"archived", "cli"})
	mustSeedSnapshot(t, cfg, "p20260103a", []string{"done"})
	mustSeedSnapshot(t, cfg, "p20260104a", []string{"archived"})
	mustSeedSnapshot(t, cfg, "p20260105a", []string{"moto"})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfgPath
}

func projectIDs(projects []project.Project) []string {
	ids := make([]string, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
}

func TestResolveScope(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		want  listScope
	}{
		{"default shows local and metadata-only, hides hidden", nil, listScope{presence: presenceAll}},
		{"--local", []string{"--local"}, listScope{presence: presenceLocal}},
		{"--missing", []string{"--missing"}, listScope{presence: presenceMissing}},
		{"--no-hide", []string{"--no-hide"}, listScope{presence: presenceAll, showHidden: true}},
		{"--all", []string{"--all"}, listScope{presence: presenceAll, showHidden: true}},
		{"--local --no-hide", []string{"--local", "--no-hide"}, listScope{presence: presenceLocal, showHidden: true}},
		{"--missing --no-hide", []string{"--missing", "--no-hide"}, listScope{presence: presenceMissing, showHidden: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: "x"}
			addScopeFlags(cmd)
			if err := cmd.ParseFlags(tt.flags); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			if got := resolveScope(cmd); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPresenceIncludes(t *testing.T) {
	local := project.Project{ID: "a", Local: true}
	missing := project.Project{ID: "b"}
	tests := []struct {
		pr                      presence
		wantLocal, wantMissing bool
	}{
		{presenceAll, true, true},
		{presenceLocal, true, false},
		{presenceMissing, false, true},
	}
	for _, tt := range tests {
		if got := tt.pr.includes(local); got != tt.wantLocal {
			t.Errorf("presence %d includes local = %v, want %v", tt.pr, got, tt.wantLocal)
		}
		if got := tt.pr.includes(missing); got != tt.wantMissing {
			t.Errorf("presence %d includes metadata-only = %v, want %v", tt.pr, got, tt.wantMissing)
		}
	}
}

func TestScopeFlagsMutuallyExclusive(t *testing.T) {
	tests := [][]string{
		{"--local", "--missing"},
		{"--local", "--all"},
		{"--missing", "--all"},
	}

	for _, args := range tests {
		t.Run(args[0]+" "+args[1], func(t *testing.T) {
			cmd := &cobra.Command{Use: "test"}
			addScopeFlags(cmd)
			if err := cmd.ParseFlags(args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			if err := cmd.ValidateFlagGroups(); err == nil {
				t.Errorf("%v: expected mutual-exclusion error, got nil", args)
			}
		})
	}
}

func TestActiveHideTags(t *testing.T) {
	configured := []string{"archived"}
	tests := []struct {
		name  string
		scope listScope
		want  []string
	}{
		{"hiding applies", listScope{presenceLocal, false}, configured},
		{"hiding lifted", listScope{presenceLocal, true}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.scope.activeHideTags(configured); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("activeHideTags = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsHiddenByTags(t *testing.T) {
	hideTags := []string{"archived", "done"}
	tests := []struct {
		name         string
		tags         []string
		hideTags     []string
		explicitTags []string
		want         bool
	}{
		{"no tags", nil, hideTags, nil, false},
		{"unrelated tags", []string{"cli"}, hideTags, nil, false},
		{"carries a hide tag", []string{"archived"}, hideTags, nil, true},
		{"hide tag among others", []string{"cli", "done"}, hideTags, nil, true},
		{"no hide tags configured", []string{"archived"}, nil, nil, false},
		{"explicit tag lifts its hide tag", []string{"archived"}, hideTags, []string{"archived"}, false},
		{"unrelated explicit tag does not lift", []string{"archived", "cli"}, hideTags, []string{"cli"}, true},
		{"explicit tag lifts only the tag it names", []string{"archived", "done"}, hideTags, []string{"archived"}, true},
		{"explicit tags lift every named hide tag", []string{"archived", "done"}, hideTags, []string{"archived", "done"}, false},
		{"substring is not a match", []string{"archived-2024"}, hideTags, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := project.Project{ID: "p20260101a", Tags: tt.tags}
			if got := isHiddenByTags(p, tt.hideTags, tt.explicitTags); got != tt.want {
				t.Errorf("isHiddenByTags(tags=%v, hide=%v, explicit=%v) = %v, want %v",
					tt.tags, tt.hideTags, tt.explicitTags, got, tt.want)
			}
		})
	}
}

