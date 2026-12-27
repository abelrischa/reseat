# reseat: design (version 1)

Status: approved
Date: 2026-12-27

## Change after the first reboot test

VS Code opened on the wrong workspace even though it was not running before. Its
`code` command is a script that hands over to another process, and Hyprland only
applies the workspace rule to the process it started. So `restore` now also
waits up to 30 seconds for each launched app's window, and moves it if it is on
the wrong workspace. It never touches windows that were open before. Where the
text below says that version 1 does not watch for or move windows, this section
replaces it.

## Intent

After a full shutdown, get the same apps back on the same Hyprland workspaces
without opening them by hand. It is also a project for learning Go, and will be
published on GitHub. So the code should stay small and readable, and lean on the
standard library.

## What it does

```
reseat save <name> [--force]       save the open apps and their workspaces
reseat restore <name> [--dry-run]  open the apps from a snapshot
reseat list                        list snapshots, marking the autostart one
reseat delete <name>               delete a snapshot
reseat autostart <name>            restore this snapshot after every login
reseat autostart --off             stop doing that
```

Saving is manual. `save` refuses to replace an existing snapshot unless given
`--force`, and refuses to save when no windows are open. Restoring only opens apps; it never closes or moves a window.

## Decided together

- Go, named `reseat`.
- Named snapshots, saved by hand.
- One chosen snapshot restores itself at startup.
- Version 1 launches each app with a workspace rule and does not watch for the
  windows afterwards. Startup is the main use, when apps are not running yet.

## Approaches considered

| Approach | Trade-off |
|---|---|
| Launch with a workspace rule (picked) | Least code. Misses if the app is already running, and cannot tell. |
| Launch, watch for the window, move it | Catches every case, but needs event handling, matching and timeouts. Planned for version 2. |
| Replay the process's command line | Works without a launcher entry, but breaks when an app reports its command as one string, as Chrome can. |

Tested on Hyprland 0.57.2: foot, Calculator and Folio opened on the requested
workspace when not running. New windows of Zen and VS Code, already running,
opened on the current workspace instead, while Hyprland still answered `ok`.

## How it works

**Save.** Read `hyprctl clients -j`. Skip scratchpad (special) workspaces. Find
each window's launcher entry (`.desktop` file) from its class: first by
`StartupWMClass`, then by file name, both ignoring case. User entries win over
system ones. Windows that share both a process and a class become one
entry, on the first window's workspace, and `save` says so. Windows with no launcher entry are
reported and saved without a way to launch them.

**Snapshot file.** `~/.local/share/reseat/<name>.json`, readable and editable:

```json
{
  "version": 1,
  "saved_at": "2026-12-27T19:00:00+07:00",
  "apps": [
    { "class": "zen", "workspace": 1, "desktop": "zen.desktop" },
    { "class": "my-tool", "workspace": 6, "command": "my-tool --flag" }
  ]
}
```

`command` is for apps with no launcher entry, and is added by hand. Names may
use letters, digits, `-` and `_`. Files are written to a temporary file and then
renamed, so a failed save cannot damage a good snapshot.

**Restore.** Skip apps that already have a window open when restore starts, and
say so. Launch the rest in order, each on its saved workspace without switching
to it:

```
hl.dispatch(hl.dsp.exec_cmd("uwsm-app -- zen.desktop", { workspace = "1 silent" }))
```

One app failing does not stop the others. The exit code is non-zero if any
failed. `--dry-run` prints the plan and launches nothing.

**Autostart.** `autostart <name>` writes
`~/.config/omarchy/hooks/post-boot.d/reseat`, which runs
`reseat restore <name>` with the program's full path. `--off` removes that file.
Omarchy runs these hooks about two seconds after Hyprland starts, which includes
logging out and back in, not only booting. Output goes to
`~/.local/state/reseat/restore.log`.

## Known limits, to state in the README

- Apps come back, not their contents. Tabs and files depend on each app.
- Tiling positions, window sizes and floating state are not saved.
- An app already running in the background can open on the wrong workspace.
  Omarchy keeps some default browsers running hidden from login, so this can
  affect those users even at startup. It does not affect Zen here.
- Extra windows that an app reopens by itself may land on the wrong workspace.
- Omarchy web apps may not match a launcher entry, and then need a `command`.
- Needs Omarchy with Hyprland's Lua configuration.

## Not in version 1

Watching for and moving windows, automatic saving, terminal folders, a snapshot
picker, and support for desktops other than Omarchy.

## What would make this a failure

- Closing windows or losing work.
- Overwriting a good snapshot without being asked to.
- Saying an app was restored when all it knows is that a launch was requested.
  Messages therefore say "launched".

## Left to the builder

Package layout, command parsing, exact wording, and the release process.
Matching, planning and file handling must be testable without Hyprland running.
Go is not installed on this machine yet, so that is the first step.

## How we will know it works

Automated tests cover matching, planning and snapshot files. Then one real
check: save the current five-app layout, turn on autostart, reboot, and see each
app on its workspace.
