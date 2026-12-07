# Germ Context Menu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用统一、分组、带图标的右键菜单替换现有基础菜单，并保证终端刷新不会把它关闭。

**Architecture:** `internal/app/options.go` 使用 nsgo 的 styled `ui.ContextMenu`，保留终端动作和测试 ID。`App.Root` 持有菜单的 `core.Signal[bool]`，菜单通过受控 `Open` / `OnOpenChange` 读写它；标签生命周期只负责在真实切换时复位，标题与输出刷新不复位。

**Tech Stack:** Go、nsgo v0.4.0 `ui` / `core` / `base/terminal`、Lucide 图标、nsgotest headless 引擎。

## Global Constraints

- `CGO_ENABLED=0`，不新增依赖，不引入 `import "C"`。
- 所有自动化验证必须 headless；不打开 GUI、不截图、不修改机器设置。
- 保留全部 10 个操作、快捷键、禁用规则、测试 ID 和 MCP 行为。
- 四组顺序固定：标签页、编辑、显示、设置；3 条分隔线；关闭标签页不使用危险红色。
- 图标依次为 `Plus`、`X`、`Copy`、`ClipboardPaste`、`LassoSelect`、`Eraser`、`ZoomIn`、`ZoomOut`、`RotateCcw`、`Settings`。
- 注释与标识符英文，README 与 docs 中文。
- 当前目录没有 Git 仓库，不初始化、不提交，计划中的每个任务以测试结果作为检查点。
- Go 命令前统一执行：

```sh
export PATH="/c/Program Files/Go/bin:$PATH"
export GOMODCACHE="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\.gomodcache"
export GOCACHE="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\.gocache"
export GOSUMDB=off CGO_ENABLED=0
export NSGO_GHOSTTY_VT="C:\\Users\\mzh\\Documents\\kimi\\Workspaces\\germ\\ghostty-vt.dll"
```

---

### Task 1: 菜单视觉与结构

**Files:**
- Modify: `internal/app/options_test.go:3-12,116-180`
- Modify: `internal/app/options.go:3-9,89-157`

**Interfaces:**
- Consumes: 现有 `func (a *App) menu(tb *tab, view terminal.View) core.Node`、`terminal.Ref` 和 `messages.Messages`。
- Produces: 返回 `ui.ContextMenu`；子节点为 10 个 `ui.MenuItem` 与 3 个 `ui.MenuSeparator`，顺序和测试 ID 不变。

- [ ] **Step 1: 把结构测试改成期望 styled 菜单**

将 `options_test.go` 的 nsgo 导入改为：

```go
import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"germ/internal/config"
	"germ/internal/shell"
)
```

把 `TestMenuHasTheTerminalsActions` 和 `TestMenuCopyNeedsASelection` 完整替换为：

```go
// TestMenuHasTheTerminalsActions checks the styled secondary-click menu:
// its groups, icons, the session's actions and the settings panel's way in.
func TestMenuHasTheTerminalsActions(t *testing.T) {
	a := New(Options{Config: config.Default(), Shell: shell.Shell{Name: "Bash"}})
	node := a.menu(&tab{ref: &terminal.Ref{}}, terminal.View{})
	cm, ok := node.(ui.ContextMenu)
	if !ok {
		t.Fatalf("the menu is %T", node)
	}
	trigger, ok := cm.Trigger.(core.View)
	if !ok || len(trigger.Children) != 1 {
		t.Fatalf("the trigger is %T", cm.Trigger)
	}
	if _, ok := trigger.Children[0].(terminal.View); !ok {
		t.Errorf("the trigger holds %T, want the terminal's view", trigger.Children[0])
	}

	var ids []string
	separators := 0
	for _, child := range cm.Children {
		switch c := child.(type) {
		case ui.MenuItem:
			if c.Icon == nil {
				t.Errorf("%s has no icon", c.TestID)
			}
			ids = append(ids, c.TestID)
		case ui.MenuSeparator:
			separators++
		}
	}
	want := []string{
		"germ-menu-new-tab", "germ-menu-close-tab",
		"germ-menu-copy", "germ-menu-paste", "germ-menu-select-all", "germ-menu-clear",
		"germ-menu-zoom-in", "germ-menu-zoom-out", "germ-menu-zoom-reset",
		"germ-menu-settings",
	}
	if len(ids) != len(want) {
		t.Fatalf("the menu has %v", ids)
	}
	for i, id := range want {
		if ids[i] != id {
			t.Fatalf("item %d is %q, want %q (menu: %v)", i, ids[i], id, ids)
		}
	}
	if separators != 3 {
		t.Errorf("the menu has %d separators, want 3", separators)
	}
}

// TestMenuCopyNeedsASelection checks that copy is disabled with nothing
// selected, as a terminal's is.
func TestMenuCopyNeedsASelection(t *testing.T) {
	a := New(Options{Config: config.Default(), Shell: shell.Shell{Name: "Bash"}})
	cm := a.menu(&tab{ref: &terminal.Ref{}}, terminal.View{}).(ui.ContextMenu)
	for _, child := range cm.Children {
		item, ok := child.(ui.MenuItem)
		if !ok || item.TestID != "germ-menu-copy" {
			continue
		}
		if item.Disabled == nil {
			t.Fatal("copy is always enabled")
		}
		if !item.Disabled() {
			t.Error("copy is enabled with nothing selected")
		}
		return
	}
	t.Fatal("the menu has no copy item")
}
```

