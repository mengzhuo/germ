# Germ Radial Context Menu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 Germ 增加可调整外径、可隐藏和排序内置操作的 Quicker 风格单圈扇区右键菜单，同时保持现有列表菜单与外部控制兼容。

**Architecture:** 配置包负责新字段、有效 ID 和自愈；应用层以同一个动作注册表生成列表与圆形菜单。圆形菜单由纯几何、确定性约束求解、阻尼弹簧和 nsgo Canvas/Overlay 四层组成，设置与 MCP patch 都汇入既有 `updateConfig` 路径。

**Tech Stack:** Go、nsgo v0.4.0（`core.Canvas`、`core.Drawing`、`core.Overlay`、`core.View`、`nsgotest`）、标准库 `math` / `encoding/json`。

## Global Constraints

- 所有构建与测试保持 `CGO_ENABLED=0`；不得引入 cgo、`import "C"`、`go:linkname` 或新第三方依赖。
- 注释与标识符使用英文；README、docs 和本计划使用中文；新增界面文案同时提供英文和中文。
- 常规验证全部 headless，不打开窗口、不截图；只有用户再次明确要求真实窗口截图时才运行 Germ 窗口或 `tools/winshot`。
- 配置版本保持 `1`；旧配置缺省为 `list`、十个默认操作和 `400` 点外径。
- 不新增 MCP 工具，不开放任意命令、脚本、自定义图标或任意文本；外部控制只复用 `ApplyConfigPatch`。
- 不修改 PowerShell 执行策略、PATH、注册表、ACL 或其他用户机器设置。
- 不修改 `.gomodcache` 中的 nsgo 源码；它只作为 API 只读参考。
- 工作区不是 Git 仓库：不初始化 Git、不提交，各任务以指定测试通过作为检查点。
- 默认列表行为、其他右键行为、终端键位和既有 MCP 工具保持不变。
- 物理挤压只改变当前视图的扇区平移量，不修改配置；圆心、扇区尺寸和朝向不变，极端小窗口也不切回列表。

## File Map

- `internal/config/config.go`：`menuStyle`、`menuItems`、`radialSize`、有效 ID、默认顺序与自愈。
- `internal/config/config_test.go`：默认值、切片隔离、未知值、重复项、尺寸和持久化测试。
- `internal/app/menu.go`：共享动作注册表、配置过滤、列表节点和菜单样式分派。
- `internal/app/menu_test.go`：注册表、隐藏、顺序、分组分隔线和动作行为测试。
- `internal/app/menu_radial_geometry.go`：点、多边形、等角扇区、文字测量、命中和浮层几何。
- `internal/app/menu_radial_physics.go`：SAT 碰撞、8 点边界、确定性目标求解和弹簧积分。
- `internal/app/menu_radial.go`：Canvas 绘制、主题、中心关闭、快捷键浮层、输入和动画生命周期。
- `internal/app/menu_radial_test.go`：几何、物理、绘制、输入、极端窗口和动画测试。
- `internal/app/menu_settings.go`：菜单样式、圆盘大小、显示、排序与恢复默认控件。
- `internal/app/menu_settings_test.go`：设置交互、禁用规则与立即保存测试。
- `internal/app/options.go`：删除原列表菜单实现，保留设置到 nsgo 的映射。
- `internal/app/app.go`：只增加本次右键坐标，继续复用 `menuOpen`。
- `internal/app/ui_test.go`：列表和圆盘共用真实终端 headless 生命周期测试。
- `internal/app/remote_test.go`：三个新字段的 patch、回读和文件持久化测试。
- `internal/messages/messages.go`：菜单设置与关闭菜单的中英文案。
- `README.md`、`AGENTS.md`：字段、设置入口、挤压规则和验证方式。

---

### Task 1: 配置字段、默认顺序与自愈

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`

**Interfaces:**
- Consumes: 既有 `Config.Normalize`、`Default`、`Save`、`LoadFile`。
- Produces: `MenuStyleList`、`MenuStyleRadial`、`RadialSizeMin`、`RadialSizeDefault`、`RadialSizeMax`、`DefaultMenuItems() []string`、`ValidMenuItem(string) bool`，以及 `Config.MenuStyle string`、`Config.MenuItems []string`、`Config.RadialSize float64`。

- [ ] **Step 1: 写入默认、切片副本、未知项与尺寸边界的失败测试**

把下列测试追加到 `internal/config/config_test.go`；保留现有测试不动：

```go
func TestRadialMenuDefaults(t *testing.T) {
	cfg := Default()
	if cfg.Version != 1 || cfg.MenuStyle != MenuStyleList || cfg.RadialSize != 400 {
		t.Fatalf("defaults = version %d, style %q, size %v", cfg.Version, cfg.MenuStyle, cfg.RadialSize)
	}
	want := []string{
		"new-tab", "close-tab", "copy", "paste", "select-all", "clear",
		"zoom-in", "zoom-out", "zoom-reset", "settings",
	}
	if !reflect.DeepEqual(cfg.MenuItems, want) {
		t.Fatalf("menu items = %v, want %v", cfg.MenuItems, want)
	}
	first := DefaultMenuItems()
	first[0] = "settings"
	second := DefaultMenuItems()
	if second[0] != "new-tab" || cfg.MenuItems[0] != "new-tab" {
		t.Fatal("a caller changed the shared default menu order")
	}
}

func TestMenuItemsNormalizeInUserOrder(t *testing.T) {
	tests := []struct {
		name  string
		items []string
		want  []string
	}{
		{name: "order and hide", items: []string{"settings", "copy", "new-tab"}, want: []string{"settings", "copy", "new-tab"}},
		{name: "unknown and duplicate", items: []string{"copy", "bogus", "copy", "paste"}, want: []string{"copy", "paste"}},
		{name: "nil", items: nil, want: DefaultMenuItems()},
		{name: "empty", items: []string{}, want: DefaultMenuItems()},
		{name: "all unknown", items: []string{"bogus", "other"}, want: DefaultMenuItems()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.MenuItems = tt.items
			cfg.Normalize()
			if !reflect.DeepEqual(cfg.MenuItems, tt.want) {
				t.Fatalf("items = %v, want %v", cfg.MenuItems, tt.want)
			}
		})
	}
}

func TestRadialMenuStyleAndSizeNormalize(t *testing.T) {
	tests := []struct {
		style string
		size  float64
		wantS string
		wantN float64
	}{
		{style: "", size: 0, wantS: "list", wantN: 400},
		{style: "pie", size: 100, wantS: "list", wantN: 280},
		{style: "radial", size: 900, wantS: "radial", wantN: 560},
		{style: "radial", size: 437, wantS: "radial", wantN: 437},
		{style: "list", size: 280, wantS: "list", wantN: 280},
	}
	for _, tt := range tests {
		cfg := Default()
		cfg.MenuStyle, cfg.RadialSize = tt.style, tt.size
		cfg.Normalize()
		if cfg.MenuStyle != tt.wantS || cfg.RadialSize != tt.wantN {
			t.Errorf("style/size = %q/%v, want %q/%v", cfg.MenuStyle, cfg.RadialSize, tt.wantS, tt.wantN)
		}
	}
}

func TestRadialMenuConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Default()
	want.MenuStyle = MenuStyleRadial
	want.MenuItems = []string{"copy", "paste", "new-tab", "settings"}
	want.RadialSize = 440
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.MenuStyle != want.MenuStyle || got.RadialSize != want.RadialSize || !reflect.DeepEqual(got.MenuItems, want.MenuItems) {
		t.Fatalf("round trip = %+v, want menu %+v", got, want)
	}
}
```

- [ ] **Step 2: 运行测试并确认因新标识符缺失而失败**

Run: `go test ./internal/config -run 'TestRadialMenu|TestMenuItemsNormalize'`

Expected: FAIL，编译器报告 `MenuStyleList`、`DefaultMenuItems` 或 `Config.MenuStyle` 未定义。

- [ ] **Step 3: 实现配置常量、字段、默认副本与规范化**

在 `internal/config/config.go` 的 `Version` 常量后加入：

```go
const (
	MenuStyleList   = "list"
	MenuStyleRadial = "radial"

	RadialSizeMin     = 280.0
	RadialSizeDefault = 400.0
	RadialSizeMax     = 560.0
)

var menuItemIDs = []string{
	"new-tab", "close-tab", "copy", "paste", "select-all", "clear",
	"zoom-in", "zoom-out", "zoom-reset", "settings",
}

// DefaultMenuItems returns the built-in actions in their original order.
// The copy keeps a caller from changing later defaults.
func DefaultMenuItems() []string {
	return append([]string(nil), menuItemIDs...)
}

// ValidMenuItem reports whether id names a built-in menu action.
func ValidMenuItem(id string) bool {
	for _, candidate := range menuItemIDs {
		if id == candidate {
			return true
		}
	}
	return false
}

func normalizeMenuItems(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, id := range items {
		if !ValidMenuItem(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return DefaultMenuItems()
	}
	return out
}
```

在 `Config` 的 `RightClick` 字段后加入：

```go
	// MenuStyle is "list" or "radial" when RightClick is "menu".
	MenuStyle string `json:"menuStyle,omitempty"`
	// MenuItems holds visible built-in action IDs in display order.
	MenuItems []string `json:"menuItems,omitempty"`
	// RadialSize is the radial menu's outer diameter in points.
	RadialSize float64 `json:"radialSize,omitempty"`
```

在 `Default()` 返回值中让 `RightClick` 后三项为：

```go
		RightClick:      "menu",
		MenuStyle:       MenuStyleList,
		MenuItems:       DefaultMenuItems(),
		RadialSize:      RadialSizeDefault,
```

在 `Normalize` 的 `RightClick` 修复后加入：

```go
	c.MenuStyle = oneOf(c.MenuStyle, []string{MenuStyleList, MenuStyleRadial}, def.MenuStyle)
	c.MenuItems = normalizeMenuItems(c.MenuItems)
	if c.RadialSize == 0 || math.IsNaN(c.RadialSize) {
		c.RadialSize = def.RadialSize
	}
	c.RadialSize = min(max(c.RadialSize, RadialSizeMin), RadialSizeMax)
```

同时在 import 块加入 `"math"`。`+Inf` 和 `-Inf` 会分别被夹到 560 和 280；范围内的 437 等手工值不吸附到 20 点网格。

- [ ] **Step 4: 运行配置包与现有全量单元测试**

Run: `go test ./internal/config && go test ./...`

Expected: PASS；`TestLoadFileMissingGivesDefaults` 等既有测试继续通过，配置版本仍为 1。

---

### Task 2: 共享动作注册表与可配置列表菜单

**Files:**
- Create: `internal/app/menu.go`
- Create: `internal/app/menu_test.go`
- Modify: `internal/app/options.go:91-154`

**Interfaces:**
- Consumes: `config.DefaultMenuItems()`、`Config.MenuItems`、`App.menuOpen`、既有 `terminal.Ref`。
- Produces: `menuAction`、`App.menuActions(*tab) []menuAction`、`configuredMenuActions([]menuAction, []string) []menuAction`、`listMenuChildren([]menuAction) []core.Node`、`App.menu(*tab, terminal.View) core.Node`。

- [ ] **Step 1: 写注册表覆盖、顺序、隐藏、禁用与分隔线的失败测试**

创建 `internal/app/menu_test.go`：

```go
package app

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"germ/internal/config"
)

func actionIDs(actions []menuAction) []string {
	out := make([]string, len(actions))
	for i, action := range actions {
		out[i] = action.id
	}
	return out
}

func TestMenuActionRegistryMatchesConfig(t *testing.T) {
	a := New(Options{Config: config.Default()})
	actions := a.menuActions(&tab{})
	if got, want := actionIDs(actions), config.DefaultMenuItems(); !reflect.DeepEqual(got, want) {
		t.Fatalf("registry IDs = %v, want %v", got, want)
	}
	for _, action := range actions {
		if action.text == "" || action.icon == nil || action.icon() == nil || action.run == nil {
			t.Errorf("action %q is incomplete: %+v", action.id, action)
		}
	}
}

func TestConfiguredMenuActionsHideAndReorder(t *testing.T) {
	a := New(Options{Config: config.Default()})
	all := a.menuActions(&tab{})
	got := configuredMenuActions(all, []string{"settings", "copy", "copy", "unknown", "new-tab"})
	if want := []string{"settings", "copy", "new-tab"}; !reflect.DeepEqual(actionIDs(got), want) {
		t.Fatalf("configured IDs = %v, want %v", actionIDs(got), want)
	}
}

