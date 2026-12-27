package session

import (
	"reflect"
	"strings"
	"testing"

	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

func window(class string, pid, workspace int) hypr.Client {
	return hypr.Client{Class: class, PID: pid, Workspace: hypr.Workspace{ID: workspace}}
}

// lookup pretends every class except "unknown" has a launcher entry.
func lookup(class string) (string, bool) {
	if class == "unknown" {
		return "", false
	}
	return class + ".desktop", true
}

func app(class string, workspace int) snapshot.App {
	return snapshot.App{Class: class, Workspace: workspace, Desktop: class + ".desktop"}
}

func checkCapture(t *testing.T, windows []hypr.Client, want []snapshot.App) (notes []string) {
	t.Helper()
	got, notes := Capture(windows, lookup)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	return notes
}

func TestCaptureSortsByWorkspace(t *testing.T) {
	notes := checkCapture(t,
		[]hypr.Client{window("c", 1, 3), window("a", 2, 1), window("b", 3, 2), window("a2", 4, 1)},
		[]snapshot.App{app("a", 1), app("a2", 1), app("b", 2), app("c", 3)})
	if len(notes) != 0 {
		t.Errorf("unexpected notes: %q", notes)
	}
}

func TestCaptureSkipsSpecialWorkspaces(t *testing.T) {
	checkCapture(t,
		[]hypr.Client{window("a", 1, -98), window("b", 2, 1)},
		[]snapshot.App{app("b", 1)})
}

func TestCaptureMergesSameProcess(t *testing.T) {
	notes := checkCapture(t,
		[]hypr.Client{window("zen", 10, 4), window("zen", 10, 1)},
		[]snapshot.App{app("zen", 1)})
	if len(notes) != 1 || !strings.Contains(notes[0], "zen") || !strings.Contains(notes[0], "2 windows") {
		t.Errorf("notes: %q", notes)
	}
}

func TestCaptureKeepsSeparateProcesses(t *testing.T) {
	checkCapture(t,
		[]hypr.Client{window("foot", 1, 1), window("foot", 2, 2)},
		[]snapshot.App{app("foot", 1), app("foot", 2)})
}

// A browser and its web apps share a process but are different apps.
func TestCaptureKeepsDifferentClassesOfOneProcess(t *testing.T) {
	checkCapture(t,
		[]hypr.Client{window("chrome", 1, 1), window("chrome-mail", 1, 2)},
		[]snapshot.App{app("chrome", 1), app("chrome-mail", 2)})
}

func TestCaptureNotesMissingEntry(t *testing.T) {
	notes := checkCapture(t,
		[]hypr.Client{window("unknown", 1, 1)},
		[]snapshot.App{{Class: "unknown", Workspace: 1}})
	if len(notes) != 1 || !strings.Contains(notes[0], "unknown") {
		t.Errorf("notes: %q", notes)
	}
}

func TestPlan(t *testing.T) {
	byCommand := snapshot.App{Class: "tool", Workspace: 2, Command: "tool"}
	noWay := snapshot.App{Class: "unknown", Workspace: 3}

	got := Plan([]snapshot.App{app("zen", 1), byCommand, noWay, app("slack", 4)}, []hypr.Client{window("Zen", 1, 7)})
	want := []Step{{app("zen", 1), SkipOpen}, {byCommand, Launch}, {noWay, CannotLaunch}, {app("slack", 4), Launch}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestCommandLine(t *testing.T) {
	tests := []struct {
		app  snapshot.App
		want string
	}{
		{snapshot.App{Desktop: "zen.desktop"}, `uwsm-app -- 'zen.desktop'`},
		{snapshot.App{Desktop: "Google Photos.desktop"}, `uwsm-app -- gtk-launch 'Google Photos.desktop'`},
		{snapshot.App{Desktop: "Bob's.desktop"}, `uwsm-app -- gtk-launch 'Bob'\''s.desktop'`},
		{snapshot.App{Command: "my-tool --flag"}, `uwsm-app -- sh -c 'my-tool --flag'`},
		{snapshot.App{Desktop: "zen.desktop", Command: "zen -P work"}, `uwsm-app -- sh -c 'zen -P work'`},
		{snapshot.App{Command: `cd '/my dir' && A=1 x`}, `uwsm-app -- sh -c 'cd '\''/my dir'\'' && A=1 x'`},
	}
	for _, test := range tests {
		if got := CommandLine(test.app); got != test.want {
			t.Errorf("got %s, want %s", got, test.want)
		}
	}
}
