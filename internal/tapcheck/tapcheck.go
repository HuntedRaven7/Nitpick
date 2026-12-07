// Package tapcheck verifies a Homebrew cask against a GoReleaser checksums file.
package tapcheck

import (
	"bufio"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	caskNameRE = regexp.MustCompile(`^\s*cask\s+"([^"]+)"`)
	versionRE  = regexp.MustCompile(`^\s*version\s+"([^"]+)"`)
	sha256RE   = regexp.MustCompile(`^\s*sha256\s+"([0-9a-fA-F]{64})"\s*$`)
	urlRE      = regexp.MustCompile(`^\s*url\s+"([^"]+)"\s*$`)
	checksumRE = regexp.MustCompile(`^([0-9a-fA-F]{64})\s+\*?(\S+)\s*$`)
)

type caskEntry struct {
	sha256 string
	url    string
}

// Check compares the version and every sha256/url pair in a cask with the
// checksums of the release matching that version. It reports the first
// mismatch found.
func Check(cask, checksums string) error {
	name, version, entries, err := parseCask(cask)
	if err != nil {
		return err
	}
	sums, err := parseChecksums(checksums)
	if err != nil {
		return err
	}

	checked := make(map[string]bool, len(entries))
	for _, entry := range entries {
		artifact := strings.ReplaceAll(path.Base(entry.url), "#{version}", version)
		want, ok := sums[artifact]
		if !ok {
			return fmt.Errorf("no release checksum for %s", artifact)
		}
		if !strings.EqualFold(entry.sha256, want) {
			return fmt.Errorf("sha256 mismatch for %s: cask %s, release %s", artifact, entry.sha256, want)
		}
		checked[artifact] = true
	}

	prefix := name + "_" + version + "_"
	var missing []string
	for artifact := range sums {
		if strings.HasPrefix(artifact, prefix) && strings.HasSuffix(artifact, ".tar.gz") && !checked[artifact] {
			missing = append(missing, artifact)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("cask is missing checksums for %s", strings.Join(missing, ", "))
	}
	return nil
}

func parseCask(cask string) (name, version string, entries []caskEntry, err error) {
	var pending string
	scanner := bufio.NewScanner(strings.NewReader(cask))
	for scanner.Scan() {
		line := scanner.Text()
		if m := caskNameRE.FindStringSubmatch(line); m != nil && name == "" {
			name = m[1]
			continue
		}
		if m := versionRE.FindStringSubmatch(line); m != nil && version == "" {
			version = m[1]
			continue
		}
		if m := sha256RE.FindStringSubmatch(line); m != nil {
			pending = m[1]
			continue
		}
		if m := urlRE.FindStringSubmatch(line); m != nil {
			if pending == "" {
				return "", "", nil, fmt.Errorf("cask url %s has no sha256", m[1])
			}
			entries = append(entries, caskEntry{sha256: pending, url: m[1]})
			pending = ""
		}
	}
	if err := scanner.Err(); err != nil {
		return "", "", nil, err
	}
	if name == "" || version == "" {
		return "", "", nil, fmt.Errorf("cask is missing a name or version")
	}
	if pending != "" {
		return "", "", nil, fmt.Errorf("cask sha256 %s has no url", pending)
	}
	if len(entries) == 0 {
		return "", "", nil, fmt.Errorf("cask is missing sha256/url pairs")
	}
	return name, version, entries, nil
}

func parseChecksums(data string) (map[string]string, error) {
	sums := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		m := checksumRE.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("invalid checksums line %q", line)
		}
		if prev, ok := sums[m[2]]; ok && !strings.EqualFold(prev, m[1]) {
			return nil, fmt.Errorf("conflicting checksums for %s", m[2])
		}
		sums[m[2]] = m[1]
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(sums) == 0 {
		return nil, fmt.Errorf("no checksums found")
	}
	return sums, nil
}