func TestMenuActionShortcutsAndDisabledRules(t *testing.T) {
	a := New(Options{Config: config.Default()})
	byID := make(map[string]menuAction)
	for _, action := range a.menuActions(&tab{}) {
		byID[action.id] = action
	}
	shortcuts := map[string]string{
		"new-tab": "ctrl+shift+t", "close-tab": "ctrl+shift+w",
		"copy": "ctrl+shift+c", "paste": "ctrl+shift+v", "select-all": "",
		"clear": "", "zoom-in": "ctrl+=", "zoom-out": "ctrl+-",
		"zoom-reset": "ctrl+0", "settings": "ctrl+,",
	}
	for id, want := range shortcuts {
		if got := byID[id].shortcut; got != want {
			t.Errorf("%s shortcut = %q, want %q", id, got, want)
		}
	}
	for _, id := range []string{"copy", "paste", "select-all"} {
		if disabled := byID[id].disabled; disabled == nil || !disabled() {
			t.Errorf("%s must be disabled without a terminal selection/reference", id)
		}
	}
}

func TestListMenuChildrenFollowOrderAndGroups(t *testing.T) {
	a := New(Options{Config: config.Default()})
	all := a.menuActions(&tab{})
	actions := configuredMenuActions(all, []string{"new-tab", "close-tab", "copy", "paste", "settings"})
	children := listMenuChildren(actions)
	var kinds []string
	var items []ui.MenuItem
	for _, child := range children {
		switch node := child.(type) {
		case ui.MenuItem:
			kinds = append(kinds, "item")
			items = append(items, node)
		case ui.MenuSeparator:
			kinds = append(kinds, "separator")
		default:
			t.Fatalf("unexpected list child %T", child)
		}
	}
	if want := []string{"item", "item", "separator", "item", "item", "separator", "item"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("list layout = %v, want %v", kinds, want)
	}
	if got, want := items[0].TestID, "germ-menu-new-tab"; got != want {
		t.Fatalf("first test ID = %q, want %q", got, want)
	}
	if len(listMenuChildren(actions[:1])) != 1 {
		t.Fatal("a one-item menu gained a separator")
	}
}

var _ core.Node = ui.MenuItem{}
```

- [ ] **Step 2: 运行测试并确认注册表尚未存在**

Run: `go test ./internal/app -run 'TestMenuAction|TestConfiguredMenu|TestListMenuChildren'`

Expected: FAIL，编译器报告 `menuAction`、`menuActions` 或 `listMenuChildren` 未定义。

- [ ] **Step 3: 把原动作行为移入注册表并生成列表**

创建 `internal/app/menu.go`，完整内容如下：

```go
package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// menuAction is one built-in operation shared by both menu styles.
type menuAction struct {
	id       string
	group    string
	text     string
	icon     func() *core.SVG
	shortcut string
	run      func()
	disabled func() bool
}

// menuActions builds current-language actions bound to the active tab.
func (a *App) menuActions(tb *tab) []menuAction {
	m := a.messages()
	var ref *terminal.Ref
	if tb != nil {
		ref = tb.ref
	}
	perform := func(action terminal.Action, amount core.Points) func() {
		return func() {
			if ref != nil {
				ref.Perform(action, amount)
			}
		}
	}
	hasRef := func() bool { return ref != nil }
	noSelection := func() bool { return ref == nil || !ref.Selected() }
	return []menuAction{
		{id: "new-tab", group: "tabs", text: m.NewTab, icon: lucide.Plus, shortcut: "ctrl+shift+t", run: a.Open},
		{id: "close-tab", group: "tabs", text: m.CloseTab, icon: lucide.X, shortcut: "ctrl+shift+w", run: a.CloseActive},
		{id: "copy", group: "edit", text: m.Copy, icon: lucide.Copy, shortcut: "ctrl+shift+c", run: func() {
			if ref != nil { ref.Copy() }
		}, disabled: noSelection},
		{id: "paste", group: "edit", text: m.Paste, icon: lucide.ClipboardPaste, shortcut: "ctrl+shift+v", run: func() {
			if ref != nil { ref.Paste() }
		}, disabled: func() bool { return !hasRef() }},
		{id: "select-all", group: "edit", text: m.SelectAll, icon: lucide.LassoSelect, run: func() {
			if ref != nil { ref.SelectAll() }
		}, disabled: func() bool { return !hasRef() }},
		{id: "clear", group: "edit", text: m.ClearScreen, icon: lucide.Eraser, run: perform(terminal.ClearScreen, 0)},
		{id: "zoom-in", group: "view", text: m.ZoomIn, icon: lucide.ZoomIn, shortcut: "ctrl+=", run: perform(terminal.IncreaseFontSize, 1)},
		{id: "zoom-out", group: "view", text: m.ZoomOut, icon: lucide.ZoomOut, shortcut: "ctrl+-", run: perform(terminal.DecreaseFontSize, 1)},
		{id: "zoom-reset", group: "view", text: m.ResetZoom, icon: lucide.RotateCcw, shortcut: "ctrl+0", run: perform(terminal.ResetFontSize, 0)},
		{id: "settings", group: "settings", text: m.Settings.Title, icon: lucide.Settings, shortcut: "ctrl+,", run: a.OpenSettings},
	}
}

// configuredMenuActions applies the already normalized order and visibility.
func configuredMenuActions(all []menuAction, ids []string) []menuAction {
	byID := make(map[string]menuAction, len(all))
	for _, action := range all {
		byID[action.id] = action
	}
	out := make([]menuAction, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		action, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, action)
	}
	return out
}

// listMenuChildren inserts separators only between adjacent visible groups.
func listMenuChildren(actions []menuAction) []core.Node {
	children := make([]core.Node, 0, len(actions)*2)
	for i, action := range actions {
		if i > 0 && actions[i-1].group != action.group {
			children = append(children, ui.MenuSeparator{})
		}
		children = append(children, ui.MenuItem{
			Text: action.text, Icon: action.icon, Shortcut: action.shortcut,
			OnSelect: action.run, Disabled: action.disabled,
			TestID: "germ-menu-" + action.id,
		})
	}
	return children
}

// menu keeps one open state while selecting the configured presentation.
func (a *App) menu(tb *tab, view terminal.View) core.Node {
	if a.config().MenuStyle == "radial" {
		return a.radialMenu(tb, view)
	}
	return a.listMenu(tb, view)
}

// listMenu is the original styled list, fed by the configured action order.
func (a *App) listMenu(tb *tab, view terminal.View) core.Node {
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	return ui.ContextMenu{
		Open: a.menuIsOpen,
		OnOpenChange: func(open bool, _ base.Reason) { a.setMenuOpen(open) },
		Style: fill,
		Trigger: core.View{Style: fill, Children: []core.Node{view}},
		Children: listMenuChildren(configuredMenuActions(a.menuActions(tb), a.config().MenuItems)),
	}
}
```

从 `internal/app/options.go` 删除第 91–154 行的旧 `menu` 函数，并删除已不再使用的 `base`、`lucide` import；保留 `terminal`、`core`、`ui` 和 `config`。为让本任务独立通过，在新建 `internal/app/menu_radial.go` 放入以下静态入口，Task 5 会用完整圆盘替换整个文件：

```go
package app

