// Package desktop finds the launcher entry (.desktop file) that belongs to a
// window, so the app can be started again later.
package desktop

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const extension = ".desktop"

// Index finds launcher entries by window class.
type Index struct {
	byWMClass  map[string]string // lower-case StartupWMClass to entry ID
	byFileName map[string]string // lower-case file name, no extension, to entry ID
}

// DefaultDirs lists the standard launcher entry folders, the user's own first.
func DefaultDirs() []string {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	system := os.Getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}

	var dirs []string
	for _, dir := range append([]string{home}, filepath.SplitList(system)...) {
		dirs = append(dirs, filepath.Join(dir, "applications"))
	}
	return dirs
}

// Load reads the launcher entries in dirs. When two folders have a match,
// the earlier folder wins. Missing folders are ignored.
func Load(dirs []string) (*Index, error) {
	ix := &Index{byWMClass: map[string]string{}, byFileName: map[string]string{}}
	seen := map[string]bool{}

	for _, dir := range dirs {
		files, err := os.ReadDir(dir) // sorted by name
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			id := file.Name()
			if !strings.HasSuffix(id, extension) || seen[id] {
				continue
			}
			// An entry replaces one with the same name in a later folder,
			// even when it only exists to hide it.
			seen[id] = true

			entry, err := parse(filepath.Join(dir, id))
			if err != nil {
				continue // one unreadable entry should not stop the rest
			}
			if entry["Hidden"] == "true" || entry["NoDisplay"] == "true" {
				continue
			}
			addIfNew(ix.byWMClass, entry["StartupWMClass"], id)
			addIfNew(ix.byFileName, strings.TrimSuffix(id, extension), id)
		}
	}
	return ix, nil
}

// Lookup returns the ID of the entry for a window class, such as
// "zen.desktop". It ignores case.
func (ix *Index) Lookup(class string) (id string, ok bool) {
	key := strings.ToLower(class)
	if id, ok := ix.byWMClass[key]; ok {
		return id, true
	}
	id, ok = ix.byFileName[key]
	return id, ok
}

func addIfNew(m map[string]string, name, id string) {
	key := strings.ToLower(name)
	if _, exists := m[key]; key != "" && !exists {
		m[key] = id
	}
}

// parse reads the key=value lines of a file's [Desktop Entry] section.
func parse(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := map[string]string{}
	inEntry := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if key, value, found := strings.Cut(line, "="); inEntry && found {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return values, scanner.Err()
}
