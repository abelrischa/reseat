package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/abelrischa/reseat/internal/autostart"
	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

type launch struct {
	command   string
	workspace int
}

// fakeDesktop records launches instead of starting anything.
type fakeDesktop struct {
	windows  []hypr.Client
	launched []launch
	failOn   string         // launches whose command contains this fail
	landsOn  map[string]int // class to the workspace it wrongly opens on; 0 means it never opens
	moved    []string
}

func (f *fakeDesktop) Clients() ([]hypr.Client, error) { return f.windows, nil }

func (f *fakeDesktop) Launch(command string, workspace int) error {
	f.launched = append(f.launched, launch{command, workspace})
	if f.failOn != "" && strings.Contains(command, f.failOn) {
		return errors.New("launch refused")
	}
	class := strings.TrimSuffix(strings.TrimPrefix(command, "uwsm-app -- '"), ".desktop'")
	if wrong, set := f.landsOn[class]; set {
		workspace = wrong
	}
	if workspace > 0 {
		f.windows = append(f.windows, hypr.Client{Address: "new-" + class, Class: class, Workspace: hypr.Workspace{ID: workspace}})
	}
	return nil
}

func (f *fakeDesktop) Move(address string, workspace int) error {
	f.moved = append(f.moved, fmt.Sprintf("%s to %d", address, workspace))
	return nil
}

// harness is a CLI whose files are in a temporary folder.
type harness struct {
	*CLI
	t        *testing.T
	desktop  *fakeDesktop
	out, err bytes.Buffer
}

func newHarness(t *testing.T) *harness {
	dir := t.TempDir()
	h := &harness{t: t, desktop: &fakeDesktop{}}
	h.CLI = &CLI{
		Desktop: h.desktop,
		Lookup: func(class string) (string, bool) {
			if class == "unknown" {
				return "", false
			}
			return class + ".desktop", true
		},
		Store: snapshot.Store{Dir: filepath.Join(dir, "snapshots")},
		Hook:  autostart.Hook{Path: filepath.Join(dir, "hook"), LogPath: filepath.Join(dir, "log"), Exe: "/bin/reseat"},
		Now:   func() time.Time { return time.Date(2026, 12, 27, 19, 0, 0, 0, time.UTC) },
		Sleep: func(time.Duration) {},
		Out:   &h.out,
		Err:   &h.err,
	}
	return h
}

// run runs a command, checks its exit code, and returns only its own output.
func (h *harness) run(wantCode int, args ...string) (out, errOut string) {
	h.t.Helper()
	h.out.Reset()
	h.err.Reset()
	if code := h.Run(args); code != wantCode {
		h.t.Fatalf("reseat %s: exit %d, want %d\nstdout: %s\nstderr: %s",
			strings.Join(args, " "), code, wantCode, &h.out, &h.err)
	}
	return h.out.String(), h.err.String()
}

// open sets the open windows, on workspaces 1, 2, 3 and so on.
func (h *harness) open(classes ...string) {
	h.desktop.windows = nil
	for i, class := range classes {
		h.desktop.windows = append(h.desktop.windows,
			hypr.Client{Class: class, PID: i + 1, Workspace: hypr.Workspace{ID: i + 1}})
	}
}

// given saves a snapshot of the classes, then closes every window.
func (h *harness) given(name string, classes ...string) {
	h.t.Helper()
	h.open(classes...)
	h.run(0, "save", name)
	h.open()
}

func (h *harness) autostart() string {
	h.t.Helper()
	name, err := h.Hook.Current()
	if err != nil {
		h.t.Fatal(err)
	}
	return name
}

func contains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q does not contain %q", text, part)
		}
	}
}

func TestSave(t *testing.T) {
	h := newHarness(t)
	h.open("zen", "slack")
	out, _ := h.run(0, "save", "work")
	want := "Saved \"work\": 2 windows\n  workspace 1  zen\n  workspace 2  slack\n"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}

	snap, err := h.Store.Load("work")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Apps) != 2 || !snap.SavedAt.Equal(h.Now()) {
		t.Errorf("saved %+v", snap)
	}
}

func TestSaveShowsNotes(t *testing.T) {
	h := newHarness(t)
	h.open("unknown")
	out, _ := h.run(0, "save", "work")
	contains(t, out, `Saved "work": 1 window`, "unknown", "no launcher entry")
}

func TestSaveExisting(t *testing.T) {
	h := newHarness(t)
	h.open("zen")
	h.run(0, "save", "work")
	_, errOut := h.run(1, "save", "work")
	contains(t, errOut, "--force")
	h.run(0, "save", "work", "--force")
	h.run(0, "save", "--force", "work")
}

func TestSaveNoWindows(t *testing.T) {
	h := newHarness(t)
	h.run(1, "save", "work")
	if _, err := h.Store.Load("work"); !errors.Is(err, snapshot.ErrNotFound) {
		t.Errorf("got %v, want no snapshot", err)
	}
}