import (
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

// radialMenu shares the working list until the radial renderer lands.
func (a *App) radialMenu(tb *tab, view terminal.View) core.Node {
	return a.listMenu(tb, view)
}
```

这段入口不改变配置、不递归，也只允许存在于 Task 2 的检查点；Task 5 必须删除它并交付真正的圆形视图。

- [ ] **Step 4: 运行注册表与列表回归**

Run: `go test ./internal/app -run 'TestMenuAction|TestConfiguredMenu|TestListMenuChildren|TestContextMenuOpensAndActs'`

Expected: PASS；默认列表仍含十项，现有右键生命周期不变。

---

### Task 3: 扇区几何、固定圆心、文字与命中区域

**Files:**
- Create: `internal/app/menu_radial_geometry.go`
- Create: `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: `config.RadialSizeMin/Default/Max`。
- Produces: `radialPoint`、`radialSector`、`radialLayout`、`newRadialLayout(core.Point, int, float64) radialLayout`、`fitRadialText`、`hitRadial`、`radialTooltipBounds`、`translatedRadialPolygon`、`radialPolygonBounds`。

- [ ] **Step 1: 写等角、尺寸、文字、中心命中和浮层的失败测试**

创建 `internal/app/menu_radial_test.go`：

```go
package app

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

func closeFloat(a, b float64) bool { return math.Abs(a-b) < 0.001 }

func TestRadialGeometryEqualSectorsAndClockwiseOrder(t *testing.T) {
	for _, count := range []int{1, 2, 4, 10} {
		layout := newRadialLayout(core.Point{X: 600, Y: 400}, count, 400)
		if len(layout.Sectors) != count || layout.Center != (radialPoint{X: 600, Y: 400}) {
			t.Fatalf("count %d: layout = %+v", count, layout)
		}
		if count == 1 {
			continue
		}
		first := layout.Sectors[0].Content
		if !closeFloat(first.X, 600) || first.Y >= 400 {
			t.Errorf("first content = %+v, want straight up", first)
		}
		span := layout.Sectors[0].End - layout.Sectors[0].Start
		previous := -math.Pi / 2
		for i, sector := range layout.Sectors {
			if !closeFloat(sector.End-sector.Start, span) {
				t.Errorf("sector %d span = %v, want the common %v", i, sector.End-sector.Start, span)
			}
			angle := math.Atan2(sector.Content.Y-400, sector.Content.X-600)
			if angle < -math.Pi/2 { angle += 2*math.Pi }
			if i > 0 && angle <= previous {
				t.Errorf("sector %d is not clockwise: %v after %v", i, angle, previous)
			}
			previous = angle
			if len(sector.Polygon) < 4 {
				t.Errorf("sector %d has only %d polygon points", i, len(sector.Polygon))
			}
		}
	}
}

func TestRadialGeometrySizesAndConstantText(t *testing.T) {
	for _, diameter := range []float64{280, 400, 437, 560} {
		layout := newRadialLayout(core.Point{X: 400, Y: 300}, 10, diameter)
		if !closeFloat(layout.OuterRadius*2, diameter) || layout.TextSize != 13 {
			t.Errorf("diameter %v: outer %v, text %v", diameter, layout.OuterRadius*2, layout.TextSize)
		}
		if layout.CloseRadius < 22 {
			t.Errorf("diameter %v: close hit diameter %v, want at least 44", diameter, layout.CloseRadius*2)
		}
		measure := func(text string) float64 { return float64(utf8.RuneCountInString(text)) * 13 }
		for _, sector := range layout.Sectors {
			fitted := fitRadialText("Reset text size", sector.TextWidth, measure)
			if fitted == "" || measure(fitted) > sector.TextWidth+0.001 {
				t.Errorf("diameter %v: fitted %q is %v wide, limit %v", diameter, fitted, measure(fitted), sector.TextWidth)
			}
		}
	}
}

func TestFitRadialTextKeepsShortTextAndEllipsizesByRune(t *testing.T) {
	measure := func(text string) float64 { return float64(utf8.RuneCountInString(text)) * 13 }
	if got := fitRadialText("复制", 40, measure); got != "复制" {
		t.Fatalf("short text = %q", got)
	}
	got := fitRadialText("还原字号", 40, measure)
	if !strings.HasSuffix(got, "…") || measure(got) > 40 || utf8.ValidString(got) == false {
		t.Fatalf("fitted Chinese text = %q", got)
	}
}

func TestRadialHitUsesDisplayedPolygonsAndFixedCenter(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 300, Y: 300}, 4, 400)
	offsets := make([]radialPoint, 4)
	offsets[0] = radialPoint{X: 30, Y: 20}
	center := hitRadial(layout, offsets, nil, radialPoint{X: 300, Y: 300})
	if !center.Close || center.Action != -1 || center.Outside {
		t.Fatalf("center hit = %+v", center)
	}
	moved := translatedRadialPolygon(layout.Sectors[0].Polygon, offsets[0])
	point := radialPolygonCentroid(moved)
	hit := hitRadial(layout, offsets, nil, point)
	if hit.Action != 0 || hit.Close || hit.Outside {
		t.Fatalf("moved sector hit = %+v at %+v", hit, point)
	}
	outside := hitRadial(layout, offsets, nil, radialPoint{X: 2, Y: 2})
	if !outside.Outside {
		t.Fatalf("outside hit = %+v", outside)
	}
}

func TestRadialPolygonTranslationDoesNotChangeShape(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 400, Y: 300}, 10, 280)
	offset := radialPoint{X: 17, Y: -9}
	for _, sector := range layout.Sectors {
		moved := translatedRadialPolygon(sector.Polygon, offset)
		for i := range sector.Polygon {
			delta := radialPoint{X: moved[i].X - sector.Polygon[i].X, Y: moved[i].Y - sector.Polygon[i].Y}
			if delta != offset {
				t.Fatalf("translation changed vertex %d: %+v", i, delta)
			}
		}
	}
	if reflect.DeepEqual(layout.Sectors[0].Polygon, layout.Sectors[1].Polygon) {
		t.Fatal("distinct sectors share the same polygon")
	}
}
```

- [ ] **Step 2: 运行几何测试并确认类型尚未定义**

Run: `go test ./internal/app -run 'TestRadialGeometry|TestFitRadialText|TestRadialHit|TestRadialPolygon'`

Expected: FAIL，编译器报告 `radialPoint` 和 `newRadialLayout` 未定义。

- [ ] **Step 3: 实现完整几何与命中函数**

创建 `internal/app/menu_radial_geometry.go`：

```go
package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"germ/internal/config"
)

const radialTextSize = 13.0

type radialPoint struct { X, Y float64 }

func (p radialPoint) add(q radialPoint) radialPoint { return radialPoint{p.X + q.X, p.Y + q.Y} }
func (p radialPoint) sub(q radialPoint) radialPoint { return radialPoint{p.X - q.X, p.Y - q.Y} }
func (p radialPoint) mul(v float64) radialPoint     { return radialPoint{p.X * v, p.Y * v} }
func (p radialPoint) length() float64               { return math.Hypot(p.X, p.Y) }

func radialFromCore(p core.Point) radialPoint { return radialPoint{X: float64(p.X), Y: float64(p.Y)} }
func radialToCore(p radialPoint) core.Point   { return core.Point{X: core.Points(p.X), Y: core.Points(p.Y)} }

type radialSector struct {
	Polygon   []radialPoint
	Content   radialPoint
	Start     float64
	End       float64
	TextWidth float64
}

type radialLayout struct {
	Center      radialPoint
	Diameter    float64
	OuterRadius float64
	InnerRadius float64
	CloseRadius float64
	TextSize    float64
	Sectors     []radialSector
}

func radialPolar(center radialPoint, radius, angle float64) radialPoint {
	return radialPoint{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
}

// newRadialLayout creates equal annular sectors; the first bisector points up.
func newRadialLayout(origin core.Point, count int, diameter float64) radialLayout {
	if count < 1 { count = 1 }
	if count > 10 { count = 10 }
	diameter = min(max(diameter, config.RadialSizeMin), config.RadialSizeMax)
	center := radialFromCore(origin)
	outer := diameter / 2
	closeRadius := max(22, diameter*0.075)
	inner := closeRadius + 6
	layout := radialLayout{
		Center: center, Diameter: diameter, OuterRadius: outer,
		InnerRadius: inner, CloseRadius: closeRadius, TextSize: radialTextSize,
		Sectors: make([]radialSector, count),
	}
	step := 2 * math.Pi / float64(count)
	for i := 0; i < count; i++ {
		mid := -math.Pi/2 + float64(i)*step
		start, end := mid-step/2, mid+step/2
		var polygon []radialPoint
		if count == 1 {
			// The sole visible action is a ring. Its outer convex hull is used
			// for window constraints; the fixed center remains a separate hit.
			for j := 0; j < 32; j++ {
				polygon = append(polygon, radialPolar(center, outer, float64(j)*2*math.Pi/32))
			}
			start, end = -math.Pi, math.Pi
		} else {
			gap := math.Min(2*math.Pi/180, step/8)
			start += gap / 2
			end -= gap / 2
			segments := max(2, int(math.Ceil((end-start)/(math.Pi/12))))
			for j := 0; j <= segments; j++ {
				angle := start + (end-start)*float64(j)/float64(segments)
				polygon = append(polygon, radialPolar(center, outer, angle))
			}
			// A straight inner chord keeps the collision polygon convex.
			polygon = append(polygon, radialPolar(center, inner, end), radialPolar(center, inner, start))
		}
		textRadius := (inner+outer)/2 + 14
		textWidth := math.Max(24, 2*textRadius*math.Sin((end-start)/2)-8)
		if count == 1 { textWidth = outer }
		layout.Sectors[i] = radialSector{
			Polygon: polygon, Content: radialPolar(center, (inner+outer)/2, mid),
			Start: start, End: end, TextWidth: textWidth,
		}
	}
	return layout
}

// fitRadialText preserves short labels and ellipsizes by rune, never bytes.
func fitRadialText(text string, width float64, measure func(string) float64) string {
	if measure(text) <= width { return text }
	runes := []rune(text)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if measure(candidate) <= width { return candidate }
	}
	if measure("…") <= width { return "…" }
	return ""
}

func translatedRadialPolygon(polygon []radialPoint, offset radialPoint) []radialPoint {
	out := make([]radialPoint, len(polygon))
	for i, p := range polygon { out[i] = p.add(offset) }
	return out
}

func radialPolygonCentroid(polygon []radialPoint) radialPoint {
	var out radialPoint
	for _, p := range polygon { out = out.add(p) }
	if len(polygon) > 0 { out = out.mul(1 / float64(len(polygon))) }
	return out
}

func radialPolygonBounds(polygon []radialPoint) core.Bounds {
	if len(polygon) == 0 { return core.Bounds{} }
	minX, minY, maxX, maxY := polygon[0].X, polygon[0].Y, polygon[0].X, polygon[0].Y
	for _, p := range polygon[1:] {
		minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		maxX, maxY = math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	return core.Bounds{
		Origin: radialToCore(radialPoint{X: minX, Y: minY}),
		Size: core.Size{Width: core.Points(maxX-minX), Height: core.Points(maxY-minY)},
	}
}

func radialPointInPolygon(point radialPoint, polygon []radialPoint) bool {
	inside := false
	for i, j := 0, len(polygon)-1; i < len(polygon); j, i = i, i+1 {
		a, b := polygon[i], polygon[j]
		if (a.Y > point.Y) != (b.Y > point.Y) && point.X < (b.X-a.X)*(point.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}

type radialHit struct {
	Action  int
	Close   bool
	Outside bool
}

// hitRadial checks the fixed center first, then the current polygons topmost first.
func hitRadial(layout radialLayout, offsets []radialPoint, order []int, point radialPoint) radialHit {
	if point.sub(layout.Center).length() <= layout.CloseRadius {
		return radialHit{Action: -1, Close: true}
	}
	if len(order) != len(layout.Sectors) {
		order = make([]int, len(layout.Sectors))
		for i := range order { order[i] = i }
	}
	for n := len(order)-1; n >= 0; n-- {
		i := order[n]
		if radialPointInPolygon(point, translatedRadialPolygon(layout.Sectors[i].Polygon, offsets[i])) {
			return radialHit{Action: i}
		}
	}
	return radialHit{Action: -1, Outside: true}
}

func radialRect(x, y, width, height float64) core.Bounds {
	return core.Bounds{Origin: radialToCore(radialPoint{X: x, Y: y}), Size: core.Size{Width: core.Points(width), Height: core.Points(height)}}
}

func radialOverlapArea(a, b core.Bounds) float64 {
	x := math.Max(0, math.Min(float64(a.Origin.X+a.Size.Width), float64(b.Origin.X+b.Size.Width))-math.Max(float64(a.Origin.X), float64(b.Origin.X)))
	y := math.Max(0, math.Min(float64(a.Origin.Y+a.Size.Height), float64(b.Origin.Y+b.Size.Height))-math.Max(float64(a.Origin.Y), float64(b.Origin.Y)))
	return x*y
}

// radialTooltipBounds tries right, left, top and bottom, scoring overlap before clamping.
func radialTooltipBounds(layout radialLayout, action int, offsets []radialPoint, window core.Size, width, height float64) core.Bounds {
	var target core.Bounds
	if action == -1 {
		target = radialRect(layout.Center.X-layout.CloseRadius, layout.Center.Y-layout.CloseRadius, 2*layout.CloseRadius, 2*layout.CloseRadius)
	} else {
		target = radialPolygonBounds(translatedRadialPolygon(layout.Sectors[action].Polygon, offsets[action]))
	}
	x, y := float64(target.Origin.X), float64(target.Origin.Y)
	w, h := float64(target.Size.Width), float64(target.Size.Height)
	candidates := []core.Bounds{
		radialRect(x+w+8, y+(h-height)/2, width, height),
		radialRect(x-width-8, y+(h-height)/2, width, height),
		radialRect(x+(w-width)/2, y-height-8, width, height),
		radialRect(x+(w-width)/2, y+h+8, width, height),
	}
	best, bestScore := candidates[0], math.Inf(1)
	for _, candidate := range candidates {
		score := 0.0
		for i, sector := range layout.Sectors {
			if i == action { continue }
			score += radialOverlapArea(candidate, radialPolygonBounds(translatedRadialPolygon(sector.Polygon, offsets[i])))
		}
		if score < bestScore { best, bestScore = candidate, score }
	}
	px := min(max(float64(best.Origin.X), 8), math.Max(8, float64(window.Width)-width-8))
	py := min(max(float64(best.Origin.Y), 8), math.Max(8, float64(window.Height)-height-8))
	return radialRect(px, py, width, height)
}

```

`TextWidth` 是文字最大宽度，绘制时仍使用完整动作名作为无障碍名称；标签只在视觉上按 rune 省略，不改变动作名称。

- [ ] **Step 4: 运行几何测试**

Run: `gofmt -w internal/app/menu_radial_geometry.go internal/app/menu_radial_test.go && go test ./internal/app -run 'TestRadialGeometry|TestFitRadialText|TestRadialHit|TestRadialPolygon'`

Expected: PASS；所有断言只依赖 Task 3 已定义的几何函数，浮层的碰撞输入在 Task 4 测试。

---

### Task 4: 确定性凸多边形碰撞与窗口边界

**Files:**
- Create: `internal/app/menu_radial_physics.go`
- Modify: `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: `radialLayout`、`radialPoint`、`translatedRadialPolygon`。
- Produces: `solveRadialOffsets(radialLayout, core.Size) []radialPoint`、`resolveRadialConstraints(radialLayout, core.Size, []radialPoint, float64) []radialPoint`、`springRadialStep`。

- [ ] **Step 1: 写四边、四角、确定性、非重叠与极端窗口测试**

把下列测试追加到 `internal/app/menu_radial_test.go`：

```go
func TestRadialTooltipStaysInsideAndUsesStableFallback(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 12, Y: 12}, 10, 400)
	offsets := solveRadialOffsets(layout, core.Size{Width: 640, Height: 480})
	first := radialTooltipBounds(layout, 0, offsets, core.Size{Width: 640, Height: 480}, 116, 42)
	second := radialTooltipBounds(layout, 0, offsets, core.Size{Width: 640, Height: 480}, 116, 42)
	if first != second {
		t.Fatalf("tooltip is not deterministic: %+v then %+v", first, second)
	}
	if first.Origin.X < 8 || first.Origin.Y < 8 || first.Origin.X+first.Size.Width > 632 || first.Origin.Y+first.Size.Height > 472 {
		t.Fatalf("tooltip outside usable window: %+v", first)
	}
}

func assertRadialInside(t *testing.T, layout radialLayout, offsets []radialPoint, window core.Size) {
	t.Helper()
	for i, sector := range layout.Sectors {
		for _, p := range translatedRadialPolygon(sector.Polygon, offsets[i]) {
			if p.X < 8-0.01 || p.Y < 8-0.01 || p.X > float64(window.Width)-8+0.01 || p.Y > float64(window.Height)-8+0.01 {
				t.Fatalf("sector %d vertex %+v violates 8-point bounds in %+v", i, p, window)
			}
		}
	}
}

