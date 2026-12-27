# reseat

Save which apps are open on each workspace in [Omarchy](https://omarchy.org),
and open them again later or every time you log in.

```console
$ reseat save work
Saved "work": 3 windows
  workspace 1  zen
  workspace 2  slack
  workspace 3  notion

$ reseat autostart work
"work" will be restored after every login
```

`reseat` never closes a window, and never moves one that was already open. If an
app it just started opens on the wrong workspace, it moves that window.

## Install

You need Omarchy with Hyprland's Lua configuration (tested with Omarchy 4.6.3
and Hyprland 0.57.2) and [Go](https://go.dev) 1.27 or newer
(`omarchy install dev-env go`).

```bash
GOBIN=~/.local/bin go install github.com/abelrischa/reseat@latest
```

Setting `GOBIN` matters if Go came from Omarchy. Otherwise the program goes into
a folder that belongs to one Go version, and autostart stops working when you
remove that version.

For Tab completion in bash, run this and open a new terminal:

```bash
mkdir -p ~/.local/share/bash-completion/completions
reseat completion bash > ~/.local/share/bash-completion/completions/reseat
```

## Commands

| Command | What it does |
|---|---|
| `reseat save <name>` | Save the open apps and their workspaces. `--force` replaces an existing snapshot |
| `reseat restore <name>` | Open the apps that are not open already. `--dry-run` only shows the plan |
| `reseat list` | List snapshots and the apps in them |
| `reseat delete <name>` | Delete a snapshot |
| `reseat autostart <name>` | Restore this snapshot after every login |
| `reseat autostart --off` | Stop doing that |
| `reseat completion bash` | Print the Tab completion script for bash |

## Snapshot files

Snapshots are files you can edit, in `~/.local/share/reseat/<name>.json`:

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

`desktop` is the app's launcher entry. If an app has none, `save` tells you, and
you can add a `command` to run instead. If both are set, `command` is used.
Commands run in a shell (`sh`), so only restore snapshot files you trust.

## Known limits

- Apps come back, not what was in them. Tabs and files depend on each app.
- Tiling positions, window sizes and floating state are not saved, and
  scratchpad windows are skipped.
- Several windows of one running app are saved once. Extra windows that the app
  reopens by itself may land on the wrong workspace.
- Some apps, such as VS Code, open on the current workspace first and are moved a
  moment later.
- `reseat` waits up to 30 seconds for each window. A window that opens later than
  that stays where it opened, and the app is reported as missing.
- Omarchy web apps may not match a launcher entry, and then need a `command`.
- Autostart runs after every login, not only after a boot.

If autostart does not do what you expect, look in
`~/.local/state/reseat/restore.log`.

## Alternatives

These do more, including saving automatically and restoring terminal folders:

- [wbarakat/omarchy-session-restore](https://github.com/wbarakat/omarchy-session-restore)
- [westphae/omarchy-session-restore](https://github.com/westphae/omarchy-session-restore)

## Uninstall

```bash
reseat autostart --off
rm ~/.local/bin/reseat ~/.local/share/bash-completion/completions/reseat
rm -r ~/.local/share/reseat ~/.local/state/reseat
```

## License

[MIT](LICENSE)
