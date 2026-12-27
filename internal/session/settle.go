package session

import (
	"slices"
	"strings"
	"time"

	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

// interval is how often Settle looks for new windows.
const interval = 250 * time.Millisecond

// Mover is what Settle needs from Hyprland.
type Mover interface {
	Clients() ([]hypr.Client, error)
	Move(address string, workspace int) error
}

// Outcome is what became of one launched app. From is the workspace its
// window opened on. Err is set if the window could not be moved.
type Outcome struct {
	App      snapshot.App
	Appeared bool
	From     int
	Err      error
}

// Settle waits for the windows of launched apps, and moves those that opened
// on the wrong workspace. Hyprland only places a window itself when it belongs
// to the process it started, and some apps, such as VS Code, are started
// through a script that hands over to another process.
//
// Windows in before were there already and are never touched. Settle returns
// when every app has a window, or after timeout.
func Settle(desktop Mover, launched []snapshot.App, before []hypr.Client, timeout time.Duration, sleep func(time.Duration)) ([]Outcome, error) {
	outcomes := make([]Outcome, len(launched))
	for i, app := range launched {
		outcomes[i].App = app
	}
	handled := map[string]bool{} // window addresses
	for _, window := range before {
		handled[window.Address] = true
	}

	for waited := time.Duration(0); ; waited += interval {
		windows, err := desktop.Clients()
		if err != nil {
			return outcomes, err
		}
		windows = slices.DeleteFunc(slices.Clone(windows), func(w hypr.Client) bool { return handled[w.Address] })

		// Pair up windows that are already in place first, so that they are
		// not moved to make room for another window of the same app.
		for _, inPlace := range []bool{true, false} {
			for _, window := range windows {
				if handled[window.Address] {
					continue
				}
				i := slices.IndexFunc(outcomes, func(o Outcome) bool {
					return !o.Appeared && strings.EqualFold(o.App.Class, window.Class) &&
						(!inPlace || o.App.Workspace == window.Workspace.ID)
				})
				if i < 0 {
					continue
				}
				handled[window.Address] = true
				outcomes[i].Appeared = true
				outcomes[i].From = window.Workspace.ID
				if !inPlace {
					outcomes[i].Err = desktop.Move(window.Address, outcomes[i].App.Workspace)
				}
			}
		}

		waiting := slices.ContainsFunc(outcomes, func(o Outcome) bool { return !o.Appeared })
		if !waiting || waited >= timeout {
			return outcomes, nil
		}
		sleep(interval)
	}
}
