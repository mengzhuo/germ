# Font Picker Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace Germ's font-family text field with a searchable, grouped, previewable installed-font selector while retaining a text-input fallback.

**Architecture:** A pure font model normalizes and groups font families. A Windows-only, pure-syscall GDI adapter enumerates families; each `App` caches its result once. The settings panel uses nsgo `ui.Select[string]` with reactive `OptionsFunc`, real-font previews and localized text, falling back to the existing `ui.Input` when enumeration returns nothing.

**Tech Stack:** Go 1.27.3, nsgo v0.4.0, `golang.org/x/sys/windows`, `syscall`, GDI `EnumFontFamiliesExW`, nsgotest.

## Global Constraints

- `CGO_ENABLED=0` must remain true; no `import "C"`, new module or machine-setting change.
- All automated verification is headless. Never open a GUI window or take a screenshot unless the user explicitly asks.
- Comments and identifiers are English; README/docs are Chinese.
- Errors printed by the program use the `germ: ` prefix and stderr.
- Preserve current settings behavior: `updateConfig` normalizes, applies and saves changes immediately.
- The workspace has no `.git` directory. Do not initialize one or run commit commands; each task's passing tests are its checkpoint.
- Before Go commands, use the repository-local caches and emulator:
  ```sh
  export PATH="/c/Program Files/Go/bin:$PATH"
  export GOMODCACHE="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\.gomodcache"
  export GOCACHE="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\.gocache"
  export GOSUMDB=off CGO_ENABLED=0
  export NSGO_GHOSTTY_VT="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\ghostty-vt.dll"
  ```

---

### Task 1: Font model and deterministic grouping

**Files:**
- Create: `internal/app/fonts.go`
- Test: `internal/app/fonts_test.go`

**Interfaces:**
- Consumes: nothing outside the Go standard library.
- Produces:
  ```go
  type fontFamily struct {
      name      string
      monospace bool
      current   bool
  }
  func normalizeFonts(found []fontFamily, current string) []fontFamily
  ```

- [ ] **Step 1: Write the failing model tests**

Create `internal/app/fonts_test.go`:

```go
package app

import (
    "reflect"
    "testing"
)

func TestNormalizeFontsGroupsSortsAndKeepsCurrent(t *testing.T) {
    got := normalizeFonts([]fontFamily{
        {name: "Zebra Sans"},
        {name: "@Vertical Mono", monospace: true},
        {name: "consolas", monospace: true},
        {name: "Consolas"},
        {name: "Arial"},
        {name: " Cascadia Mono ", monospace: true},
        {name: ""},
    }, "My Missing Font")
    want := []fontFamily{
        {name: "My Missing Font", current: true},
        {name: " Cascadia Mono ", monospace: true},
        {name: "consolas", monospace: true},
        {name: "Arial"},
        {name: "Zebra Sans"},
    }
    // Names are trimmed by the implementation; spell the expected values
    // separately to make the test table readable above.
    want[1].name = "Cascadia Mono"
    if !reflect.DeepEqual(got, want) {
        t.Fatalf("fonts = %#v, want %#v", got, want)
    }
}

func TestNormalizeFontsDoesNotDuplicateInstalledCurrent(t *testing.T) {
    got := normalizeFonts([]fontFamily{{name: "Consolas", monospace: true}}, "consolas")
    want := []fontFamily{{name: "Consolas", monospace: true}}
    if !reflect.DeepEqual(got, want) {
        t.Fatalf("fonts = %#v, want %#v", got, want)
    }
}

func TestNormalizeFontsEmpty(t *testing.T) {
    if got := normalizeFonts(nil, ""); len(got) != 0 {
        t.Fatalf("empty input produced %#v", got)
    }
}
```

- [ ] **Step 2: Run the tests and confirm the missing implementation fails**

Run: `go test ./internal/app -run TestNormalizeFonts -v`
Expected: compile failure, `undefined: normalizeFonts` and `undefined: fontFamily`.

- [ ] **Step 3: Implement the pure normalizer**

Create `internal/app/fonts.go`:

