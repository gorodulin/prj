package cmd

import (
	"fmt"
	"os"
	"slices"

	"github.com/spf13/cobra"
	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/format"
)

// version is set via ldflags at build time.
var version = "dev"

var (
	cfgFile   string
	noColor   bool
	colorMode string
)

// rootLongTemplate is the root help text. The {{ID}} placeholder is replaced
// with an example project ID in the configured format (see fillExampleID).
const rootLongTemplate = `prj keeps every project at a permanent address; everything else may change.

- A project is any self-contained piece of work, big or tiny: a website, a
  router setup, research for a birthday gift.
- Each project has a permanent, creation-ordered ID (e.g. {{ID}}). Use it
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
More:   prj help concepts`

// conceptsPointer closes every help output except the concepts topic itself.
const conceptsPointer = `New to prj? Read "prj help concepts" first.`

// helpTemplate is cobra's default help template plus the concepts pointer.
// The pointer lives here rather than in the usage template so it never
// shows up in usage printed after an error.
const helpTemplate = `{{with (or .Long .Short)}}{{. | trimTrailingWhitespaces}}

{{end}}{{if or .Runnable .HasSubCommands}}{{.UsageString}}{{end}}{{if ne .Name "concepts"}}
` + conceptsPointer + `
{{end}}`

var rootCmd = &cobra.Command{
	Use:   "prj",
	Short: "Projector: permanent IDs, metadata and topic links for project folders",
	Long:  fillExampleID(rootLongTemplate, defaultSampleProjectID(), helpTextWidth),
	// Cobra runs only the NEAREST PersistentPreRunE in the command chain.
	// If a subcommand ever defines its own, it must call this validation
	// (or cobra.EnableTraverseRunHooks must be revisited).
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("color") && !slices.Contains(format.ValidColorModes, colorMode) {
			return fmt.Errorf("--color %q is not recognized (use %s)",
				colorMode, config.JoinQuoted(format.ValidColorModes))
		}
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: $UserConfigDir/prj/config.json)")
	rootCmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "disable colored output")
	rootCmd.PersistentFlags().StringVar(&colorMode, "color", "", "color output mode: auto, always, or never (overrides config)")
	rootCmd.Version = version
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true

	// Define --help now rather than lazily: cobra resolves the command
	// before it adds the flag, and would otherwise take the flag after
	// --help for its value ("prj --help --config x" failed with
	// "unknown command x").
	rootCmd.InitDefaultHelpFlag()

	// Subcommands inherit both the template and the help function.
	rootCmd.SetHelpTemplate(helpTemplate)
	defaultHelp := rootCmd.HelpFunc()
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		// Example IDs follow the configured project ID format. --config is
		// parsed by the time help runs, so it is resolved here, not in init.
		exampleID := helpExampleProjectID()
		rootCmd.Long = fillExampleID(rootLongTemplate, exampleID, helpTextWidth)
		conceptsCmd.Long = renderConcepts(exampleID)
		defaultHelp(cmd, args)
	})
}
