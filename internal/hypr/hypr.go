// Package hypr talks to the running Hyprland session through hyprctl.
package hypr

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// Workspace is the workspace a window is on. Special workspaces, such as the
// scratchpad, have negative IDs.
type Workspace struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Client is one open window.
type Client struct {
	Class     string    `json:"class"`
	PID       int       `json:"pid"`
	Workspace Workspace `json:"workspace"`
}

// Runner runs hyprctl with the given arguments and returns what it printed.
type Runner func(args ...string) ([]byte, error)

// Hyprctl sends requests to Hyprland. Tests replace Run with a fake.
type Hyprctl struct {
	Run Runner
}

// New returns a Hyprctl that runs the real hyprctl program.
func New() *Hyprctl {
	return &Hyprctl{Run: func(args ...string) ([]byte, error) {
		return exec.Command("hyprctl", args...).CombinedOutput()
	}}
}

// Clients lists the open windows.
func (h *Hyprctl) Clients() ([]Client, error) {
	out, err := h.run("clients", "-j")
	if err != nil {
		return nil, err
	}
	var clients []Client
	if err := json.Unmarshal(out, &clients); err != nil {
		return nil, fmt.Errorf("reading the window list from hyprctl: %w", err)
	}
	return clients, nil
}

// Launch asks Hyprland to run command and open its window on workspace,
// without switching to it. A nil error means the launch was accepted, not that
// a window appeared.
func (h *Hyprctl) Launch(command string, workspace int) error {
	lua := fmt.Sprintf(`hl.dispatch(hl.dsp.exec_cmd(%s, { workspace = "%d silent" }))`, luaString(command), workspace)
	out, err := h.run("eval", lua)
	if err != nil {
		return err
	}
	// hyprctl can exit successfully and still report an error in its output.
	if reply := strings.TrimSpace(string(out)); reply != "ok" {
		return fmt.Errorf("Hyprland refused the launch: %s", reply)
	}
	return nil
}

func (h *Hyprctl) run(args ...string) ([]byte, error) {
	out, err := h.Run(args...)
	if err != nil {
		return nil, fmt.Errorf("running hyprctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// luaString quotes s as a Lua string. strconv.Quote is not used because some
// of its escapes, such as \u00e9, are not valid Lua.
func luaString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}
