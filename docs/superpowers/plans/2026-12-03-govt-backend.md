# Germ govt Backend Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace Germ's libghostty-vt emulator with govt v0.3.0 and produce a separate, verified `germ-govt.exe` without overwriting `germ.exe`.

**Architecture:** Preserve NSGo's public `base/terminal` API, ConPTY lifecycle, input queue and canvas view. Reimplement its `internal/vt` package as a pure-Go adapter over govt core, render, input, selection and search packages; remove FFI from the active terminal path.

**Tech Stack:** Go 1.27.3, govt v0.3.0, vendored NSGo, Windows ConPTY, NSGo headless tests.

## Global Constraints

- `CGO_ENABLED=0` for every build and test; never add cgo or `import "C"`.
- Use `go tool nsgo build -target windows_x64 -installers=false` for the executable so identity and icon match `nsgo.yaml`.
- Do not open a Germ window. All UI tests use `nsgotest`; process tests are headless.
- Do not run `go mod vendor`: it would overwrite existing NSGo changes in `vendor/`.
- Preserve `germ.exe`; write only `germ-govt.exe` as the new executable.
- Do not change machine settings or Git history. No commits are included because the repository has no commits and the user did not request them.
- Comments and identifiers are English; user-facing documentation is Chinese.

---

### Task 1: Pin and vendor govt v0.3.0

**Files:**
- Modify: `go.mod`
- Modify: `go.sum`
- Modify: `vendor/modules.txt`
- Create: `vendor/github.com/mengzhuo/govt/**` from the verified module-cache release

**Interfaces:**
- Produces: import path `github.com/mengzhuo/govt` at exactly `v0.3.0` in vendor mode.

- [ ] **Step 1: Add the module requirement without regenerating vendor**

Run:

```sh
"/c/Program Files/Go/bin/go.exe" mod edit -require=github.com/mengzhuo/govt@v0.3.0
```

Copy the already tested directory `.gomodcache/github.com/mengzhuo/govt@v0.3.0` to `vendor/github.com/mengzhuo/govt`, excluding `.git` and module-cache metadata. Add the matching `## explicit; go 1.27` entry to `vendor/modules.txt` and preserve all unrelated entries.

- [ ] **Step 2: Verify the selected module**

Run:

```sh
"/c/Program Files/Go/bin/go.exe" list -mod=vendor -m github.com/mengzhuo/govt
```

Expected: `github.com/mengzhuo/govt v0.3.0`.

### Task 2: Replace terminal state and loading with govt

**Files:**
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/terminal.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/types.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/lib.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/terminal.go`
- Test: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/govt_terminal_test.go`

**Interfaces:**
- Consumes: `govt.New(govt.Options)`, `(*govt.Terminal).Write`, `Resize`, `Size`, `HistoryLen`, `HistoryRow`, `Viewport`, `ScrollBy`, `ScrollToRow`, `ScrollToBottom`, `ModeState`, `SetDefaultColors`, `SetDefaultCursor`, `TakeResponses`.
- Produces: existing NSGo `vt.Terminal` method signatures, with no `uintptr` Ghostty handle in their behavior.

- [ ] **Step 1: Write failing core tests**

```go
func TestGovtTerminalTextResizeAndResponses(t *testing.T) {
	term, err := NewTerminal(10, 3, Effects{})
	if err != nil { t.Fatal(err) }
	defer term.Free()
	term.Write([]byte("hello \x1b[31mred\x1b[0m"))
	if got := term.Text(); !strings.Contains(got, "hello red") {
		t.Fatalf("text = %q", got)
	}
	if err := term.Resize(5, 2, 8, 16); err != nil { t.Fatal(err) }
	if cols, rows := term.Size(); cols != 5 || rows != 2 {
		t.Fatalf("size = %dx%d", cols, rows)
	}
	var response []byte
	term.effects.WritePTY = func(p []byte) { response = append(response, p...) }
	term.Write([]byte("\x1b[5n"))
	if string(response) != "\x1b[0n" { t.Fatalf("response = %q", response) }
}

func TestGovtTerminalFreeIsSafe(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil { t.Fatal(err) }
	term.Free()
	term.Free()
	term.Write([]byte("ignored"))
	if got := term.Text(); got != "" { t.Fatalf("text after Free = %q", got) }
}
```

