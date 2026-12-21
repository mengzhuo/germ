# Gio port (branch `gio-port`, 2026-12-21)

Issues and phased migration plan: [docs/gio-port-plan.md](gio-port-plan.md).

Started from `main` at `71ba9ba`. Goal: replace the nsgo window/UI layer with Gio while keeping
the govt terminal backend, shell/PTY, config, MCP and the non-UI state in internal/app.

## Landed (commit `994a834`)

- `gioui.org v0.10.3` is now a direct dependency, vendored (CGO_ENABLED=0, no runtime/cgo).
  The vendor merge keeps all of main's local nsgo/govt patches (canvas pooling, BufferedTracker, etc.).
- `terminal.ScreenSnapshot` (new, vendored nsgo `base/terminal/snapshot.go`): copies viewport cells,
  resolved FG/BG colors, cursor position/visibility, and palette from the existing RenderState.
- `main.go` now calls `app.RunGio`, not `nsgo.Run`. Window is a Gio `app.Window` (1180x760 default).
- `internal/app/gio_run.go`:
  - Gio window loop, 10Hz invalidation using `cfg.RedrawRate`, window title from active tab.
  - Tab strip: clickable tab labels and a "+" button, active tab color; window close closes App.
  - Terminal screen: per-row colored runs via `material.Label`, per-run background fills, cursor block,
    terminal resize and snapshot after layout. Font comes from cfg.Font; fallback "Cascadia Mono, Consolas, ...".
  - Keyboard: key.Event -> Terminal.EncodeKey names; key.EditEvent -> Terminal.Send; Ctrl+Shift+T/W,
    Ctrl+Tab/Ctrl+Shift+Tab, Ctrl+1..9 shortcuts.
- `go test -count=1 -p 1 ./...`, `go vet ./...`, `build.cmd` and `germ.exe -selfcheck` all pass.

## Not ported yet (still nsgo-only UI code in internal/app)

- Settings dialog / controls, theme/font/color panels, About, licenses.
- Right-click menu and radial menu, menu editor, menu settings.
- Text selection, copy/paste, middle-click, scrollback wheel, search, links, cursor blink/shape,
  cursor image, glow, contrast, selection color, screen readers.
- IME composition, Ctrl+Shift+C/V mapping, clipboard, tab close buttons, reordering.
- MCP/web remote paths that expect the nsgo signal/window state (App state methods still exist; some need adapt).
- Wide-character and grapheme alignment: snapshot currently treats each cell as a text run (no cont handling).

So this is the first vertical slice, not feature parity. Keep the branch out of main until the checklist above is done.
