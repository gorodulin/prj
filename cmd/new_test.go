package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	for _, want := range []string{"<id><TAB><path>", "canonical form", "file name", conceptsPointer} {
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
