// Reseat saves which apps are open on each Hyprland workspace, and opens them
// again later or at login.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/abelrischa/reseat/internal/autostart"
	"github.com/abelrischa/reseat/internal/desktop"
	"github.com/abelrischa/reseat/internal/hypr"
	"github.com/abelrischa/reseat/internal/snapshot"
)

func main() {
	cli, err := newCLI()
	if err != nil {
		fmt.Fprintf(os.Stderr, "reseat: %v\n", err)
		os.Exit(1)
	}
	os.Exit(cli.Run(os.Args[1:]))
}

// newCLI connects the commands to the real desktop and home folder.
func newCLI() (*CLI, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	entries, err := desktop.Load(desktop.DefaultDirs())
	if err != nil {
		return nil, err
	}
	return &CLI{
		Desktop: hypr.New(),
		Lookup:  entries.Lookup,
		Store:   snapshot.Store{Dir: filepath.Join(envOr("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), "reseat")},
		Hook: autostart.Hook{
			Path:    filepath.Join(home, ".config", "omarchy", "hooks", "post-boot.d", "reseat"),
			LogPath: filepath.Join(envOr("XDG_STATE_HOME", filepath.Join(home, ".local", "state")), "reseat", "restore.log"),
			Exe:     exe,
		},
		Now:   time.Now,
		Sleep: time.Sleep,
		Out:   os.Stdout,
		Err:   os.Stderr,
	}, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
