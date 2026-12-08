package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"
)

// urlUserinfo matches userinfo in an absolute URL, including URLs embedded in
// an error string.
var urlUserinfo = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/@\s]+@`)

// diagnostics records structured events as JSON lines. It writes only to the
// configured file, never to stdout or stderr, so the TUI keeps the terminal.
// Writes are unbuffered: fail() exits the process without running defers.
type diagnostics struct {
	w io.Writer
}

// diag is set once by main. Helpers such as fail and pluginCommand use it.
var diag *diagnostics

func openDiagnostics(path string) (*diagnostics, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log file %s: %w", path, err)
	}
	return &diagnostics{w: f}, nil
}

func (d *diagnostics) log(level, event string, fields map[string]any) {
	if d == nil || d.w == nil {
		return
	}
	if len(fields) > 0 {
		safe := make(map[string]any, len(fields))
		for k, v := range fields {
			if s, ok := v.(string); ok {
				safe[k] = urlUserinfo.ReplaceAllString(s, "${1}redacted@")
			} else {
				safe[k] = v
			}
		}
		fields = safe
	}
	record := struct {
		Time   string         `json:"time"`
		Level  string         `json:"level"`
		Event  string         `json:"event"`
		Fields map[string]any `json:"fields,omitempty"`
	}{
		Time:   time.Now().UTC().Format(time.RFC3339Nano),
		Level:  level,
		Event:  event,
		Fields: fields,
	}
	line, err := json.Marshal(record)
	if err != nil {
		return
	}
	fmt.Fprintln(d.w, string(line))
}
