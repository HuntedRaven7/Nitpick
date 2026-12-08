package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubFS implements cliFS in memory. Tests never touch the real user config
// directory, and failures can be injected without chmod or permissions games.
type stubFS struct {
	dirs      map[string]bool
	files     map[string][]byte
	mkdirErr  error
	createErr error
}

func newStubFS() *stubFS {
	return &stubFS{dirs: map[string]bool{}, files: map[string][]byte{}}
}

func (s *stubFS) Exists(path string) (bool, error) {
	if _, ok := s.files[path]; ok {
		return true, nil
	}
	return s.dirs[path], nil
}

func (s *stubFS) MkdirAll(path string) error {
	if s.mkdirErr != nil {
		return s.mkdirErr
	}
	s.dirs[path] = true
	return nil
}

func (s *stubFS) CreateExclusive(path string, data []byte) error {
	if s.createErr != nil {
		return s.createErr
	}
	if _, ok := s.files[path]; ok {
		return os.ErrExist
	}
	s.files[path] = append([]byte(nil), data...)
	return nil
}

func TestInitWritesCommentedStarterConfig(t *testing.T) {
	path := filepath.Join("/config", "nitpick", "config.toml")
	fs := newStubFS()
	var out bytes.Buffer
	if err := runInit(path, fs, &out); err != nil {
		t.Fatal(err)
	}
	if !fs.dirs[filepath.Dir(path)] {
		t.Fatalf("config dir was not created: %v", fs.dirs)
	}
	body, ok := fs.files[path]
	if !ok {
		t.Fatal("config file was not written")
	}
	for _, want := range []string{"# Nitpick configuration", "# source =", "# [agents"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("starter config omits %q:\n%s", want, body)
		}
	}
	if !strings.Contains(out.String(), path) {
		t.Errorf("output does not name the path: %q", out.String())
	}
}

func TestInitDoesNotOverwriteExistingConfig(t *testing.T) {
	path := filepath.Join("/config", "nitpick", "config.toml")
	fs := newStubFS()
	original := []byte("[defaults]\nsource = \"staged\"\n")
	fs.files[path] = original
	var out bytes.Buffer
	if err := runInit(path, fs, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fs.files[path], original) {
		t.Fatalf("existing config was overwritten: %q", fs.files[path])
	}
	if !strings.Contains(out.String(), "already exists") {
		t.Errorf("output does not explain the skip: %q", out.String())
	}
}

func TestInitReportsFilesystemErrors(t *testing.T) {
	path := filepath.Join("/config", "nitpick", "config.toml")
	fs := newStubFS()
	fs.mkdirErr = errors.New("permission denied")
	var out bytes.Buffer
	if err := runInit(path, fs, &out); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("mkdir error = %v", err)
	}

	fs = newStubFS()
	fs.createErr = errors.New("disk full")
	if err := runInit(path, fs, &out); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("create error = %v", err)
	}

	var nilPath bytes.Buffer
	if err := runInit("", newStubFS(), &nilPath); err == nil {
		t.Fatal("expected an error when the config path cannot be determined")
	}
}
