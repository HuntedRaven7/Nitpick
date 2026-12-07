// Command nitpick is a terminal review tool for agent-written diffs.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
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
	flag.Parse()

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
	var templates []review.Template
	for _, t := range cfg.Templates {
		templates = append(templates, review.Template{Label: t.Label, Body: t.Body})
	}
	m.SetTemplates(templates)

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "nitpick:", err)
	os.Exit(1)
}
