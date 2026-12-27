package autostart

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// newHook returns a hook in a temporary folder. Its program is a script that
// prints its arguments, and the paths contain characters a shell treats
// specially.
func newHook(t *testing.T) Hook {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "it's a $HOME")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "reseat")
	if err := os.WriteFile(exe, []byte("#!/bin/bash\necho \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Hook{
		Path:    filepath.Join(dir, "post-boot.d", "reseat"),
		LogPath: filepath.Join(dir, "state", "restore.log"),
		Exe:     exe,
	}
}

func checkCurrent(t *testing.T, h Hook, want string) {
	t.Helper()
	got, err := h.Current()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Current() = %q, want %q", got, want)
	}
}

func TestEnableThenCurrent(t *testing.T) {
	h := newHook(t)
	checkCurrent(t, h, "")
	for _, name := range []string{"work", "personal"} {
		if err := h.Enable(name); err != nil {
			t.Fatal(err)
		}
		checkCurrent(t, h, name)
	}
}

func TestDisable(t *testing.T) {
	h := newHook(t)
	if err := h.Enable("work"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.Disable(); err != nil {
			t.Fatal(err)
		}
		checkCurrent(t, h, "")
	}
}

// Omarchy runs each hook with bash, so the test does the same.
func TestHookRuns(t *testing.T) {
	h := newHook(t)
	if err := h.Enable("work"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", h.Path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	log, err := os.ReadFile(h.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	// Each run starts with the date, to tell logins apart.
	want := regexp.MustCompile(`^== \d{4}-\d\d-\d\d \d\d:\d\d:\d\d\nrestore work\n$`)
	if !want.Match(log) {
		t.Errorf("log is %q, want it to match %s", log, want)
	}
}
