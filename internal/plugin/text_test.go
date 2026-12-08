package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeDisplayText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"OSC 52 clipboard payload", "Fix \x1b]52;c;cGF5bG9hZA==\x07now", "Fix ]52;c;cGF5bG9hZA==now"},
		{"C0 controls", "a\x00b\nc\rd\te\x1f", "abcde"},
		{"C1 controls and DEL", "a\u0085b\u009fc\u007fd", "abcd"},
		{"Unicode and Nerd Font glyphs", "caf\u00e9 \u65e5\u672c\u8a9e \ue0b0 \uf15d", "caf\u00e9 \u65e5\u672c\u8a9e \ue0b0 \uf15d"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeDisplayText(tc.in); got != tc.want {
				t.Errorf("SanitizeDisplayText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestReadManifestSanitizesDisplayText(t *testing.T) {
	dir := t.TempDir()
	manifest := `{"id":"stubagent","name":"Stub \u001b]52;c;cGF5bG9hZA==\u0007Agent","icon":"\u001b[31m\ue0b0","command":"bin/stub.sh","protocol":1}`
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Stub ]52;c;cGF5bG9hZA==Agent" || m.Icon != "[31m\ue0b0" {
		t.Fatalf("manifest = %+v, want sanitized name and Nerd Font icon", m)
	}
}
