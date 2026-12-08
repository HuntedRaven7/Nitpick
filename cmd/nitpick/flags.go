package main

import (
	"flag"

	"github.com/HuntedRaven7/nitpick/internal/config"
)

type cliFlags struct {
	source       *string
	ref          *string
	pr           *string
	review       *string
	config       *string
	dryRun       *bool
	addPlugin    *string
	listPlugins  *bool
	removePlugin *string
	export       *string
	version      *bool
	logFile      *string
}

// registerFlags is the single source of truth for CLI flags, shared by the
// parser, help page and shell completions.
func registerFlags(fs *flag.FlagSet) cliFlags {
	return cliFlags{
		source:       fs.String("source", "", "diff source: working-tree, staged, ref, or pr"),
		ref:          fs.String("ref", "", "ref to compare with HEAD when --source=ref"),
		pr:           fs.String("pr", "", "GitHub PR number or URL to review (implies --source=pr)"),
		review:       fs.String("review", "", "path to the saved review draft"),
		config:       fs.String("config", config.DefaultPath(), "path to the TOML config file"),
		dryRun:       fs.Bool("dry-run", false, "build the prompt but do not send it to an agent"),
		addPlugin:    fs.String("add-plugin", "", "install an agent plugin from a local git repository or https URL"),
		listPlugins:  fs.Bool("list-plugins", false, "list installed agent plugins"),
		removePlugin: fs.String("remove-plugin", "", "remove an installed agent plugin by ID"),
		export:       fs.String("export", "", "write export.md and export.patch into <dir> and exit"),
		version:      fs.Bool("version", false, "print version, commit and build date"),
		logFile:      fs.String("log-file", "", "write structured JSON-lines diagnostics to <path>"),
	}
}
