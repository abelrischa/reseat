// Package session decides what to save from the open windows, and what to
// launch from a snapshot. It does not touch the desktop itself.
package session

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

// Capture turns open windows into apps to save, ordered by workspace. lookup
// finds the launcher entry for a window class. The notes tell the user about
// windows that will not come back exactly as they are.
func Capture(clients []hypr.Client, lookup func(string) (string, bool)) (apps []snapshot.App, notes []string) {
	windows := slices.DeleteFunc(slices.Clone(clients), func(c hypr.Client) bool {
		return c.Workspace.ID < 1 // special workspaces, such as the scratchpad
	})
	slices.SortStableFunc(windows, func(a, b hypr.Client) int {
		return a.Workspace.ID - b.Workspace.ID
	})

	// Launching an app twice does not reliably give two windows, so windows
	// of one running app are saved once. A browser's web apps share its
	// process but have their own class, and stay separate.
	type key struct {
		pid   int
		class string
	}
	count := map[key]int{}
	for _, w := range windows {
		count[key{w.PID, w.Class}]++
	}

	saved := map[key]bool{}
	for _, w := range windows {
		k := key{w.PID, w.Class}
		if saved[k] {
			continue
		}
		saved[k] = true

		desktop, found := lookup(w.Class)
		apps = append(apps, snapshot.App{Class: w.Class, Workspace: w.Workspace.ID, Desktop: desktop})
		if count[k] > 1 {
			notes = append(notes, fmt.Sprintf("%s has %d windows; saved once, on workspace %d", w.Class, count[k], w.Workspace.ID))
		}
		if !found {
			notes = append(notes, fmt.Sprintf("%s (workspace %d) has no launcher entry; add a \"command\" to the snapshot file to restore it", w.Class, w.Workspace.ID))
		}
	}
	return apps, notes
}

// Action is what a restore does with one app.
type Action int

const (
	Launch       Action = iota
	SkipOpen            // a window of this app is already open
	CannotLaunch        // no launcher entry and no command
)

// Step is one app in a restore, with what to do about it.
type Step struct {
	App    snapshot.App
	Action Action
}

// Plan decides what to do with each saved app, given the windows open now.
func Plan(apps []snapshot.App, open []hypr.Client) []Step {
	isOpen := map[string]bool{}
	for _, c := range open {
		isOpen[strings.ToLower(c.Class)] = true
	}

	var steps []Step
	for _, app := range apps {
		action := Launch
		switch {
		case isOpen[strings.ToLower(app.Class)]:
			action = SkipOpen
		case app.Desktop == "" && app.Command == "":
			action = CannotLaunch
		}
		steps = append(steps, Step{App: app, Action: action})
	}
	return steps
}

// uwsmEntry matches the launcher entry names that uwsm-app accepts. It refuses
// others, such as names with spaces, which Omarchy web apps often have.
var uwsmEntry = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*\.desktop$`)

// CommandLine returns the shell command that starts app. uwsm-app is how
// Omarchy starts apps, so they get their own place in the session.
func CommandLine(app snapshot.App) string {
	switch {
	case app.Command != "":
		return "uwsm-app -- sh -c " + quote(app.Command)
	case uwsmEntry.MatchString(app.Desktop):
		return "uwsm-app -- " + quote(app.Desktop)
	default:
		return "uwsm-app -- gtk-launch " + quote(app.Desktop)
	}
}

// quote protects s from the shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
