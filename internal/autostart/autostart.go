// Package autostart restores a chosen snapshot at login, using the scripts
// Omarchy runs after the desktop has started.
package autostart

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// marker starts the line of the script that records the snapshot's name.
const marker = "# reseat-snapshot: "

// Hook is the script Omarchy runs. Exe is the reseat program it starts, and
// LogPath is where the output goes.
type Hook struct {
	Path, LogPath, Exe string
}

// Enable makes the named snapshot the one restored at login, replacing any
// earlier choice.
func (h Hook) Enable(name string) error {
	script := fmt.Sprintf(`#!/bin/bash
# Written by "reseat autostart". Turn it off with "reseat autostart --off".
%s%s
mkdir -p %s
exec >>%s 2>&1
date '+== %%F %%T'
%s restore %s
`, marker, name, quote(filepath.Dir(h.LogPath)), quote(h.LogPath), quote(h.Exe), quote(name))

	if err := os.MkdirAll(filepath.Dir(h.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(h.Path, []byte(script), 0o755)
}

// Disable stops restoring at login. It is not an error if it was already off.
func (h Hook) Disable() error {
	if err := os.Remove(h.Path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Current returns the snapshot restored at login, or "" if there is none.
func (h Hook) Current() (name string, err error) {
	data, err := os.ReadFile(h.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(data)) {
		if name, found := strings.CutPrefix(line, marker); found {
			return strings.TrimSpace(name), nil
		}
	}
	return "", nil
}

// quote protects s from the shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
