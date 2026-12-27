package hypr

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// fakeRunner stands in for the hyprctl program: it remembers the arguments
// it was called with and returns a canned answer.
type fakeRunner struct {
	args   []string
	output string
	err    error
}

func (f *fakeRunner) run(args ...string) ([]byte, error) {
	f.args = args
	return []byte(f.output), f.err
}

func TestClients(t *testing.T) {
	fake := &fakeRunner{output: `[{"address":"0x5a","class":"zen","pid":10,"workspace":{"id":1,"name":"1"}}]`}
	h := &Hyprctl{Run: fake.run}

	got, err := h.Clients()
	if err != nil {
		t.Fatal(err)
	}
	want := []Client{{Address: "0x5a", Class: "zen", PID: 10, Workspace: Workspace{ID: 1, Name: "1"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(fake.args, []string{"clients", "-j"}) {
		t.Errorf("called hyprctl with %q", fake.args)
	}
}

func TestClientsBadJSON(t *testing.T) {
	h := &Hyprctl{Run: (&fakeRunner{output: "not json"}).run}
	if _, err := h.Clients(); err == nil {
		t.Error("expected an error")
	}
}

func TestFailureIncludesOutput(t *testing.T) {
	h := &Hyprctl{Run: (&fakeRunner{output: "is Hyprland running?", err: errors.New("exit status 1")}).run}
	if _, err := h.Clients(); err == nil || !strings.Contains(err.Error(), "is Hyprland running?") {
		t.Errorf("got error %v, want it to include the output", err)
	}
}

func TestLaunch(t *testing.T) {
	fake := &fakeRunner{output: "ok\n"}
	h := &Hyprctl{Run: fake.run}

	if err := h.Launch("uwsm-app -- zen.desktop", 1); err != nil {
		t.Fatal(err)
	}
	want := []string{"eval", `hl.dispatch(hl.dsp.exec_cmd("uwsm-app -- zen.desktop", { workspace = "1 silent" }))`}
	if !reflect.DeepEqual(fake.args, want) {
		t.Errorf("got  %q\nwant %q", fake.args, want)
	}
}

func TestLaunchEscapes(t *testing.T) {
	fake := &fakeRunner{output: "ok"}
	h := &Hyprctl{Run: fake.run}

	if err := h.Launch(`a "b" \c`, 1); err != nil {
		t.Fatal(err)
	}
	if want := `"a \"b\" \\c"`; !strings.Contains(fake.args[1], want) {
		t.Errorf("%s does not contain %s", fake.args[1], want)
	}
}

// hyprctl can exit successfully and still print an error.
func TestLaunchNotOK(t *testing.T) {
	h := &Hyprctl{Run: (&fakeRunner{output: "error: bad"}).run}
	if err := h.Launch("x", 1); err == nil || !strings.Contains(err.Error(), "error: bad") {
		t.Errorf("got error %v, want it to include the output", err)
	}
}

func TestMove(t *testing.T) {
	fake := &fakeRunner{output: "ok"}
	h := &Hyprctl{Run: fake.run}

	if err := h.Move("0x5a", 4); err != nil {
		t.Fatal(err)
	}
	want := []string{"eval", `hl.dispatch(hl.dsp.window.move({ workspace = "4", follow = false, window = "address:0x5a" }))`}
	if !reflect.DeepEqual(fake.args, want) {
		t.Errorf("got  %q\nwant %q", fake.args, want)
	}
	fake.output = "error: bad"
	if h.Move("0x5a", 4) == nil {
		t.Error("expected an error")
	}
}