```go
package app

import (
    "sort"
    "strings"
)

// fontFamily is one installed family; current marks a configured family
// that enumeration did not return.
type fontFamily struct {
    name      string
    monospace bool
    current   bool
}

// normalizeFonts removes vertical and duplicate families, orders monospace
// families first, and retains an unlisted configured family as current.
func normalizeFonts(found []fontFamily, current string) []fontFamily {
    byName := make(map[string]fontFamily, len(found))
    for _, f := range found {
        f.name = strings.TrimSpace(f.name)
        f.current = false
        if f.name == "" || strings.HasPrefix(f.name, "@") {
            continue
        }
        key := strings.ToLower(f.name)
        if old, ok := byName[key]; ok {
            old.monospace = old.monospace || f.monospace
            byName[key] = old
            continue
        }
        byName[key] = f
    }
    out := make([]fontFamily, 0, len(byName)+1)
    for _, f := range byName {
        out = append(out, f)
    }
    sort.Slice(out, func(i, j int) bool {
        if out[i].monospace != out[j].monospace {
            return out[i].monospace
        }
        a, b := strings.ToLower(out[i].name), strings.ToLower(out[j].name)
        if a != b {
            return a < b
        }
        return out[i].name < out[j].name
    })
    current = strings.TrimSpace(current)
    if current != "" {
        if _, ok := byName[strings.ToLower(current)]; !ok {
            out = append([]fontFamily{{name: current, current: true}}, out...)
        }
    }
    return out
}
```

- [ ] **Step 4: Run the model tests**

Run: `go test ./internal/app -run TestNormalizeFonts -v`
Expected: all three tests PASS.

---

### Task 2: Pure-Go Windows font enumeration

**Files:**
- Create: `internal/app/fonts_windows.go`
- Create: `internal/app/fonts_other.go`
- Test: `internal/app/fonts_windows_test.go`

**Interfaces:**
- Consumes: `fontFamily` and `normalizeFonts` from Task 1; existing `golang.org/x/sys/windows` dependency.
- Produces: `func platformFonts() []fontFamily` on every build target.

- [ ] **Step 1: Write the failing Windows adapter test**

Create `internal/app/fonts_windows_test.go`:

```go
//go:build windows

package app

import (
    "strings"
    "testing"
)

func TestPlatformFontsReturnsCleanUniqueFamilies(t *testing.T) {
    fonts := platformFonts()
    if len(fonts) == 0 {
        t.Log("GDI returned no families; the settings control will use its input fallback")
        return
    }
    seen := map[string]bool{}
    for _, f := range fonts {
        if strings.TrimSpace(f.name) == "" || strings.HasPrefix(f.name, "@") {
            t.Errorf("invalid family %#v", f)
        }
        key := strings.ToLower(f.name)
        if seen[key] {
            t.Errorf("duplicate family %q", f.name)
        }
        seen[key] = true
    }
}
```

- [ ] **Step 2: Confirm the adapter is missing**

Run: `go test ./internal/app -run TestPlatformFontsReturnsCleanUniqueFamilies -v`
Expected: compile failure, `undefined: platformFonts`.

- [ ] **Step 3: Implement the GDI adapter and non-Windows stub**

Create `internal/app/fonts_windows.go`:

```go
//go:build windows

package app

import (
    "syscall"
    "unsafe"

    "golang.org/x/sys/windows"
)

var (
    fontUser32       = windows.NewLazySystemDLL("user32.dll")
    fontGDI32        = windows.NewLazySystemDLL("gdi32.dll")
    fontGetDC        = fontUser32.NewProc("GetDC")
    fontReleaseDC    = fontUser32.NewProc("ReleaseDC")
    fontEnumFamilies = fontGDI32.NewProc("EnumFontFamiliesExW")
)

// logFontW is the prefix and face name of Windows LOGFONTW used by
// EnumFontFamiliesExW. Its fixed layout is part of the Win32 ABI.
type logFontW struct {
    height         int32
    width          int32
    escapement     int32
    orientation    int32
    weight         int32
    italic         byte
    underline      byte
    strikeOut      byte
    charSet        byte
    outPrecision   byte
    clipPrecision  byte
    quality        byte
    pitchAndFamily byte
    faceName       [32]uint16
}

// platformFonts reads installed families without creating a window. Failure
// returns no families, for which the settings panel keeps its text input.
func platformFonts() []fontFamily {
    dc, _, _ := fontGetDC.Call(0)
    if dc == 0 {
        return nil
    }
    defer fontReleaseDC.Call(0, dc)

    var found []fontFamily
    callback := syscall.NewCallback(func(logFont, _, _ , _ uintptr) uintptr {
        entry := (*logFontW)(unsafe.Pointer(logFont))
        name := windows.UTF16ToString(entry.faceName[:])
        if name != "" {
            found = append(found, fontFamily{
                name:      name,
                monospace: entry.pitchAndFamily&0x03 == 0x01, // FIXED_PITCH
            })
        }
        return 1
    })
    var query logFontW // zero charSet is DEFAULT_CHARSET
    fontEnumFamilies.Call(dc, uintptr(unsafe.Pointer(&query)), callback, 0, 0)
    return normalizeFonts(found, "")
}
```

