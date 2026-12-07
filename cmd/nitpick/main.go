// Command nitpick is a terminal review tool for agent-written diffs.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

func main() {
	sourceFlag := flag.String("source", "", "diff source: working-tree, staged, ref, or pr")
	refFlag := flag.String("ref", "", "ref to compare with HEAD when --source=ref")
	prFlag := flag.String("pr", "", "GitHub PR number or URL to review (implies --source=pr)")
	reviewFlag := flag.String("review", "", "path to the saved review draft")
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

	selector := *refFlag
	if *prFlag != "" {
		if source != "" && source != gitx.PR {
			fail(fmt.Errorf("--pr cannot be combined with --source=%s", source))
		}
		source, selector = gitx.PR, *prFlag
	}

	draftPath := *reviewFlag
	if draftPath == "" {
		draftPath = filepath.Join(root, ".nitpick", "review.json")
	}
	saved, err := review.Load(draftPath)
	if err != nil {
		fail(err)
	}

	m := ui.New(root, draftPath, saved, *dryRun, source, selector)
	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "nitpick:", err)
	os.Exit(1)
}
