package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

var completionCommands = []struct{ name, desc string }{
	{"init", "write a commented starter config"},
	{"doctor", "show diagnostics (--fix repairs safe problems)"},
	{"config", "configuration commands"},
	{"completion", "generate shell completions"},
}

// runCompletion writes a completion script for one shell. Scripts cover the
// registered flags and the top-level commands, so they stay in sync with the
// parser rather than a second hand-maintained list.
func runCompletion(shell string, fs *flag.FlagSet, w io.Writer) error {
	var names []string
	fs.VisitAll(func(f *flag.Flag) {
		names = append(names, f.Name)
	})
	names = append(names, "help")
	usages := map[string]string{}
	fs.VisitAll(func(f *flag.Flag) {
		usages[f.Name] = f.Usage
	})

	switch shell {
	case "bash":
		fmt.Fprintf(w, `# bash completion for nitpick
_nitpick_completion() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local flags="--%s"
  local commands="%s"
  if [[ "$cur" == -* ]]; then
    COMPREPLY=( $(compgen -W "$flags" -- "$cur") )
  else
    COMPREPLY=( $(compgen -W "$commands" -- "$cur") )
  fi
}
complete -F _nitpick_completion nitpick
`, strings.Join(names, " --"), commandNames())
	case "zsh":
		fmt.Fprintf(w, `#compdef nitpick
_nitpick_completion() {
  local -a commands flags
  commands=(
%s
  )
  flags=(%s)
  if [[ "$PREFIX" == -* ]]; then
    _describe 'option' flags
  else
    _describe 'command' commands
  fi
}
compdef _nitpick_completion nitpick
`, zshCommands(), zshFlags(names))
	case "fish":
		var b strings.Builder
		b.WriteString("# fish completion for nitpick\ncomplete -c nitpick -f\n")
		for _, c := range completionCommands {
			fmt.Fprintf(&b, "complete -c nitpick -n '__fish_use_subcommand' -a '%s' -d '%s'\n", c.name, c.desc)
		}
		for _, name := range names {
			desc := strings.ReplaceAll(usages[name], "'", "")
			desc = strings.ReplaceAll(desc, "\n", " ")
			fmt.Fprintf(&b, "complete -c nitpick -l %s -d '%s'\n", name, desc)
		}
		fmt.Fprint(w, b.String())
	default:
		return fmt.Errorf("unsupported shell %q (want bash, zsh, or fish)", shell)
	}
	return nil
}

func commandNames() string {
	names := make([]string, 0, len(completionCommands))
	for _, c := range completionCommands {
		names = append(names, c.name)
	}
	return strings.Join(names, " ")
}

func zshCommands() string {
	var b strings.Builder
	for _, c := range completionCommands {
		fmt.Fprintf(&b, "    '%s:%s'\n", c.name, c.desc)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func zshFlags(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, "'--"+name+"'")
	}
	return strings.Join(quoted, " ")
}
