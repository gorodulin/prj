package cmd

import (
	_ "embed"
	"strings"

	"github.com/gorodulin/prj/internal/config"
	"github.com/gorodulin/prj/internal/project"
	"github.com/spf13/cobra"
)

// conceptsText is the body of "prj help concepts". The {{ID}} placeholder
// is replaced with an example project ID in the configured format.
//
//go:embed concepts.txt
var conceptsText string

// exampleIDPlaceholder marks where help texts show an example project ID.
const exampleIDPlaceholder = "{{ID}}"

// helpTextWidth is the column limit for help texts.
const helpTextWidth = 78

// Fixed sample IDs shown in help, one per project ID format. The ULID and
// UUIDv7 samples encode 2000-12-31, matching the aYYYYMMDDb sample date.
const (
	sampleAYMDbSuffix = "20001231a"
	sampleULID        = "00WF181P007Z3K9QX4M2A8RT6B"
	sampleUUIDv7      = "00e3c280-d800-7a31-9c4e-5b2f8d6017ca"
	sampleKSUID       = "0ujtsYcgvSTl8PAuAdqWYSMnLOv"
)

// conceptsCmd is a help topic: it has no Run function, so cobra lists it
// under "Additional help topics" and "prj help concepts" prints its Long.
var conceptsCmd = &cobra.Command{
	Use:   "concepts",
	Short: "Core ideas: IDs, flat folder, metadata, links (read this first)",
	Long:  renderConcepts(defaultSampleProjectID()),
}

func init() {
	rootCmd.AddCommand(conceptsCmd)
}

// sampleProjectID returns the fixed example ID for the given project ID
// format. Unknown formats (or an invalid aYYYYMMDDb prefix) get the sample
// of the built-in default format.
func sampleProjectID(idType, prefix string) string {
	switch idType {
	case project.FormatAYMDb:
		if project.IsValidPrefix(prefix) {
			return prefix + sampleAYMDbSuffix
		}
	case project.FormatUUIDv7:
		return sampleUUIDv7
	case project.FormatKSUID:
		return sampleKSUID
	case project.FormatULID:
		return sampleULID
	}
	return defaultSampleProjectID()
}

// defaultSampleProjectID returns the sample ID of the built-in default
// project ID format.
func defaultSampleProjectID() string {
	if config.DefaultProjectIDType == project.FormatAYMDb {
		return config.DefaultProjectIDPrefix + sampleAYMDbSuffix
	}
	return sampleProjectID(config.DefaultProjectIDType, config.DefaultProjectIDPrefix)
}

// helpExampleProjectID returns the example ID to show in help, in the
// project ID format configured on this machine. Help must never fail, so a
// config that cannot be loaded silently yields the default format's sample.
func helpExampleProjectID() string {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return defaultSampleProjectID()
	}
	return sampleProjectID(cfg.ProjectIDType, cfg.ProjectIDPrefix)
}

// renderConcepts returns the concepts text with the example ID filled in.
func renderConcepts(exampleID string) string {
	return strings.ReplaceAll(conceptsText, exampleIDPlaceholder, exampleID)
}

// fillExampleID replaces the example ID placeholder in text and re-wraps
// any "- " list item that the substitution pushed past width columns.
// Items that still fit keep their original line breaks.
func fillExampleID(text, exampleID string, width int) string {
	lines := strings.Split(strings.ReplaceAll(text, exampleIDPlaceholder, exampleID), "\n")
	var out []string
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "- ") {
			out = append(out, lines[i])
			i++
			continue
		}
		// A list item: its first line plus the indented lines that follow.
		end := i + 1
		for end < len(lines) && strings.HasPrefix(lines[end], "  ") {
			end++
		}
		item := lines[i:end]
		if tooWide(item, width) {
			item = wrapListItem(item, width)
		}
		out = append(out, item...)
		i = end
	}
	return strings.Join(out, "\n")
}

func tooWide(lines []string, width int) bool {
	for _, l := range lines {
		if len([]rune(l)) > width {
			return true
		}
	}
	return false
}

// wrapListItem re-flows the words of a "- " list item to width columns,
// indenting continuation lines by two spaces. A single word longer than the
// width stays on its own line. "e.g." is kept on the same line as the
// example that follows it.
func wrapListItem(item []string, width int) []string {
	var words []string
	glue := false
	for _, w := range strings.Fields(strings.TrimPrefix(strings.Join(item, " "), "- ")) {
		if glue {
			words[len(words)-1] += " " + w
		} else {
			words = append(words, w)
		}
		glue = strings.HasSuffix(w, "e.g.")
	}
	var out []string
	line := "-"
	for _, w := range words {
		if line != "-" && line != " " && len([]rune(line))+1+len([]rune(w)) > width {
			out = append(out, line)
			line = " "
		}
		line += " " + w
	}
	return append(out, line)
}