- [ ] **Step 2: Run tests and confirm the old FFI path is no longer acceptable**

Run the adapter tests with vendor mode. Expected before implementation: the new behavioral assertions fail or the adapter does not compile; do not treat a missing-DLL skip as a pass.

- [ ] **Step 3: Implement the terminal adapter**

Define `Terminal` with `core *govt.Terminal`, `effects Effects`, `defaults TermColors`, cell pixel metrics, selection state and monotonically changing `modeVersion`. `Write` must return without panic after `Free`, forward nonempty `TakeResponses()` to `Effects.WritePTY`, and detect title, bell and synchronized-output changes. `Resize` calls govt resize and stores cell metrics. `SetColors` converts NSGo RGB/palette values to govt colors. `SetScrollback` converts the existing byte budget to a bounded row budget while preserving negative/zero behavior at the public caller.

Implement existing coordinate APIs over govt history: viewport row zero is `HistoryLen()-rows-Viewport().Offset`; `GridRef` stores screen-history row and column plus the terminal revision. `RowText`, `ScreenRowText`, `Text`, `Scrollbar`, `AtBottom`, `AltScreen`, `Mode`, `MouseTracking`, `KittyKeyboardFlags` and `ModifyOtherKeys` read govt state. `VT` returns nil because full Ghostty state serialization is not available.

- [ ] **Step 4: Make loading explicitly pure Go**

Set `Supported = true` on the Windows native build, make `Load`/`Loaded` succeed without opening a library, and change public `terminal.LibraryPath` to return `govt v0.3.0 (pure Go)`. Keep unsupported non-native targets explicit instead of claiming a working backend.

- [ ] **Step 5: Run the core tests**

Expected: both tests pass with `CGO_ENABLED=0` and no Ghostty DLL environment variable.

### Task 3: Implement render snapshots and styles

**Files:**
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/render.go`
- Test: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/govt_render_test.go`

**Interfaces:**
- Consumes: Task 2 `Terminal.core` and coordinate conversion.
- Produces: existing `RenderState`, `Cell`, `Style`, `Color`, `Colors`, `Cursor`, `RowID`, `Wide`, `Dirty` APIs used by `base/terminal/view.go` and `mirror.go`.

- [ ] **Step 1: Write failing render tests**

```go
func TestGovtRenderState(t *testing.T) {
	term, _ := NewTerminal(8, 2, Effects{})
	defer term.Free()
	term.Write([]byte("A\x1b[1;31m红\x1b[0m"))
	rs, err := NewRenderState()
	if err != nil { t.Fatal(err) }
	defer rs.Free()
	if err := rs.Update(term); err != nil { t.Fatal(err) }
	if cols, rows := rs.Size(); cols != 8 || rows != 2 { t.Fatalf("size = %dx%d", cols, rows) }
	rs.Rows()
	if !rs.NextRow() { t.Fatal("missing first row") }
	cells := rs.RowCells()
	if len(cells) != 8 || cells[0].Codepoint != 'A' || cells[1].Codepoint != '红' {
		t.Fatalf("cells = %+v", cells)
	}
	if cells[1].Wide != WideChar || cells[2].Wide != SpacerTail { t.Fatalf("wide cells = %+v", cells[1:3]) }
	style := rs.CellStyle(1)
	if !style.Bold || style.FG.Kind != 1 || style.FG.Index != 1 { t.Fatalf("style = %+v", style) }
}
```

- [ ] **Step 2: Implement immutable frame capture**

