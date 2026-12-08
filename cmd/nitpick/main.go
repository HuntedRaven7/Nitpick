// Command nitpick is a terminal review tool for agent-written diffs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/plugin"
	"github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

func main() {
	fs := flag.NewFlagSet("nitpick", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { writeHelp(os.Stdout) }
	flags := registerFlags(fs)

	reviewFlag, configFlag := flags.review, flags.config
	dryRun, addPlugin := flags.dryRun, flags.addPlugin
	listPlugins, removePlugin := flags.listPlugins, flags.removePlugin
	exportFlag, versionFlag := flags.export, flags.version
	logFile := flags.logFile

	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}
	var logErr error
	diag, logErr = openDiagnostics(*logFile)
	if logErr != nil {
		fmt.Fprintln(os.Stderr, "nitpick:", logErr)
		os.Exit(2)
	}
	diag.log("info", "start", nil)
	if *versionFlag {
		fmt.Println(versionLine())
		return
	}

	pluginActions := 0
	if *addPlugin != "" {
		pluginActions++
	}
	if *listPlugins {
		pluginActions++
	}
	if *removePlugin != "" {
		pluginActions++
	}
	if pluginActions > 0 {
		diag.log("info", "plugin", map[string]any{"add": *addPlugin, "list": *listPlugins, "remove": *removePlugin})
		pluginCommand(*addPlugin, *listPlugins, *removePlugin)
		return
	}

	if args := fs.Args(); len(args) > 0 {
		switch args[0] {
		case "init":
			path, err := subcommandConfig("init", args[1:], *configFlag)
			if err != nil {
				if errors.Is(err, flag.ErrHelp) {
					return
				}
				fail(err)
			}
			diag.log("info", "init", map[string]any{"config": path})
			if err := runInit(path, osFS{}, os.Stdout); err != nil {
				fail(err)
			}
			return
		case "doctor":
			path, fix, err := subcommandDoctor(args[1:], *configFlag)
			if err != nil {
				if errors.Is(err, flag.ErrHelp) {
					return
				}
				fail(err)
			}
			diag.log("info", "doctor", map[string]any{"config": path, "fix": fix})
			runDoctorOptions(path, fix, osFS{}, os.Stdout)
			return
		case "config":
			if len(args) < 2 || args[1] != "check" {
				fail(fmt.Errorf("usage: nitpick config check [--config <path>]"))
			}
			path, err := subcommandConfig("config check", args[2:], *configFlag)
			if err != nil {
				if errors.Is(err, flag.ErrHelp) {
					return
				}
				fail(err)
			}
			if err := runConfigCheck(path, fs, os.Stdout); err != nil {
				fail(err)
			}
			return
		case "completion":
			if len(args) != 2 {
				fail(fmt.Errorf("usage: nitpick completion bash|zsh|fish"))
			}
			if err := runCompletion(args[1], fs, os.Stdout); err != nil {
				fail(err)
			}
			return
		default:
			fail(fmt.Errorf("unknown command %q (see --help)", args[0]))
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	root, err := gitx.RepoRoot(cwd)
	if err != nil {
		fail(err)
	}

	cfg, err := config.Load(*configFlag)
	if err != nil {
		fail(err)
	}
	diag.log("info", "config", map[string]any{"path": *configFlag})
	cfg.Apply()

	source, selector, err := effectiveSource(fs, cfg.Defaults, flags)
	if err != nil {
		fail(err)
	}
	diag.log("info", "source", map[string]any{"source": string(source)})

	draftPath := *reviewFlag
	if draftPath == "" {
		draftPath = ui.DefaultDraftPath(root)
	}
	saved, err := review.Load(draftPath)
	if err != nil {
		fail(err)
	}

	if *exportFlag != "" {
		markdown, patch, err := review.ExportTo(*exportFlag, saved)
		if err != nil {
			fail(err)
		}
		fmt.Printf("exported %s\n%s\n", markdown, patch)
		return
	}

	m := ui.New(root, draftPath, saved, *dryRun, source, selector)
	keys, err := config.ResolveKeyMap(cfg.Keys)
	if err != nil {
		fail(err)
	}
	if err := m.SetKeys(keys); err != nil {
		fail(err)
	}
	m.SetDefaultAgent(cfg.Defaults.Agent)
	m.SetRememberLastUsed(cfg.RememberLastUsed)
	m.SetFavorites(cfg.Favorites)
	var templates []review.Template
	for _, t := range cfg.Templates {
		templates = append(templates, review.Template{Label: t.Label, Body: t.Body})
	}
	m.SetTemplates(templates)
	m.SetCommentTypes(cfg.CommentTypes)
	m.SetEditor(cfg.Editor)

	p := tea.NewProgram(m)
	diag.log("info", "tui", map[string]any{"draft": draftPath, "dry_run": *dryRun})
	if _, err := p.Run(); err != nil {
		fail(err)
	}
}

// effectiveSource resolves the diff source and selector from flags and config.
// An explicit --pr implies PR even when the config sets another default source.
func effectiveSource(fs *flag.FlagSet, defaults config.Defaults, flags cliFlags) (gitx.Source, string, error) {
	explicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "source" {
			explicit = true
		}
	})
	value := *flags.source
	// --pr implies PR even when the config names another default source.
	if !explicit && *flags.pr == "" {
		value = defaults.Source
	}
	var source gitx.Source
	switch value {
	case "":
	case "working-tree":
		source = gitx.WorkingTree
	case "staged":
		source = gitx.Staged
	case "ref":
		source = gitx.Ref
	case "pr":
		source = gitx.PR
	default:
		return "", "", fmt.Errorf("unknown --source %q (want working-tree, staged, ref, or pr)", value)
	}
	selector := *flags.ref
	if selector == "" && source == gitx.Ref {
		selector = defaults.Ref
	}
	if *flags.pr != "" {
		if source != "" && source != gitx.PR {
			return "", "", fmt.Errorf("--pr cannot be combined with --source=%s", source)
		}
		source, selector = gitx.PR, *flags.pr
	}
	return source, selector, nil
}

