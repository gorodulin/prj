package format

import (
	"fmt"
	"io"
	"strings"

	"github.com/gorodulin/prj/internal/project"
)

// DefaultFormat is the built-in template used when no format is configured.
const DefaultFormat = `{{.ID | red}} {{.Local | flag}} {{.ID | date "YY-MM-DD" | cyan}} {{.Title | yellow}} {{.Tags | join ", " | green}}`

// Options controls formatter behavior.
type Options struct {
	Color bool // resolved by caller via IsTTY
}

// Format writes projects to w in the requested format.
// Named formats: "json", "jsonl".
// If format contains "{{", it is treated as a Go text/template string.
// Empty string uses DefaultFormat.
func Format(w io.Writer, projects []project.Project, format string, opts Options) error {
	switch {
	case format == "":
		return formatTemplate(w, projects, DefaultFormat, opts)
	case format == "json":
		return formatJSON(w, projects, opts)
	case format == "jsonl":
		return formatJSONL(w, projects, opts)
	case strings.Contains(format, "{{"):
		return formatTemplate(w, projects, format, opts)
	default:
		return fmt.Errorf("unknown format %q (use json, jsonl, or a Go template)", format)
	}
}

// Record is the JSON form of a project, the same from every command that
// prints projects (list, find, last, info).
type Record struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Path        string   `json:"path"`
	Tags        []string `json:"tags"`
	Local       bool     `json:"local"`
	HasReadme   bool     `json:"has_readme"`
	Date        string   `json:"date,omitempty"`
	DateTimeUTC string   `json:"datetime_utc,omitempty"`
}

// NewRecord returns the JSON form of p. Tags is always a slice (never nil)
// so that it serializes as [].
func NewRecord(p project.Project) Record {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	return Record{
		ID:          p.ID,
		Title:       p.Title,
		Path:        p.Path,
		Tags:        tags,
		Local:       p.Local,
		HasReadme:   p.HasReadme,
		Date:        p.Date,
		DateTimeUTC: p.DateTimeUTC,
	}
}

// Records returns the JSON form of each project, never nil.
func Records(projects []project.Project) []Record {
	records := make([]Record, len(projects))
	for i, p := range projects {
		records[i] = NewRecord(p)
	}
	return records
}
