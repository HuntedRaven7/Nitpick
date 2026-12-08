package main

import (
	"bytes"
	"encoding/json"
	"io"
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
