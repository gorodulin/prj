---
title: Projector
tags: [cli, cross-platform, focus, golang, links, metadata, programming, project, project-management, projector, sync]
---

# Projector (prj)

Projector is a cross-platform CLI tool for managing project folders, their metadata, and links.

It keeps every project at a permanent address; everything else may change:

- A project is any self-contained piece of work, big or tiny: a website, a
  router setup, research for a birthday gift.
- Each project has a permanent, creation-ordered ID (e.g. `p20001231a`). Use it
  to refer to the project anywhere: docs, comments, notes, chats.
- Each project lives in a folder named by its ID, in one flat projects folder
  per machine. Folders are never renamed, moved or nested, so relative paths
  between projects stay valid and one project can symlink another.
- Titles and tags live in a separate metadata folder that merges across
  machines, so a project can be known here while its folder is elsewhere.
- The links folder is a derived view, mostly for people: a topic tree you
  build, which `prj link` fills with links according to tags.

The tool explains itself: `prj help concepts` is a one-page guide to these
ideas, with advice on titles and tags and defaults for AI agents working with
your projects. `prj --help` points to it.

## Install

### Quick install (Linux, macOS, FreeBSD)

```bash
curl -sSfL https://raw.githubusercontent.com/gorodulin/prj/main/scripts/install.sh | sh
```

To install a specific version:

```bash
VERSION=0.3.0 curl -sSfL https://raw.githubusercontent.com/gorodulin/prj/main/scripts/install.sh | sh
```

Works in Docker containers (Alpine, slim, etc.). Installs to `/usr/local/bin` or `~/.local/bin`.
Shell completions for bash, zsh, and fish are installed automatically when
standard completion directories are found. Restart your shell to activate.

### macOS (Homebrew)

```bash
brew tap gorodulin/tap
brew install prj
```

