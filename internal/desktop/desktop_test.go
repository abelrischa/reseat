package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// folder creates a temporary applications folder. files maps a file name to
// the lines of its [Desktop Entry] section.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		content := "[Desktop Entry]\nType=Application\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// check loads dirs and looks up class. An empty want means "no match".
func check(t *testing.T, class, want string, dirs ...string) {
	t.Helper()
	ix, err := Load(dirs)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := ix.Lookup(class)
	if got != want || ok != (want != "") {
		t.Errorf("Lookup(%q) = %q, %v; want %q", class, got, ok, want)
	}
}

func TestLookupByWMClass(t *testing.T) {
	dir := folder(t, map[string]string{"com.notion.app.desktop.notion.desktop": "StartupWMClass=notion"})
	check(t, "notion", "com.notion.app.desktop.notion.desktop", dir)
}

func TestLookupByFileName(t *testing.T) {
	dir := folder(t, map[string]string{"com.microsoft.VSCode.desktop": "Exec=code"})
	check(t, "com.microsoft.VSCode", "com.microsoft.VSCode.desktop", dir)
}

func TestLookupIgnoresCase(t *testing.T) {
	dir := folder(t, map[string]string{"x.desktop": "StartupWMClass=Slack", "Folio.desktop": ""})
	check(t, "slack", "x.desktop", dir)
	check(t, "folio", "Folio.desktop", dir)
}

func TestWMClassBeatsFileName(t *testing.T) {
	dir := folder(t, map[string]string{"a.desktop": "StartupWMClass=b", "b.desktop": ""})
	check(t, "b", "a.desktop", dir)
}

func TestUserEntryWins(t *testing.T) {
	user := folder(t, map[string]string{"z-mine.desktop": "StartupWMClass=zen"})
	system := folder(t, map[string]string{"a-theirs.desktop": "StartupWMClass=zen"})
	check(t, "zen", "z-mine.desktop", user, system)
}

func TestHiddenMasksSystemEntry(t *testing.T) {
	user := folder(t, map[string]string{"zen.desktop": "Hidden=true"})
	system := folder(t, map[string]string{"zen.desktop": "StartupWMClass=zen"})
	check(t, "zen", "", user, system)
}

func TestIgnoresNoDisplay(t *testing.T) {
	dir := folder(t, map[string]string{"handler.desktop": "StartupWMClass=code\nNoDisplay=true"})
	check(t, "code", "", dir)
}

func TestIgnoresActionSections(t *testing.T) {
	dir := folder(t, map[string]string{"app.desktop": "Exec=app\n[Desktop Action x]\nStartupWMClass=other"})
	check(t, "other", "", dir)
}

func TestUnknownAndEmptyClass(t *testing.T) {
	dir := folder(t, map[string]string{"app.desktop": "StartupWMClass="})
	check(t, "nope", "", dir)
	check(t, "", "", dir)
}

func TestLoadIgnoresMissingFolder(t *testing.T) {
	dir := folder(t, map[string]string{"app.desktop": ""})
	check(t, "app", "app.desktop", filepath.Join(dir, "missing"), dir)
}

func TestDefaultDirs(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "")
	want := []string{"/home/me/.local/share/applications", "/usr/local/share/applications", "/usr/share/applications"}
	if got := DefaultDirs(); !reflect.DeepEqual(got, want) {
		t.Errorf("defaults: got %q, want %q", got, want)
	}

	t.Setenv("XDG_DATA_HOME", "/data")
	t.Setenv("XDG_DATA_DIRS", "/a:/b")
	want = []string{"/data/applications", "/a/applications", "/b/applications"}
	if got := DefaultDirs(); !reflect.DeepEqual(got, want) {
		t.Errorf("from environment: got %q, want %q", got, want)
	}
}
