package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/metadata"
	"github.com/gorodulin/prj/internal/project"
)

// newNewTestConfig writes a minimal config sufficient for `prj new` to
// produce a metadata snapshot (i.e. with metadata_folder, machine_*).
func newNewTestConfig(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		ProjectsFolder:  filepath.Join(tmp, "Projects"),
		MetadataFolder:  filepath.Join(tmp, "Metadata"),
		MetadataSuffix:  ".meta",
		MachineID:       "test",
		MachineName:     "test",
		RetentionDays:   30,
		ProjectIDType:   project.FormatAYMDb,
		ProjectIDPrefix: "p",
	}
	if err := os.MkdirAll(cfg.ProjectsFolder, 0o755); err != nil {
		t.Fatalf("mkdir Projects: %v", err)
	}
	if err := os.MkdirAll(cfg.MetadataFolder, 0o755); err != nil {
		t.Fatalf("mkdir Metadata: %v", err)
	}
	cfgPath := filepath.Join(tmp, "config.json")
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfgPath
}

func runNewCommand(t *testing.T, args []string) (string, error) {
	t.Helper()
	resetFlags := func(fs *pflag.FlagSet) {
		fs.VisitAll(func(f *pflag.Flag) {
			f.Changed = false
			_ = f.Value.Set(f.DefValue)
		})
	}
	resetFlags(rootCmd.PersistentFlags())
	resetFlags(newCmd.Flags())
	cfgFile = ""
	noColor = false
	colorMode = ""

	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldOut := os.Stdout
	os.Stdout = wOut

	rootCmd.SetArgs(args)
	execErr := rootCmd.Execute()

	_ = wOut.Close()
	os.Stdout = oldOut

	buf, _ := io.ReadAll(rOut)
	return string(buf), execErr
}

func TestNew_Tags(t *testing.T) {
	cfgPath := newNewTestConfig(t)

	out, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--title", "Tagged", "--tags", "wip,cli"})
	if err != nil {
		t.Fatalf("new --tags: %v", err)
	}
	parts := strings.SplitN(strings.TrimRight(out, "\n"), "\t", 2)
	if len(parts) != 2 {
		t.Fatalf("expected '<id>\\t<path>' output, got %q", out)
	}
	id := parts[0]

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if want := filepath.Join(cfg.ProjectsFolder, id); parts[1] != want {
		t.Errorf("path = %q, want %q", parts[1], want)
	}
	snaps, err := metadata.ReadSnapshots(cfg.MetadataDir(id))
	if err != nil {
		t.Fatalf("read snapshots: %v", err)
	}
	if len(snaps) == 0 {
		t.Fatalf("no snapshots written for %s", id)
	}
	head := metadata.LatestHead(snaps)
	want := []string{"cli", "wip"}
	if !sliceEqual(head.Tags, want) {
		t.Errorf("tags = %v, want %v", head.Tags, want)
	}
}

// The deprecated --tag alias was removed in 0.14.
func TestNew_TagFlagRemoved(t *testing.T) {
	cfgPath := newNewTestConfig(t)
	_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--title", "X", "--tag", "b"})
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --tag") {
		t.Fatalf("expected unknown flag error, got %v", err)
	}
	assertNoProjectFolders(t, cfgPath)
}

func TestNew_HelpDescribesOutputAndTags(t *testing.T) {
	out, _, err := runCommandCapture(t, newCmd, []string{"new", "--help"})
	if err != nil {
		t.Fatalf("new --help: %v", err)
	}
	for _, want := range []string{"<id><TAB><path>", "canonical form", "file name", "backdate the project", "(default: today)", "times are local", conceptsPointer} {
		if !strings.Contains(out, want) {
			t.Errorf("new help lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "--tag ") {
		t.Errorf("new help still lists --tag:\n%s", out)
	}
}

func assertNoProjectFolders(t *testing.T, cfgPath string) {
	t.Helper()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	entries, err := os.ReadDir(cfg.ProjectsFolder)
	if err != nil {
		t.Fatalf("read projects folder: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected no leftover project folders, found %d (first: %s)", len(entries), entries[0].Name())
	}
}

func TestNew_MissingMachineConfigLeavesNoFolder(t *testing.T) {
	cfgPath := newNewTestConfig(t)
	cfg, _ := config.Load(cfgPath)
	cfg.MachineID = ""
	cfg.MachineName = ""
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--title", "X"})
	if err == nil || !strings.Contains(err.Error(), "machine_id") {
		t.Fatalf("expected missing machine_id error, got %v", err)
	}
	assertNoProjectFolders(t, cfgPath)
}

func TestNew_MetadataWriteFailureRemovesFolder(t *testing.T) {
	cfgPath := newNewTestConfig(t)
	cfg, _ := config.Load(cfgPath)
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	// Read-only metadata folder: still scannable, but the snapshot dir can't be created.
	if err := os.Chmod(cfg.MetadataFolder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfg.MetadataFolder, 0o755) })

	_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--title", "X", "--readme"})
	if err == nil || !strings.Contains(err.Error(), "write metadata") {
		t.Fatalf("expected metadata write error, got %v", err)
	}
	assertNoProjectFolders(t, cfgPath)
}