Create `internal/app/fonts_other.go`:

```go
//go:build !windows

package app

// Germ's installed-font selector currently has a Windows backend only.
func platformFonts() []fontFamily { return nil }
```

- [ ] **Step 4: Format and run the adapter and model tests**

Run: `gofmt -w internal/app/fonts.go internal/app/fonts_windows.go internal/app/fonts_other.go internal/app/fonts_test.go internal/app/fonts_windows_test.go && go test ./internal/app -run "TestNormalizeFonts|TestPlatformFonts" -v`
Expected: model tests PASS; Windows adapter test PASSes, or logs the supported empty fallback without failing.

---

### Task 3: Reactive font options, previews and per-App cache

**Files:**
- Modify: `internal/app/app.go:76-87`
- Modify: `internal/messages/messages.go:24-55,92-121,157-186`
- Create: `internal/app/font_options.go`
- Test: `internal/app/font_options_test.go`

**Interfaces:**
- Consumes: `normalizeFonts`, `fontFamily`, `platformFonts`.
- Produces:
  ```go
  func (a *App) fonts() []fontFamily
  func makeFontOptions(found []fontFamily, current string, m messages.SettingsText) []ui.Option[string]
  ```
- Adds `fontSource func() []fontFamily`, `fontsOnce sync.Once`, and `fontList []fontFamily` to `App`; tests set `fontSource` before the first `fonts()` call.

- [ ] **Step 1: Write failing option and cache tests**

Create `internal/app/font_options_test.go`:

```go
package app

import (
    "testing"

    "github.com/nsgo-dev/nsgo/core"
    "germ/internal/messages"
)

func TestMakeFontOptionsGroupsAndPreviews(t *testing.T) {
    m := messages.For("en").Settings
    options := makeFontOptions([]fontFamily{
        {name: "Arial"},
        {name: "Consolas", monospace: true},
    }, "Missing Font", m)
    if len(options) != 3 {
        t.Fatalf("%d options, want 3", len(options))
    }
    groups := []string{m.FontCurrentGroup, m.FontMonospaceGroup, m.FontOtherGroup}
    for i, option := range options {
        if option.Group != groups[i] {
            t.Errorf("option %d group = %q, want %q", i, option.Group, groups[i])
        }
        preview, ok := option.Leading.(core.Text)
        if !ok || preview.Style.FontFamily != option.Value {
            t.Errorf("option %q has preview %#v", option.Value, option.Leading)
        }
    }
}

func TestAppFontsEnumeratesOnce(t *testing.T) {
    a := New(Options{})
    calls := 0
    a.fontSource = func() []fontFamily {
        calls++
        return []fontFamily{{name: "Consolas", monospace: true}}
    }
    _ = a.fonts()
    _ = a.fonts()
    if calls != 1 {
        t.Fatalf("font source called %d times, want once", calls)
    }
}
```

- [ ] **Step 2: Confirm the new interfaces are missing**

Run: `go test ./internal/app -run "TestMakeFontOptions|TestAppFonts" -v`
Expected: compile failures for `makeFontOptions`, `a.fontSource`, and `a.fonts`.

- [ ] **Step 3: Add localized strings and the cache**

Add these fields to `SettingsText` beside `FontFamilyNote`:

```go
FontSystemDefault     string
FontSearchPlaceholder string
FontMonospaceGroup    string
FontOtherGroup        string
FontCurrentGroup      string
```

Add English values:

```go
FontSystemDefault:     "System monospace",
FontSearchPlaceholder: "Search fonts",
FontMonospaceGroup:    "Monospace",
FontOtherGroup:        "Other fonts",
FontCurrentGroup:      "Current font",
```

Add Chinese values:

```go
FontSystemDefault:     "系统等宽字体",
FontSearchPlaceholder: "搜索字体",
FontMonospaceGroup:    "等宽字体",
FontOtherGroup:        "其他字体",
FontCurrentGroup:      "当前字体",
```

Add to `App` after the settings signals:

```go
fontSource func() []fontFamily
fontsOnce  sync.Once
fontList   []fontFamily
```

- [ ] **Step 4: Implement cached access and options**

Create `internal/app/font_options.go`:

