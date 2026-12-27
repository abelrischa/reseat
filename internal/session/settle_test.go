package session

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

// timeline is a desktop whose windows change each time it is looked at. The
// last entry stays once the timeline runs out.
type timeline struct {
	looks   [][]hypr.Client
	looked  int
	moved   map[string]int // address to workspace
	moveErr error
}

func (d *timeline) Clients() ([]hypr.Client, error) {
	look := d.looks[min(d.looked, len(d.looks)-1)]
	d.looked++
	return look, nil
}

func (d *timeline) Move(address string, workspace int) error {
	if d.moved == nil {
		d.moved = map[string]int{}
	}
	d.moved[address] = workspace
	return d.moveErr
}

func at(address, class string, workspace int) hypr.Client {
	return hypr.Client{Address: address, Class: class, Workspace: hypr.Workspace{ID: workspace}}
}

func settle(t *testing.T, d *timeline, before []hypr.Client, apps ...snapshot.App) ([]Outcome, time.Duration) {
	t.Helper()
	var waited time.Duration
	outcomes, err := Settle(d, apps, before, 30*time.Second, func(d time.Duration) { waited += d })
	if err != nil {
		t.Fatal(err)
	}
	return outcomes, waited
}

func checkMoves(t *testing.T, d *timeline, want map[string]int) {
	t.Helper()
	if len(d.moved)+len(want) > 0 && !reflect.DeepEqual(d.moved, want) {
		t.Errorf("moved %v, want %v", d.moved, want)
	}
}

func TestSettleLeavesCorrectWindows(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{{at("a", "zen", 1)}}}
	got, waited := settle(t, d, nil, app("zen", 1))
	if want := []Outcome{{App: app("zen", 1), Appeared: true, From: 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	checkMoves(t, d, nil)
	if waited != 0 {
		t.Errorf("waited %v with nothing to wait for", waited)
	}
}

// VS Code does this: the window comes later, on the workspace in view.
func TestSettleMovesLateWindow(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{{}, {}, {at("a", "Code", 5)}}}
	got, _ := settle(t, d, nil, app("code", 4))
	if want := []Outcome{{App: app("code", 4), Appeared: true, From: 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	checkMoves(t, d, map[string]int{"a": 4})
}

func TestSettleNeverTouchesOtherWindows(t *testing.T) {
	old := at("old", "zen", 7)
	d := &timeline{looks: [][]hypr.Client{{old, at("b", "slack", 7), at("new", "zen", 7)}}}
	settle(t, d, []hypr.Client{old}, app("zen", 1))
	checkMoves(t, d, map[string]int{"new": 1})
}

func TestSettleGivesUp(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{{}}}
	got, waited := settle(t, d, nil, app("zen", 1))
	if want := []Outcome{{App: app("zen", 1)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if waited != 30*time.Second {
		t.Errorf("waited %v, want 30s", waited)
	}
}

// With two windows of one class, the one already in place must stay there.
func TestSettlePairsWindowsOfOneClass(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{{at("a", "foot", 5), at("b", "foot", 1)}}}
	settle(t, d, nil, app("foot", 1), app("foot", 2))
	checkMoves(t, d, map[string]int{"a": 2})
}

// Once a window has been dealt with, the user may move it.
func TestSettleHandlesEachWindowOnce(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{
		{at("a", "zen", 1)},
		{at("a", "zen", 8)},
		{at("a", "zen", 8), at("b", "slack", 2)},
	}}
	settle(t, d, nil, app("zen", 1), app("slack", 2))
	checkMoves(t, d, nil)
}

func TestSettleReportsFailedMove(t *testing.T) {
	d := &timeline{looks: [][]hypr.Client{{at("a", "zen", 5)}}, moveErr: errors.New("no")}
	got, _ := settle(t, d, nil, app("zen", 1))
	if !got[0].Appeared || got[0].Err == nil {
		t.Errorf("got %+v, want a move error", got[0])
	}
}
