# Gio port (branch `gio-port`, 2026-12-21)

Issues and phased migration plan: [docs/gio-port-plan.md](gio-port-plan.md).
UI design system and the 2026-12-21 redesign: [docs/ui-design.md](ui-design.md).

Started from `main` at `71ba9ba`. Goal: replace the nsgo window/UI layer with Gio while keeping
the govt terminal backend, shell/PTY, config, MCP and the non-UI state in internal/app.

## Landed

- `gioui.org v0.10.3` is now a direct dependency, vendored (CGO_ENABLED=0, no runtime/cgo).
  The vendor merge keeps all of main's local nsgo/govt patches (canvas pooling, BufferedTracker, etc.).
- `terminal.ScreenSnapshot` (vendored nsgo `base/terminal/snapshot.go`) reads the viewport,
  resolved FG/BG colors, cursor state, palette and cell attributes from RenderState without a View.
- `main.go` calls `app.RunGio`. The window is a Gio `app.Window` (1180x760 default).
- Gio window loop: `RedrawRate` invalidation, window title from the active tab, focus restoration,
  full app shortcuts (Ctrl+Shift+T/W/C/V, Ctrl+Tab, Ctrl+1..9, Ctrl+,), terminal key encoding,
  IME-free text input, clipboard read/write.
- Terminal: snapshot renderer with wide/CJK cells, bold/italic/underline/strike/overline/faint,
  padding, selection, wheel scrollback, block/bar/underline cursor with blink, scrollbar,
  theme switching (configured theme, then default LightTheme/DarkTheme; auto reads Windows).
- Chrome: redesigned tab strip, grouped context menu with keyboard navigation, settings dialog
  (categories, search, native controls, searchable select picker, ANSI palette editor, menu
  content editor, cursor-image path, collapsible license text), empty state.
- The nsgo settings metadata (`settingsCategories`) and the App state/config/MCP code are shared,
  so both implementations edit the same values.

## Not ported yet

- Radial menu rendering; `MenuStyle=radial` can be selected but the Gio window still draws the list.
- IME composition; system font enumeration and `Font.Family` actually taking effect (Go Mono plus
  a Microsoft YaHei fallback is used).
- Glow, MinimumContrast, cursor image pixels as the cursor, link hover, search highlight, screen
  reader semantics, scrollbar dragging.
- MCP paths that still rely on the nsgo window scope/signal state need a Gio adapter.
- The old nsgo UI files/tests are still in the tree (they test the old implementation).

See [docs/gio-port-plan.md](gio-port-plan.md) for the full checklist. Keep the branch out of main
until that checklist minus this note is done.
