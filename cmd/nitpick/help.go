package main

import (
	"fmt"
	"io"
)

// version, commit and date are replaced by GoReleaser ldflags. The defaults
// keep `go build ./cmd/nitpick` useful for development.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func versionLine() string {
	return fmt.Sprintf("nitpick %s (commit %s, built %s)", version, commit, date)
}

const helpText = `Nitpick reviews agent-written diffs in the terminal.

Usage:
  nitpick [flags] [command]

Commands:
  init                  write a commented starter config (no overwrite)
  doctor [--fix]        show detected agents, paths, config and plugin state
  config check          validate TOML config and print effective settings
  completion <shell>    generate completions for bash, zsh or fish

Review flags:
  --source <name>       diff source: working-tree, staged, ref, or pr
  --ref <ref>           ref to compare with HEAD when --source=ref
  --pr <number|url>     GitHub PR to review (implies --source=pr)
  --review <path>       path to a saved review draft
  --dry-run             build the review prompt but do not send it

Output flags:
  --log-file <path>    write structured JSON-lines diagnostics to <path>
  --export <dir>        write export.md and export.patch into <dir> and exit
  --version             print version, commit and build date and exit
  --help                show this help

Config and plugin flags:
  --config <path>       TOML config file (default: user config directory)
  --add-plugin <src>    install an agent plugin from a local git repository or https URL
  --list-plugins        list installed agent plugins
  --remove-plugin <id>  remove an installed agent plugin

Examples:
  nitpick                                    review working-tree changes
  nitpick --source=staged                     review staged changes
  nitpick --source=ref --ref=HEAD~2            review two commits back
  nitpick --pr=https://github.com/org/repo/pull/7
  nitpick --dry-run --review=.nitpick/review.json
  nitpick --export=./review-output            export the saved draft and exit
  nitpick doctor                              diagnose agents and paths
  nitpick doctor --fix                        create a missing config dir
  nitpick init                                write a starter config to the user config dir
  nitpick --log-file=./nitpick.log            record structured diagnostics to a file
  nitpick config check                        inspect effective settings
  nitpick completion bash > nitpick.bash      install shell completions
`

func writeHelp(w io.Writer) {
	fmt.Fprint(w, helpText)
}