Store `render.Frame` in `RenderState`, with row index and current row cells. Map govt cell rune, combining codepoints, continuation, style and link ID to NSGo cells. Map govt attributes to bold, italic, faint, blink, inverse, invisible, strikethrough, overline and underline. Resolve palette/default/cursor colors without retaining mutable govt terminal memory.

- [ ] **Step 3: Implement dirty and selection ranges**

Use `render.Tracker` for dirty rows. `Clean` marks the current frame clean. Resolve the terminal's bound selection to each visible row and return inclusive start/end columns. Cursor coordinates must be viewport-relative and invisible when outside the viewport or hidden by the program.

- [ ] **Step 4: Run render and core tests**

Expected: text, wide-cell, style, color and cursor assertions pass; repeated `Free` is harmless.

### Task 4: Implement input, selection, search and explicit feature fallbacks

**Files:**
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/encode.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/selection.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/search.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/rows.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/images.go`
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/clipboard.go`
- Test: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/govt_input_test.go`
- Test: `vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt/govt_selection_test.go`

**Interfaces:**
- Consumes: `github.com/mengzhuo/govt/input`, `selection`, `search` and Task 2 mode/coordinate APIs.
- Produces: the existing NSGo input, gesture, search and selection signatures; no FFI types remain in active adapter files.

- [ ] **Step 1: Add failing protocol tests**

```go
func TestGovtInputProtocols(t *testing.T) {
	term, _ := NewTerminal(80, 24, Effects{})
	defer term.Free()
	keys, _ := NewKeyEncoder()
	defer keys.Free()
	keys.Sync(term, false)
	if got := keys.Encode(KeyEvent{Action: KeyPress, Key: KeyA, Mods: ModCtrl, Text: "a", Unshifted: 'a'}); string(got) != "\x01" {
		t.Fatalf("ctrl-a = %q", got)
	}
	if got := EncodePaste("a\nb", true); string(got) != "\x1b[200~a\nb\x1b[201~" {
		t.Fatalf("paste = %q", got)
	}
	if got := EncodeFocus(true); string(got) != "\x1b[I" { t.Fatalf("focus = %q", got) }
}

func TestGovtSelectionTracksHistory(t *testing.T) {
	term, _ := NewTerminal(10, 2, Effects{})
	defer term.Free()
	term.Write([]byte("one\r\ntwo\r\nthree"))
	ref, ok := term.ScreenCellAt(0, 0)
	if !ok { t.Fatal("missing selection anchor") }
	term.SetSelection(&Selection{start: ref, end: ref})
	got, ok := term.SelectionText()
	if !ok || got != "o" { t.Fatalf("selection = %q, %v", got, ok) }
}
```

- [ ] **Step 2: Implement keyboard and mouse encoding**

Map NSGo key constants to govt special keys or runes. Preserve NSGo action/modifier ordering at its public boundary and translate to govt's ordering inside the adapter. `KeyEncoder.Sync` captures `term.core.ModeState()`. Mouse sync captures mode and pixel geometry; encoding converts pixels to zero-based cells and filters motion/release according to tracking mode. Preserve horizontal wheel constants by mapping them to the existing NSGo behavior or returning nil where govt has no horizontal event.

- [ ] **Step 3: Implement selection and gestures**

Use `selection.NewAt`, `SelectWord`, `SelectLine`, `ExtendAt` and `Resolve`. Gesture stores click count/time/position, active kind and rectangle flag; press/drag/tick produce NSGo `Selection` values with fresh grid references. `SelectionText` extracts selected text and joins soft-wrapped rows. `SelectAll` covers all history. Search uses govt search results and converts them to NSGo selections; `Tick` performs bounded synchronous work and `Feed` refreshes terminal data.

- [ ] **Step 4: Implement explicit unsupported fallbacks**

Image placement iteration returns no images and image storage remains empty. Kitty clipboard paste events return false when govt cannot encode them. Clipboard writes supported by govt callbacks continue through `Effects`; unsupported deferred reads return the existing refused response. `PasteIsSafe` rejects text containing carriage returns, newlines or other C0 controls except tab.

- [ ] **Step 5: Remove Ghostty FFI from the active package**

Remove obsolete `abi.go`, `ffi*.go`, `memory*.go`, `marshal_js.go`, `open_*.go` and `parameters_js.go` from the active vendored `internal/vt` package once all their symbols have pure-Go replacements. Do not leave duplicate definitions or an implicit DLL fallback.

- [ ] **Step 6: Run all adapter tests**

Expected: protocol and selection tests pass; image and unsupported-extension tests assert empty/false rather than crashing.

### Task 5: Reconcile NSGo integration and Germ tests

**Files:**
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/terminal.go` for pure-Go loading and cell resize integration
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/view.go` for snapshot and cursor compatibility
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/mouse.go` for pixel-to-cell input integration
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/search.go` for synchronous govt search status
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/clipboard.go` for supported clipboard writes and refused unsupported reads
- Modify: `vendor/github.com/nsgo-dev/nsgo/base/terminal/mirror.go` for the explicit unavailable-VT fallback
- Modify: `internal/selfcheck/selfcheck.go` only if its wording still names a shared library
- Modify: `README.md` build/backend facts and experimental limitations
- Modify: `docs/architecture.md` terminal-core facts

