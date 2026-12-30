package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/metadata"
	"github.com/gorodulin/prj/internal/project"
)

// resolveCurrentProjectID resolves the magic "current" ID to the actual
// project ID by checking if the cwd is inside projects_folder.
func resolveCurrentProjectID(cfg config.Config) (string, error) {
	if err := requireConfig(cfg, "projects_folder"); err != nil {
		return "", err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}

	// Resolve symlinks so that "current" works when cwd is inside a
	// symlinked path (e.g. a link created by "prj link").
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}

	projFolder, err := filepath.EvalSymlinks(cfg.ProjectsFolder)
	if err != nil {
		return "", fmt.Errorf("resolve projects folder: %w", err)
	}

	return projectIDFromPath(cwd, projFolder, cfg.ProjectIDType, cfg.ProjectIDPrefix)
}

// projectIDFromPath extracts a valid project ID from cwd relative to
// projectsFolder. Returns an error if cwd is not inside a project folder.
func projectIDFromPath(cwd, projectsFolder, idFormat, idPrefix string) (string, error) {
	rel, err := filepath.Rel(projectsFolder, cwd)
	if err != nil {
		return "", fmt.Errorf("not inside a project folder (cwd is %s)", cwd)
	}

	// Must be inside projects_folder, not at it or outside.
	if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("not inside a project folder (cwd is %s)", cwd)
	}

	// First path component is the project ID.
	id := strings.SplitN(rel, string(filepath.Separator), 2)[0]

	if idFormat != "" && !project.IsValidID(id, idFormat, idPrefix) {
		return "", fmt.Errorf("not inside a project folder (cwd is %s)", cwd)
	}

	return id, nil
}

// expandProjectID replaces "current" with the resolved project ID, or
// returns the input unchanged.
func expandProjectID(id string, cfg config.Config) (string, error) {
	if id != "current" {
		return id, nil
	}
	return resolveCurrentProjectID(cfg)
}

// resolveProject builds the full record of one project: Title and Tags from
// metadata, falling back to README for title, and the creation date encoded
// in the ID. Path and HasReadme are set if hasLocalFolder is true.
func resolveProject(id string, cfg config.Config, hasLocalFolder bool) project.Project {
	p := project.Project{ID: id, Local: hasLocalFolder}

	if hasLocalFolder {
		p.Path = filepath.Join(cfg.ProjectsFolder, id)
		if fi, err := os.Stat(filepath.Join(p.Path, "README.md")); err == nil && !fi.IsDir() {
			p.HasReadme = true
		}
	}

	if idTime, ok := project.ParseIDTime(id); ok {
		p.Date = idTime.Format("2006-01-02")
		if cfg.ProjectIDType != project.FormatAYMDb {
			p.DateTimeUTC = idTime.UTC().Format(time.RFC3339)
		}
	}

	if cfg.MetadataFolder != "" {
		metaDir := cfg.MetadataDir(id)
		snapshots, err := metadata.ReadSnapshots(metaDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: read metadata for %s: %v\n", id, err)
		} else if len(snapshots) > 0 {
			m := metadata.LatestHead(snapshots)
			p.Title = m.Title
			p.Tags = m.Tags
		}
	}

	if p.Title == "" && p.HasReadme {
		p.Title = project.ReadmeTitle(p.Path)
	}

	return p
}

// resolveProjects resolves each ID in order (see resolveProject).
func resolveProjects(ids []string, cfg config.Config, localSet map[string]bool) []project.Project {
	projects := make([]project.Project, 0, len(ids))
	for _, id := range ids {
		projects = append(projects, resolveProject(id, cfg, localSet[id]))
	}
	return projects
}
