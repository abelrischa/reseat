package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/abelrischa/reseat/internal/autostart"
	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/session"
	"github.com/abelrischa/reseat/internal/snapshot"
)

const usage = `reseat saves which apps are open on each workspace, and opens them again.

Usage:
  reseat save <name> [--force]       save the open apps and their workspaces
  reseat restore <name> [--dry-run]  open the apps from a snapshot
  reseat list                        list snapshots
  reseat delete <name>               delete a snapshot
  reseat autostart <name>            restore this snapshot after every login
  reseat autostart --off             stop doing that
  reseat completion bash             print the Tab completion script for bash
`

//go:embed completion.bash
var bashCompletion string

// Desktop is what the commands need from Hyprland.
type Desktop interface {
	Clients() ([]hypr.Client, error)
	Launch(command string, workspace int) error
	Move(address string, workspace int) error
}

// windowTimeout is how long a restore waits for windows to appear.
const windowTimeout = 30 * time.Second

// CLI holds everything the commands use, so tests can replace the parts that
// touch the real desktop.
type CLI struct {
	Desktop  Desktop
	Lookup   func(class string) (desktop string, ok bool)
	Store    snapshot.Store
	Hook     autostart.Hook
	Now      func() time.Time
	Sleep    func(time.Duration)
	Out, Err io.Writer
}

// errUsage means the command was typed wrong.
var errUsage = errors.New("wrong usage")

// Run runs one command and returns the exit code: 0 for success, 1 for
// failure and 2 for wrong usage.
func (c *CLI) Run(args []string) int {
	err := c.dispatch(args)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprint(c.Err, usage)
		return 2
	default:
		fmt.Fprintf(c.Err, "reseat: %v\n", err)
		return 1
	}
}

func (c *CLI) dispatch(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	command, args := args[0], args[1:]
	switch command {
	case "save":
		name, force, err := nameAndFlag(args, "--force")
		if err != nil {
			return err
		}
		return c.save(name, force)
	case "restore":
		name, dryRun, err := nameAndFlag(args, "--dry-run")
		if err != nil {
			return err
		}
		return c.restore(name, dryRun)
	case "delete":
		name, _, err := nameAndFlag(args, "")
		if err != nil {
			return err
		}
		return c.delete(name)
	case "autostart":
		if slices.Equal(args, []string{"--off"}) {
			return c.autostartOff()
		}
		name, _, err := nameAndFlag(args, "")
		if err != nil {
			return err
		}
		return c.autostartOn(name)
	case "list":
		if len(args) > 0 {
			return errUsage
		}
		return c.list()
	case "completion":
		if !slices.Equal(args, []string{"bash"}) {
			return errUsage
		}
		fmt.Fprint(c.Out, bashCompletion)
		return nil
	case "help", "--help", "-h":
		fmt.Fprint(c.Out, usage)
		return nil
	}
	return errUsage
}

// nameAndFlag reads one snapshot name and one optional flag, in any order.
// The standard flag package only accepts flags before the name.
func nameAndFlag(args []string, flag string) (name string, set bool, err error) {
	for _, arg := range args {
		switch {
		case strings.HasPrefix(arg, "-") && arg == flag:
			set = true
		case strings.HasPrefix(arg, "-") || name != "":
			return "", false, errUsage
		default:
			name = arg
		}
	}
	if name == "" {
		return "", false, errUsage
	}
	return name, set, nil
}

