// Package plugin installs agent plugins from local git repositories and lists
// the installed set. A plugin is a manifest plus a command that speaks the
// external-process protocol documented in the README.
package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ManifestFileName is the manifest file a plugin repository carries at its root.
const ManifestFileName = "manifest.json"

// ProtocolVersion is the only external-command protocol version this build speaks.
const ProtocolVersion = 1

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

// Manifest is the contract stored in a plugin repository.
type Manifest struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon,omitempty"`
	Command  string `json:"command"`
	Protocol int    `json:"protocol,omitempty"`
	// Source and Commit pin a remote install; both are empty for local installs.
	Source string `json:"source,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// Plugin is an installed manifest and the directory it was installed into.
type Plugin struct {
	Manifest
	Dir string
}

// Validate rejects manifests that cannot be installed safely.
func (m Manifest) Validate() error {
	if !idPattern.MatchString(m.ID) {
		return fmt.Errorf("id %q must start with a lowercase letter or digit and contain only lowercase letters, digits, '-' or '_'", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(m.Command) == "" {
		return errors.New("command is required")
	}
	clean := filepath.Clean(m.Command)
	if filepath.IsAbs(m.Command) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("command %q must stay inside the plugin directory or be a name on PATH", m.Command)
	}
	if m.Protocol != 0 && m.Protocol != ProtocolVersion {
		return fmt.Errorf("unsupported protocol %d (want %d)", m.Protocol, ProtocolVersion)
	}
	return nil
}

// ReadManifest loads and validates the manifest in dir.
func ReadManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestFileName))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", ManifestFileName, err)
	}
	m.Name = SanitizeDisplayText(m.Name)
	m.Icon = SanitizeDisplayText(m.Icon)
	if err := m.Validate(); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", ManifestFileName, err)
	}
	normalize(&m)
	return m, nil
}

func normalize(m *Manifest) {
	if m.Protocol == 0 {
		m.Protocol = ProtocolVersion
	}
}

// writeManifest stores m as the manifest in dir.
func writeManifest(dir string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ManifestFileName), append(data, '\n'), 0o644)
}

func sameManifest(a, b Manifest) bool {
	normalize(&a)
	normalize(&b)
	return a == b
}

// CommandPath resolves the plugin command. A path with a separator is looked
// up inside the plugin directory; a bare name is looked up on PATH.
func (p Plugin) CommandPath() string {
	if !strings.ContainsAny(p.Command, `/\`) {
		path, err := exec.LookPath(p.Command)
		if err != nil {
			return ""
		}
		return path
	}
	path := filepath.Join(p.Dir, filepath.Clean(p.Command))
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return ""
	}
	return path
}