**Interfaces:**
- Consumes: all previous adapter APIs.
- Produces: unchanged Germ application behavior at public boundaries and accurate govt diagnostics.

- [ ] **Step 1: Compile all Germ packages**

Run `go test -run '^$' ./...` with the prescribed cache environment. Expected: no undefined symbols, duplicate definitions or FFI references.

- [ ] **Step 2: Run focused behavioral tests**

Run adapter tests plus `go test ./internal/app ./internal/selfcheck ./internal/mcp`. Any real terminal UI test must remain headless and may skip only when the sandbox cannot create ConPTY; report every skip.

- [ ] **Step 3: Run the complete suite and static checks**

Run `go test ./...`, `go vet ./...` and the cgo dependency listing. Expected: exit code zero and an empty cgo list. Do not enable race testing because Go requires cgo for `-race`.

- [ ] **Step 4: Update user-facing facts**

Document that `germ-govt.exe` is experimental, uses govt v0.3.0, needs no Ghostty DLL, and does not provide Kitty graphics/full Ghostty state mirroring. Do not claim tmux parity or performance improvements without measurements.

### Task 6: Build and verify germ-govt.exe

**Files:**
- Create: `germ-govt.exe`
- Create: `dist/Germ-0.1.0-windows_x64/Germ.exe` through NSGo packaging

**Interfaces:**
- Consumes: completed pure-Go adapter and `nsgo.yaml` identity/icon settings.
- Produces: the requested standalone executable.

- [ ] **Step 1: Build through NSGo**

Run with `CGO_ENABLED=0` and workspace-local Go caches:

```sh
"/c/Program Files/Go/bin/go.exe" tool nsgo build -target windows_x64 -installers=false
```

Expected: `dist/Germ-0.1.0-windows_x64/Germ.exe` exists and the command exits zero.

- [ ] **Step 2: Produce the requested name**

Copy the packaged executable to `germ-govt.exe`; do not copy it over `germ.exe`. Confirm the new file exists, has nonzero size, and `germ.exe` retains its previous size and modification timestamp.

- [ ] **Step 3: Run headless executable checks**

```sh
./germ-govt.exe -lib
./germ-govt.exe -shells
./germ-govt.exe -selfcheck
```

Expected: `-lib` reports `govt v0.3.0 (pure Go)`; shell discovery succeeds; selfcheck exits zero when at least one discovered shell works. No window is opened.

- [ ] **Step 4: Final evidence check**

Record exact test/build results and the executable's absolute path. Report unsupported features and any skipped tests plainly. Deliver only the verified `germ-govt.exe`, not intermediate package files.
