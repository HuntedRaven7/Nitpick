package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeBinary(t *testing.T, dir, name string) {
	t.Helper()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\necho ran > \"$NITPICK_TEST_MARKER\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorReportsDiscoveryWithoutRunningAgents(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	brewDir := filepath.Join(tmp, "brew", "bin")
	for _, dir := range []string{binDir, brewDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fakeBinary(t, binDir, "claude")
	fakeBinary(t, brewDir, "amp") // resolvable only through HOMEBREW_PREFIX

	sessions := filepath.Join(tmp, "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	pluginDir := filepath.Join(tmp, "plugins")
	configDir := filepath.Join(tmp, "config", "nitpick")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(configDir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[defaults]\nsource = \"staged\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(tmp, "agent-was-run")
	t.Setenv("NITPICK_TEST_MARKER", marker)
	t.Setenv("PATH", binDir)
	t.Setenv("HOMEBREW_PREFIX", filepath.Join(tmp, "brew"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NITPICK_PLUGIN_DIR", pluginDir)
	t.Setenv("NITPICK_CLAUDE_PROJECTS_DIR", sessions)

	var out bytes.Buffer
	runDoctor(configPath, &out)
	got := out.String()
	for _, want := range []string{
		"nitpick doctor", "Agents:", "claude", "detected", "amp",
		"Session directories:", sessions, "present",
		"Homebrew paths:", brewDir,
		"Config:", configPath, "present",
		"Plugins:", pluginDir,
		"Errors:", "(none)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("doctor output omits %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("doctor executed an agent binary")
	}
}

func TestDoctorFixCreatesMissingConfigDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PATH", filepath.Join(tmp, "bin"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NITPICK_PLUGIN_DIR", filepath.Join(tmp, "plugins"))
	t.Setenv("HOMEBREW_PREFIX", "")

	configPath := filepath.Join(tmp, "config", "nitpick", "config.toml")
	fs := newStubFS()
	var out bytes.Buffer
	runDoctorOptions(configPath, true, fs, &out)
	got := out.String()

	if !fs.dirs[filepath.Dir(configPath)] {
		t.Fatalf("config dir was not created: %v", fs.dirs)
	}
	for _, want := range []string{"Fixes:", "created config dir", filepath.Dir(configPath), "Not fixed:", "nitpick init"} {
		if !strings.Contains(got, want) {
			t.Errorf("doctor --fix output omits %q:\n%s", want, got)
		}
	}
}

func TestDoctorFixReportsWhatItCannotRepair(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PATH", filepath.Join(tmp, "bin"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NITPICK_PLUGIN_DIR", filepath.Join(tmp, "plugins"))
	t.Setenv("HOMEBREW_PREFIX", "")

	configPath := filepath.Join(tmp, "config", "nitpick", "config.toml")
	fs := newStubFS()
	fs.mkdirErr = errors.New("read-only filesystem")
	var out bytes.Buffer
	runDoctorOptions(configPath, true, fs, &out)
	got := out.String()
	if !strings.Contains(got, "Not fixed:") || !strings.Contains(got, "read-only filesystem") {
		t.Errorf("doctor --fix did not report the unfixed problem:\n%s", got)
	}
	if strings.Contains(got, "created config dir") {
		t.Errorf("doctor reported a fix that failed:\n%s", got)
	}
}

func TestDoctorWithoutFixLeavesFilesystemAlone(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PATH", filepath.Join(tmp, "bin"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NITPICK_PLUGIN_DIR", filepath.Join(tmp, "plugins"))
	t.Setenv("HOMEBREW_PREFIX", "")

	configPath := filepath.Join(tmp, "config", "nitpick", "config.toml")
	fs := newStubFS()
	var out bytes.Buffer
	runDoctor(configPath, &out)
	got := out.String()
	if len(fs.dirs) != 0 || len(fs.files) != 0 {
		t.Fatalf("read-only doctor mutated the filesystem: %v %v", fs.dirs, fs.files)
	}
	if strings.Contains(got, "Fixes:") || strings.Contains(got, "Not fixed:") {
		t.Errorf("read-only doctor printed fix sections:\n%s", got)
	}
}

func TestDoctorReportsConfigErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(path, []byte("[defaults\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	runDoctor(path, &out)
	errorsSection := out.String()[strings.Index(out.String(), "Errors:"):]
	if !strings.Contains(errorsSection, "parse") {
		t.Fatalf("doctor did not report the config error:\n%s", errorsSection)
	}
}
