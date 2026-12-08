package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("nitpick", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	registerFlags(fs)
	return fs
}

func TestHelpCoversRegisteredFlags(t *testing.T) {
	var help bytes.Buffer
	writeHelp(&help)
	fs := testFlagSet()
	fs.VisitAll(func(f *flag.Flag) {
		if !strings.Contains(help.String(), "--"+f.Name) {
			t.Errorf("help omits registered flag --%s", f.Name)
		}
	})
	for _, want := range []string{"Commands:", "doctor", "config check", "completion", "Examples:", "--version", "--export"} {
		if !strings.Contains(help.String(), want) {
			t.Errorf("help omits %q", want)
		}
	}
}

func TestPluginURLDetection(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want bool
	}{
		{"https://github.com/you/plugin.git", true},
		{"file:///tmp/plugin.git", true},
		{"../my-plugin", false},
		{"/tmp/my-plugin", false},
		{"ssh://host/plugin.git", false},
	} {
		if got := pluginURL(tc.src); got != tc.want {
			t.Errorf("pluginURL(%q) = %v, want %v", tc.src, got, tc.want)
		}
	}
}

func TestVersionLineUsesInjectedValues(t *testing.T) {
	savedVersion, savedCommit, savedDate := version, commit, date
	t.Cleanup(func() { version, commit, date = savedVersion, savedCommit, savedDate })
	version, commit, date = "v1.2.3", "abc123", "2026-12-07"

	got := versionLine()
	for _, want := range []string{"nitpick", "v1.2.3", "abc123", "2026-12-07"} {
		if !strings.Contains(got, want) {
			t.Errorf("version line %q omits %q", got, want)
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	fs := testFlagSet()
	for _, tc := range []struct {
		shell, marker, flag string
	}{
		{"bash", "complete -F _nitpick_completion nitpick", "--export"},
		{"zsh", "#compdef nitpick", "--export"},
		{"fish", "complete -c nitpick -f", "-l export"},
	} {
		t.Run(tc.shell, func(t *testing.T) {
			var out bytes.Buffer
			if err := runCompletion(tc.shell, fs, &out); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tc.marker, tc.flag, "doctor", "config", "completion"} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("completion omits %q", want)
				}
			}
		})
	}
	var out bytes.Buffer
	if err := runCompletion("powershell", fs, &out); err == nil {
		t.Fatal("expected an error for an unsupported shell")
	}
}

func TestConfigCheckSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	body := `editor = "nvim"
remember_last_used = true

[defaults]
source = "staged"
ref = "main"
agent = "claude"

[keys]
add_comment = "x"
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	fs := testFlagSet()
	if err := fs.Parse([]string{"--source", "working-tree", "--ref", "HEAD~3"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runConfigCheck(path, fs, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"present", "working-tree", "flag --source", "HEAD~3", "flag --ref",
		"claude", "config", "nvim", "true", "keys.add_comment", "config",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("config check omits %q:\n%s", want, out.String())
		}
	}
}

func TestConfigCheckMissingAndInvalid(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.toml")
	var out bytes.Buffer
	if err := runConfigCheck(missing, testFlagSet(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "missing; using defaults") || !strings.Contains(out.String(), "working-tree") {
		t.Fatalf("missing config report:\n%s", out.String())
	}

	bad := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(bad, []byte("[defaults\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runConfigCheck(bad, testFlagSet(), &out); err == nil {
		t.Fatal("expected an error for malformed TOML")
	}
}

func TestSubcommandDoctor(t *testing.T) {
	path, fix, err := subcommandDoctor([]string{"--config", "/tmp/custom.toml", "--fix"}, "/default.toml")
	if err != nil || path != "/tmp/custom.toml" || !fix {
		t.Fatalf("path = %q, fix = %v, err = %v", path, fix, err)
	}
	path, fix, err = subcommandDoctor(nil, "/default.toml")
	if err != nil || path != "/default.toml" || fix {
		t.Fatalf("path = %q, fix = %v, err = %v", path, fix, err)
	}
	if _, _, err := subcommandDoctor([]string{"--bogus"}, "/default.toml"); err == nil {
		t.Fatal("expected an error for an unknown doctor flag")
	}
	if _, _, err := subcommandDoctor([]string{"extra"}, "/default.toml"); err == nil {
		t.Fatal("expected an error for an extra argument")
	}
	if _, _, err := subcommandDoctor([]string{"--help"}, "/default.toml"); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help error = %v, want flag.ErrHelp", err)
	}
}

func TestSubcommandConfig(t *testing.T) {
	got, err := subcommandConfig("doctor", []string{"--config", "/tmp/custom.toml"}, "/default.toml")
	if err != nil || got != "/tmp/custom.toml" {
		t.Fatalf("config = %q, err = %v", got, err)
	}
	if _, err := subcommandConfig("doctor", []string{"--bogus"}, "/default.toml"); err == nil {
		t.Fatal("expected an error for an unknown subcommand flag")
	}
	if _, err := subcommandConfig("doctor", []string{"extra"}, "/default.toml"); err == nil {
		t.Fatal("expected an error for an extra argument")
	}
	if _, err := subcommandConfig("doctor", []string{"--help"}, "/default.toml"); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help error = %v, want flag.ErrHelp", err)
	}
}