- [ ] **Step 2: 运行结构测试并确认按预期失败**

Run:

```sh
go test ./internal/app -run 'TestMenuHasTheTerminalsActions|TestMenuCopyNeedsASelection' -count=1
```

Expected: FAIL；`TestMenuHasTheTerminalsActions` 报告菜单仍是 `base.ContextMenu`。

- [ ] **Step 3: 用 styled UI 组件实现菜单**

`options.go` 保留 `base` 导入用于 `base.Reason`，新增：

```go
"github.com/nsgo-dev/nsgo/icons/lucide"
"github.com/nsgo-dev/nsgo/ui"
```

将 `menu` 函数完整替换为：

```go
// menu is Germ's styled secondary-click menu: the session's actions and
// the view's in one place. App owns its open state across terminal redraws.
func (a *App) menu(tb *tab, view terminal.View) core.Node {
	m := a.messages()
	ref := tb.ref
	item := func(id, text, shortcut string, icon func() *core.SVG, run func(), disabled func() bool) core.Node {
		return ui.MenuItem{
			Text:     text,
			Icon:     icon,
			Shortcut: shortcut,
			OnSelect: run,
			Disabled: disabled,
			TestID:   "germ-menu-" + id,
		}
	}
	perform := func(action terminal.Action, amount core.Points) func() {
		return func() {
			if ref != nil {
				ref.Perform(action, amount)
			}
		}
	}
	selected := func() bool { return ref != nil && !ref.Selected() }
	hasRef := func() bool { return ref != nil }

	// The trigger fills the box the view is laid out in, as NSGo's own
	// terminal does: the menu is an overlay over it.
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	return ui.ContextMenu{
		Open: a.menuIsOpen,
		OnOpenChange: func(open bool, _ base.Reason) {
			a.setMenuOpen(open)
		},
		Style:   fill,
		Trigger: core.View{Style: fill, Children: []core.Node{view}},
		Children: []core.Node{
			item("new-tab", m.NewTab, "ctrl+shift+t", lucide.Plus, a.Open, nil),
			item("close-tab", m.CloseTab, "ctrl+shift+w", lucide.X, a.CloseActive, nil),
			ui.MenuSeparator{},
			item("copy", m.Copy, "ctrl+shift+c", lucide.Copy, func() {
				if ref != nil {
					ref.Copy()
				}
			}, selected),
			item("paste", m.Paste, "ctrl+shift+v", lucide.ClipboardPaste, func() {
				if ref != nil {
					ref.Paste()
				}
			}, func() bool { return !hasRef() }),
			item("select-all", m.SelectAll, "", lucide.LassoSelect, func() {
				if ref != nil {
					ref.SelectAll()
				}
			}, func() bool { return !hasRef() }),
			item("clear", m.ClearScreen, "", lucide.Eraser, perform(terminal.ClearScreen, 0), nil),
			ui.MenuSeparator{},
			item("zoom-in", m.ZoomIn, "ctrl+=", lucide.ZoomIn, perform(terminal.IncreaseFontSize, 1), nil),
			item("zoom-out", m.ZoomOut, "ctrl+-", lucide.ZoomOut, perform(terminal.DecreaseFontSize, 1), nil),
			item("zoom-reset", m.ResetZoom, "ctrl+0", lucide.RotateCcw, perform(terminal.ResetFontSize, 0), nil),
			ui.MenuSeparator{},
			item("settings", m.Settings.Title, "ctrl+,", lucide.Settings, a.OpenSettings, nil),
		},
	}
}
```

