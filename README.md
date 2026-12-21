# Germ

[**English**](README.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/mengzhuo/germ/actions/workflows/ci.yml/badge.svg)](https://github.com/mengzhuo/germ/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mengzhuo/germ.svg)](https://pkg.go.dev/github.com/mengzhuo/germ)
[![Go Report Card](https://goreportcard.com/badge/github.com/mengzhuo/germ)](https://goreportcard.com/report/github.com/mengzhuo/germ)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
![Platform](https://img.shields.io/badge/platform-windows-lightgrey)

[Homepage](https://github.com/mengzhuo/germ) · [Releases](https://github.com/mengzhuo/germ/releases) · [Issues](https://github.com/mengzhuo/germ/issues)

**A Git Bash replacement for Windows: a native terminal emulator in pure Go, with zero cgo.**

Germ draws its window and controls with [Gio](https://gioui.org), interprets VT sequences with the pure-Go
core of [govt](https://github.com/mengzhuo/govt) v0.8.0, and runs your bash through Windows' ConPTY. There is no C
anywhere in the chain: built with `CGO_ENABLED=0`, it ships as a single exe and needs no Ghostty DLL.

The window layer is the Gio port (`app.RunGio`, `gioui.org/app.Window`). The NSGo module is still vendored
for its terminal-state wrapper around govt and for the shared settings metadata, not for the window.

![The Germ window](docs/screenshot.png)

## Why not another terminal

Git Bash is, in practice, **MinTTY plus MSYS2 bash**, and its pain is structural:

| Git Bash / MinTTY | Germ |
| --- | --- |
| Interactive programs need a `winpty` wrapper or they deadlock and smear | A real ConPTY console: programs believe they run in a terminal, **no winpty** |
| A separate MinTTY window, not a native one | A native Gio window, GPU-rendered and DPI-scaled |
| Ctrl+Insert / Shift+Insert, at odds with Windows | Ctrl+Shift+C / Ctrl+Shift+V (the Insert pair also works), with a right-click menu |
| No tabs | A native tab strip: Ctrl+Shift+T / Ctrl+Shift+W / Ctrl+Tab / Ctrl+1..9 |
| CJK fallback and wide characters drift | Font fallback and cell-aware wide-character / grapheme handling |
| Themes only through `.minttyrc`, fonts by hand-editing | Any of Ghostty's **617 themes**, a settings panel (Ctrl+,), everything in one JSON |
| Opaque configuration | One JSON where every field is behaviour; out-of-range values heal themselves |

It is still **real bash**: it launches the `bash.exe` beside `git.exe`, with `/etc/profile`, `MSYSTEM` and
`CHERE_INVOKING` set the way Git for Windows sets them, so your `~/.bashrc` works unchanged.

## What it is made of

| Layer | What | Why it needs no cgo |
| --- | --- | --- |
| Window and controls | Gio (gioui.org), Direct3D 11 via pure-Go syscall bindings | no cgo; the D3D11 backend is reached through Go syscalls |
| Terminal emulation | govt v0.8.0 | Pure Go; nothing is loaded and nothing crosses a C ABI |
| Pseudo-console | `kernel32!CreatePseudoConsole` and five more APIs | Hand-written STARTUPINFOEX and attribute lists, pure `syscall` |
| Tabs, themes, menus, config, MCP | This project; MCP uses the official `modelcontextprotocol/go-sdk` | Pure Go |

Direct dependencies are Gio, nsgo, govt, `golang.org/x/sys`, `golang.org/x/image` and the MCP Go SDK. The dependency graph holds **no `runtime/cgo`**:

```console
$ go list -deps . | grep cgo          # empty
$ CGO_ENABLED=0 go build ./...        # passes
```

> The govt backend is experimental: no Kitty graphics, and state mirroring is not Ghostty's full one. Ghostty is
> still the source of the theme set and its file format. The vendored govt is v0.8.0 plus `CursorVisibility`
> callback plumbing, and nsgo carries the pure-Go terminal backend plus local patches for the configured
> frame-rate cap, burst coalescing, and keeping the last settled cursor when a synchronized frame ends just after
> showing it until ConPTY delivers the rest of its tail (at most 60 ms), and recovering Control or Alt shortcuts
> that a Windows input method marks `VK_PROCESSKEY`. A link pressed with Control still opens when a TUI repaints
> its cell before the release.
> Numbers and method: [docs/performance.md](docs/performance.md).

## Installation

Germ is built from source: its vendored nsgo carries the pure-Go terminal backend, so `go install` is not the
supported path (it would fetch the unpatched module). Clone and build:

```powershell
git clone https://github.com/mengzhuo/germ.git; cd germ
.\build.cmd
```

The result is a single `germ.exe` beside the repository: no installer, no DLL, no runtime to add.

## Quick start

Go 1.27.5+ and any shell you want to run (Git for Windows, MSYS2 or PowerShell).

```powershell
git clone <this repo> germ; cd germ

.\build.cmd                # builds germ.exe with its icon and identity
```

```sh
bash build.sh              # the same script for Git Bash / MSYS
```

```powershell
.\germ.exe -shells         # which shells were found, and which one is the default
.\germ.exe -selfcheck      # no window: emulator loads, ConPTY starts, a keystroke round-trips
.\germ.exe -themes         # 617 Ghostty theme names to pick from
.\germ.exe                 # open the window

go tool nsgo build         # package into dist/Germ-0.1.0-windows_x64/
```

> **Why `.cmd` and not `.ps1`**: a fresh Windows defaults to the Restricted execution policy, so
> `powershell -File build.ps1` is refused outright. Batch files are not subject to it, which is why `build.cmd` is
> the default entry point. To use the PowerShell script, pass `-ExecutionPolicy Bypass` for that one call, or
> change the policy yourself — Germ will not touch machine settings.

## Usage

```
germ                      a session in your home directory
germ .                    a session in the current directory
germ -shell bash          find the program by name (through PATH)
germ -args "--login -i"   override the start arguments
germ -dir C:/src          set the start directory
germ -shells              list the shells found
germ -themes              list the available theme names
germ -dump-config         print the settings in effect
germ -selfcheck           headless end-to-end check; the exit code is the verdict
germ -mcp                 bridge an MCP client's stdio to the running window
germ -write-config        write the current defaults to the settings file
germ -config path.json    use another settings file
```

## Appearance, mouse and menus

**Themes** are Ghostty's own: `germ -themes` prints all 617. Light and dark can differ, and `appearance: auto`
follows the system; a name that does not load reports one line and falls back to the terminal's colours.
`theme.palette` is exactly 16 `#RRGGBB` ANSI colours — empty follows the theme, and an incomplete or invalid set is
cleared as a whole (it never overrides the foreground, background, cursor or selection).

**Fonts** come from a searchable list with a preview per face; an empty family means the system monospace font, and
`font.letterSpacing` / `font.lineSpacing` widen the grid's cells between glyphs and lines.
The cursor is a block, bar or underline, blinking or not, and `cursorImage` can draw a PNG or JPEG in its place while
focused, scaled to the cell and chosen in Settings with the system's file picker. `padding.x` / `padding.y`, `minimumContrast` (WCAG, 0 keeps the program's colours), `glow` (0–100, a blurred copy of the text
behind it in its own colour) and `hideScrollbar` round out
the look. **Language** is `en` or `zh`; a first run follows the Windows UI language.

**Mouse and clipboard**: `copyOnSelect` (default true) copies a released non-empty drag, and a click that selects
nothing keeps the clipboard. `middleClick` is `paste` (the default: on a desktop the middle button pastes even where a
program captures the mouse) or `ignore` (the click goes to the program). `clipboardWrite` (default true) lets programs
set the clipboard through OSC 52,
so a copy in tmux, vim or SSH reaches the system clipboard.

**Right click** is Germ's menu by default. When a program captures the mouse (tmux, vim, opencode), the right
click belongs to it: with the radial menu **Shift+right-click** opens Germ's menu; the list menu leaves the click
to the program. `rightClick` can also be `paste`, `copy`, `copy-or-paste` or `ignore`.

`menuStyle` is `radial` (default) or `list`. A new installation shows only Copy, Paste, Select All and Clear; the
other built-in actions can be enabled in settings. The radial menu centres on the click, spaces its configured
actions at equal angles and keeps the visible arc at an edge (a half disc at an edge, a quarter in a corner) without
panning or scaling; `radialSize` is the user's minimum diameter (1–560 points) and `radialPadding` the minimum
sector padding (0–64 points). The menu's open state survives terminal repaints; Escape, an outside click, an action
or a tab switch close it and return focus to the terminal.

| Action | Shortcut |
| --- | --- |
| New tab / close tab | Ctrl+Shift+T / Ctrl+Shift+W |
| Copy / paste | Ctrl+Shift+C / Ctrl+Shift+V, or Ctrl+Insert / Shift+Insert |
| Larger / smaller / reset text | Ctrl+= / Ctrl+- / Ctrl+0 |
| Settings | Ctrl+, |
| Tabs | Ctrl+Tab / Ctrl+Shift+Tab, Ctrl+1..9 |

## Settings panel

The gear at the tab strip's right edge, the menu's Settings or `Ctrl+,` opens it: General / Appearance / Font /
Terminal / Shell / About, with a name search on top; the Terminal page includes wheel speed and direction. Every setting in the file has a control, changes save at
once, and editing here is the same as editing the JSON — including the self-healing rules. **About** lists the
Germ version, the Go runtime version and the open-source components as a table — name, version, licence and site — and
folds each licence's own text open; the same texts ship as `THIRD_PARTY_NOTICES.txt` beside `germ.exe`.

## MCP: external control

The window embeds an MCP server, so an AI or automation client can list and drive sessions, type into them, read
the screen, change the text size, read and write settings, and ask which shells and themes exist. Start Germ
normally, then add a stdio server in the client (use the real path to `germ.exe`):

```json
{"mcpServers": {"germ": {"command": "C:\\tools\\germ.exe", "args": ["-mcp"]}}}
```

`germ -mcp` opens no window: it bridges the client's stdio to the running Germ. The endpoint file is
`%APPDATA%/germ/mcp.json`, or the `mcp.json` beside a `-config` / `GERM_CONFIG` file (the bridge needs the same
flag or variable). It is removed when the window exits. Settings → MCP holds the controls: an on/off switch, the
listen address (`host:port`, port 0 picks a free one; it stays loopback only), the token, and a button that
regenerates it. An empty token makes one on the first start and saves it to the settings file. Changes take effect
on the next start; `GERM_MCP=off` disables external control for one run.

| Tool | What it does |
| --- | --- |
| `sessions_list` / `session_new` / `session_close` / `session_activate` | List, open, close and focus sessions |
| `session_send` / `session_read` | Type into a session (`enter: true` adds Return); read its screen and scrollback |
| `session_zoom` | `in` / `out` / `reset` the text size |
| `settings_get` / `settings_set` / `settings_open` | Read, patch (partial JSON `patch`), and open the panel |
| `shells_list` / `themes_list` | The shells and Ghostty themes found |

For example, `{"patch": {"font": {"size": 16}}}` sets the font to 16 points and saves it; the same tool adjusts
the radial menu (`{"patch": {"menuStyle": "radial", "radialSize": 440}}`).

## Configuration

The default file is `%APPDATA%/germ/config.json` (override with `GERM_CONFIG`; `-write-config` writes the
defaults, `-dump-config` prints what is in effect). The fields are `lang`, `appearance`, `theme.{name,light,dark,
palette}`, `font.{family,size,italic,letterSpacing,lineSpacing}`, `cursor`, `cursorBlink`, `cursorImage`, `rightClick`, `copyOnSelect`, `clipboardWrite`,
`middleClick`, `menuStyle`, `menuItems`, `radialSize`, `radialPadding`, `padding.{x,y}`, `hideScrollbar`,
`minimumContrast`, `glow`, `scrollback`, `frameRate`, `redrawRate`, `wheelSpeed`, `wheelDirection`, `mcpEnabled`, `mcpAddress`, `mcpToken` and `window.{width,height}`; the table with values and ranges is in the
[Chinese edition](README.zh-CN.md#配置). A broken file does not stop the window: unknown enums fall back to their
defaults, numbers clamp into range, and invalid JSON only reports.

## Shell discovery order

1. `GERM_SHELL`  2. `-shell`  3. `shell` in the settings file  4. Git for Windows  5. MSYS2
6. any other `bash.exe` on PATH (the WSL stub is skipped)  7. PowerShell, then `cmd.exe`, then `wsl.exe`

Every step is a file-system check, so `-shells` is instant. But *installed* is not *runnable*: under a restricted
token MSYS2-family bash exits during startup, so automatic selection **actually runs** each bash (non-interactive,
no window) and takes the first that starts, falling back to `cmd.exe` with a stderr note. A shell named explicitly
is never probed or silently replaced.

## Repository layout

```
main.go                       command line, settings, window and the MCP server
internal/shell                shell discovery and the environment
internal/app                  the window: tabs, terminal view, context menu, settings, keys
internal/mcp                  loopback MCP server, token, endpoint file, stdio bridge
internal/config               JSON settings that heal themselves
internal/selfcheck            headless end-to-end probe (-selfcheck)
tools/winshot                 screenshot tool for manual acceptance runs
```

## Tests: all headless

| Layer | Command |
| --- | --- |
| Everything | `go test -count=1 -p 1 ./...` |
| Gio window: shortcuts, tabs, menu, settings, theme, wheel | `go test ./internal/app -run TestGio` |
| Context menu opens, survives a refresh, closes and acts | `go test ./internal/app -run TestContextMenuOpensAndActs` |
| Selection, middle click, OSC 52 and menu focus | `go test github.com/nsgo-dev/nsgo/base/terminal -run '^TestGerm'` |
| Settings panel and every control | `go test ./internal/app -run 'TestSettings|TestEverySettingsControl'` |
| MCP tools and the stdio bridge | `go test ./internal/mcp -v` |
| Maximizing a real hidden window resizes the grid | `go test -tags nsgotest github.com/nsgo-dev/nsgo/internal/platform/windows -run TestGermMaximize` |
| Emulator + ConPTY + keyboard | `.\germ.exe -selfcheck` |

Run the full suite with `-p 1`: `internal/app`, `internal/selfcheck` and `internal/mcp` all start real
processes, and package-level parallelism starves those sessions into timeouts (`TestContextMenuOpensAndActs`
fails at 15 s in a full run and passes in 0.3 s alone).

The context-menu test runs in the windowless engine with a real session and both menu styles, so CI runs it.
`-selfcheck` starts a real shell in the background, types, waits for the echo and exits, creating no view; exit
code 0 means the whole chain works.

## Known issues

- **`>|govt 0.8.0` on a shell's command line**: the terminal's answer to an XTVERSION query is a DCS sequence, and
  line editors such as zsh's ZLE do not parse DCS, so the tail is left as typed text if the asker exits first.
  No program recognises the name, so Germ does not answer by default; `GERM_XTVERSION=on` restores it.
- **`the app's directory could not be made: ...\Local\default`**: a bare `go build` has no app identity, so the
  engine falls back to `default`. `build.cmd` and `go tool nsgo build` inject `dev.germ.terminal`; a machine that
  refuses `%LocalAppData%` still opens the window with only this warning.
- **In a restricted sandbox** Git for Windows and MSYS2 bash may not start (`0xC0000022`). That is not Germ: the
  same `bash.exe` fails on its own, while `cmd.exe`, PowerShell and other bash builds work.
- **PowerShell 5.1 on a zh-CN console** can leak one localised message as OEM bytes into the UTF-8 stream, which
  makes the selfcheck judge that shell failed; PowerShell 7 and `cmd.exe` are unaffected.
- Packaging builds arm64 and x64; set `build.targets` in `nsgo.yaml` to `[windows_x64]` for x64 only.
- Not done yet: window-size memory, split panes, dragging tabs, SSH sessions (nsgo's `Options.Conn` supports them).

## Credits and licence

| Component | Version | Licence | Site |
| --- | --- | --- | --- |
| [Gio](https://gioui.org) | v0.10.3 | Unlicense OR MIT | https://gioui.org |
| [govt](https://github.com/mengzhuo/govt) | v0.8.0 | MIT | https://github.com/mengzhuo/govt |
| [nsgo](https://github.com/nsgo-dev/nsgo) | v0.7.0 | Apache-2.0 | https://github.com/nsgo-dev/nsgo |
| [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | v1.9.1 | MIT / Apache-2.0 | https://github.com/modelcontextprotocol/go-sdk |
| [Ghostty](https://ghostty.org) (theme set and format) | bundled | MIT | https://ghostty.org |
| [Lucide](https://lucide.dev) (icons) | bundled | ISC | https://lucide.dev |

The performance method comes from [mengzhuo/go-performance-skills](https://github.com/mengzhuo/go-performance-skills).

Germ itself is MIT licensed; see [LICENSE](LICENSE).
