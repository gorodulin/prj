package cmd

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// approvedRootPitch is the author-approved root help text as rendered for
// project_id_type aYYYYMMDDb with prefix "p". Guards wording and wrapping.
const approvedRootPitch = `prj keeps every project at a permanent address; everything else may change.

- A project is any self-contained piece of work, big or tiny: a website, a
  router setup, research for a birthday gift.
- Each project has a permanent, creation-ordered ID (e.g. p20001231a). Use it
  to refer to the project anywhere: docs, comments, notes, chats.
- Each project lives in a folder named by its ID, in one flat projects folder
  per machine. Folders are never renamed, moved or nested, so relative paths
  between projects stay valid and one project can symlink another.
- Titles and tags live in a separate metadata folder. Change them with
  ` + "`prj edit`" + `, never by hand.
- Syncing is left to external tools (rsync, Syncthing, Resilio). Metadata is
  built to merge across machines, so a project can be known here while its
  folder is elsewhere.
- The links folder is a derived view, mostly for people: a topic tree you
  build, which ` + "`prj link`" + ` fills with links according to tags. Never create or
  edit links by hand.

Find:   prj find <term>  ->  prj info <id>  ->  cd "$(prj path <id>)"
Create: prj new --title "..." --tags a,b  ->  prj link <id>
More:   prj help concepts

Usage:
`

func TestRootHelp_ApprovedPitch(t *testing.T) {
	cfgPath := writeHelpTestConfig(t, `{"project_id_type":"aYYYYMMDDb","project_id_prefix":"p"}`)
	out, _, err := runCommandCapture(t, rootCmd, []string{"--help", "--config", cfgPath})
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	if !strings.HasPrefix(out, approvedRootPitch) {
		t.Errorf("root help does not start with the approved pitch:\n%s", out)
	}
}

func TestRootHelp_ExampleIDFollowsConfig(t *testing.T) {
	const pitch = "prj keeps every project at a permanent address; everything else may change."
	for _, tt := range helpIDCases {
		t.Run(tt.name, func(t *testing.T) {
			cfgPath := helpIDCaseConfigPath(t, tt.config)
			out, errOut, err := runCommandCapture(t, rootCmd, []string{"--help", "--config", cfgPath})
			if err != nil {
				t.Fatalf("--help: %v", err)
			}
			if errOut != "" {
				t.Errorf("help wrote to stderr: %q", errOut)
			}
			if !strings.HasPrefix(out, pitch) {
				t.Errorf("root help does not start with the pitch:\n%s", out)
			}
			if !strings.Contains(out, "(e.g. "+tt.wantID+").") {
				t.Errorf("root help lacks example ID %q:\n%s", tt.wantID, out)
			}
			if strings.Contains(out, exampleIDPlaceholder) {
				t.Error("root help still contains the ID placeholder")
			}
			pitchEnd := strings.Index(out, "Usage:")
			if pitchEnd < 0 {
				t.Fatalf("root help has no usage block:\n%s", out)
			}
			assertMaxWidth(t, out[:pitchEnd], helpTextWidth)
		})
	}
}

// The bare command and "prj help" print the same text as --help.
func TestRootHelp_Variants(t *testing.T) {
	cfgPath := writeHelpTestConfig(t, `{"project_id_type":"UUIDv7"}`)
	want, _, err := runCommandCapture(t, rootCmd, []string{"--help", "--config", cfgPath})
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	tests := []struct {
		name string
		args []string
	}{
		{name: "no arguments", args: []string{"--config", cfgPath}},
		{name: "help command", args: []string{"help", "--config", cfgPath}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := runCommandCapture(t, rootCmd, tt.args)
			if err != nil {
				t.Fatalf("%v: %v", tt.args, err)
			}
			if got != want {
				t.Errorf("output differs from --help:\n%s", got)
			}
		})
	}
}

func TestHelp_ConceptsPointer(t *testing.T) {
	cfgPath := writeHelpTestConfig(t, `{}`)
	tests := []struct {
		name string
		cmd  *cobra.Command
		args []string
	}{
		{name: "root --help", cmd: rootCmd, args: []string{"--help"}},
		{name: "new --help", cmd: newCmd, args: []string{"new", "--help"}},
		{name: "help new", cmd: rootCmd, args: []string{"help", "new"}},
		{name: "edit -h", cmd: editCmd, args: []string{"edit", "-h"}},
		{name: "help list", cmd: rootCmd, args: []string{"help", "list"}},
		{name: "config --help (has subcommands)", cmd: configCmd, args: []string{"config", "--help"}},
		{name: "help config set (nested)", cmd: rootCmd, args: []string{"help", "config", "set"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := runCommandCapture(t, tt.cmd, append(tt.args, "--config", cfgPath))
			if err != nil {
				t.Fatalf("%v: %v", tt.args, err)
			}
			if !strings.HasSuffix(out, "\n\n"+conceptsPointer+"\n") {
				t.Errorf("help does not end with the concepts pointer:\n%s", out)
			}
			if n := strings.Count(out, conceptsPointer); n != 1 {
				t.Errorf("pointer appears %d times, want 1", n)
			}
		})
	}
}

// Errors must not drag the pointer (or usage) along.
func TestHelp_ConceptsPointerNotOnErrors(t *testing.T) {
	cfgPath := writeHelpTestConfig(t, `{}`)
	out, errOut, err := runCommandCapture(t, newCmd, []string{"new", "--no-such-flag", "--config", cfgPath})
	if err == nil {
		t.Fatal("expected an unknown flag error")
	}
	if strings.Contains(out+errOut, conceptsPointer) {
		t.Errorf("pointer printed on error: stdout %q stderr %q", out, errOut)
	}
}