func TestNew_MissingMetadataFolderLeavesNothing(t *testing.T) {
	cfgPath := newNewTestConfig(t)
	cfg, _ := config.Load(cfgPath)
	typo := filepath.Join(filepath.Dir(cfg.MetadataFolder), "Metdata")
	cfg.MetadataFolder = typo
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}

	_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--title", "X"})
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing metadata folder error, got %v", err)
	}
	if _, statErr := os.Stat(typo); !os.IsNotExist(statErr) {
		t.Errorf("mistyped metadata folder %s should not have been created", typo)
	}
	assertNoProjectFolders(t, cfgPath)
}

// newDateTestConfig is newNewTestConfig with the given project ID format.
func newDateTestConfig(t *testing.T, idType string) string {
	t.Helper()
	cfgPath := newNewTestConfig(t)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.ProjectIDType = idType
	if err := config.Save(cfg, cfgPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfgPath
}

// newProjectID runs "prj new" with the given extra arguments and returns the new ID.
func newProjectID(t *testing.T, cfgPath string, args ...string) string {
	t.Helper()
	out, err := runNewCommand(t, append([]string{"new", "--config", cfgPath}, args...))
	if err != nil {
		t.Fatalf("new %v: %v", args, err)
	}
	id, _, ok := strings.Cut(out, "\t")
	if !ok {
		t.Fatalf("expected '<id>\\t<path>' output, got %q", out)
	}
	return id
}

var allIDFormats = []string{project.FormatAYMDb, project.FormatULID, project.FormatUUIDv7, project.FormatKSUID}

func idDate(t *testing.T, id string) string {
	t.Helper()
	at, ok := project.ParseIDTime(id)
	if !ok {
		t.Fatalf("ParseIDTime(%q) failed", id)
	}
	return at.Format("2006-01-02")
}

func TestNewDate_BackdatesUnderAnyIDFormat(t *testing.T) {
	for _, format := range allIDFormats {
		t.Run(format, func(t *testing.T) {
			cfgPath := newDateTestConfig(t, format)
			id := newProjectID(t, cfgPath, "--date", "2019-03-14")
			if !project.IsValidID(id, format, "p") {
				t.Errorf("%q is not a valid %s ID", id, format)
			}
			if got := idDate(t, id); got != "2019-03-14" {
				t.Errorf("ID %q is dated %s, want 2019-03-14", id, got)
			}
		})
	}
	t.Run("the date in an aYYYYMMDDb ID is the date typed", func(t *testing.T) {
		cfgPath := newDateTestConfig(t, project.FormatAYMDb)
		for _, date := range []string{"2019-03-14", "20190314", "2019-03-14 23:59", "2019-03-14T00:00:01"} {
			if id := newProjectID(t, cfgPath, "--date", date); !strings.HasPrefix(id, "p20190314") {
				t.Errorf("--date %q gave %q, want p20190314<x>", date, id)
			}
		}
	})
}

func TestNewDate_TimeIsOptionalAndExact(t *testing.T) {
	for _, format := range []string{project.FormatULID, project.FormatUUIDv7, project.FormatKSUID} {
		t.Run(format, func(t *testing.T) {
			cfgPath := newDateTestConfig(t, format)
			id := newProjectID(t, cfgPath, "--date", "2019-03-14T15:30:45+02:00")
			got, _ := project.ParseIDTime(id)
			if want := time.Date(2019, 3, 14, 13, 30, 45, 0, time.UTC); !got.Equal(want) {
				t.Errorf("ID %q encodes %v, want %v", id, got.UTC(), want)
			}
		})
	}
}

func TestNewDate_KeepsEntryOrderWithinADay(t *testing.T) {
	for _, format := range allIDFormats {
		t.Run(format, func(t *testing.T) {
			cfgPath := newDateTestConfig(t, format)
			ids := []string{
				newProjectID(t, cfgPath, "--date", "2019-03-14 18:00"), // already on that day
				newProjectID(t, cfgPath, "--date", "2019-03-14"),
				newProjectID(t, cfgPath, "--date", "2019-03-14"),
				newProjectID(t, cfgPath, "--date", "2019-03-14"),
			}
			for i := 1; i < len(ids); i++ {
				if project.CompareIDs(ids[i-1], ids[i]) >= 0 {
					t.Errorf("project %d (%s) does not sort after project %d (%s)", i, ids[i], i-1, ids[i-1])
				}
				if got := idDate(t, ids[i]); got != "2019-03-14" {
					t.Errorf("project %d (%s) is dated %s", i, ids[i], got)
				}
			}
		})
	}
}

func TestNewDate_RefusesFutureDates(t *testing.T) {
	cfgPath := newDateTestConfig(t, project.FormatULID)
	tomorrow := time.Now().AddDate(0, 0, 1)
	for _, date := range []string{
		tomorrow.Format("2006-01-02"),
		time.Now().Add(time.Hour).Format("2006-01-02T15:04:05Z07:00"),
	} {
		_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--date", date})
		if err == nil || !strings.Contains(err.Error(), "in the future") {
			t.Errorf("--date %s: err = %v, want 'in the future'", date, err)
		}
	}
	assertNoProjectFolders(t, cfgPath)
}

func TestNewDate_RefusesVagueDates(t *testing.T) {
	cfgPath := newDateTestConfig(t, project.FormatULID)
	for _, date := range []string{"2019", "2019-03", "yesterday", "14.03.2019"} {
		_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--date", date})
		if err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
			t.Errorf("--date %s: err = %v, want one listing the accepted forms", date, err)
		}
	}
	assertNoProjectFolders(t, cfgPath)
}

