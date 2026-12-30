package format

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/gorodulin/prj/internal/project"
)

func formatJSON(w io.Writer, projects []project.Project, opts Options) error {
	if err := WriteJSON(w, Records(projects)); err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	return nil
}

func formatJSONL(w io.Writer, projects []project.Project, opts Options) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, p := range projects {
		if err := enc.Encode(NewRecord(p)); err != nil {
			return fmt.Errorf("encode jsonl: %w", err)
		}
	}
	return nil
}