func (c *CLI) save(name string, force bool) error {
	clients, err := c.Desktop.Clients()
	if err != nil {
		return err
	}
	apps, notes := session.Capture(clients, c.Lookup)
	if len(apps) == 0 {
		return errors.New("no windows are open, so there is nothing to save")
	}
	err = c.Store.Save(name, snapshot.Snapshot{Version: snapshot.Version, SavedAt: c.Now(), Apps: apps}, force)
	if errors.Is(err, snapshot.ErrExists) {
		return fmt.Errorf("%w; use --force to replace it", err)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(c.Out, "Saved %q: %s\n", name, windows(len(apps)))
	c.printApps(apps)
	for _, note := range notes {
		fmt.Fprintf(c.Out, "  note: %s\n", note)
	}
	return nil
}

func (c *CLI) restore(name string, dryRun bool) error {
	snap, err := c.Store.Load(name)
	if err != nil {
		return err
	}
	open, err := c.Desktop.Clients()
	if err != nil {
		return err
	}

	failed := 0
	var launched []snapshot.App
	for _, step := range session.Plan(snap.Apps, open) {
		app := step.App
		result := ""
		switch {
		case step.Action == session.SkipOpen:
			result = "already open, skipped"
		case step.Action == session.CannotLaunch:
			failed++
			fmt.Fprintf(c.Err, "workspace %d  %s: no launcher entry or command, cannot launch\n", app.Workspace, app.Class)
			continue
		case dryRun:
			result = "would launch"
		default:
			if err := c.Desktop.Launch(session.CommandLine(app), app.Workspace); err != nil {
				failed++
				fmt.Fprintf(c.Err, "workspace %d  %s: %v\n", app.Workspace, app.Class, err)
				continue
			}
			launched = append(launched, app)
			result = "launched"
		}
		fmt.Fprintf(c.Out, "workspace %d  %s: %s\n", app.Workspace, app.Class, result)
	}

	outcomes, err := session.Settle(c.Desktop, launched, open, windowTimeout, c.Sleep)
	if err != nil {
		return err
	}
	for _, o := range outcomes {
		switch {
		case !o.Appeared:
			failed++
			fmt.Fprintf(c.Err, "workspace %d  %s: no window appeared within %v\n", o.App.Workspace, o.App.Class, windowTimeout)
		case o.Err != nil:
			failed++
			fmt.Fprintf(c.Err, "workspace %d  %s: opened on workspace %d and could not be moved: %v\n", o.App.Workspace, o.App.Class, o.From, o.Err)
		case o.From != o.App.Workspace:
			fmt.Fprintf(c.Out, "workspace %d  %s: moved here from workspace %d\n", o.App.Workspace, o.App.Class, o.From)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d apps could not be restored", failed, len(snap.Apps))
	}
	return nil
}

func (c *CLI) list() error {
	infos, err := c.Store.List()
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		fmt.Fprintln(c.Out, "No snapshots yet. Save one with: reseat save <name>")
		return nil
	}
	current, err := c.Hook.Current()
	if err != nil {
		return err
	}

	width := 0
	for _, info := range infos {
		width = max(width, len(info.Name))
	}
	for _, info := range infos {
		if info.Err != nil {
			fmt.Fprintf(c.Out, "%-*s   unreadable: %v\n", width, info.Name, info.Err)
			continue
		}
		mark := ""
		if info.Name == current {
			mark = "   autostart"
		}
		fmt.Fprintf(c.Out, "%-*s   %-9s   %s%s\n", width, info.Name, windows(len(info.Apps)), info.SavedAt.Format("2006-01-02 15:04"), mark)
		c.printApps(info.Apps)
	}
	return nil
}

// printApps lists apps under a snapshot's heading.
func (c *CLI) printApps(apps []snapshot.App) {
	for _, app := range apps {
		fmt.Fprintf(c.Out, "  workspace %d  %s\n", app.Workspace, app.Class)
	}
}

func (c *CLI) delete(name string) error {
	if err := c.Store.Delete(name); err != nil {
		return err
	}
	fmt.Fprintf(c.Out, "Deleted %q\n", name)

	current, err := c.Hook.Current()
	if err != nil || current != name {
		return err
	}
	if err := c.Hook.Disable(); err != nil {
		return err
	}
	fmt.Fprintln(c.Out, "Autostart is now off, because it used this snapshot")
	return nil
}

func (c *CLI) autostartOn(name string) error {
	if _, err := c.Store.Load(name); err != nil {
		return err
	}
	if err := c.Hook.Enable(name); err != nil {
		return err
	}
	fmt.Fprintf(c.Out, "%q will be restored after every login\n", name)
	return nil
}

func (c *CLI) autostartOff() error {
	if err := c.Hook.Disable(); err != nil {
		return err
	}
	fmt.Fprintln(c.Out, "Autostart is off")
	return nil
}

func windows(n int) string {
	if n == 1 {
		return "1 window"
	}
	return fmt.Sprintf("%d windows", n)
}
