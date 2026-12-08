package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticsWritesStructuredJSONLines(t *testing.T) {
	var out bytes.Buffer
	d := &diagnostics{w: &out}
	d.log("info", "config", map[string]any{"path": "/tmp/config.toml"})
	d.log("error", "fatal", map[string]any{"error": "boom"})

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d log lines, want 2:\n%s", len(lines), out.String())
	}
	first := map[string]any{}
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("first line is not JSON: %v", err)
	}
	for key, want := range map[string]any{
		"level": "info", "event": "config",
	} {
		if first[key] != want {
			t.Errorf("field %s = %v, want %v", key, first[key], want)
		}
	}
	fields, ok := first["fields"].(map[string]any)
	if !ok || fields["path"] != "/tmp/config.toml" {
		t.Errorf("fields = %v", first["fields"])
	}
	if first["time"] == "" {
		t.Error("log record has no timestamp")
	}
	second := map[string]any{}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("second line is not JSON: %v", err)
	}
	if second["event"] != "fatal" {
		t.Errorf("second event = %v", second["event"])
	}
}

func TestDiagnosticsWithoutFileIsNoop(t *testing.T) {
	var d *diagnostics
	d.log("info", "ignored", nil) // must not panic
	d = &diagnostics{w: io.Discard}
	d.log("info", "ignored", nil)
	if _, err := openDiagnostics(""); err != nil {
		t.Fatalf("empty path: %v", err)
	}
	if _, err := openDiagnostics("/nonexistent-dir/nitpick.log"); err == nil {
		t.Fatal("expected an error for an unopenable log path")
	}
}

func TestDiagnosticsRedactsURLUserinfoAndIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nitpick.log")
	d, err := openDiagnostics(path)
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := d.w.(*os.File); ok {
		defer f.Close()
	}
	url := "https://user:token@example.com/private.git"
	d.log("info", "plugin", map[string]any{"add": url})
	d.log("error", "fatal", map[string]any{"error": "clone failed: " + url})

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "user:token@") || strings.Contains(string(data), "token") {
		t.Fatalf("credentials reached the log:\n%s", data)
	}
	if !strings.Contains(string(data), "https://<redacted>@example.com/private.git") {
		t.Errorf("log lost the redacted URL:\n%s", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("log mode = %04o, want 0600", perm)
	}
}