Shell completions for bash, zsh, and fish are installed automatically.
Try `prj lis<Tab>` to verify. If autocompletion doesn't work, see
[Homebrew Shell Completion](https://docs.brew.sh/Shell-Completion).

### Windows (WinGet)

```
winget install gorodulin.prj
```

Requires Windows 10 1809 or later. For manual PowerShell install or
more details, see [docs/windows-distribution.md](docs/windows-distribution.md).

### From source

Requires Go 1.19+:

```bash
go install github.com/gorodulin/prj@latest
```

Or clone and build:

```bash
git clone https://github.com/gorodulin/prj.git
cd prj
make install
```

## Quick start

Run the interactive setup wizard:

```bash
prj init
```

It walks through machine identity, folders, and project ID format, and offers
a native folder picker on macOS, Linux, and Windows. Then create a project:

```bash
prj new --title "My Project"
```

If you'd rather configure manually, set the keys directly:

```bash
prj config set projects_folder /path/to/your/projects
prj config set metadata_folder /path/to/metadata
prj config set machine_name "my-laptop"
prj config set machine_id "$(uuidgen)"
```

Add `links_folder` to organize projects by topic. See below.

## Commands

### `prj list`

List every known project with its title and tags: projects with a folder on
this machine and projects known only from metadata.

```bash
prj list                    # every project, except hidden ones
prj list --local            # only projects with a folder on this machine
prj list --missing          # only metadata-only projects (no folder here)
prj list --no-hide          # include projects hidden by list_hide_tags
prj list --all              # everything, hidden included
prj list --tags wip,cli     # only projects that have all of these tags
prj list --exclude-tags done  # drop projects that have any of these tags
prj list --last 5           # the five newest (after hiding and filtering)
prj list --tags wip --last 3  # the three newest wip projects
prj list --json             # a JSON object (see Output formats)
prj list --jsonl            # one JSON object per line
```

`prj list` takes no search words: to search, use [`prj find`](#prj-find-word---tags-tags),
which is `prj list` plus a query. `prj list`, `prj find` and `prj last`
share every flag shown here.

`--tags` and `--exclude-tags` compare whole tags (`--tags experiment` does
not match a project tagged `experiments`).

`--last <N>` keeps only the N most recent projects that are left after
hiding and filtering, still printed oldest first. Recency is the creation
order encoded in project IDs.

Projects without a local folder are marked `-` in the default output and
have an empty `path`. Add `--local` when you need a folder to open.

#### Hidden projects

Projects tagged with any tag in the [`list_hide_tags`](#config) config key are
hidden from `prj list`, `prj find`, and `prj last`. Commands that take a
project ID (`info`, `path`, `edit`, `link`, …) are not affected.

```bash
prj config set list_hide_tags archived,done
prj list                    # archived and done projects are hidden
prj list --no-hide          # show them
prj list --tags archived    # explicit --tags lifts hiding for the tags it names
prj list --all              # everything, hidden included
```

`--tags` lifts hiding only for the tags it names: `--tags cli` still hides
a project tagged `archived,cli`. Search words never lift hiding.

`--local`, `--missing`, and `--all` are mutually exclusive; `--local` and
`--missing` combine with `--no-hide`.

#### What a command left out

On a terminal, a line on stderr tells you when the command left projects
out, so stdout stays clean for pipes and templates:

```
2 project(s) hidden by list_hide_tags; use --no-hide to show them
1 more not on this machine; remove --local to show them
14 more match only some of the words; write OR between words to show them
```

When nothing is found, the reason and these lines go to stderr whatever the
output is, and nothing is printed to stdout. With `--json` the same counts
are in the output itself (see below).

#### Output formats

The `--format` / `-f` flag controls output. It accepts a named format
or a Go [text/template](https://pkg.go.dev/text/template) string:

```bash
prj list                    # default template: ID, title, tags
prj list -f json            # a JSON object holding all fields (same as --json)
prj list -f jsonl           # one JSON object per line (same as --jsonl)
prj list -f '{{.ID}}'      # custom Go template
```

Default output (one project per line, colorized on TTY):
```
01J5B3GR41... + 26-04-02 prj (Golang) cli, golang
01J5B3H2K8... + 26-04-01 ZFS conversion automation, zfs
```

`--json` prints one object, the same from `prj list`, `prj find` and
`prj last`:

```json
{
  "error": null,
  "matched": 14,
  "results": [
    {
      "id": "prj20260402a",
      "title": "prj (Golang)",
      "path": "/Users/.../prj20260402a",
      "tags": ["cli", "golang"],
      "local": true,
      "has_readme": true,
      "date": "2026-04-02"
    }
  ],
  "more": [
    { "change": "add --no-hide", "extra": 2 }
  ]
}
```

| Key | Meaning |
|---|---|
| `results` | The projects, oldest first. Each is the same record `prj info --json` prints: `id`, `title`, `path` (empty without a local folder), `tags`, `local`, `has_readme`, `date`, and `datetime_utc` when the ID encodes a time of day. `date` is absent if the ID encodes none |
| `matched` | How many projects matched before `--last` cut the list. `results` holds the newest N of them |
| `more` | What one change to the command would add. `extra` counts the further projects that single change would match, counted before `--last`; only changes that add something are listed |
| `error` | `null`, or `{"code": "...", "reason": "..."}` when the command failed. The exit status is then 1 and `results` is empty |

The `change` strings are a fixed set, safe to match in scripts:

| `change` | Means |
|---|---|
| `add --no-hide` | Matching projects are hidden by `list_hide_tags` |
| `remove --local` | Matching projects have no folder on this machine |
| `remove --missing` | Matching projects have a folder on this machine |
| `join terms with OR` | Projects match some of the search words but not all (see `prj find`) |

An empty `more` does not prove that nothing else exists: each entry is one
change on its own, so a project that is both hidden and not on this machine
appears in none, and removing `--tags` or `--exclude-tags` is never
suggested.

Error codes: `invalid_query` (the search words cannot be read, or `prj list`
was given words), `invalid_argument` (a bad `--last` or `N`),
`config_load_failed`, and `scan_failed` (a folder cannot be read). Mistyped
flags are reported by the flag parser as plain text on stderr, as is a
config file that cannot be loaded when only its `list_format` asks for JSON.
Put flags before `--`: everything after it is a search word.

`--jsonl` prints the same records, one per line, and nothing else: no
`matched`, no `more`. Use `--json` when a script needs to know whether
`--last` cut the list.

#### Custom templates

Pass a Go template string to `--format`:

```bash
prj list -f '{{.ID}}'                          # just IDs
prj list -f '{{.ID}}\t{{.Title}}'              # ID and title
prj list -f '{{.Tags | join ","}}'             # comma-separated tags
prj list -f '{{.ID | green}}\t{{.Title}}'      # with color (TTY only)
prj list -f '{{if .Title}}{{.Title}}{{end}}'   # titles only, skip blanks
```

Available fields: `.ID`, `.Title`, `.Path`, `.Tags` ([]string), `.Local` and
`.HasReadme` (booleans), `.Date` (`YYYY-MM-DD`) and `.DateTimeUTC` (RFC 3339,
empty when the ID encodes a date only).

Template functions:
| Function | Example | Description |
|---|---|---|
| `join` | `{{.Tags \| join ","}}` | Join string slice with separator |
| `date` | `{{.ID \| date "YYYY-MM-DD"}}` | Extract date from project ID. Tokens: `YYYY`, `YY`, `MM`, `DD`, `HH`, `mm`, `ss` |
| `upper`, `lower` | `{{.ID \| upper}}` | Change case |
| `bold`, `dim`, `italic`, `underline` | `{{.ID \| bold}}` | Text styling (auto-disabled when piped) |
| `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white` | `{{.Title \| green}}` | Foreground color (auto-disabled when piped) |
| `brightblack`, `brightred`, `brightgreen`, `brightyellow`, `brightblue`, `brightmagenta`, `brightcyan`, `brightwhite` | `{{.Title \| brightblue}}` | Bright foreground color (`brightblack` is dark gray) |

Escape sequences `\t` and `\n` are interpreted in template strings.

Color is auto-disabled when output is piped. Force it on (or off) per
invocation with the global `--color` flag, which overrides the `color` config
field:

```bash
prj list --color=always | tail    # keep color through the pipe
prj list --color=never            # plain output even on a TTY
```

`--no-color` still works and wins over `--color`. Full precedence:
`--no-color` → `--color` → `color` config → TTY auto-detect.

#### Default format in config

Set `list_format` in config to change the default (overridden by `--format`):

```json
{
  "list_format": "{{.ID}}\t{{.Title}}"
}
```

#### Title resolution

Title is resolved from metadata if configured, otherwise from the first
`#` heading in the project's `README.md`, otherwise the project ID alone.

#### Scripting examples

```bash
# Get all project IDs
prj list -f '{{.ID}}'

# Loop over id + path pairs
prj list --local -f jsonl | jq -r '[.id, .path] | @tsv' | while IFS=$'\t' read -r id path; do
  echo "backing up $id from $path"
done

# Projects with a specific tag
prj list --tags golang -f '{{.ID}}'

# Read the JSON object
prj list --json | jq -r '.results[] | select(.has_readme | not) | .id'

# Feed IDs into another command (--local: only projects with a folder here)
prj list --local -f '{{.ID}}' | xargs -I{} prj path {}
```

### `prj find <word>... [--tags <tags>]`

Search every known project by words. It is `prj list` plus a query: same
projects, same flags, same output.

```bash
prj find moto                       # one word
prj find python gps                 # both words: more words narrow the search
prj find "gps tracker"              # the exact phrase
prj find moto OR bike OR scooter    # any of the words
prj find python gps OR php glonass  # python and gps, or php and glonass
prj find zfs --tags wip             # the word, among projects tagged wip
prj find zfs --exclude-tags done    # the word, without projects tagged done
prj find --tags wip                 # tags only
prj find zfs --last 1               # the newest match
prj find zfs --local                # only projects with a folder on this machine
prj find zfs --json                 # same output formats as list
prj find -- -foo                    # a word that starts with a dash
```

- A word matches if it appears anywhere in a project's ID, title or tags,
  whatever the letter case. `experiment` finds the tags `experiment` and
  `experiments` alike.
- A quoted phrase is matched as one piece, inside the title or inside one
  tag.
- Words next to each other must all match. You may write `and` between
  them; it changes nothing.
- `OR` separates whole searches, and the results are merged:
  `a b OR c d` means "a and b", or "c and d". There are no parentheses; to
  ask for "a or b" together with "c or d", write out the four combinations.
- `and` and `or` work in any letter case. One of them can be searched as a
  word only as part of a longer quoted phrase: `prj find "trick or treat"`.
  On its own it is always the operator, quoted or not.

At least one word or `--tags` is required.

When several words find nothing, the words may simply be too narrow
together. `prj find` says so:

```
$ prj find moto bike scooter
No projects match.
14 more match only some of the words; write OR between words to show them
```

### `prj last [<N>]`

List the N most recent projects (default 1), oldest first. It is a shorthand
for `prj list --last N` and takes the same flags apart from `--last` itself;
for the newest projects
matching some words, use `prj find <word>... --last N`.

```bash
prj last                    # the newest project
prj last 5                  # the five newest
prj last 5 --local          # the five newest with a folder on this machine
prj last 5 --tags wip       # the five newest wip projects
prj last 5 --no-hide        # include projects hidden by list_hide_tags
prj last 5 --json           # same output formats as list
```

Recency is the creation order encoded in project IDs, so `prj last 5` shows
the same projects as `prj list | tail -n 5`, but keeps `--json` output valid.
Hidden projects (see [Hidden projects](#hidden-projects)) are skipped, so
`prj last` returns the N most recent visible projects.

The newest project may have been created on another machine and have no
folder here yet. Use `--local` when a script needs a path:
`cd "$(prj last --local -f '{{.Path}}')"`.

### `prj new`

Create a new project with an auto-generated ID.

```bash
prj new                                          # folder only
prj new --title "My Project"                     # + title
prj new --title "My Project" --tags "cli,golang" # + title and tags
prj new --title "My Project" --readme            # + README.md
```

Output: `<id><TAB><path>` (tab-separated, for use in scripts).

```bash
# Use in scripts:
id=$(prj new --title "Experiment" | cut -f1)
```

`--date` registers a project that started earlier: its ID carries that date
instead of today's.

```bash
prj new --date 2019-03-14                 # day known
prj new --date "2019-03-14 15:30"         # time known
prj new --date 2019-03-14T15:30:45+02:00  # explicit UTC offset
```

- The value is read in local time unless it carries an offset. It must not
  be in the future; a year or a month alone is not accepted.
- With a date alone, the project comes after the projects that already exist
  for that day, so several projects backdated to one day keep the order in
  which you created them.
- `aYYYYMMDDb` uses only the date. `KSUID` cannot encode a time before
  2014-05-13, `ULID` and `UUIDv7` before 1970.
- Only the ID is backdated; the metadata records when you ran the command.
- Known limits:
  - Under `aYYYYMMDDb`, a value with an explicit UTC offset keeps the date
    as typed. With an offset far ahead of yours (e.g. `+14:00`), the ID can
    be dated one day after your local today.
  - With a date alone, if that day's last project was created in the final
    second of the day, the order of the two is not guaranteed.

`--readme` creates a `README.md` with YAML front matter:
```markdown
---
title: My Project
tags: [cli, golang]
---

# My Project
```

Tags should repeat the title's meaningful words, in canonical form
(`motorcycle`, not `Motorcycles`). Tag filters read only tags, never the
title.

### `prj edit [<project-id>...]`

Edit project metadata (title and/or tags). Accepts one or more IDs,
separated by spaces or commas (`prj edit a b` or `prj edit a,b`).

```bash
prj edit prj20260402a --title "New Title"           # set title
prj edit prj20260402a --set-tags "cli,golang"       # replace all tags
prj edit prj20260402a --add-tags "new-tag"          # add to existing tags
prj edit prj20260402a --remove-tags "old-tag"       # remove specific tags
prj edit prj20260402a --title "" --set-tags ""      # clear title and tags
prj edit current --add-tags "wip"                   # edit project in cwd
prj edit --add-tags "wip"                           # same: no ID means project in cwd
prj edit prj20260402a prj20260403b --add-tags wip   # bulk: same edit on many
prj edit prj20260402a --add-tags wip --dry-run      # preview without writing
```

`--set-tags` and `--add-tags`/`--remove-tags` are mutually exclusive.
`--add-tag` and `--remove-tag` are accepted as aliases of the plural flags.
`--tags` is a deprecated alias of `--set-tags` and prints a notice on stderr.
All tag operations (`--set-tags`, `--add-tags`, `--remove-tags`) apply to every ID
when multiple are given; only `--title` is rejected in bulk mode.
`current` is single-ID only. Duplicate IDs are deduped to one operation.

Output: `<id><TAB><status><TAB><title>` per project (`status` is `updated`,
`created`, or `unchanged`). Single-ID mode prints `<id><TAB><title>` for changes
and `no changes` to stderr when nothing changed.

Register a project that exists on another machine but not on this one:
```bash
prj edit prj20250101a --force --title "Remote Project" --set-tags "infra"
```

`--force` creates metadata for a project even if its folder is not
present locally. The ID must still be a valid project ID format.

Pass `--dry-run` to compute what would change without writing metadata.
Output is identical to a real run except a `DRY RUN — no metadata written`
banner is printed to stderr first. In `--json` mode the envelope carries
`"dry_run": true`.

#### `--json` envelope

Pass `--json` for a uniform JSON envelope on stdout. The shape is the same
in all modes:

```json
{
  "error": null,
  "results": [
    {
      "id": "prj20260402a",
      "status": "updated",
      "title": "New Title",
      "path": "/Users/.../prj20260402a",
      "local": true,
      "tags": ["cli", "golang"],
      "tags_added": ["golang"],
      "tags_removed": []
    }
  ],
  "errors": []
}
```

- `error` is `null` on success or a `{code, reason}` object for invocation
  errors (e.g. `title_unsupported_in_bulk`, `flags_conflict`,
  `no_flags_provided`, `config_load_failed`). When set, `results` and `errors`
  are empty.
- `results[]` holds one entry per processed ID.
- `errors[]` holds per-ID failures (`invalid_id_format`, `unknown_id`,
  `current_unsupported_in_bulk`, `metadata_io_failed`).
- Exit code is `1` if `error` is set or `errors[]` is non-empty, else `0`.
- Purge messages still go to stderr; the `no changes` stderr line is
  suppressed (status `unchanged` conveys it).

Pass `--jsonl` for line-oriented output: one JSON record per project on
stdout, plus one `{"id":"…","error":{"code":"…","reason":"…"}}` line per
per-ID failure. Top-level invocation errors collapse to a single error
line. Mutually exclusive with `--json`. In `--jsonl` mode there is no
envelope and no `dry_run` field; dry-run state is signaled only by the
stderr `DRY RUN — no metadata written` banner.

### `prj info [<project-id>...]`

Display project details. Accepts one or more IDs, separated by spaces or
commas; with no arguments, shows the project containing the current working
directory.

```bash
prj info                                    # project in cwd
prj info prj20260402a                       # human-readable
prj info prj20260402a prj20260403b          # multiple projects, blank-line separated
prj info current                            # project in cwd, explicit form
prj info prj20260402a --json                # JSON envelope
prj info prj20260402a prj20260403b --jsonl  # one JSON object per line
```

Human-mode bulk output prints each project's block in order, separated by
a blank line. Unknown IDs go to stderr; the command exits 1 on any
per-ID failure (partial failure mirrors `prj edit`).

#### `--json` envelope

Pass `--json` for a uniform JSON envelope on stdout. The shape matches
`prj edit --json`:

```json
{
  "error": null,
  "results": [
    {
      "id": "prj20260402a",
      "title": "My Project",
      "path": "/Users/.../prj20260402a",
      "tags": ["cli", "golang"],
      "local": true,
      "has_readme": true,
      "date": "2026-04-02"
    }
  ],
  "errors": []
}
```

- `error` is `null` on success or `{code, reason}` for invocation errors
  (e.g. `config_load_failed`). When set, `results` and `errors` are empty.
- `results[]` holds one entry per resolved ID. `date` is omitted when the
  ID format has no embedded timestamp; `datetime_utc` is omitted for the
  date-only `aYYYYMMDDb` format.
- `errors[]` holds per-ID failures (`invalid_id_format`, `unknown_id`).
- Exit code is `1` if `error` is set or `errors[]` is non-empty, else `0`.

**Breaking change:** prior releases emitted a flat project object for
single-ID `info --json`. Scripts that read it should now use
`.results[0]`. Error responses also use the structured envelope
(`error.code`, `error.reason`) instead of `{"error":"<msg>"}`.

#### `--jsonl`

Pass `--jsonl` for line-oriented output: one JSON record per project on
stdout, plus one `{"id":"…","error":{"code":"…","reason":"…"}}` line per
per-ID failure. Mutually exclusive with `--json`.

### `prj link [<project-id>...]`

Sync project links in a user-organized folder tree. Several IDs can be
separated by spaces or commas.

```bash
prj link                    # sync all projects
prj link prj20260402a         # sync one project only
prj link prj20260402a prj20260403b  # sync several projects
prj link current            # sync project in cwd (single ID only)
prj link prj20260402a --json  # machine-readable result
prj link --dry-run          # preview changes
prj link --verbose          # include unchanged links in output
prj link --all              # include metadata-only projects
prj link --kind symlink     # override link type
prj link --warn-unplaced    # list projects with no matching placement
```

You organize the link tree yourself — create folders for topics you care
about. `prj link` then places a link for each project into the folders
that match its tags. Folder names are converted to tags
(e.g. `"Photo & Video"` becomes two tags: `photo` and `video`; names are
split on ` & `, lowercased, and spaces become underscores).

A project is linked in the deepest matching folder of every matching
branch, so it can appear in several places. A subfolder is reached only
through matching parents: for `Programming/golang/`, tag the project both
`programming` and `golang`. If no folder matches a project's tags and a
fallback folder exists (see `link_sink_name` in [Config](#config)), the
project is placed there instead.

Tags listed in `link_exclusive_tags` make their folders exclusive. With
`prj config set link_exclusive_tags archived` and an `Archived/` folder in
the tree, a project tagged `archived` is linked only in or below that
folder and its links elsewhere are removed on the next `prj link`. Without
such a folder, placement is unchanged.

With several IDs, an invalid or unknown ID is reported per ID, the others
are still synced, and the exit code is 1.

Output shows what changed:
```
+ Programming/golang/prj (Golang)       → prj20260402a
- Photos/Old Holiday                    (prj20250101a)
~ Work/cli/prj (Golang)                → prj20260402a (wrong kind: want symlink)

2 created, 1 removed, 1 replaced
```

Only links created by Projector are touched. Regular files and directories
in the link tree are never modified.

#### `--json` and `--jsonl`

`--json` prints the same envelope as `prj edit` and `prj info`, grouped per
project, plus a `summary`:

```json
{
  "error": null,
  "dry_run": true,
  "results": [
    {
      "id": "prj20260402a",
      "placed": true,
      "links": [
        {"path": "Old/prj (Golang)", "action": "removed"},
        {"path": "Programming/golang/prj (Golang)", "action": "created"},
        {"path": "Work/cli/prj (Golang)", "action": "conflict", "detail": "blocked by regular file"}
      ]
    }
  ],
  "errors": [],
  "summary": {"created": 1, "removed": 1, "replaced": 0, "conflicts": 1, "unchanged": 0}
}
```

- `path` is relative to `links_folder` and always uses `/`. `action` is one
  of `created`, `removed`, `replaced`, `conflict`, `unchanged`.
- Unchanged links are listed only with `--verbose`; `summary.unchanged`
  always counts them.
- `placed` tells whether the project matched any folder in this run, so a
  project with nothing to change can be told apart from an unplaced one.
- `results[]` holds every project with a listed link and every requested ID;
  with `--warn-unplaced` also every unplaced project.
- `dry_run` appears only with `--dry-run`; the actions are then previews.
- Exit code is `1` if `error` is set or `errors[]` is non-empty. Conflicts
  alone do not fail the command.

`--jsonl` prints one result object per line, then one error line per failed
ID, without envelope or summary. See
[docs/link-system.md](docs/link-system.md#json-output) for the error codes.

See [docs/link-system.md](docs/link-system.md) for the full design.

### `prj path [<project-id>]`

Print the full path to a project folder.

```bash
prj path prj20260402a            # /Users/.../projects/prj20260402a
prj path                         # path of project in cwd
cd "$(prj path)"                 # jump to project root from anywhere inside it
prj path current                 # path of project in cwd, explicit form
prj path prj20260402a --strict   # error if folder doesn't exist
```

Default: prints the path for any valid ID, warns on stderr if the folder doesn't exist locally. Useful as a path builder in scripts.

`--strict`: exits with error code 1 if the folder doesn't exist. Use in scripts that need the folder to be present.

```bash
# Path builder (always succeeds for valid IDs):
dir=$(prj path prj20250101a)

# Strict (fails if not synced):
dir=$(prj path prj20250101a --strict) || echo "not synced"
```

Invalid ID format always errors regardless of `--strict`.

### `prj fixrefs <project-id> [<project-id>...]`

Repair cross-project symlinks inside project folders, rewriting their targets
as machine-independent relative paths. Several IDs can be separated by spaces
or commas.

Stable sibling paths let you symlink one project from another (e.g. a playbook
project pointing at a shared Ansible-role project). When such links are created
with absolute paths, they break after syncing to a machine with a different
folder layout. `prj fixrefs` scans a project recursively for symlinks whose
target references a sibling project and rebuilds the path before the project ID
as a correct relative path. The suffix after the project ID is preserved.

```bash
prj fixrefs prj20260402a              # preview (dry-run by default)
prj fixrefs prj20260402a --apply      # rewrite the symlinks
prj fixrefs prj20260402a --verbose    # also list unchanged symlinks
prj fixrefs current                   # scan project in cwd
prj fixrefs prj20260402a prj20260401b # scan several projects
```

A symlink is a candidate only when its target contains **exactly one** path
component that is a valid project ID for the configured `project_id_type`.
Targets with no project ID, two or more project IDs (ambiguous), or a foreign
ID format are left untouched. The target does not need to exist. Only symlinks
are modified — regular files and directories are never touched.

Default is a dry-run preview; pass `--apply` to perform the rewrites. The
operation is interruptible (Ctrl-C stops before any change). Output shows each
changed link as `~ <link>  <old> → <new>` and a summary line; exit code is `1`
on any error.

`fixrefs` requires `project_id_type` to be configured (without it, no project
IDs are recognizable). It is unrelated to `prj link`, which manages the
separate links *tree*.

## Config

### `prj config`

View and modify configuration from the command line.

```bash
prj config set projects_folder /path/to/projects
prj config set metadata_folder /path/to/metadata
prj config get projects_folder       # print a single value
prj config list                      # show all keys and values
prj config path                      # print config file location
```

Config file location (auto-detected per platform):
- macOS: `~/Library/Application Support/prj/config.json`
- Linux/BSD: `~/.config/prj/config.json`
- Windows: `%AppData%\prj\config.json`

Only `projects_folder` is required. All other fields are optional and
enable additional features.

```json
{
  "projects_folder": "/path/to/projects",
  "metadata_folder": "/path/to/metadata",
  "list_format": "{{.ID}}\t{{.Title}}",
  "links_folder": "/path/to/links",
  "link_kind": "symlink",
  "link_title_format": "{{.ID}} {{.Title}}",
  "link_sink_name": "unsorted",
  "project_id_type": "aYYYYMMDDb",
  "project_id_prefix": "prj",
  "machine_name": "Newton",
  "machine_id": "newton",
  "color": "auto",
  "list_hide_tags": ["archived", "done"],
  "link_exclusive_tags": ["archived"]
}
```

| Field | Description |
|---|---|
| `projects_folder` | **(required)** Root directory containing project folders |
| `metadata_folder` | Root directory for project metadata (titles, tags, edit history). Metadata directories are named `<project-id>_meta` |
| `project_id_type` | ID format for new projects: `ULID` (default), `UUIDv7`, `KSUID`, `aYYYYMMDDb`. See [Choosing a project ID format](#choosing-a-project-id-format) |
| `project_id_prefix` | Prefix for `aYYYYMMDDb` IDs: 1-5 lowercase letters, optionally followed by `-` or `_` (default: `prj`). Ignored by other formats |
| `machine_name` | Human-readable name for this machine (recorded in metadata) |
| `machine_id` | Machine identifier (recorded in metadata). Up to 36 characters, `[a-zA-Z0-9_.-]` only |
| `retention_days` | Automatically delete metadata entries older than N days. 0 = disabled (default) |
| `links_folder` | Root of the folder tree for `prj link` |
| `link_kind` | Link type: `symlink` (default) or `finder-alias` |
| `link_title_format` | Go template for link names. Fields: `{{.Title}}`, `{{.ID}}`. Supports same functions as `list_format` (`date`, `upper`, `lower`, etc.). Old `{token}` syntax is auto-migrated |
| `list_format` | Default output format for `prj list`: `json`, `jsonl`, or a Go template (e.g. `"{{.ID}}\t{{.Title}}"`). Overridden by `--format` flag |
| `link_sink_name` | Fallback folder name for projects that match no tag-based folder (empty = disabled) |
| `list_hide_tags` | Projects with any of these tags are hidden from `prj list`, `prj find`, and `prj last` unless `--no-hide`, `--all`, or a matching `--tags` is given. Stored as a JSON array; set with a comma-separated list (`prj config set list_hide_tags archived,done`), clear with `prj config set list_hide_tags ""`. Tags are lowercased and `#` is stripped. Unset = nothing hidden |
| `link_exclusive_tags` | Tags whose folders are exclusive in the links tree: a project that lands in or below a folder matching one of these tags is linked only there. Same value format as `list_hide_tags`. Unset = no exclusive folders |
| `color` | Colored output mode: `auto` (default, on when stdout is a TTY), `always`, or `never`. Overridden per-invocation by the global `--color=auto\|always\|never` flag; the global `--no-color` flag overrides both. Precedence: `--no-color` → `--color` → this config field → TTY auto-detect |

## Metadata

The metadata folder stores project titles, tags, and their edit history.
It is separate from the projects folder — configure it via
`prj config set metadata_folder /path/to/metadata`.

With metadata configured, you can:
- See titles and tags in `prj list` output
- Edit titles and tags with `prj edit`
- List projects that aren't present on this machine (`prj list --missing`)

### Syncing across machines

Projector does not sync files itself. Use a file sync tool (Resilio Sync,
Syncthing, etc.) to sync `projects_folder` and `metadata_folder` across
machines. Metadata folders from different machines can be merged freely —
just combine their contents into one folder.

See [docs/metadata-system.md](docs/metadata-system.md) for the internal design.

### Automatic cleanup

Metadata files accumulate over time but are tiny (~1KB each). To
automatically delete old entries, set `retention_days` in config:

```json
{ "retention_days": 180 }
```

Cleanup runs after `prj new` and `prj edit`. At least 2 entries per
project are always kept. Disabled by default.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Error (invalid args, missing config, folder creation failed, etc.) |

Warnings (e.g. missing project folder in non-strict mode) go to stderr but don't affect the exit code.

## Choosing a project ID format

Every project folder is named by its ID. Once you pick a format, all future
projects use it and existing folders stay as they are — there are no aliases
or migration tools. Choose carefully.

Set the format via `project_id_type` in config. Default: `ULID`.

### Comparison

| | ULID | UUIDv7 | KSUID | aYYYYMMDDb |
|---|---|---|---|---|
| Example | `01J5B3GR41TSV4RRPQD3NGHX42` | `01932c07-a9c3-7b2a-8f1a-6b3c9d4e5f67` | `2E8JwMKbBEgHvAsD9kNLRqpTiS0` | `prj20260402a` |
| Length | 26 | 36 (with dashes) | 27 | 12-16 |
| Characters | `0-9 A-Z` (no I, L, O, U) | `0-9 a-f` + dashes | `0-9 A-Z a-z` | `a-z 0-9 - _` |
| Time precision | Milliseconds | Milliseconds | Seconds | Day |
| Lexicographic sort | Yes | Yes | Yes | Yes |
| Case-sensitive | No | No | **Yes** | No |
| Globally unique | Yes | Yes | Yes | No (needs collision check) |
| Filesystem-safe | All OS | All OS | **Rare risk on case-insensitive FS** | All OS |

### Recommendations

**ULID** (default) — best general-purpose choice. Short, case-insensitive,
globally unique without collision checks. Safe on macOS (APFS/HFS+) and
Windows (NTFS) which are case-insensitive by default. Crockford Base32
avoids ambiguous characters (0/O, 1/I/L).

**aYYYYMMDDb** — the best choice for personal projects. Human-friendly,
date-based, short and readable (`prj20260402a`). You can create folders
by hand and instantly see when a project was started. The prefix is
configurable via `project_id_prefix` (default: `prj`). Proven in practice
over 20 years of personal project management. Not globally unique across
machines — requires scanning existing IDs to avoid collisions. The date is
your local calendar date, shown as written on every machine; a new ID takes
the suffix after the highest one of its day, never a free one below it.

**UUIDv7** — use if your tooling expects standard UUIDs. Same time precision
as ULID but longer (36 chars with dashes).

**KSUID** — use with caution. Mixed-case Base62 means `2E8Jw` and `2e8jw`
are different IDs but point to the same folder on macOS and Windows.
Only safe on case-sensitive filesystems (Linux ext4, ZFS). Collision risk
is extremely low in practice.

## Development

```bash
make help     # show all targets
make build    # compile
make check    # test + lint
make cover    # HTML coverage report
make cross    # cross-compile all platforms
```