func TestRadialSolverEdgesCornersAndDeterminism(t *testing.T) {
	window := core.Size{Width: 1200, Height: 800}
	origins := []core.Point{
		{X: 600, Y: 208}, {X: 600, Y: 592}, {X: 208, Y: 400}, {X: 992, Y: 400},
		{X: 208, Y: 208}, {X: 992, Y: 208}, {X: 208, Y: 592}, {X: 992, Y: 592},
	}
	for _, origin := range origins {
		layout := newRadialLayout(origin, 10, 400)
		first := solveRadialOffsets(layout, window)
		second := solveRadialOffsets(layout, window)
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("origin %+v is not deterministic", origin)
		}
		if layout.Center != radialFromCore(origin) {
			t.Fatalf("origin %+v moved the center to %+v", origin, layout.Center)
		}
		assertRadialInside(t, layout, first, window)
		for i := range layout.Sectors {
			for j := i+1; j < len(layout.Sectors); j++ {
				a := translatedRadialPolygon(layout.Sectors[i].Polygon, first[i])
				b := translatedRadialPolygon(layout.Sectors[j].Polygon, first[j])
				if _, overlap := radialPolygonMTV(a, b); overlap {
					t.Errorf("origin %+v leaves sectors %d and %d overlapping", origin, i, j)
				}
			}
		}
	}
}

func TestRadialSolverLeavesComfortableLayoutUntouched(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 600, Y: 400}, 10, 400)
	offsets := solveRadialOffsets(layout, core.Size{Width: 1200, Height: 800})
	for i, offset := range offsets {
		if offset.length() > 0.001 {
			t.Errorf("sector %d moved by %+v in ample space", i, offset)
		}
	}
}

func TestRadialSolverTinyWindowPrioritizesBoundsWithoutListFallback(t *testing.T) {
	window := core.Size{Width: 180, Height: 140}
	layout := newRadialLayout(core.Point{X: 90, Y: 70}, 10, 560)
	first := solveRadialOffsets(layout, window)
	second := solveRadialOffsets(layout, window)
	if len(first) != 10 || !reflect.DeepEqual(first, second) || layout.Center != (radialPoint{X: 90, Y: 70}) {
		t.Fatalf("tiny-window result = %+v, center %+v", first, layout.Center)
	}
	// A 560-point sector cannot fit whole in this window. The rule must center
	// the overflow on each constrained axis and remain deterministic; overlap
	// is allowed here, while input and z-order are tested with the real view.
	for i, sector := range layout.Sectors {
		moved := translatedRadialPolygon(sector.Polygon, first[i])
		bounds := radialPolygonBounds(moved)
		centerX := float64(bounds.Origin.X) + float64(bounds.Size.Width)/2
		centerY := float64(bounds.Origin.Y) + float64(bounds.Size.Height)/2
		if float64(bounds.Size.Width) > float64(window.Width)-16 && math.Abs(centerX-90) > 0.01 {
			t.Errorf("horizontally oversized sector %d is not centered: %+v", i, bounds)
		}
		if float64(bounds.Size.Height) > float64(window.Height)-16 && math.Abs(centerY-70) > 0.01 {
			t.Errorf("vertically oversized sector %d is not centered: %+v", i, bounds)
		}
	}
}

func TestSpringRadialStepConvergesAndStops(t *testing.T) {
	position, velocity := radialPoint{}, radialPoint{}
	target := radialPoint{X: 40, Y: -25}
	for i := 0; i < 240; i++ {
		position, velocity = springRadialStep(position, velocity, target, 1.0/60)
	}
	if position.sub(target).length() > 0.01 || velocity.length() > 0.01 {
		t.Fatalf("spring did not settle: position %+v, velocity %+v", position, velocity)
	}
}
```

- [ ] **Step 2: 运行物理测试并确认求解器缺失**

Run: `go test ./internal/app -run 'TestRadialSolver|TestSpringRadial|TestRadialTooltip'`

Expected: FAIL，编译器报告 `solveRadialOffsets`、`radialPolygonMTV` 或 `springRadialStep` 未定义。

- [ ] **Step 3: 实现 SAT、固定顺序约束、边界优先和弹簧纯函数**

创建 `internal/app/menu_radial_physics.go`：

```go
package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

func radialPolygonAxes(polygon []radialPoint) []radialPoint {
	axes := make([]radialPoint, 0, len(polygon))
	for i, a := range polygon {
		b := polygon[(i+1)%len(polygon)]
		edge := b.sub(a)
		axis := radialPoint{X: -edge.Y, Y: edge.X}
		if axis.length() > 1e-9 {
			length := axis.length()
			axes = append(axes, axis.mul(1/length))
		}
	}
	return axes
}

func radialProject(polygon []radialPoint, axis radialPoint) (float64, float64) {
	first := polygon[0].X*axis.X + polygon[0].Y*axis.Y
	minimum, maximum := first, first
	for _, p := range polygon[1:] {
		value := p.X*axis.X + p.Y*axis.Y
		minimum, maximum = math.Min(minimum, value), math.Max(maximum, value)
	}
	return minimum, maximum
}

// radialPolygonMTV returns the smallest translation that moves a out of b.
func radialPolygonMTV(a, b []radialPoint) (radialPoint, bool) {
	if len(a) < 3 || len(b) < 3 { return radialPoint{}, false }
	axes := append(radialPolygonAxes(a), radialPolygonAxes(b)...)
	centerDelta := radialPolygonCentroid(a).sub(radialPolygonCentroid(b))
	best, depth := radialPoint{}, math.Inf(1)
	for _, axis := range axes {
		minA, maxA := radialProject(a, axis)
		minB, maxB := radialProject(b, axis)
		overlap := math.Min(maxA, maxB)-math.Max(minA, minB)
		if overlap <= 0 { return radialPoint{}, false }
		if overlap < depth {
			if centerDelta.X*axis.X+centerDelta.Y*axis.Y < 0 { axis = axis.mul(-1) }
			best, depth = axis.mul(overlap+0.001), overlap
		}
	}
	return best, true
}

func radialCenterPolygon(layout radialLayout) []radialPoint {
	out := make([]radialPoint, 16)
	for i := range out { out[i] = radialPolar(layout.Center, layout.CloseRadius, float64(i)*2*math.Pi/16) }
	return out
}

func radialClampPolygon(polygon []radialPoint, window core.Size) radialPoint {
	bounds := radialPolygonBounds(polygon)
	minX, minY := float64(bounds.Origin.X), float64(bounds.Origin.Y)
	maxX := minX+float64(bounds.Size.Width)
	maxY := minY+float64(bounds.Size.Height)
	availableW, availableH := float64(window.Width)-16, float64(window.Height)-16
	dx, dy := 0.0, 0.0
	if float64(bounds.Size.Width) <= availableW {
		if minX < 8 { dx = 8-minX } else if maxX > float64(window.Width)-8 { dx = float64(window.Width)-8-maxX }
	} else {
		dx = float64(window.Width)/2-(minX+maxX)/2
	}
	if float64(bounds.Size.Height) <= availableH {
		if minY < 8 { dy = 8-minY } else if maxY > float64(window.Height)-8 { dy = float64(window.Height)-8-maxY }
	} else {
		dy = float64(window.Height)/2-(minY+maxY)/2
	}
	return radialPoint{X: dx, Y: dy}
}

// resolveRadialConstraints runs fixed-order iterations; pull is zero for animation frames.
func resolveRadialConstraints(layout radialLayout, window core.Size, offsets []radialPoint, pull float64) []radialPoint {
	out := append([]radialPoint(nil), offsets...)
	if len(out) != len(layout.Sectors) { out = make([]radialPoint, len(layout.Sectors)) }
	center := radialCenterPolygon(layout)
	for iteration := 0; iteration < 32; iteration++ {
		if pull > 0 {
			for i := range out { out[i] = out[i].mul(1-pull) }
		}
		for i := 0; i < len(out); i++ {
			for j := i+1; j < len(out); j++ {
				a := translatedRadialPolygon(layout.Sectors[i].Polygon, out[i])
				b := translatedRadialPolygon(layout.Sectors[j].Polygon, out[j])
				if move, overlap := radialPolygonMTV(a, b); overlap {
					out[i], out[j] = out[i].add(move.mul(0.5)), out[j].sub(move.mul(0.5))
				}
			}
			// A sole ring intentionally surrounds the close button.
			if len(out) > 1 {
				a := translatedRadialPolygon(layout.Sectors[i].Polygon, out[i])
				if move, overlap := radialPolygonMTV(a, center); overlap { out[i] = out[i].add(move) }
			}
		}
		for i := range out {
			moved := translatedRadialPolygon(layout.Sectors[i].Polygon, out[i])
			out[i] = out[i].add(radialClampPolygon(moved, window))
		}
	}
	// Bounds have the final say when a tiny window makes non-overlap impossible.
	for i := range out {
		moved := translatedRadialPolygon(layout.Sectors[i].Polygon, out[i])
		out[i] = out[i].add(radialClampPolygon(moved, window))
	}
	return out
}

func solveRadialOffsets(layout radialLayout, window core.Size) []radialPoint {
	return resolveRadialConstraints(layout, window, make([]radialPoint, len(layout.Sectors)), 0.02)
}

// springRadialStep is a damped spring with a capped timestep and a rest snap.
func springRadialStep(position, velocity, target radialPoint, dt float64) (radialPoint, radialPoint) {
	const stiffness, damping = 420.0, 40.0
	dt = min(max(dt, 0), 1.0/30)
	acceleration := target.sub(position).mul(stiffness).sub(velocity.mul(damping))
	velocity = velocity.add(acceleration.mul(dt))
	position = position.add(velocity.mul(dt))
	if position.sub(target).length() < 0.02 && velocity.length() < 0.05 {
		return target, radialPoint{}
	}
	return position, velocity
}
```

- [ ] **Step 4: 运行全部几何与物理测试**

Run: `gofmt -w internal/app/menu_radial_geometry.go internal/app/menu_radial_physics.go internal/app/menu_radial_test.go && go test ./internal/app -run 'TestRadial|TestFitRadial|TestSpringRadial'`

Expected: PASS；正常空间零位移，四边四角确定且保留 8 点边距，极端窗口允许重叠但圆心不动。

---

### Task 5: 一体式 Canvas 圆盘、主题、中心关闭与完整输入

**Files:**
- Replace: `internal/app/menu_radial.go`
- Modify: `internal/app/app.go:76-89`
- Modify: `internal/messages/messages.go`
- Modify: `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: Task 2 的动作注册表、Task 3 的布局与命中、Task 4 的目标求解。
- Produces: `App.radialMenu(*tab, terminal.View) core.Node`、`radialMenuState`、`radialFocusClose=-1`、`radialFocusOutside=-2`；测试 ID `germ-menu-radial`、`germ-menu-input`、`germ-menu-canvas`、`germ-menu-close` 和既有 `germ-menu-<id>`。

- [ ] **Step 1: 写真实终端上的圆盘绘制、关闭、外部点击、键盘、禁用与浮层失败测试**

把 `internal/app/menu_radial_test.go` 的 import 块扩为：

```go
import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"germ/internal/config"
)
```

追加以下 helper 与测试；helper 使用真实 `cmd.exe`，没有仿真器 DLL 时按项目规则跳过：

