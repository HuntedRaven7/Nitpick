// Command nitpick is a terminal review tool for agent-written diffs.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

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

	var source gitx.Source
	switch *sourceFlag {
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
		fail(fmt.Errorf("unknown --source %q (want working-tree, staged, ref, or pr)", *sourceFlag))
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
	if *prFlag != "" {
		if source != "" && source != gitx.PR {
			fail(fmt.Errorf("--pr cannot be combined with --source=%s", source))
		}
		source, selector = gitx.PR, *prFlag
	}

	m := ui.New(root, draftPath, saved, *dryRun, source, selector)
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
