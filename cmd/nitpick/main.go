// Command nitpick is a terminal review tool for agent-written diffs.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/plugin"
	"github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

func main() {
	sourceFlag := flag.String("source", "", "diff source: working-tree, staged, ref, or pr")
	refFlag := flag.String("ref", "", "ref to compare with HEAD when --source=ref")
	prFlag := flag.String("pr", "", "GitHub PR number or URL to review (implies --source=pr)")
	reviewFlag := flag.String("review", "", "path to the saved review draft")
	configFlag := flag.String("config", config.DefaultPath(), "path to the TOML config file")
	dryRun := flag.Bool("dry-run", false, "build the prompt but do not send it to an agent")
	addPlugin := flag.String("add-plugin", "", "install an agent plugin from a local git repository")
	listPlugins := flag.Bool("list-plugins", false, "list installed agent plugins")
	removePlugin := flag.String("remove-plugin", "", "remove an installed agent plugin by ID")
	flag.Parse()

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
		if pluginActions > 1 {
			fail(fmt.Errorf("--add-plugin, --list-plugins and --remove-plugin are mutually exclusive"))
		}
		pluginCommand(*addPlugin, *listPlugins, *removePlugin)
		return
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
	cfg.Apply()

	sourceFlagValue := *sourceFlag
	if sourceFlagValue == "" {
		sourceFlagValue = cfg.Defaults.Source
	}
	var source gitx.Source
	switch sourceFlagValue {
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
		fail(fmt.Errorf("unknown --source %q (want working-tree, staged, ref, or pr)", sourceFlagValue))
	}

	draftPath := *reviewFlag
	if draftPath == "" {
		draftPath = ui.DefaultDraftPath(root)
	}
	saved, err := review.Load(draftPath)
	if err != nil {
		fail(err)
	}

	selector := *refFlag
	if selector == "" && source == gitx.Ref {
		selector = cfg.Defaults.Ref
	}
	if *prFlag != "" {
		if source != "" && source != gitx.PR {
			fail(fmt.Errorf("--pr cannot be combined with --source=%s", source))
		}
		source, selector = gitx.PR, *prFlag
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
	m.SetDefaultAgent(cfg.Defaults.Agent)
	m.SetRememberLastUsed(cfg.RememberLastUsed)
	m.SetFavorites(cfg.Favorites)
	var templates []review.Template
	for _, t := range cfg.Templates {
		templates = append(templates, review.Template{Label: t.Label, Body: t.Body})
	}
	m.SetTemplates(templates)
	m.SetEditor(cfg.Editor)

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fail(err)
	}
}

// pluginCommand handles plugin management before repo-root resolution, so
// plugins can be installed outside a checkout.
func pluginCommand(add string, list bool, remove string) {
	switch {
	case add != "":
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, "nitpick:", err)
	os.Exit(1)
}