```go
func startRadialUI(t *testing.T) (*App, *nsgotest.App) {
	t.Helper()
	if err := terminal.Load(); err != nil { t.Skipf("the emulator does not load here: %v", err) }
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleRadial
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	return a, app
}

func canvasNodeCenter(t *testing.T, app *nsgotest.App, id string) core.Point {
	t.Helper()
	view := app.Find("id:" + id)
	if view.Node == nil { t.Fatalf("%s is not a canvas node", id) }
	bounds := view.Node.Bounds
	return core.Point{X: bounds.Origin.X+bounds.Size.Width/2, Y: bounds.Origin.Y+bounds.Size.Height/2}
}

func drawingTexts(app *nsgotest.App) []string {
	view := app.Find("id:germ-menu-canvas")
	out := make([]string, 0, len(view.Drawing.Ops))
	for _, op := range view.Drawing.Ops {
		if op.Text != "" { out = append(out, op.Text) }
	}
	return out
}

func hasDrawingText(app *nsgotest.App, text string) bool {
	for _, candidate := range drawingTexts(app) { if candidate == text { return true } }
	return false
}

func TestRadialCanvasNodesAndCenterClose(t *testing.T) {
	a, app := startRadialUI(t)
	for _, id := range config.DefaultMenuItems() {
		view := app.Find("id:germ-menu-" + id)
		if view.Node == nil || view.Node.Role != core.RoleMenuItem || view.Node.Label == "" {
			t.Errorf("%s has invalid accessibility node %+v", id, view.Node)
		}
	}
	closeNode := app.Find("id:germ-menu-close")
	if closeNode.Node.Role != core.RoleButton || closeNode.Node.Label != "Close menu" {
		t.Fatalf("close node = %+v", closeNode.Node)
	}
	app.Press("id:germ-menu-close")
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	if a.menuIsOpen() { t.Fatal("center close left the menu open") }
}

func TestRadialOutsideAndDisabledClicks(t *testing.T) {
	a, app := startRadialUI(t)
	app.PressAt("id:germ-menu-canvas", core.Point{X: 2, Y: 2})
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-copy") })
	if app.Enabled("id:germ-menu-copy") { t.Fatal("copy should be disabled without a selection") }
	app.PressAt("id:germ-menu-canvas", canvasNodeCenter(t, app, "germ-menu-copy"))
	app.Settle()
	if !a.menuIsOpen() || !app.Exists("id:germ-menu-canvas") { t.Fatal("a disabled action closed the menu") }
}

func TestRadialArrowTabEnterAndSpace(t *testing.T) {
	a, app := startRadialUI(t)
	app.Focus("id:germ-menu-input")
	if !app.Find("id:germ-menu-close").Node.Selected { t.Fatal("the center is not the initial Tab stop") }
	app.Key("down")
	if !app.Find("id:germ-menu-new-tab").Node.Selected { t.Fatal("arrow key did not focus the first sector") }
	for range config.DefaultMenuItems() { app.Key("right") }
	if !app.Find("id:germ-menu-new-tab").Node.Selected { t.Fatal("arrow keys did not wrap through all actions") }
	app.Key("tab")
	if !app.Find("id:germ-menu-close-tab").Node.Selected { t.Fatal("Tab did not follow display order") }
	app.Key("shift+tab")
	if !app.Find("id:germ-menu-new-tab").Node.Selected { t.Fatal("Shift+Tab did not reverse focus") }
	app.Key("enter")
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:tab-1") })
	if a.menuIsOpen() { t.Fatal("Enter did not run and close") }

	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	app.Focus("id:germ-menu-input")
	app.Key("space")
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
}

func TestRadialHoverAndKeyboardShortcutDetails(t *testing.T) {
	_, app := startRadialUI(t)
	if hasDrawingText(app, "ctrl+shift+t") { t.Fatal("shortcut is visible before hover") }
	app.HoverAt("id:germ-menu-canvas", canvasNodeCenter(t, app, "germ-menu-new-tab"))
	app.Settle()
	if !hasDrawingText(app, "ctrl+shift+t") { t.Fatal("hover did not show the shortcut tooltip") }
	app.Focus("id:germ-menu-input")
	app.Key("shift+tab")
	app.Settle()
	if !hasDrawingText(app, "Close menu") || !hasDrawingText(app, "Esc") {
		t.Fatal("center focus did not show Close menu and Esc")
	}
}

func TestRadialTinyWindowKeepsEveryActionKeyboardReachable(t *testing.T) {
	if err := terminal.Load(); err != nil { t.Skipf("the emulator does not load here: %v", err) }
	cfg := config.Default()
	cfg.MenuStyle, cfg.RadialSize = config.MenuStyleRadial, 560
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(180, 140))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-radial") })
	app.Focus("id:germ-menu-input")
	for i, id := range config.DefaultMenuItems() {
		app.Key("down")
		if !app.Find("id:germ-menu-" + id).Node.Selected { t.Fatalf("action %d %s is not keyboard reachable", i, id) }
	}
	app.Key("escape")
	app.WaitForGone("id:germ-menu-radial", 2*time.Second)
}
```

- [ ] **Step 2: 运行测试并确认圆形视图尚未实现**

Run: `go test ./internal/app -run 'TestRadialCanvas|TestRadialOutside|TestRadialArrow|TestRadialHover|TestRadialTiny'`

Expected: FAIL；Task 2 的静态入口仍产生列表，因此 `germ-menu-canvas`、`germ-menu-input` 和 `germ-menu-close` 不存在。

- [ ] **Step 3: 记录原始右键点并加入中英文关闭文案**

在 `App` 的 `menuOpen` 声明后加入：

```go
	// menuOrigin is the current radial menu's fixed center in surface points.
	menuOrigin core.Point
```

在 `setMenuOpen` 后加入：

```go
func (a *App) setMenuOrigin(point core.Point) {
	a.mu.Lock()
	a.menuOrigin = point
	a.mu.Unlock()
}

func (a *App) currentMenuOrigin() core.Point {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.menuOrigin
}
```

在 `messages.Messages` 中增加 `CloseMenu string`，英文表设 `CloseMenu: "Close menu"`，中文表设 `CloseMenu: "关闭菜单"`。

- [ ] **Step 4: 用完整圆形实现替换 Task 2 的静态入口**

将 `internal/app/menu_radial.go` 整体替换为：

```go
package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	radialFocusOutside = -2
	radialFocusClose   = -1
)

type radialMenuState struct {
	app           *App
	actions       []menuAction
	layout        radialLayout
	offsets       *core.Signal[[]radialPoint]
	active        *core.Signal[int]
	stopAnimation func()
}

func (s *radialMenuState) currentOffsets() []radialPoint {
	return append([]radialPoint(nil), s.offsets.GetUntracked()...)
}

func (s *radialMenuState) order() []int {
	active := s.active.GetUntracked()
	order := make([]int, len(s.actions))
	for i := range order { order[i] = i }
	if active >= 0 && active < len(order) {
		order = append(order[:active], order[active+1:]...)
		order = append(order, active)
	}
	return order
}

func (s *radialMenuState) close() {
	s.stopAnimation()
	s.app.setMenuOpen(false)
}

func (s *radialMenuState) activate(index int) {
	s.stopAnimation()
	if index == radialFocusClose {
		s.app.setMenuOpen(false)
		return
	}
	if index < 0 || index >= len(s.actions) { return }
	action := s.actions[index]
	if action.disabled != nil && action.disabled() { return }
	s.app.setMenuOpen(false)
	action.run()
}

func (s *radialMenuState) hover(point core.Point) {
	hit := hitRadial(s.layout, s.currentOffsets(), s.order(), radialFromCore(point))
	active := radialFocusOutside
	if hit.Close { active = radialFocusClose } else if hit.Action >= 0 { active = hit.Action }
	if active != s.active.GetUntracked() { s.active.Set(active) }
}

func (s *radialMenuState) press(point core.Point) {
	s.stopAnimation()
	hit := hitRadial(s.layout, s.currentOffsets(), s.order(), radialFromCore(point))
	switch {
	case hit.Close:
		s.app.setMenuOpen(false)
	case hit.Outside:
		s.app.setMenuOpen(false)
	case hit.Action >= 0:
		s.activate(hit.Action)
	}
}

func (s *radialMenuState) key(event core.KeyEvent) bool {
	active := s.active.GetUntracked()
	count := len(s.actions)
	switch event.Key {
	case "escape":
		s.close()
	case "down", "right":
		if active < 0 { active = 0 } else { active = (active+1)%count }
		s.active.Set(active)
	case "up", "left":
		if active < 0 { active = count-1 } else { active = (active-1+count)%count }
		s.active.Set(active)
	case "tab":
		if event.Modifiers.Shift {
			if active == radialFocusClose { active = count-1 } else if active == 0 { active = radialFocusClose } else if active > 0 { active-- }
		} else {
			if active == radialFocusClose || active == radialFocusOutside { active = 0 } else if active == count-1 { active = radialFocusClose } else { active++ }
		}
		s.active.Set(active)
	case "enter", "space":
		s.activate(active)
	default:
		return false
	}
	return true
}

func radialPath(polygon []radialPoint) core.Path {
	var path core.Path
	if len(polygon) == 0 { return path }
	path.MoveTo(float32(polygon[0].X), float32(polygon[0].Y))
	for _, p := range polygon[1:] { path.LineTo(float32(p.X), float32(p.Y)) }
	path.ClosePath()
	return path
}

func (s *radialMenuState) drawTooltip(d *core.Drawing, window core.Size, palette ui.Palette) {
	active := s.active.GetUntracked()
	if active == radialFocusOutside { return }
	first, second := "", ""
	if active == radialFocusClose {
		first, second = s.app.messages().CloseMenu, "Esc"
	} else {
		if active < 0 || active >= len(s.actions) || s.actions[active].shortcut == "" { return }
		first = s.actions[active].shortcut
	}
	font := core.Font{Size: 12}
	width := math.Max(float64(d.MeasureText(first, font)), float64(d.MeasureText(second, font)))+24
	height := 30.0
	if second != "" { height = 46 }
	bounds := radialTooltipBounds(s.layout, active, s.currentOffsets(), window, width, height)
	path := core.Path{}
	path.RoundRect(float32(bounds.Origin.X), float32(bounds.Origin.Y), float32(bounds.Size.Width), float32(bounds.Size.Height), 6)
	d.SetFillColor(palette.Raised)
	d.FillPath(&path, core.NonZero)
	d.SetStrokeColor(palette.Border)
	d.SetLineWidth(1)
	d.StrokePath(&path)
	d.SetFillColor(palette.Text)
	x, y := float64(bounds.Origin.X)+12, float64(bounds.Origin.Y)+19
	d.FillText(first, float32(x), float32(y), font)
	if second != "" { d.FillText(second, float32(x), float32(y+17), font) }
}

func (s *radialMenuState) draw(cx *core.Scope) func(*core.Drawing, core.Size) {
	return func(d *core.Drawing, size core.Size) {
		palette := ui.ColorsOf(cx).Now()
		offsets := s.offsets.Get()
		active := s.active.Get()
		pressed := core.MouseButtonHeld(cx, core.MouseButtonLeft)
		font := core.Font{Size: core.Points(s.layout.TextSize)}
		for _, index := range s.order() {
			action, sector := s.actions[index], s.layout.Sectors[index]
			polygon := translatedRadialPolygon(sector.Polygon, offsets[index])
			fill := palette.Surface
			if index == active { fill = palette.Hover }
			if index == active && pressed { fill = palette.Pressed }
			path := radialPath(polygon)
			if len(s.actions) == 1 {
				path.Ellipse(float32(s.layout.Center.X), float32(s.layout.Center.Y), float32(s.layout.InnerRadius), float32(s.layout.InnerRadius))
				d.SetFillColor(fill)
				d.FillPath(&path, core.EvenOdd)
			} else {
				d.SetFillColor(fill)
				d.FillPath(&path, core.NonZero)
			}
			d.SetStrokeColor(palette.Border)
			d.SetLineWidth(1)
			d.StrokePath(&path)

			content := sector.Content.add(offsets[index])
			color := palette.Text
			disabled := action.disabled != nil && action.disabled()
			if disabled { color = ui.Alpha(palette.Text, 0.45) }
			d.SetFillColor(color)
			d.DrawSVGIn(action.icon(), float32(content.X-9), float32(content.Y-20), 18, 18)
			label := fitRadialText(action.text, sector.TextWidth, func(text string) float64 { return float64(d.MeasureText(text, font)) })
			metrics := d.TextMetrics(label, font)
			d.FillText(label, float32(content.X-float64(metrics.Width)/2), float32(content.Y+18), font)
			d.Node(core.CanvasNode{
				ID: action.id, Bounds: radialPolygonBounds(polygon), Role: core.RoleMenuItem,
				Label: action.text, Hint: action.shortcut, TestID: "germ-menu-"+action.id,
				Selected: index == active, Disabled: disabled,
			})
		}

		center := s.layout.Center
		d.SetFillColor(palette.Raised)
		if active == radialFocusClose { d.SetFillColor(palette.Hover) }
		d.BeginPath()
		d.Ellipse(float32(center.X), float32(center.Y), float32(s.layout.CloseRadius), float32(s.layout.CloseRadius))
		d.Fill()
		d.SetStrokeColor(palette.Border)
		d.Stroke()
		d.SetFillColor(palette.Text)
		d.DrawSVGIn(lucide.X(), float32(center.X-10), float32(center.Y-10), 20, 20)
		d.Node(core.CanvasNode{
			ID: "close", Role: core.RoleButton, Label: s.app.messages().CloseMenu, Hint: "Esc",
			TestID: "germ-menu-close", Selected: active == radialFocusClose,
			Bounds: radialRect(center.X-s.layout.CloseRadius, center.Y-s.layout.CloseRadius, 2*s.layout.CloseRadius, 2*s.layout.CloseRadius),
		})
		s.drawTooltip(d, size, palette)
	}
}

func (a *App) radialOverlay(cx *core.Scope, tb *tab, origin core.Point) core.Node {
	actions := configuredMenuActions(a.menuActions(tb), a.config().MenuItems)
	layout := newRadialLayout(origin, len(actions), a.config().RadialSize)
	state := &radialMenuState{app: a, actions: actions, layout: layout, stopAnimation: func() {}}
	state.offsets = core.NewSignalFunc(cx, make([]radialPoint, len(actions)), nil)
	state.active = core.NewSignal(cx, radialFocusClose)
	canvasRef, inputRef := &core.Ref{}, &core.Ref{}
	focused := false
	cx.Cleanup(func() { state.stopAnimation() })
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	canvas := core.Canvas{
		Ref: canvasRef, TestID: "germ-menu-canvas", Style: fill, Draw: state.draw(cx),
		OnPress: func(event core.PressEvent) { state.press(event.Position) },
		OnAccessibilityAction: func(event core.CanvasActionEvent) {
			if event.Action != core.ActionActivate { return }
			if event.NodeID == "close" || event.NodeID == "germ-menu-close" { state.activate(radialFocusClose); return }
			for i, action := range state.actions {
				if event.NodeID == action.id || event.NodeID == "germ-menu-"+action.id { state.activate(i); return }
			}
		},
	}
	// An overlay is a root: core ignores its position insets, so size it explicitly.
	return core.Overlay{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Role: core.RoleMenu, Label: a.messages().Settings.Title, TestID: "germ-menu-radial",
		OnCancel: state.close, OnPressOutside: func(core.Point) { state.close() },
		Children: []core.Node{core.View{
			Ref: inputRef, TestID: "germ-menu-input", Style: fill, Focusable: func() bool { return true },
			OnLayout: func(core.Bounds) { if !focused { focused = true; inputRef.Focus() } },
			OnMouseMove: func(event core.MouseEvent) { state.hover(event.Position) },
			OnMouseLeave: func(core.MouseEvent) { state.active.Set(radialFocusOutside) },
			OnKeyDown: state.key,
			Children: []core.Node{canvas},
		}},
	}
}

func (a *App) radialMenu(tb *tab, view terminal.View) core.Node {
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	trigger := core.View{
		Style: fill, Children: []core.Node{view},
		OnContextMenu: func(event core.ContextMenuEvent) {
			a.setMenuOrigin(event.PagePosition)
			a.setMenuOpen(true)
		},
	}
	return core.View{Style: fill, Children: []core.Node{
		trigger,
		core.Show{When: a.menuIsOpen, Then: func(cx *core.Scope) core.Node {
			return a.radialOverlay(cx, tb, a.currentMenuOrigin())
		}},
	}}
}
```