func TestRestore(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen", "slack", "notion")
	h.open("slack")

	out, _ := h.run(0, "restore", "work")
	want := []launch{{"uwsm-app -- 'zen.desktop'", 1}, {"uwsm-app -- 'notion.desktop'", 3}}
	if !reflect.DeepEqual(h.desktop.launched, want) {
		t.Errorf("launched %+v, want %+v", h.desktop.launched, want)
	}
	contains(t, out, "launched", "already open, skipped")
}

func TestRestoreMissing(t *testing.T) {
	h := newHarness(t)
	_, errOut := h.run(1, "restore", "work")
	contains(t, errOut, "work", "not found")
}

func TestRestoreContinuesAfterFailure(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen", "slack")
	h.desktop.failOn = "zen"

	_, errOut := h.run(1, "restore", "work")
	if len(h.desktop.launched) != 2 {
		t.Errorf("tried %d launches, want 2", len(h.desktop.launched))
	}
	contains(t, errOut, "zen", "launch refused")
}

func TestRestoreReportsUnlaunchable(t *testing.T) {
	h := newHarness(t)
	h.given("work", "unknown", "zen")
	_, errOut := h.run(1, "restore", "work")
	contains(t, errOut, "unknown")
	if len(h.desktop.launched) != 1 {
		t.Errorf("tried %d launches, want 1", len(h.desktop.launched))
	}
}

func TestRestoreMovesMisplacedWindow(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen", "code")
	h.desktop.landsOn = map[string]int{"code": 1}

	out, _ := h.run(0, "restore", "work")
	contains(t, out, "workspace 2  code: moved here from workspace 1")
	if want := []string{"new-code to 2"}; !reflect.DeepEqual(h.desktop.moved, want) {
		t.Errorf("moved %q, want %q", h.desktop.moved, want)
	}
}

func TestRestoreReportsMissingWindow(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen", "code")
	h.desktop.landsOn = map[string]int{"code": 0}

	_, errOut := h.run(1, "restore", "work")
	contains(t, errOut, "workspace 2  code: no window appeared within 30s", "1 of 2 apps")
}

func TestRestoreDryRun(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen")
	out, _ := h.run(0, "restore", "work", "--dry-run")
	contains(t, out, "would launch")
	if len(h.desktop.launched) != 0 {
		t.Errorf("a dry run launched %+v", h.desktop.launched)
	}
}

func TestList(t *testing.T) {
	h := newHarness(t)
	out, _ := h.run(0, "list")
	contains(t, out, "No snapshots")

	h.given("personal", "zen")
	h.given("work", "zen", "slack")
	h.run(0, "autostart", "work")
	if err := os.WriteFile(filepath.Join(h.Store.Dir, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _ = h.run(0, "list")
	want := "broken     unreadable: " + filepath.Join(h.Store.Dir, "broken.json") + ": unexpected EOF\n" +
		"personal   1 window    2026-12-27 19:00\n" +
		"  workspace 1  zen\n" +
		"work       2 windows   2026-12-27 19:00   autostart\n" +
		"  workspace 1  zen\n" +
		"  workspace 2  slack\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestAutostart(t *testing.T) {
	h := newHarness(t)
	h.run(1, "autostart", "work")
	if got := h.autostart(); got != "" {
		t.Errorf("autostart is %q after a failure", got)
	}
	h.given("work", "zen")
	h.run(0, "autostart", "work")
	if got := h.autostart(); got != "work" {
		t.Errorf("autostart is %q, want work", got)
	}
	h.run(0, "autostart", "--off")
	if got := h.autostart(); got != "" {
		t.Errorf("autostart is %q after --off", got)
	}
}

func TestDeleteTurnsOffAutostart(t *testing.T) {
	h := newHarness(t)
	h.given("work", "zen")
	h.given("personal", "zen")
	h.run(0, "autostart", "work")

	h.run(0, "delete", "personal")
	if got := h.autostart(); got != "work" {
		t.Errorf("deleting another snapshot changed autostart to %q", got)
	}
	out, _ := h.run(0, "delete", "work")
	contains(t, out, "Autostart is now off")
	if got := h.autostart(); got != "" {
		t.Errorf("autostart is still %q", got)
	}
	h.run(1, "delete", "work")
}

func TestUsage(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{
		{}, {"dance"}, {"save"}, {"restore"}, {"delete"}, {"autostart"},
		{"save", "a", "b"}, {"save", "a", "--dry-run"}, {"list", "a"}, {"autostart", "a", "--off"},
	} {
		_, errOut := h.run(2, args...)
		contains(t, errOut, "Usage:")
	}
	for _, arg := range []string{"help", "--help", "-h"} {
		out, _ := h.run(0, arg)
		contains(t, out, "Usage:")
	}
}