此步暂时引用 Task 2 才加入的 `menuIsOpen` / `setMenuOpen`，因此先不编译；结构测试与生命周期实现一起通过，避免为了中间状态增加临时状态 API。

- [ ] **Step 4: 在 Task 2 完成后复跑结构测试**

Run:

```sh
go test ./internal/app -run 'TestMenuHasTheTerminalsActions|TestMenuCopyNeedsASelection' -count=1
```

Expected: PASS，10 项顺序不变、每项有图标、3 条分隔线、无选区时复制禁用。

---

### Task 2: 菜单状态与生命周期回归

**Files:**
- Modify: `internal/app/ui_test.go:34-62`
- Modify: `internal/app/app.go:76-86,115-123,300-401`

**Interfaces:**
- Consumes: Task 1 的 `ui.ContextMenu{Open: a.menuIsOpen, OnOpenChange: ...}`。
- Produces: `func (a *App) menuIsOpen() bool` 与 `func (a *App) setMenuOpen(open bool)`；`Root` 初始化 `menuOpen *core.Signal[bool]`。

- [ ] **Step 1: 扩展真实终端菜单测试，先引用尚不存在的 API**

将 `TestContextMenuOpensAndActs` 完整替换为：

```go
// TestContextMenuOpensAndActs checks the secondary click without a window:
// terminal redraws keep the menu open, Escape closes it, it can reopen, and
// choosing an item runs it and closes the menu.
func TestContextMenuOpensAndActs(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	cfg := config.Default()
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })

	app.RightClick("id:terminal")
	for _, id := range []string{
		"germ-menu-new-tab", "germ-menu-close-tab", "germ-menu-copy", "germ-menu-paste",
		"germ-menu-select-all", "germ-menu-clear",
		"germ-menu-zoom-in", "germ-menu-zoom-out", "germ-menu-zoom-reset", "germ-menu-settings",
	} {
		app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:" + id) })
	}

	// A title update redraws the terminal, but must not remount a closed menu.
	app.Post(func() {
		a.mu.Lock()
		tb := a.tabs[a.active]
		a.mu.Unlock()
		a.setTitle(tb, "menu lifecycle probe")
	})
	app.Settle()
	app.Find("id:germ-menu-new-tab")
	open := false
	app.Post(func() { open = a.menuIsOpen() })
	if !open {
		t.Fatal("a terminal title update closed the menu")
	}

	app.Key("Escape")
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-new-tab") })

	// Choosing the menu's new tab opens a second session and closes it.
	app.Press("id:germ-menu-new-tab")
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:tab-1") })
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	app.Post(func() { open = a.menuIsOpen() })
	if open {
		t.Fatal("choosing new tab left the menu open")
	}
}
```

- [ ] **Step 2: 运行生命周期测试并确认编译失败**

Run:

```sh
go test ./internal/app -run TestContextMenuOpensAndActs -count=1
```

Expected: FAIL，编译器报告 `a.menuIsOpen undefined`。

- [ ] **Step 3: 添加应用持有的菜单信号**

在 `App` 的 `rev *core.Signal[int]` 后增加：

```go
	// menuOpen survives terminal redraws, whose body rebuilds the menu node.
	menuOpen *core.Signal[bool]
```

在 `Root` 的 `a.rev = core.NewSignal(cx, 0)` 后增加：

```go
	a.menuOpen = core.NewSignal(cx, false)
```

在 `Root` 后增加两个方法：

```go
// menuIsOpen reports the context menu's state; before Root there is no menu.
func (a *App) menuIsOpen() bool {
	return a.menuOpen != nil && a.menuOpen.Get()
}

// setMenuOpen changes the context menu on the root's UI scope.
func (a *App) setMenuOpen(open bool) {
	if a.menuOpen != nil {
		a.menuOpen.Set(open)
	}
}
```

- [ ] **Step 4: 在真实标签生命周期边界关闭菜单**

`open` 在成功 append 并设置 active 后、解锁前保持现有互斥逻辑，解锁后立即、return 前加入：

```go
	a.setMenuOpen(false)
	return nil
```

`CloseActive` 在现有 `a.mu.Unlock()` 后、`tb.term.Close()` 前加入：

```go
	a.setMenuOpen(false)
```