`core.EvenOdd`、`core.NonZero`、`core.ActionActivate` 均为 nsgo v0.4.0 已导出的别名。中心在命中测试中最先处理，所以单项圆环不会吞掉关闭按钮；重叠时 `order()` 让悬停或键盘聚焦扇区最后绘制、最先命中。

- [ ] **Step 5: 运行圆盘绘制与输入测试**

Run: `gofmt -w internal/app/menu_radial.go internal/app/menu_radial_test.go internal/app/app.go internal/messages/messages.go && go test ./internal/app -run 'TestRadialCanvas|TestRadialOutside|TestRadialArrow|TestRadialHover|TestRadialTiny|TestContextMenuOpensAndActs'`

Expected: PASS；列表生命周期仍通过，圆盘支持中心关闭、外部点击、方向键、Tab、Enter、Space 和禁用项，浮层只在悬停或聚焦时出现。

---

### Task 6: 阻尼弹簧、逐帧约束与立即清理

**Files:**
- Modify: `internal/app/menu_radial_physics.go`
- Modify: `internal/app/menu_radial.go`
- Modify: `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: `springRadialStep`、`resolveRadialConstraints`、`radialMenuState.offsets`。
- Produces: `radialMotion`、`newRadialMotion`、`Resize(core.Size)`、`Stop()`、`Offsets() []radialPoint`。

- [ ] **Step 1: 写命中跟随、逐帧边界、动作停止和无持续重绘的失败测试**

追加到 `internal/app/menu_radial_test.go`：

```go
func startRadialOverlayForMotion(t *testing.T) (*App, *nsgotest.App) {
	t.Helper()
	a := New(Options{Config: config.Default(), Open: func(o terminal.Options) (Session, error) {
		return &fakeSession{lastOpt: o}, nil
	}})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.cx = cx
		a.rev = core.NewSignal(cx, 0)
		a.menuOpen = core.NewSignal(cx, true)
		return a.radialOverlay(cx, &tab{}, core.Point{X: 12, Y: 12})
	}, nsgotest.Size(1200, 800))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	return a, app
}

func TestRadialAnimationHitFollowsCurrentPolygon(t *testing.T) {
	a, app := startRadialOverlayForMotion(t)
	before := app.Find("id:germ-menu-new-tab").Node.Bounds
	app.Advance(50 * time.Millisecond)
	during := app.Find("id:germ-menu-new-tab").Node.Bounds
	if before == during { t.Fatal("animation did not update the accessibility/hit bounds") }
	point := core.Point{X: during.Origin.X+during.Size.Width/2, Y: during.Origin.Y+during.Size.Height/2}
	app.PressAt("id:germ-menu-canvas", point)
	app.WaitUntil(2*time.Second, func() bool {
		sessions, _ := a.snapshot()
		return len(sessions) == 1 && !a.menuIsOpen()
	})
}

func TestRadialAnimationStopsWithoutFrameLeak(t *testing.T) {
	var motion *radialMotion
	draws := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		layout := newRadialLayout(core.Point{X: 12, Y: 12}, 10, 400)
		value := core.NewSignalFunc(cx, make([]radialPoint, 10), nil)
		motion = newRadialMotion(cx, value, layout)
		motion.Resize(core.Size{Width: 1200, Height: 800})
		return core.Canvas{
			TestID: "motion-probe", Style: core.Style{Width: core.Pt(1200), Height: core.Pt(800)},
			Draw: func(d *core.Drawing, size core.Size) { value.Get(); draws++ },
		}
	})
	app.Settle()
	app.Advance(50 * time.Millisecond)
	if draws < 2 { t.Fatal("the spring produced no animation drawing") }
	app.Post(motion.Stop)
	app.Settle()
	if !motion.stopped || motion.stop != nil { t.Fatal("Stop left a pending animation callback") }
	before := draws
	app.Advance(2 * time.Second)
	app.Settle()
	if draws != before { t.Fatal("a stopped spring kept redrawing") }
}

func TestRadialMotionResizeReconstraintsEveryFrame(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 90, Y: 70}, 10, 560)
	window := core.Size{Width: 180, Height: 140}
	offsets := make([]radialPoint, 10)
	velocity := make([]radialPoint, 10)
	target := solveRadialOffsets(layout, window)
	for frame := 0; frame < 120; frame++ {
		for i := range offsets {
			offsets[i], velocity[i] = springRadialStep(offsets[i], velocity[i], target[i], 1.0/60)
		}
		offsets = resolveRadialConstraints(layout, window, offsets, 0)
		if len(offsets) != 10 { t.Fatal("constraint pass dropped an action") }
	}
	again := resolveRadialConstraints(layout, window, offsets, 0)
	for i := range offsets {
		// Iterative collision projection has sub-millipoint floating-point noise.
		if again[i].sub(offsets[i]).length() > 0.001 {
			t.Fatalf("constraint pass did not settle sector %d: %+v then %+v", i, offsets[i], again[i])
		}
	}
}
```

这些测试直接以固定右键坐标挂载应用自己的圆盘，不依赖 nsgotest 不存在的坐标右键 API，也不打开窗口。

- [ ] **Step 2: 运行动画测试并确认尚未接入帧循环**

Run: `go test ./internal/app -run 'TestRadialAnimation|TestRadialMotionResize'`

Expected: FAIL；`radialMotion` 未定义，或静态圆盘的 Bounds 不随 `Advance` 更新。

- [ ] **Step 3: 实现可停止的弹簧帧循环**

在 `internal/app/menu_radial_physics.go` 加入 `time` import 和以下类型：

```go
type radialMotion struct {
	cx       *core.Scope
	value    *core.Signal[[]radialPoint]
	layout   radialLayout
	window   core.Size
	target   []radialPoint
	current  []radialPoint
	velocity []radialPoint
	last     time.Time
	stop     func()
	stopped  bool
}

func newRadialMotion(cx *core.Scope, value *core.Signal[[]radialPoint], layout radialLayout) *radialMotion {
	m := &radialMotion{
		cx: cx, value: value, layout: layout,
		current: make([]radialPoint, len(layout.Sectors)),
		velocity: make([]radialPoint, len(layout.Sectors)),
	}
	cx.Cleanup(m.Stop)
	m.schedule()
	return m
}

func (m *radialMotion) schedule() {
	if m.stopped || m.stop != nil { return }
	m.stop = m.cx.RequestAnimationFrame(m.tick)
}

func (m *radialMotion) tick(at time.Time) {
	m.stop = nil
	if m.stopped { return }
	if m.window.Width <= 0 || m.window.Height <= 0 {
		m.schedule()
		return
	}
	if m.last.IsZero() { m.last = at }
	dt := at.Sub(m.last).Seconds()
	m.last = at
	settled := true
	for i := range m.current {
		m.current[i], m.velocity[i] = springRadialStep(m.current[i], m.velocity[i], m.target[i], dt)
		if m.current[i] != m.target[i] || m.velocity[i] != (radialPoint{}) { settled = false }
	}
	m.current = resolveRadialConstraints(m.layout, m.window, m.current, 0)
	m.value.Set(append([]radialPoint(nil), m.current...))
	if !settled { m.schedule() }
}

func (m *radialMotion) Resize(size core.Size) {
	if m.stopped || m.window == size { return }
	m.window = size
	m.target = solveRadialOffsets(m.layout, size)
	m.current = resolveRadialConstraints(m.layout, size, m.current, 0)
	m.value.Set(append([]radialPoint(nil), m.current...))
	m.last = time.Time{}
	m.schedule()
}

func (m *radialMotion) Stop() {
	if m.stopped { return }
	m.stopped = true
	if m.stop != nil { m.stop(); m.stop = nil }
}

func (m *radialMotion) Offsets() []radialPoint {
	return append([]radialPoint(nil), m.current...)
}
```

`tick` 只保留这一份帧逻辑；零尺寸时等待布局，其他每帧先积分再执行无回拉约束，静止后不再请求帧。

- [ ] **Step 4: 把动画接入 Canvas 布局与所有退出口**

在 `radialOverlay` 创建 `state` 后、创建 `canvas` 前加入：

```go
	motion := newRadialMotion(cx, state.offsets, layout)
	state.stopAnimation = motion.Stop
```

给 `core.Canvas` 增加：

```go
		OnLayout: func(bounds core.Bounds) { motion.Resize(bounds.Size) },
```

`state.press` 已先停止动画，`state.activate`、中心、外部点击、Escape 和 `cx.Cleanup(func() { state.stopAnimation() })` 都汇入同一 `stopAnimation`；视图重建只停止帧循环，不主动关闭菜单，菜单开关仍只由 App 的既有状态与输入行为控制。键盘方向、Tab、Enter、Space 的入口开头统一调用 `s.stopAnimation()`；方向与 Tab 只移动焦点，Enter/Space 继续执行原逻辑。命中始终读取 `state.offsets` 的当前帧，而不是 `motion.target`。

- [ ] **Step 5: 运行动画与全部圆盘测试**

Run: `gofmt -w internal/app/menu_radial.go internal/app/menu_radial_physics.go internal/app/menu_radial_test.go && go test ./internal/app -run 'TestRadial'`

Expected: PASS；帧推进更新显示与命中 Bounds，动作不等待动画，关闭后没有待执行帧或持续重绘。

---

### Task 7: 设置面板的大小、显示、排序与恢复默认

**Files:**
- Create: `internal/app/menu_settings.go`
- Create: `internal/app/menu_settings_test.go`
- Modify: `internal/app/settings.go:244-425`
- Modify: `internal/app/settings_controls_test.go`
- Modify: `internal/messages/messages.go`

**Interfaces:**
- Consumes: `config.DefaultMenuItems()`、`updateConfig`、`configLive`、Task 2 的动作名称。
- Produces: `App.menuSettingsItems(messages.SettingsText) []ui.SettingsItem`、`menuEditorOrder(config.Config) []string`、`toggleMenuItem(*config.Config, string, bool)`、`moveMenuItem(*config.Config, string, int)`；测试 ID `set-menu-style`、`set-radial-size`、`menu-item-<id>`、`menu-up-<id>`、`menu-down-<id>`、`menu-reset`。

**排序约束:** `menuItems` 只持久化可见项，因此隐藏项在编辑器中按默认顺序列在可见项之后，并保留复选框。隐藏项的移动按钮禁用并显示说明；显示该项后即可在可见区域内排序。这样不会产生看似生效、重启后却丢失的隐藏顺序。首项上移、末个可见项下移及边界按钮均禁用。

- [ ] **Step 1: 写大小、样式、隐藏、排序、保护与恢复默认的失败测试**

创建 `internal/app/menu_settings_test.go`：

```go
package app

