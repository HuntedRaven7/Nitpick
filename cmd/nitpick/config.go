package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/HuntedRaven7/nitpick/internal/config"
)

type setting struct {
	name   string
	value  string
	source string
}

// runConfigCheck reports the settings the review screen would use, along
// with whether each came from a flag, the config file, or a built-in default.
func runConfigCheck(path string, fs *flag.FlagSet, w io.Writer) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	keys, err := config.ResolveKeyMap(cfg.Keys)
	if err != nil {
		return err
	}

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	value := func(name string) string {
		if f := fs.Lookup(name); f != nil {
			return f.Value.String()
		}
		return ""
	}
	source := func(flagName string, fromConfig bool) string {
		if set[flagName] {
			return "flag --" + flagName
		}
		if fromConfig {
			return "config"
		}
		return "default"
	}

	state := "present"
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		state = "missing; using defaults"
	}
	fmt.Fprintf(w, "Config: %s (%s)\n\n", path, state)

	var rows []setting
	sourceValue := cfg.Defaults.Source
	if set["source"] {
		sourceValue = value("source")
	}
	if sourceValue == "" {
		sourceValue = "working-tree"
	}
	rows = append(rows,
		setting{"source", sourceValue, source("source", cfg.Defaults.Source != "")},
		setting{"ref", dash(pick(set, value, "ref", cfg.Defaults.Ref)), source("ref", cfg.Defaults.Ref != "")},
		setting{"pr", dash(value("pr")), source("pr", false)},
		setting{"agent", dash(cfg.Defaults.Agent), source("", cfg.Defaults.Agent != "")},
		setting{"editor", editorValue(cfg.Editor), source("", cfg.Editor != "")},
		setting{"remember_last_used", strconv.FormatBool(cfg.RememberLastUsed), source("", cfg.RememberLastUsed)},
		setting{"favorites", strings.Join(cfg.Favorites, ", "), source("", len(cfg.Favorites) > 0)},
		setting{"templates", strconv.Itoa(len(cfg.Templates)), source("", len(cfg.Templates) > 0)},
		setting{"comment_types", strconv.Itoa(len(cfg.CommentTypes)), source("", len(cfg.CommentTypes) > 0)},
	)

	actions := make([]string, 0, len(keys))
	for action := range keys {
		actions = append(actions, action)
	}
	sort.Strings(actions)
	for _, action := range actions {
		_, overridden := cfg.Keys[action]
		rows = append(rows, setting{"keys." + action, keys.Key(action), source("", overridden)})
	}

	ids := make([]string, 0, len(cfg.Agents))
	for id := range cfg.Agents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		opts := cfg.Agents[id]
		rows = append(rows,
			setting{"agents." + id + ".icon", dash(opts.Icon), "config"},
			setting{"agents." + id + ".session_dir", dash(opts.SessionDir), "config"},
			setting{"agents." + id + ".permission_mode", dash(opts.PermissionMode), "config"},
			setting{"agents." + id + ".approval_mode", dash(opts.ApprovalMode), "config"},
		)
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SETTING\tVALUE\tSOURCE")
	for _, row := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", row.name, dash(row.value), row.source)
	}
	return tw.Flush()
}

func pick(set map[string]bool, value func(string) string, flagName, fallback string) string {
	if set[flagName] {
		return value(flagName)
	}
	return fallback
}

func editorValue(editor string) string {
	if editor == "" {
		return "$EDITOR or vi"
	}
	return editor
}
