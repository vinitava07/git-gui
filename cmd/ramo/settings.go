package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"ramo/internal/git"
	"strings"
)

type preferences struct {
	Profiles     []git.Identity          `json:"profiles,omitempty"`
	Authors      map[string]git.Identity `json:"authors,omitempty"`
	Light        bool                    `json:"light"`
	SideBySide   bool                    `json:"side_by_side"`
	Repository   string                  `json:"repository,omitempty"`
	Repositories []string                `json:"repositories,omitempty"`
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Ramo", "settings.json")
}

func (c *client) readSettings() {
	path := settingsPath()
	if path == "" {
		return
	}
	var prefs preferences
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &prefs) == nil {
		c.profiles.profiles, c.profiles.selected = prefs.Profiles, prefs.Authors
		c.light, c.split, c.lastRepo = prefs.Light, prefs.SideBySide, prefs.Repository
		for _, path := range prefs.Repositories {
			c.addRepository(path)
		}
		c.addRepository(prefs.Repository)
		return
	}
	// Older builds stored just the theme in a text file.
	data, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "theme"))
	c.light = strings.TrimSpace(string(data)) == "light"
}

func (c *client) setStartupRepo(args []string) {
	c.dir, _ = os.Getwd()
	if len(args) > 0 {
		c.dir = args[0]
		if absolute, err := filepath.Abs(c.dir); err == nil {
			c.dir = absolute
		}
		return
	}
	if c.lastRepo != "" {
		c.startupFallback = c.dir
		c.dir = c.lastRepo
	}
}

func (c *client) saveSettings() {
	prefs := preferences{Profiles: c.profiles.profiles, Authors: c.profiles.selected, Light: c.light, SideBySide: c.split, Repository: c.lastRepo, Repositories: c.repositories}
	if err := writeSettings(settingsPath(), prefs); err != nil {
		c.notice = "Could not save preferences."
		c.remoteOutcome = outcomeNeutral
	}
}

func writeSettings(path string, prefs preferences) error {
	if path == "" {
		return os.ErrNotExist
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encodeErr := json.NewEncoder(file).Encode(prefs)
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