import (
	"reflect"
	"testing"
	"time"

	"germ/internal/config"
)

func TestMenuSettingsStyleSizeAndPersistence(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "terminal")
	if app.Enabled("id:set-radial-size") { t.Fatal("radial size is enabled for list style") }
	choose(t, app, "set-menu-style", 1)
	if got := a.config().MenuStyle; got != config.MenuStyleRadial { t.Fatalf("style = %q", got) }
	app.WaitUntil(2*time.Second, func() bool { return app.Enabled("id:set-radial-size") })
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "437")
	app.Submit("id:set-radial-size")
	if got := a.config().RadialSize; got != 437 { t.Fatalf("manual radial size = %v, want 437", got) }
	loaded, err := config.LoadFile(path)
	if err != nil { t.Fatal(err) }
	if loaded.MenuStyle != "radial" || loaded.RadialSize != 437 { t.Fatalf("saved menu settings = %+v", loaded) }
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-size") })
	if a.config().RadialSize != 437 { t.Fatal("switching presentation erased the size") }
}

func TestMenuSettingsHideShowReorderAndRestore(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "terminal")
	choose(t, app, "set-menu-style", 1)
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "440")
	app.Submit("id:set-radial-size")

	app.Press("id:menu-item-copy")
	app.WaitUntil(2*time.Second, func() bool { return !menuIDVisible(a.config().MenuItems, "copy") })
	if !app.Exists("id:menu-item-copy") { t.Fatal("hiding copy removed its editor row") }
	if app.Enabled("id:menu-up-copy") || app.Enabled("id:menu-down-copy") { t.Fatal("hidden item has non-persistent move controls") }
	app.Press("id:menu-item-copy")
	app.WaitUntil(2*time.Second, func() bool { return menuIDVisible(a.config().MenuItems, "copy") })

	if app.Enabled("id:menu-up-new-tab") { t.Fatal("first visible item can move up") }
	app.Press("id:menu-down-new-tab")
	app.WaitUntil(2*time.Second, func() bool { return reflect.DeepEqual(a.config().MenuItems[:2], []string{"close-tab", "new-tab"}) })
	app.Press("id:menu-up-new-tab")
	app.WaitUntil(2*time.Second, func() bool { return reflect.DeepEqual(a.config().MenuItems[:2], []string{"new-tab", "close-tab"}) })
	// Re-showing copy appended it after settings; assert the actual last visible row.
	last := a.config().MenuItems[len(a.config().MenuItems)-1]
	if app.Enabled("id:menu-down-"+last) { t.Fatalf("last visible item %s can move down", last) }

	for _, id := range config.DefaultMenuItems() {
		if id != "settings" { app.Press("id:menu-item-" + id) }
	}
	app.Settle()
	if got := a.config().MenuItems; !reflect.DeepEqual(got, []string{"settings"}) { t.Fatalf("visible items = %v", got) }
	if app.Enabled("id:menu-item-settings") { t.Fatal("the last visible checkbox is not protected") }
	app.Press("id:menu-reset")
	app.Settle()
	if !reflect.DeepEqual(a.config().MenuItems, config.DefaultMenuItems()) { t.Fatalf("reset items = %v", a.config().MenuItems) }
	if a.config().MenuStyle != "radial" || a.config().RadialSize != 440 || a.config().RightClick != "menu" {
		t.Fatal("reset changed style, size or right-click behavior")
	}
	loaded, err := config.LoadFile(path)
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(loaded.MenuItems, config.DefaultMenuItems()) || loaded.RadialSize != 440 { t.Fatalf("saved reset = %+v", loaded) }
}
```

追加编辑器顺序与搜索测试；`menuIDVisible` 由本任务的产品文件提供，测试文件不得重复定义：

```go
func TestMenuEditorOrderKeepsHiddenRowsDeterministic(t *testing.T) {
	cfg := config.Default()
	cfg.MenuItems = []string{"settings", "copy"}
	got := menuEditorOrder(cfg)
	want := []string{"settings", "copy", "new-tab", "close-tab", "paste", "select-all", "clear", "zoom-in", "zoom-out", "zoom-reset"}
	if !reflect.DeepEqual(got, want) { t.Fatalf("editor order = %v, want %v", got, want) }
}

func TestMenuSettingsSearchKeywords(t *testing.T) {
	_, app, _ := settingsControlApp(t)
	app.Type("id:settings-search", "radial")
	app.Find("id:settings-terminal-menu-style")
	app.Find("id:settings-terminal-radial-size")
}
```

- [ ] **Step 2: 运行设置测试并确认控件与辅助函数不存在**

Run: `go test ./internal/app -run 'TestMenuSettings|TestMenuEditorOrder'`

Expected: FAIL；编译器报告 `menuIDVisible`、`menuEditorOrder` 未定义，实现这些纯函数后，UI 断言继续因 `set-menu-style`、`set-radial-size` 不存在而失败。

- [ ] **Step 3: 实现设置控件与纯编辑函数**

创建 `internal/app/menu_settings.go`：

```go
package app

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"germ/internal/config"
	"germ/internal/messages"
)

func menuIDVisible(items []string, id string) bool {
	for _, candidate := range items { if candidate == id { return true } }
	return false
}

// menuEditorOrder lists visible actions in configured order, then hidden defaults.
func menuEditorOrder(cfg config.Config) []string {
	out := append([]string(nil), cfg.MenuItems...)
	for _, id := range config.DefaultMenuItems() {
		if !menuIDVisible(out, id) { out = append(out, id) }
	}
	return out
}

func toggleMenuItem(cfg *config.Config, id string, visible bool) {
	if visible {
		if !menuIDVisible(cfg.MenuItems, id) { cfg.MenuItems = append(cfg.MenuItems, id) }
		return
	}
	if len(cfg.MenuItems) <= 1 { return }
	out := cfg.MenuItems[:0]
	for _, candidate := range cfg.MenuItems { if candidate != id { out = append(out, candidate) } }
	cfg.MenuItems = append([]string(nil), out...)
}

func moveMenuItem(cfg *config.Config, id string, delta int) {
	if !menuIDVisible(cfg.MenuItems, id) { return }
	index := -1
	for i, candidate := range cfg.MenuItems { if candidate == id { index = i; break } }
	next := index+delta
	if index < 0 || next < 0 || next >= len(cfg.MenuItems) { return }
	cfg.MenuItems[index], cfg.MenuItems[next] = cfg.MenuItems[next], cfg.MenuItems[index]
	cfg.MenuItems = append([]string(nil), cfg.MenuItems...)
}

func (a *App) menuSettingsItems(m messages.SettingsText) []ui.SettingsItem {
	keywords := []string{"菜单", "圆形", "圆盘", "大小", "排序", "menu", "radial", "size"}
	return []ui.SettingsItem{
		{
			ID: "menu-style", Title: m.MenuStyle, Keywords: keywords,
			Control: ui.Select[string]{
				Options: []ui.Option[string]{{Value: "list", Label: m.MenuStyleList}, {Value: "radial", Label: m.MenuStyleRadial}},
				Value: func() string { return a.configLive().MenuStyle },
				OnChange: func(value string) { a.updateConfig(func(c *config.Config) { c.MenuStyle = value }) },
				Label: m.MenuStyle, TestID: "set-menu-style",
			},
		},
		{
			ID: "radial-size", Title: m.RadialSize, Description: m.RadialSizeNote, Keywords: keywords,
			Control: ui.NumberInput{
				Value: func() float64 { return a.configLive().RadialSize },
				OnChange: func(value float64) { a.updateConfig(func(c *config.Config) { c.RadialSize = value }) },
				Min: config.RadialSizeMin, Max: config.RadialSizeMax, Step: 20, NoSnap: true,
				Disabled: func() bool { return a.configLive().MenuStyle != config.MenuStyleRadial },
				Label: m.RadialSize, TestID: "set-radial-size",
			},
		},
		{
			ID: "menu-content", Title: m.MenuContent, Description: m.MenuContentNote,
			Keywords: keywords, Stacked: true, Control: a.menuSettingsEditor(m),
		},
		{
			ID: "menu-reset", Title: m.MenuRestoreDefaults, Keywords: keywords,
			Control: ui.Button{Text: m.MenuRestoreDefaults, TestID: "menu-reset", OnPress: func() {
				a.updateConfig(func(c *config.Config) { c.MenuItems = config.DefaultMenuItems() })
			}},
		},
	}
}

func (a *App) menuSettingsEditor(m messages.SettingsText) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		cfg := a.configLive()
		actions := a.menuActions(nil)
		byID := make(map[string]menuAction, len(actions))
		for _, action := range actions { byID[action.id] = action }
		rows := make([]core.Node, 0, 10)
		visibleIndex := 0
		for _, id := range menuEditorOrder(cfg) {
			id := id
			action := byID[id]
			visible := menuIDVisible(cfg.MenuItems, id)
			index := visibleIndex
			if visible { visibleIndex++ }
			rows = append(rows, core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.Checkbox{
						Checked: func() bool { return menuIDVisible(a.configLive().MenuItems, id) },
						Disabled: func() bool {
							current := a.configLive().MenuItems
							return menuIDVisible(current, id) && len(current) == 1
						},
						OnChange: func(checked bool) { a.updateConfig(func(c *config.Config) { toggleMenuItem(c, id, checked) }) },
						Text: action.text, Label: action.text, TestID: "menu-item-"+id,
						Style: core.Style{FlexGrow: 1},
					},
					ui.Button{
						Icon: lucide.ChevronUp, Label: m.MoveUp+" "+action.text, TestID: "menu-up-"+id,
						Disabled: func() bool { return !visible || index == 0 },
						OnPress: func() { a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, -1) }) },
					},
					ui.Button{
						Icon: lucide.ChevronDown, Label: m.MoveDown+" "+action.text, TestID: "menu-down-"+id,
						Disabled: func() bool { return !visible || index == len(cfg.MenuItems)-1 },
						OnPress: func() { a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, 1) }) },
					},
				},
			})
		}
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: rows}
	})
}
```

`index` 和 `visible` 是该次 Dynamic 构建的值，配置变化会重建行；Checkbox 的 `Checked`/`Disabled` 仍通过 `configLive` 跟随当前值。

在 `messages.SettingsText` 增加字段：

```go
	MenuStyle           string
	MenuStyleList       string
	MenuStyleRadial     string
	RadialSize          string
	RadialSizeNote      string
	MenuContent         string
	MenuContentNote     string
	MenuRestoreDefaults string
	MoveUp              string
	MoveDown            string
```

英文表加入：

```go
			MenuStyle: "Menu style", MenuStyleList: "List", MenuStyleRadial: "Radial",
			RadialSize: "Radial diameter", RadialSizeNote: "Outer diameter in points, 280–560; typed values are not snapped.",
			MenuContent: "Menu content", MenuContentNote: "Hidden items keep their default positions; show an item to reorder it.",
			MenuRestoreDefaults: "Restore default actions", MoveUp: "Move up", MoveDown: "Move down",
```

中文表加入：

```go
			MenuStyle: "菜单样式", MenuStyleList: "列表", MenuStyleRadial: "圆形",
			RadialSize: "圆盘大小", RadialSizeNote: "外径，280–560 点；手工输入不吸附步长。",
			MenuContent: "菜单内容", MenuContentNote: "隐藏项保留默认位置；显示该项后可调整顺序。",
			MenuRestoreDefaults: "恢复默认操作", MoveUp: "上移", MoveDown: "下移",
