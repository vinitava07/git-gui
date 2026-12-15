package main

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/layout"
	"ramo/internal/git"
)

func TestRestorePreferences(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "theme"), []byte("light"), 0600); err != nil {
		t.Fatal(err)
	}
	c := client{results: make(chan result, 1)}
	c.readSettings()
	if !c.light {
		t.Fatal("legacy theme was lost")
	}
	repo := filepath.Join(t.TempDir(), "project")
	c.results <- result{data: git.Snapshot{Root: repo}}
	c.update(layout.Context{})
	c.buttons[changeLayout].Click()
	c.update(layout.Context{})

	var reopened client
	reopened.readSettings()
	reopened.setStartupRepo(nil)
	if !reopened.light || !reopened.split || reopened.dir != repo {
		t.Fatalf("preferences not restored: light=%v split=%v repo=%q", reopened.light, reopened.split, reopened.dir)
	}
	other := t.TempDir()
	var explicit client
	explicit.readSettings()
	explicit.setStartupRepo([]string{other})
	if explicit.dir != other || explicit.lastRepo != repo || explicit.startupFallback != "" {
		t.Fatal("command-line path did not override saved repo")
	}
	reopened.buttons[changeLayout].Click()
	reopened.update(layout.Context{})
	explicit.readSettings()
	if explicit.split || !explicit.light || explicit.lastRepo != repo {
		t.Fatal("switching to unified lost other preferences")
	}
}