`Activate` 在现有 `a.mu.Unlock()` 后、`a.notify()` 前加入：

```go
	a.setMenuOpen(false)
```

`Cycle` 同样在有效切换后的 `a.mu.Unlock()` 与 `a.notify()` 之间加入：

```go
	a.setMenuOpen(false)
```

`Close` 在成功设置 `closed`、清空 tabs 并解锁后，关闭会话前加入：

```go
	a.setMenuOpen(false)
```

标题与退出通知的 `setTitle`、`setExited`、`notify` 不调用 `setMenuOpen`，这是刷新不关闭菜单的关键。

- [ ] **Step 5: 格式化并运行菜单与结构测试**

Run:

```sh
gofmt -w internal/app/app.go internal/app/options.go internal/app/options_test.go internal/app/ui_test.go
go test ./internal/app -run 'TestMenu|TestContextMenuOpensAndActs' -count=1
```

Expected: PASS；测试不创建窗口，真实 `cmd.exe` 在 headless 引擎中运行。

- [ ] **Step 6: 运行设置与主题回归**

Run:

```sh
go test ./internal/app -run 'TestSettings|TestEverySettingsControl|TestThemeSwitch|TestTitleChangeKeeps' -count=1
```

Expected: PASS，无主题切换崩溃、设置弹层或既有控件回归。

---

### Task 3: 文档与完整交付验证

**Files:**
- Modify: `README.md:122-136,288-300`
- Modify: `AGENTS.md:58,78`
- Verify: `internal/app/app.go`
- Verify: `internal/app/options.go`
- Verify: `internal/app/options_test.go`
- Verify: `internal/app/ui_test.go`

**Interfaces:**
- Consumes: Task 1 的 styled 菜单和 Task 2 的受控状态。
- Produces: 与实现一致的用户/代理文档、完整测试通过的可执行文件。

- [ ] **Step 1: 更新菜单与测试说明**

README 右键段落在 `rightClick` 说明后补充：

```markdown
菜单按「标签页 / 编辑 / 显示 / 设置」分组，每项带图标，圆角、悬浮、禁用和配色跟随当前浅色或深色主题。
菜单打开状态独立于终端重绘：标题或输出刷新不会把它关掉；Escape、点击外部、选择动作或切换标签页会正常关闭。
```

README 测试表把菜单行名称改为「右键菜单打开、刷新、关闭与动作」，正文改为：

```markdown
右键那一条用 nsgotest 在**无窗口**的引擎里跑：起一个真实会话，`RightClick("id:terminal")`，
逐个断言 10 个 `germ-menu-*` 项都在；模拟标题刷新后菜单仍在，Escape 能关闭并能再次右键打开；
最后按「新建标签页」，断言 `tab-1` 出现且菜单关闭——不弹窗、不抢焦点，CI 里可以跑。
（需要 `ghostty-vt.dll`：打包目录里有，或走默认的缓存解压。）
```

AGENTS 的菜单端到端行同步为：右键 → 10 项 → 标题刷新仍在 → Escape → 再次打开 → 新建标签页 → `tab-1` 且菜单关闭；`options.go` 行补充「styled 菜单与受控打开状态」。

- [ ] **Step 2: 全量格式、测试、静态检查与无 CGO 验证**

Run:

```sh
gofmt -w internal/app internal/messages main.go
go test ./... -count=1
go vet ./...
test -z "$(gofmt -l internal/app internal/messages main.go)"
go list -deps . | awk '/cgo/{print; bad=1} END{exit bad}'
```

Expected: 每条退出码均为 0；测试无 FAIL；格式检查无输出；CGO 检查无输出。

- [ ] **Step 3: 构建并运行真实进程自检**

Run:

```sh
cmd //c build.cmd
./germ.exe -lib
./germ.exe -selfcheck
```

Expected: 构建输出 `built germ.exe`；`-lib` 指向可加载 DLL；`-selfcheck` 退出码 0。相邻 DLL 若因沙箱 ACL 无法覆盖但现有 DLL 可加载，记录警告，不修改权限。

- [ ] **Step 4: 最终自查并交付**

核对：10 项与快捷键未变、复制禁用规则未变、没有新依赖、没有 CGO、没有打开窗口或截图。回复说明视觉分组与图标、刷新不消失修复、测试与构建结果，链接 `germ.exe`；明确真实窗口像素外观尚未人工验收。