// subcommandConfig parses flags that follow a subcommand. The main flag set
// stops at the first positional argument, so `nitpick --config x doctor` and
// `nitpick doctor --config x` both work.
func subcommandConfig(name string, args []string, fallback string) (string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("config", fallback, "path to the TOML config file")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeHelp(os.Stdout)
			return "", flag.ErrHelp
		}
		return "", err
	}
	if rest := fs.Args(); len(rest) > 0 {
		return "", fmt.Errorf("%s: unexpected argument %q", name, rest[0])
	}
	return *path, nil
}

// subcommandDoctor parses the doctor subcommand's flags. It mirrors
// subcommandConfig so `--config` works before or after the command.
func subcommandDoctor(args []string, fallback string) (string, bool, error) {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("config", fallback, "path to the TOML config file")
	fix := fs.Bool("fix", false, "repair safe problems and report the rest")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeHelp(os.Stdout)
			return "", false, flag.ErrHelp
		}
		return "", false, err
	}
	if rest := fs.Args(); len(rest) > 0 {
		return "", false, fmt.Errorf("doctor: unexpected argument %q", rest[0])
	}
	return *path, *fix, nil
}

// pluginCommand handles plugin management before repo-root resolution, so
// plugins can be installed outside a checkout.
func pluginCommand(add string, list bool, remove string) {
	switch {
	case add != "":
		if pluginURL(add) {
			id, commit, err := plugin.InstallRemote(add, plugin.Dir())
			if err != nil {
				fail(err)
			}
			fmt.Printf("installed plugin %s at %s from %s\n", id, commit, add)
			return
		}
		p, err := plugin.Install(add)
		if err != nil {
			fail(err)
		}
		fmt.Printf("installed plugin %s (%s)\n", p.ID, p.Name)
	case list:
		installed, err := plugin.Installed()
		if err != nil {
			fail(err)
		}
		if len(installed) == 0 {
			fmt.Println("no plugins installed")
			return
		}
		for _, p := range installed {
			fmt.Printf("%s\t%s\t%s\n", p.ID, p.Name, p.Command)
		}
	case remove != "":
		if err := plugin.Remove(remove); err != nil {
			fail(err)
		}
		fmt.Printf("removed plugin %s\n", remove)
	}
}

// pluginURL reports whether add is a remote git URL rather than a local path.
func pluginURL(add string) bool {
	return strings.HasPrefix(add, "https://") || strings.HasPrefix(add, "file://")
}

func fail(err error) {
	diag.log("error", "fatal", map[string]any{"error": err.Error()})
	fmt.Fprintln(os.Stderr, "nitpick:", err)
	os.Exit(1)
}
