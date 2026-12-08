package plugin

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// dirEnv overrides the install directory; tests use it to work offline.
const dirEnv = "NITPICK_PLUGIN_DIR"

// Dir returns the directory holding installed plugins.
func Dir() string {
	if dir := os.Getenv(dirEnv); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "nitpick", "plugins")
}

// Installed lists plugins with valid manifests, sorted by ID. A broken plugin
// is skipped so it cannot hide the working ones.
func Installed() ([]Plugin, error) {
	root := Dir()
	if root == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var found []Plugin
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		manifest, err := ReadManifest(dir)
		if err != nil {
			continue
		}
		found = append(found, Plugin{Manifest: manifest, Dir: dir})
	}
	sort.Slice(found, func(i, j int) bool { return found[i].ID < found[j].ID })
	return found, nil
}

// Install clones a local git repository into the plugin directory and registers
// it. Installing the same manifest twice is a no-op; a different plugin with
// the same ID must be removed first so no installed data is overwritten.
func Install(src string) (Plugin, error) {
	root := Dir()
	if root == "" {
		return Plugin{}, errors.New("no plugin directory: set " + dirEnv)
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		return Plugin{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Plugin{}, fmt.Errorf("plugin repo %q: %w", src, err)
	}
	if !info.IsDir() {
		return Plugin{}, fmt.Errorf("plugin repo %q is not a directory", src)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Plugin{}, err
	}
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return Plugin{}, err
	}
	defer os.RemoveAll(tmp)

	checkout := filepath.Join(tmp, "repo")
	clone := exec.Command("git", "clone", "--quiet", "--", abs, checkout)
	var stderr bytes.Buffer
	clone.Stderr = &stderr
	if err := clone.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return Plugin{}, fmt.Errorf("clone %q: %s: %w", src, detail, err)
		}
		return Plugin{}, fmt.Errorf("clone %q: %w", src, err)
	}

	manifest, err := ReadManifest(checkout)
	if err != nil {
		return Plugin{}, fmt.Errorf("invalid plugin: %w", err)
	}
	target := filepath.Join(root, manifest.ID)
	if current, err := ReadManifest(target); err == nil {
		if sameManifest(current, manifest) {
			return Plugin{Manifest: current, Dir: target}, nil
		}
		return Plugin{}, fmt.Errorf("plugin %q is already installed; remove it first", manifest.ID)
	}
	if _, err := os.Lstat(target); err == nil {
		return Plugin{}, fmt.Errorf("plugin path %q exists but has no valid manifest", target)
	}
	if err := os.Rename(checkout, target); err != nil {
		return Plugin{}, err
	}
	return Plugin{Manifest: manifest, Dir: target}, nil
}

// InstallRemote clones an HTTPS git repository into root and records the source
// URL and pinned commit in the manifest. A file:// URL is accepted for offline
// installs and tests. Reinstalling the same URL and commit is a no-op; a
// different manifest or commit under the same ID must be removed first.
func InstallRemote(repoURL, root string) (id, commit string, err error) {
	u, err := url.Parse(repoURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid plugin URL %q: %w", repoURL, err)
	}
	if !((u.Scheme == "https" && u.Host != "") || (u.Scheme == "file" && u.Path != "")) {
		return "", "", fmt.Errorf("plugin URL %q must be an https:// or file:// URL", repoURL)
	}
	if u.User != nil {
		return "", "", fmt.Errorf("plugin URL %q must not contain credentials", repoURL)
	}
	if root == "" {
		root = Dir()
	}
	if root == "" {
		return "", "", errors.New("no plugin directory: set " + dirEnv)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", "", err
	}
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)

	checkout := filepath.Join(tmp, "repo")
	clone := exec.Command("git", "clone", "--quiet", "--", repoURL, checkout)
	var stderr bytes.Buffer
	clone.Stderr = &stderr
	if err := clone.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return "", "", fmt.Errorf("clone %q: %s: %w", repoURL, detail, err)
		}
		return "", "", fmt.Errorf("clone %q: %w", repoURL, err)
	}

	manifest, err := ReadManifest(checkout)
	if err != nil {
		return "", "", fmt.Errorf("invalid plugin: %w", err)
	}
	manifestPath := filepath.Join(checkout, ManifestFileName)
	info, err := os.Lstat(manifestPath)
	if err != nil {
		return "", "", fmt.Errorf("invalid plugin: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("invalid plugin: %s is not a regular file", ManifestFileName)
	}
	out, err := exec.Command("git", "-C", checkout, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", "", fmt.Errorf("resolve commit for %q: %w", repoURL, err)
	}
	commit = strings.TrimSpace(string(out))
	if !commitPattern.MatchString(commit) {
		return "", "", fmt.Errorf("unexpected commit %q for %q", commit, repoURL)
	}

	manifest.Source = repoURL
	manifest.Commit = commit
	if err := writeManifest(checkout, manifest); err != nil {
		return "", "", err
	}
	target := filepath.Join(root, manifest.ID)
	if current, err := ReadManifest(target); err == nil {
		if sameManifest(current, manifest) {
			return current.ID, current.Commit, nil
		}
		return "", "", fmt.Errorf("plugin %q is already installed; remove it first", manifest.ID)
	}
	if _, err := os.Lstat(target); err == nil {
		return "", "", fmt.Errorf("plugin path %q exists but has no valid manifest", target)
	}
	if err := os.Rename(checkout, target); err != nil {
		return "", "", err
	}
	return manifest.ID, commit, nil
}

// Remove deletes an installed plugin by ID.
func Remove(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id %q", id)
	}
	root := Dir()
	if root == "" {
		return errors.New("no plugin directory: set " + dirEnv)
	}
	dir := filepath.Join(root, id)
	if _, err := ReadManifest(dir); err != nil {
		return fmt.Errorf("plugin %q is not installed", id)
	}
	return os.RemoveAll(dir)
}
