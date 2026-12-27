// Package snapshot stores named lists of apps and their workspaces as JSON
// files that people can read and edit.
package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Version is the file format version this program reads and writes.
const Version = 1

const extension = ".json"

var (
	ErrExists   = errors.New("snapshot already exists")
	ErrNotFound = errors.New("snapshot not found")
)

// App is one app to open. Desktop is its launcher entry. Command, meant to be
// added by hand, is used instead when set.
type App struct {
	Class     string `json:"class"`
	Workspace int    `json:"workspace"`
	Desktop   string `json:"desktop,omitempty"`
	Command   string `json:"command,omitempty"`
}

// Snapshot is a saved set of apps.
type Snapshot struct {
	Version int       `json:"version"`
	SavedAt time.Time `json:"saved_at"`
	Apps    []App     `json:"apps"`
}

// Info summarises a snapshot for listing. Err is set if it cannot be read.
type Info struct {
	Name    string
	Apps    int
	SavedAt time.Time
	Err     error
}

// Store keeps snapshots as files in Dir.
type Store struct {
	Dir string
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

// ValidName reports whether name can be used for a snapshot. Names become
// file names, so this also keeps them inside the snapshot folder.
func ValidName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid snapshot name %q: use letters, digits, - and _, not starting with -", name)
	}
	return nil
}

// Save writes a snapshot. It returns ErrExists if the name is taken, unless
// force is set.
func (s Store) Save(name string, snap Snapshot, force bool) error {
	if err := ValidName(name); err != nil {
		return err
	}
	if !force {
		_, err := os.Stat(s.path(name))
		if err == nil {
			return fmt.Errorf("%q: %w", name, ErrExists)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return replaceFile(s.path(name), append(data, '\n'))
}

// replaceFile writes a temporary file and renames it over path, so a failure
// part-way never damages the existing file.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".reseat-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // does nothing once the rename has worked

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Load reads and checks a snapshot.
func (s Store) Load(name string) (Snapshot, error) {
	if err := ValidName(name); err != nil {
		return Snapshot{}, err
	}
	path := s.path(name)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, fmt.Errorf("%q: %w", name, ErrNotFound)
	}
	if err != nil {
		return Snapshot{}, err
	}

	var snap Snapshot
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields() // catches typing mistakes in edited files
	if err := decoder.Decode(&snap); err != nil {
		return Snapshot{}, fmt.Errorf("%s: %w", path, err)
	}
	if snap.Version != Version {
		return Snapshot{}, fmt.Errorf("%s: version %d is not supported, expected %d", path, snap.Version, Version)
	}
	if len(snap.Apps) == 0 {
		return Snapshot{}, fmt.Errorf("%s: there are no apps in this snapshot", path)
	}
	for i, app := range snap.Apps {
		if app.Workspace < 1 {
			return Snapshot{}, fmt.Errorf("%s: app %d (%s): workspace must be 1 or higher, not %d", path, i+1, app.Class, app.Workspace)
		}
	}
	return snap, nil
}

// List describes every snapshot, sorted by name.
func (s Store) List() ([]Info, error) {
	files, err := os.ReadDir(s.Dir) // sorted by name
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var infos []Info
	for _, file := range files {
		name, isJSON := strings.CutSuffix(file.Name(), extension)
		if !isJSON || ValidName(name) != nil {
			continue
		}
		snap, err := s.Load(name)
		infos = append(infos, Info{Name: name, Apps: len(snap.Apps), SavedAt: snap.SavedAt, Err: err})
	}
	return infos, nil
}

// Delete removes a snapshot.
func (s Store) Delete(name string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	err := os.Remove(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%q: %w", name, ErrNotFound)
	}
	return err
}

func (s Store) path(name string) string {
	return filepath.Join(s.Dir, name+extension)
}