```

- [ ] **Step 4: 把三行设置和恢复按钮插入右键行为之后**

在 `settingsCategories` 中把 `return []ui.SettingsCategory{` 改为 `categories := []ui.SettingsCategory{`，保持现有字面量不变；在字面量结束后、`settingsCategories` 函数末尾加入：

```go
	viewItems := categories[3].Groups[1].Items
	items := append([]ui.SettingsItem(nil), viewItems[:1]...)
	items = append(items, a.menuSettingsItems(m)...)
	categories[3].Groups[1].Items = append(items, viewItems[1:]...)
	return categories
```

在 `TestEverySettingsControl` 的终端段、右键选择之后加入：

```go
	choose(t, app, "set-right-click", 0) // menu
	choose(t, app, "set-menu-style", 1) // radial
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "437")
	app.Submit("id:set-radial-size")
```

在保存文件 `checks` 切片加入：

```go
		{"right click", loaded.RightClick, "menu"},
		{"menu style", loaded.MenuStyle, "radial"},
		{"radial size", loaded.RadialSize, 437.0},
```

删除该测试原先重复的 `{"right click", loaded.RightClick, "paste"}` 条目，避免一个检查点同时期待两个值；测试前面的 `paste` 操作仍用于验证旧行为，随后切回 `menu`。

- [ ] **Step 5: 运行设置、字体和主题回归**

Run: `gofmt -w internal/app/menu_settings.go internal/app/menu_settings_test.go internal/app/settings.go internal/app/settings_controls_test.go internal/messages/messages.go && go test ./internal/app -run 'TestMenuSettings|TestMenuEditorOrder|TestEverySettingsControl|TestSettings|TestUpdateConfig|TestFont'`

Expected: PASS；大小手工值 437 保留，列表样式禁用大小，隐藏项仍在，最后可见项受保护，恢复默认不改样式和大小，所有修改立即写文件。

---

### Task 8: 外部配置 patch 与两种样式的真实终端生命周期

**Files:**
- Create: `internal/app/remote_test.go`
- Replace: `internal/app/ui_test.go:34-87`

**Interfaces:**
- Consumes: 既有 `ApplyConfigPatch`、`ConfigJSON`、`config.Save`、`App.setTitle`、`App.setExited`、`App.notify`。
- Produces: 列表与圆盘共用的 `testContextMenuLifecycle(t, style)`；不增加任何 MCP 方法或协议字段。

- [ ] **Step 1: 写 patch 回读、规范化与文件持久化测试**

创建 `internal/app/remote_test.go`：

```go
package app

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"germ/internal/config"
)

func TestApplyConfigPatchSupportsRadialMenu(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a := New(Options{Config: config.Default(), ConfigPath: path})
	data, err := a.ApplyConfigPatch([]byte(`{"menuStyle":"radial","menuItems":["settings","copy","copy","unknown"],"radialSize":437}`))
	if err != nil { t.Fatal(err) }
	var got config.Config
	if err := json.Unmarshal(data, &got); err != nil { t.Fatal(err) }
	if got.MenuStyle != "radial" || got.RadialSize != 437 || !reflect.DeepEqual(got.MenuItems, []string{"settings", "copy"}) {
		t.Fatalf("patch response = %+v", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(loaded, got) { t.Fatalf("file = %+v, response = %+v", loaded, got) }
	if got.Version != 1 { t.Fatalf("config version = %d", got.Version) }
}

func TestApplyConfigPatchNormalizesRadialMenu(t *testing.T) {
	a := New(Options{Config: config.Default()})
	data, err := a.ApplyConfigPatch([]byte(`{"menuStyle":"unknown","menuItems":[],"radialSize":999}`))
	if err != nil { t.Fatal(err) }
	var got config.Config
	if err := json.Unmarshal(data, &got); err != nil { t.Fatal(err) }
	if got.MenuStyle != "list" || got.RadialSize != 560 || !reflect.DeepEqual(got.MenuItems, config.DefaultMenuItems()) {
		t.Fatalf("normalized patch = %+v", got)
	}
}
```

- [ ] **Step 2: 运行外部控制兼容性的正向回归测试**

Run: `go test ./internal/app -run 'TestApplyConfigPatch'`

Expected: PASS。Task 1 的字段与 `Normalize` 已让既有通用合并逻辑支持这些 patch，因此本步骤无需修改 `remote.go`，也不伪造失败预期；测试不需要启动 MCP 进程或打开窗口。

- [ ] **Step 3: 把原列表生命周期测试扩成两种样式的同一组断言**

用下面代码替换 `internal/app/ui_test.go` 原 `TestContextMenuOpensAndActs`，保留 `uiShell`：

```go
func testContextMenuLifecycle(t *testing.T, style string) {
	t.Helper()
	if err := terminal.Load(); err != nil { t.Skipf("the emulator does not load here: %v", err) }
	cfg := config.Default()
	cfg.MenuStyle = style
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	for _, id := range config.DefaultMenuItems() {
		app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-" + id) })
	}
	if style == config.MenuStyleRadial {
		app.Find("id:germ-menu-close")
	} else if app.Exists("id:germ-menu-canvas") {
		t.Fatal("list style gained a radial canvas")
	}

	app.Post(func() {
		a.mu.Lock()
		tb := a.tabs[a.active]
		a.mu.Unlock()
		a.setTitle(tb, "menu lifecycle probe")
		a.setExited(tb)
		a.notify() // output-style redraw without closing the menu
	})
	app.Settle()
	app.Find("id:germ-menu-new-tab")
	if !a.menuIsOpen() { t.Fatal("terminal title/output/exit refresh closed the menu") }

	app.Key("Escape")
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-new-tab") })
	app.Press("id:germ-menu-new-tab")
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:tab-1") })
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	if a.menuIsOpen() { t.Fatal("choosing new tab left the menu open") }
}

func TestContextMenuOpensAndActs(t *testing.T) {
	for _, style := range []string{config.MenuStyleList, config.MenuStyleRadial} {
		t.Run(style, func(t *testing.T) { testContextMenuLifecycle(t, style) })
	}
}
```

- [ ] **Step 4: 运行生命周期、MCP 与全量回归**

Run: `gofmt -w internal/app/ui_test.go internal/app/remote_test.go && go test ./internal/app -run 'TestContextMenuOpensAndActs|TestApplyConfigPatch' && go test ./internal/mcp && go test ./...`

Expected: PASS；列表和圆盘都覆盖右键打开、标题/输出/退出刷新、Escape、重复打开和动作关闭，MCP 工具集合不变。

---

### Task 9: 文档、格式、构建与最终自检

**Files:**
- Modify: `README.md`
- Modify: `AGENTS.md`
- Verify: 所有本计划触及的 Go 文件

**Interfaces:**
- Consumes: 前八项任务的实际行为与测试结果。
- Produces: 用户可读的配置说明和可复现的 headless 验证说明；不改变产品行为。

- [ ] **Step 1: 更新 README 的菜单、设置、MCP 示例与字段表**

把 `README.md` 第 122–124 行的右键说明扩为：

```markdown
**右键**默认是 Germ 自己的菜单；`rightClick` 改成 `paste` / `copy` / `copy-or-paste` / `ignore` 则换成一个动作。
`menuStyle` 可选 `list`（默认）或 `radial`。圆形菜单以此次右键点为固定圆心，十项默认等角排列，
图标和名称位于一体式扇区内，中心 X、外部点击或 Escape 关闭；方向键循环操作，Tab 包含中心按钮。
`menuItems` 按给定顺序列出要显示的内置 ID，未知和重复项会剔除，空结果恢复默认；隐藏项不会自动补回。
`radialSize` 是圆盘外径，默认 400 点，范围 280–560；它只影响圆形样式。靠近边缘时扇区只平移、不缩放，
通过确定性碰撞约束和短暂弹簧挤入窗口，四边尽量保留 8 点边距；极端小窗口允许重叠，焦点项置顶，不降级为列表。
```

在设置面板段加入：

```markdown
「终端 → 右键」后可选择菜单样式、调整圆盘大小、显示或隐藏十个内置操作、上移/下移可见项并恢复默认操作。
隐藏项仍留在编辑器中；显示后可排序。恢复默认只还原操作及顺序，不改变菜单样式、圆盘大小或右键行为。
所有修改立即保存并生效。
```

在 MCP `settings_set` 示例后加入：

```json
{ "patch": { "menuStyle": "radial", "radialSize": 440, "menuItems": ["copy", "paste", "new-tab", "settings"] } }
```

在完整配置 JSON 的 `"rightClick": "menu"` 后加入：

```json
  "menuStyle": "radial",
  "menuItems": ["new-tab", "close-tab", "copy", "paste", "select-all", "clear", "zoom-in", "zoom-out", "zoom-reset", "settings"],
  "radialSize": 400,
```

在字段表的 `rightClick` 后加入：

```markdown
| `menuStyle` | `list` `radial` | 仅 `rightClick=menu` 时有效，默认 `list` |
| `menuItems` | 内置操作 ID 数组 | 显示与顺序；未知/重复剔除，空结果恢复默认 |
| `radialSize` | 280–560 点 | 圆盘外径，默认 400；0 恢复默认，范围内手工值不吸附 |
```

- [ ] **Step 2: 更新 AGENTS 的结构、五处设置规则与 headless 测试**

在 `AGENTS.md` 代码结构的 `internal/app` 一行后加入：

```text
internal/app/menu*.go       共享动作注册表、列表/圆形菜单、几何物理、设置编辑器
```

在测试表「菜单端到端」一行后补充：

```text
| 圆形菜单 | `go test ./internal/app -run 'TestRadial|TestContextMenuOpensAndActs'` | 几何、四边四角、极端窗口、动画、键盘/鼠标、真实终端生命周期，全部无窗口 |
| 菜单设置与外部控制 | `go test ./internal/app -run 'TestMenuSettings|TestApplyConfigPatch'` | 大小、隐藏、排序、恢复默认、patch 回读与持久化 |
```

在「新增一个设置要同时改五处」一段后补充说明：菜单相关新字段还必须覆盖 `README` 完整 JSON 示例、`menu_settings_test.go` 和 `remote_test.go`；菜单 ID 必须同时存在于 `config` 默认表和 `menuAction` 注册表。

- [ ] **Step 3: 格式化并运行全量测试、vet 与 cgo 检查**

Run:

```sh
gofmt -w internal/app internal/config internal/messages main.go
go test ./...
go vet ./...
test -z "$(gofmt -l internal/app internal/config internal/messages main.go)"
go list -deps . | awk '/cgo/{print; bad=1} END{exit bad}'
```

Expected: 所有命令退出码为 0；格式检查无输出，cgo 检查无输出。不得为了通过检查开启 cgo 或添加绕过。

- [ ] **Step 4: 使用项目构建脚本并执行真实 shell 自检**

Run:

```sh
cmd //c build.cmd
./germ.exe -selfcheck
```

Expected: `build.cmd` 注入 Germ 应用标识并把 `ghostty-vt.dll` 放到 exe 旁；自检退出码为 0。自检启动真实 shell 但不打开 GUI。若受限环境导致某个 bash 失败，先按 AGENTS 的环境坑区分环境问题，不能改 ConPTY 或机器设置来掩盖。

- [ ] **Step 5: 最终行为核对**

逐项确认测试已经覆盖并实际通过：

1. 默认配置不变，未知样式、未知/重复/空菜单项和尺寸边界自愈。
2. 十个注册表动作完整，图标、快捷键、禁用规则和执行目标保留。
3. 列表严格按配置排序，只在相邻不同分组间加分隔线，`radialSize` 不影响列表。
4. 圆形第一项朝上、顺时针等角、径向尺寸相同、中心至少 44×44 点。
5. 280、400、437、560 外径正确，文字保持 13 点，最小尺寸标签不越界。
6. 四边四角求解确定，圆心不动、形状不变，正常场景保留 8 点边距且不重叠。
7. 极端小窗口不切列表，允许重叠，焦点项置顶，全部操作仍可键盘访问。
8. 动画每帧重约束，命中跟随当前位置，动作/关闭立即停止且无遗留帧。
9. 两种样式真实终端 headless 生命周期通过。
10. 中心、外部、方向键、Tab、Enter、Space、禁用项和快捷键浮层通过。
11. 设置大小、样式禁用、隐藏/显示、排序、边界、最后项保护、恢复默认和立即保存通过。
12. 三个新字段的外部 patch、回读和持久化通过，配置版本仍为 1。
13. 设置、字体、主题切换、MCP、全量测试、vet、构建与自检通过。

只有用户再次明确要求时才打开真实窗口截图；本任务的完成不依赖像素截图。
