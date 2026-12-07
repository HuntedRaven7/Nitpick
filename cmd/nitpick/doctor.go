package main

import (
	"fmt"
	"io"
	"os"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/plugin"
)

// runDoctor prints a read-only snapshot of discovery state. Session
// directories are inspected on disk; no agent binary is executed.
func runDoctor(configPath string, w io.Writer) {
	brew, harnesses := agent.Inspect()
	var errs []error

	fmt.Fprintln(w, "nitpick doctor")

	fmt.Fprintln(w, "\nAgents:")
	for _, d := range harnesses {
		state := "not detected"
		if d.Detected {
			state = "detected"
		}
		fmt.Fprintf(w, "  %-11s %-12s %s\n", d.ID, state, dash(d.Binary))
	}

	fmt.Fprintln(w, "\nSession directories:")
	for _, d := range harnesses {
		if d.SessionDir == "" {
			continue
		}
		state := "present"
		if _, err := os.ReadDir(d.SessionDir); err != nil {
			if os.IsNotExist(err) {
				state = "missing"
			} else {
				state = "unreadable"
				errs = append(errs, fmt.Errorf("%s session directory %s: %w", d.ID, d.SessionDir, err))
			}
		}
		fmt.Fprintf(w, "  %-11s %-10s %s\n", d.ID, state, d.SessionDir)
	}

	fmt.Fprintln(w, "\nHomebrew paths:")
	if len(brew) == 0 {
		fmt.Fprintln(w, "  (none)")
	}
	for _, dir := range brew {
		fmt.Fprintf(w, "  %s\n", dir)
	}

	fmt.Fprintln(w, "\nConfig:")
	fmt.Fprintf(w, "  %s\n", configPath)
	if _, err := os.Stat(configPath); err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintln(w, "  missing; defaults in effect")
		} else {
			errs = append(errs, fmt.Errorf("config %s: %w", configPath, err))
		}
	} else {
		fmt.Fprintln(w, "  present")
	}
	if _, err := config.Load(configPath); err != nil {
		errs = append(errs, err)
	}

	fmt.Fprintln(w, "\nPlugins:")
	fmt.Fprintf(w, "  dir: %s\n", dash(plugin.Dir()))
	installed, err := plugin.Installed()
	if err != nil {
		errs = append(errs, fmt.Errorf("plugins: %w", err))
	} else if len(installed) == 0 {
		fmt.Fprintln(w, "  (none)")
	}
	for _, p := range installed {
		fmt.Fprintf(w, "  %-11s %s\n", p.ID, dash(p.CommandPath()))
	}

	fmt.Fprintln(w, "\nErrors:")
	if len(errs) == 0 {
		fmt.Fprintln(w, "  (none)")
	}
	for _, err := range errs {
		fmt.Fprintf(w, "  %v\n", err)
	}
}

func dash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