```go
package app

import (
    "github.com/nsgo-dev/nsgo/core"
    "github.com/nsgo-dev/nsgo/ui"
    "germ/internal/messages"
)

// fonts enumerates once per window; tests replace fontSource before this call.
func (a *App) fonts() []fontFamily {
    a.fontsOnce.Do(func() {
        source := a.fontSource
        if source == nil {
            source = platformFonts
        }
        a.fontList = source()
    })
    return a.fontList
}

// makeFontOptions gives every family a searchable label, a stable group and
// a specimen rendered in that family.
func makeFontOptions(found []fontFamily, current string, m messages.SettingsText) []ui.Option[string] {
    families := normalizeFonts(found, current)
    options := make([]ui.Option[string], 0, len(families))
    for _, family := range families {
        group := m.FontOtherGroup
        if family.current {
            group = m.FontCurrentGroup
        } else if family.monospace {
            group = m.FontMonospaceGroup
        }
        options = append(options, ui.Option[string]{
            Value: family.name,
            Label: family.name,
            Group: group,
            Leading: core.Text{
                Content:  "Ag 中文 0oO1lI",
                MaxLines: 1,
                Style: core.Style{
                    FontFamily: family.name,
                    FontSize:   13,
                },
            },
        })
    }
    return options
}
```

- [ ] **Step 5: Run option and cache tests**

Run: `gofmt -w internal/app/app.go internal/app/font_options.go internal/app/font_options_test.go internal/messages/messages.go && go test ./internal/app -run "TestMakeFontOptions|TestAppFonts" -v`
Expected: both tests PASS.

---

### Task 4: Settings selector and end-to-end headless behavior

**Files:**
- Modify: `internal/app/settings.go:154-222,272-299`
- Modify: `internal/app/settings_controls_test.go:16-35,86-92`
- Create: `internal/app/settings_font_test.go`

**Interfaces:**
- Consumes: `a.fonts()`, `makeFontOptions`, localized fields and existing `choose` / `text` control factories.
- Produces: `set-font-family` as a searchable `ui.Select[string]` when fonts exist, otherwise the existing `ui.Input`; `OnClear` writes `Font.Family = ""`.

- [ ] **Step 1: Change the existing control test to select, and add search/clear/fallback tests**

In `settingsControlApp`, inject deterministic fonts after `New` and before `nsgotest.Start`:

```go
a.fontSource = func() []fontFamily {
    return []fontFamily{
        {name: "Arial"},
        {name: "Cascadia Mono", monospace: true},
        {name: "Consolas", monospace: true},
    }
}
```

Replace the font-family `Clear` / `Type` lines in `TestEverySettingsControl` with:

```go
choose(t, app, "set-font-family", 0)
if got := a.config().Font.Family; got != "Cascadia Mono" {
    t.Errorf("font family = %q", got)
}
```

Create `internal/app/settings_font_test.go`:

```go
package app

import (
    "path/filepath"
    "testing"
    "time"

    "github.com/nsgo-dev/nsgo/base/terminal"
    "github.com/nsgo-dev/nsgo/nsgotest"
    "germ/internal/config"
)

func TestFontPickerSearchesAndClears(t *testing.T) {
    a, app, path := settingsControlApp(t)
    page(app, "font")

    app.Press("id:set-font-family")
    app.Type("role:textbox Search fonts", "Consolas")
    app.Press("role:option Consolas")
    app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Family == "Consolas" })

    app.Press("role:button Clear")
    app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Family == "" })
    saved, err := config.LoadFile(path)
    if err != nil || saved.Font.Family != "" {
        t.Fatalf("saved family = %q, err = %v", saved.Font.Family, err)
    }
}

func TestFontPickerFallsBackToInput(t *testing.T) {
    path := filepath.Join(t.TempDir(), "config.json")
    a := New(Options{
        Config: config.Default(), ConfigPath: path, Shell: uiShell(t),
        Open: func(terminal.Options) (Session, error) { return &fakeSession{}, nil },
    })
    a.fontSource = func() []fontFamily { return nil }
    t.Cleanup(a.Close)
    app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
    app.Press("id:open-settings")
    app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
    page(app, "font")

    app.Clear("id:set-font-family")
    app.Type("id:set-font-family", "Custom Fallback")
    if got := a.config().Font.Family; got != "Custom Fallback" {
        t.Fatalf("family = %q", got)
    }
}
```

- [ ] **Step 2: Run the behavior tests before wiring the selector**

