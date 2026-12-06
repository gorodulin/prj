package metadata

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

var snapshotFilenameRe = regexp.MustCompile(`^\d{8}T\d{6}Z\.json$`)

// Snapshot represents a single metadata snapshot file.
type Snapshot struct {
	Filename    string   // e.g. "20251028T232210Z.json"
	BasedOn     []string `json:"based_on"`
	// TitleSet is the intent of this edit: nil when the edit did not touch
	// the title. It lets a title edit and a tag edit made on different
	// machines merge without one reverting the other.
	TitleSet *string `json:"title_set"`
	// Title is the resolved title at the time of this edit, written by every
	// edit so that a snapshot stays usable after older ones are purged. Nil
	// in snapshots written before prj 0.14.1.
	Title       *string  `json:"title"`
	Tags        []string `json:"tags"`
	TagsAdded   []string `json:"tags_added"`
	TagsRemoved []string `json:"tags_removed"`
	MachineID   string   `json:"machine_id"`
	MachineName string   `json:"machine_name"`
	Version     int      `json:"version"`
}

// IsSnapshotFilename reports whether name matches the snapshot naming convention.
func IsSnapshotFilename(name string) bool {
	return snapshotFilenameRe.MatchString(name)
}

// ReadSnapshots reads all valid snapshot files from a metadata directory.
// Returns them sorted by filename (chronological order).
// Returns nil, nil if the directory does not exist.
func ReadSnapshots(dir string) ([]Snapshot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read metadata dir %s: %w", dir, err)
	}

	var snapshots []Snapshot
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !IsSnapshotFilename(name) {
			continue
		}

		s, err := readSnapshotFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read snapshot %s: %w", name, err)
		}
		s.Filename = name
		snapshots = append(snapshots, s)
	}

	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].Filename < snapshots[j].Filename
	})

	return snapshots, nil
}

func readSnapshotFile(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}

	var raw struct {
		BasedOn     json.RawMessage `json:"based_on"`
		TitleSet    *string         `json:"title_set"`
		Title       *string         `json:"title"`
		Tags        []string        `json:"tags"`
		TagsAdded   []string        `json:"tags_added"`
		TagsRemoved []string        `json:"tags_removed"`
		MachineID   string          `json:"machine_id"`
		MachineName string          `json:"machine_name"`
		Version     int             `json:"version"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		return Snapshot{}, err
	}

	s := Snapshot{
		TitleSet:    raw.TitleSet,
		Title:       raw.Title,
		Tags:        raw.Tags,
		TagsAdded:   raw.TagsAdded,
		TagsRemoved: raw.TagsRemoved,
		MachineID:   raw.MachineID,
		MachineName: raw.MachineName,
		Version:     raw.Version,
	}

	// Normalize based_on: null, string, or []string → []string
	s.BasedOn = normalizeBasedOn(raw.BasedOn)

	return s, nil
}

// A taken snapshot name frees up within a second; retry a little beyond that.
const (
	snapshotNameRetries    = 30
	snapshotNameRetryDelay = 50 * time.Millisecond
)

// BuildSnapshotFilename returns a snapshot filename for the current UTC time.
func BuildSnapshotFilename() string {
	return time.Now().UTC().Format("20060102T150405Z") + ".json"
}

// WriteSnapshot creates the project's metadata directory if needed and writes a
// snapshot file. The parent (the configured metadata folder) must already exist,
// so a mistyped metadata_folder fails instead of silently creating a new tree.
func WriteSnapshot(dir string, s Snapshot) (string, error) {
	if err := os.Mkdir(dir, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("metadata folder %s does not exist", filepath.Dir(dir))
		}
		return "", fmt.Errorf("create metadata dir %s: %w", dir, err)
	}

	// Write with based_on always as array for consistency.
	out := struct {
		BasedOn     []string `json:"based_on"`
		TitleSet    *string  `json:"title_set"`
		Title       string   `json:"title"`
		Tags        []string `json:"tags"`
		TagsAdded   []string `json:"tags_added"`
		TagsRemoved []string `json:"tags_removed"`
		MachineID   string   `json:"machine_id"`
		MachineName string   `json:"machine_name"`
		Version     int      `json:"version"`
	}{
		BasedOn:     s.BasedOn,
		TitleSet:    s.TitleSet,
		Tags:        s.Tags,
		TagsAdded:   s.TagsAdded,
		TagsRemoved: s.TagsRemoved,
		MachineID:   s.MachineID,
		MachineName: s.MachineName,
		Version:     s.Version,
	}

	// Every snapshot carries the resolved title. A caller that only states
	// the intent gets it copied.
	if s.Title != nil {
		out.Title = *s.Title
	} else if s.TitleSet != nil {
		out.Title = *s.TitleSet
	}

	// Ensure nil slices become [] in JSON, not null.
	if out.BasedOn == nil {
		out.BasedOn = []string{}
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if out.TagsAdded == nil {
		out.TagsAdded = []string{}
	}
	if out.TagsRemoved == nil {
		out.TagsRemoved = []string{}
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal snapshot: %w", err)
	}

	// Snapshot names have one-second resolution. Never overwrite an existing
	// snapshot (it would lose that edit, e.g. the title set by "prj new"
	// when "prj edit" follows within the same second): wait for a free name.
	for attempt := 0; ; attempt++ {
		filename := BuildSnapshotFilename()
		path := filepath.Join(dir, filename)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, fs.ErrExist) && attempt < snapshotNameRetries {
			time.Sleep(snapshotNameRetryDelay)
			continue
		}
		if err != nil {
			return "", fmt.Errorf("write snapshot %s: %w", path, err)
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			os.Remove(path)
			return "", fmt.Errorf("write snapshot %s: %w", path, werr)
		}
		return filename, nil
	}
}

// normalizeBasedOn converts the flexible based_on field to a uniform []string.
func normalizeBasedOn(raw json.RawMessage) []string {
	if raw == nil || string(raw) == "null" {
		return nil
	}

	// Try as array first (most common in real data)
	var arr []string
	if json.Unmarshal(raw, &arr) == nil {
		return arr
	}

	// Try as single string
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return []string{single}
	}

	return nil
}