func TestNewDate_SurfacesFormatLimits(t *testing.T) {
	tests := []struct {
		format, date, wantMsg string
	}{
		{project.FormatKSUID, "2014-05-12", "2014-05-13T16:53:20Z"},
		{project.FormatULID, "1969-07-20", "1970-01-01T00:00:00Z"},
		{project.FormatUUIDv7, "1969-07-20", "1970-01-01T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			cfgPath := newDateTestConfig(t, tt.format)
			_, err := runNewCommand(t, []string{"new", "--config", cfgPath, "--date", tt.date})
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("err = %v, want one naming %s", err, tt.wantMsg)
			}
			assertNoProjectFolders(t, cfgPath)
		})
	}
	t.Run("aYYYYMMDDb has no lower limit", func(t *testing.T) {
		cfgPath := newDateTestConfig(t, project.FormatAYMDb)
		if id := newProjectID(t, cfgPath, "--date", "1969-07-20"); id != "p19690720a" {
			t.Errorf("got %q, want p19690720a", id)
		}
	})
}

func TestNewDate_OnlyTheIDIsBackdated(t *testing.T) {
	cfgPath := newDateTestConfig(t, project.FormatAYMDb)
	before := time.Now().UTC().Truncate(time.Second)
	id := newProjectID(t, cfgPath, "--date", "2019-03-14", "--title", "Old work")

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	entries, err := os.ReadDir(cfg.MetadataDir(id))
	if err != nil || len(entries) != 1 {
		t.Fatalf("metadata dir: %d entries, err %v; want one snapshot", len(entries), err)
	}
	name := strings.TrimSuffix(entries[0].Name(), ".json")
	written, err := time.Parse("20060102T150405Z", name)
	if err != nil {
		t.Fatalf("snapshot name %q: %v", name, err)
	}
	if written.Before(before) {
		t.Errorf("snapshot is dated %v, want the real creation time (>= %v)", written, before)
	}
}

func TestNew_IDCarriesTheLocalDate(t *testing.T) {
	cfgPath := newDateTestConfig(t, project.FormatAYMDb)
	before := time.Now().Format("20060102")
	id := newProjectID(t, cfgPath)
	after := time.Now().Format("20060102")
	if id != "p"+before+"a" && id != "p"+after+"a" {
		t.Errorf("got %q, want p%sa", id, after)
	}
}

func TestCreationTime(t *testing.T) {
	loc := time.FixedZone("", 3*3600)
	at := func(day, hour, min int) time.Time { return time.Date(2019, 3, day, hour, min, 0, 0, loc) }
	now := at(14, 9, 0)

	ulidAt := func(at time.Time) string {
		id, err := project.GenerateID(project.FormatULID, "", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	tests := []struct {
		name     string
		raw      string
		existing []string
		want     time.Time
	}{
		{"no --date is now", "", nil, now},
		{"a past day without projects is its noon", "2019-03-10", nil, at(10, 12, 0)},
		{"a past day with projects is a second after the last", "2019-03-10", []string{ulidAt(at(10, 16, 0))}, at(10, 16, 0).Add(time.Second)},
		{"a time is taken as given, in now's zone", "2019-03-10 07:15", []string{ulidAt(at(10, 16, 0))}, at(10, 7, 15)},
		{"today before noon is now, not the coming noon", "2019-03-14", nil, now},
		{"today after an earlier project is a second after it", "2019-03-14", []string{ulidAt(at(14, 8, 0))}, at(14, 8, 0).Add(time.Second)},
		{"earlier today with a time", "2019-03-14 08:59", nil, at(14, 8, 59)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := creationTime(tt.raw, tt.existing, now)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}

	for _, raw := range []string{"2019-03-15", "2019-03-14 09:01", "2019-03-14T06:30Z"} {
		t.Run("refuses the future: "+raw, func(t *testing.T) {
			if got, err := creationTime(raw, nil, now); err == nil {
				t.Errorf("got %v, want an error", got)
			}
		})
	}
}
