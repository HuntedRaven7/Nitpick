package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/plugin"
)

// runDoctor prints a read-only snapshot of discovery state. Session
// directories are inspected on disk; no agent binary is executed.
func runDoctor(configPath string, w io.Writer) {
	runDoctorOptions(configPath, false, osFS{}, w)
}

// runDoctorOptions prints discovery state. With fix set it creates the config
// directory when missing and reports the problems it cannot repair.
func runDoctorOptions(configPath string, fix bool, fs cliFS, w io.Writer) {
	brew, harnesses := agent.Inspect()
	var errs []error
	var unfixed []string
	var fixes []string

	fmt.Fprintln(w, "nitpick doctor")

	fmt.Fprintln(w, "\nAgents:")
	for _, d := range harnesses {
		state := "not detected"
		if d.Detected {
			state = "detected"
		} else if fix {
			if d.Binary == "" {
				unfixed = append(unfixed, fmt.Sprintf("%s: no agent binary found", d.ID))
			} else {
				unfixed = append(unfixed, fmt.Sprintf("%s: binary %s not found", d.ID, d.Binary))
			}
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
				if fix {
					unfixed = append(unfixed, fmt.Sprintf("%s session directory %s is missing", d.ID, d.SessionDir))
				}
			} else {
				state = "unreadable"
				err := fmt.Errorf("%s session directory %s: %w", d.ID, d.SessionDir, err)
				errs = append(errs, err)
				if fix {
					unfixed = append(unfixed, err.Error())
				}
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
	exists, err := fs.Exists(configPath)
	switch {
	case err != nil:
		err := fmt.Errorf("config %s: %w", configPath, err)
		errs = append(errs, err)
		if fix {
			unfixed = append(unfixed, err.Error())
		}
	case exists:
		fmt.Fprintln(w, "  present")
	default:
		fmt.Fprintln(w, "  missing; defaults in effect")
		if fix {
			unfixed = append(unfixed, "config file missing; run `nitpick init` to write a starter")
			if configPath != "" {
				dir := filepath.Dir(configPath)
				dirExists, derr := fs.Exists(dir)
				if derr != nil {
					err := fmt.Errorf("config dir %s: %w", dir, derr)
					errs = append(errs, err)
					unfixed = append(unfixed, err.Error())
				} else if !dirExists {
					if err := fs.MkdirAll(dir); err != nil {
						err := fmt.Errorf("create config dir %s: %w", dir, err)
						errs = append(errs, err)
						unfixed = append(unfixed, err.Error())
					} else {
						msg := fmt.Sprintf("created config dir %s", dir)
						fixes = append(fixes, msg)
						fmt.Fprintf(w, "  %s\n", msg)
					}
				}
			}
		}
	}
	if _, err := config.Load(configPath); err != nil {
		errs = append(errs, err)
		if fix {
			unfixed = append(unfixed, err.Error())
		}
	}

	fmt.Fprintln(w, "\nPlugins:")
	fmt.Fprintf(w, "  dir: %s\n", dash(plugin.Dir()))
	installed, err := plugin.Installed()
	if err != nil {
		err := fmt.Errorf("plugins: %w", err)
		errs = append(errs, err)
		if fix {
			unfixed = append(unfixed, err.Error())
		}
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

	if fix {
		fmt.Fprintln(w, "\nFixes:")
		if len(fixes) == 0 {
			fmt.Fprintln(w, "  (none)")
		}
		for _, msg := range fixes {
			fmt.Fprintf(w, "  %s\n", msg)
		}
		fmt.Fprintln(w, "\nNot fixed:")
		if len(unfixed) == 0 {
			fmt.Fprintln(w, "  (none)")
		}
		for _, msg := range unfixed {
			fmt.Fprintf(w, "  %s\n", msg)
		}
	}
}

func dash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