Run: `go test ./internal/app -run "TestFontPicker|TestEverySettingsControl" -v`
Expected: the new search test fails because `set-font-family` is still an input; the existing control test fails to find a select option. The fallback test may already pass.

- [ ] **Step 3: Add the conditional font control factory**

Inside `settingsCategories`, after the `text` factory, add:

```go
// font searches installed families when available, but never removes the
// ability to enter a family directly if enumeration failed.
font := func(id, label string, get func() string, set func(*config.Config, string)) core.Node {
    if len(a.fonts()) == 0 {
        return text(id, label, "Cascadia Mono", get, set)
    }
    pick := choose(id, label, get, set)
    pick.Options = nil
    pick.OptionsFunc = func() []ui.Option[string] {
        return makeFontOptions(a.fonts(), get(), m)
    }
    pick.Placeholder = m.FontSystemDefault
    pick.Searchable = true
    pick.SearchPlaceholder = m.FontSearchPlaceholder
    pick.OnClear = func() {
        a.updateConfig(func(c *config.Config) { set(c, "") })
    }
    pick.Style = core.Style{Width: core.Pt(280)}
    return pick
}
```

Replace the font family's `text(...)` call with:

```go
Control: font("font-family", m.FontFamily,
    func() string { return a.configLive().Font.Family },
    func(c *config.Config, v string) { c.Font.Family = v }),
```

- [ ] **Step 4: Run all font and settings behavior tests**

Run: `gofmt -w internal/app/settings.go internal/app/settings_controls_test.go internal/app/settings_font_test.go && go test ./internal/app -run "TestFontPicker|TestEverySettingsControl|TestSettingsPanel" -v`
Expected: all selected tests PASS, including search, selection, clear, fallback and existing settings behavior.

- [ ] **Step 5: Run the complete App package to catch popup regressions**

Run: `go test ./internal/app -v`
Expected: all App tests PASS, including theme switching and settings popup tests.

---

### Task 5: Documentation and complete regression verification

**Files:**
- Modify: `README.md` font description, directory structure and test table.
- Modify: `AGENTS.md` code structure.
- Verify: all Go sources and `germ.exe`.

**Interfaces:**
- Consumes: all previous tasks.
- Produces: documented behavior and a rebuilt executable; no new public Go API.

- [ ] **Step 1: Update user and maintainer documentation**

In `README.md`, replace the font-family prose with:

````markdown
**字体**通过可搜索下拉框选择：等宽字体排在前面，其它已安装字体也可搜索，每项直接显示该字体的样式。
清除选择则使用系统等宽字体；已有但未被系统枚举到的字体名称会保留。枚举失败时退回文本输入。
`size` 是点，`italic` 取斜体变体：

```json
{ "font": { "family": "Cascadia Mono", "size": 14, "italic": false } }
```
````

Add `internal/app/fonts*.go` to both directory guides with the description `系统字体枚举、等宽分组与选择器选项；失败退回文本输入`.
Add to the headless test table:

```markdown
| **字体搜索、预览、清除与降级** | `go test ./internal/app -run "TestFont|TestNormalizeFonts|TestPlatformFonts"` | 否 |
```

- [ ] **Step 2: Run formatting, full tests, vet and the no-CGO check**

Run:

```sh
gofmt -w internal/app internal/messages main.go
go test ./...
go vet ./...
gofmt -l internal/app internal/messages main.go
go list -deps . | awk '/cgo/{print; bad=1} END{exit bad}'
```

Expected: all tests PASS; vet exits 0; `gofmt -l` prints nothing; the dependency check prints nothing and exits 0.

- [ ] **Step 3: Build and run the real headless process chain**

Run: `cmd //c build.cmd && ./germ.exe -selfcheck`
Expected: `built germ.exe` and selfcheck exit 0 with at least one shell passing. On this sandbox, the DLL copy may print `Access is denied`; the existing adjacent DLL must still load successfully. Git Bash, PowerShell or WSL failures already documented as sandbox permission issues must not be misreported as font-selector regressions.

- [ ] **Step 4: Final scope check**

Confirm all of these are true:

- Font options include every enumerated non-vertical family, with monospace families first.
- Existing custom configuration appears under `Current font` / `当前字体`.
- Each option's `Leading` is a `core.Text` whose `FontFamily` equals the option value.
- Clearing saves an empty family; failed enumeration retains editable text input.
- No new module, CGO dependency, GUI launch, registry write or system-setting change occurred.
- Real-window visual appearance is explicitly left for the user's manual review because automated verification is headless.
