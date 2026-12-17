//go:build !js

package main

import (
	"os"
	"path/filepath"
)

const (
	onWeb         = false
	fineByDefault = true
)

func settingsFile() (string, bool) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "topspin", "options.json"), err == nil
}

func loadSettings() []byte {
	if f, ok := settingsFile(); ok {
		if b, err := os.ReadFile(f); err == nil {
			return b
		}
	}
	return nil
}

// saveSettings is best effort: failing to store preferences is no reason to stop playing.
func saveSettings(b []byte) {
	if f, ok := settingsFile(); ok && os.MkdirAll(filepath.Dir(f), 0o755) == nil {
		_ = os.WriteFile(f, b, 0o644)
	}
}
