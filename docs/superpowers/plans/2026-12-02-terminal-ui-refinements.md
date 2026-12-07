# Germ 终端 UI 与鼠标交互改进实施计划

> **执行方式：** 在当前会话使用 `superpowers:executing-plans` 按任务执行；禁止使用子代理。每个任务先写失败测试，再实现，再运行指定检查点。步骤使用 checkbox 跟踪。

**目标：** 完成圆盘无 tooltip、空间不足隐藏文字、ANSI 16 色覆盖、标题栏内标签与独立关闭、复制粘贴回归修复、默认选中自动复制和默认中键粘贴，并保证所有新行为可配置、可远程修改、可无窗口测试。

**架构：** Germ 继续拥有配置、设置、标签和菜单；NSGo 只在项目内 `vendor/` 副本增加 `View.CopyOnSelect` 与 `View.MiddleClickAction`，在真实选区和 mouse reporting 状态可见的位置处理鼠标。配置与 MCP patch 统一经过 `updateConfig`，标签按钮、快捷键和远程关闭统一经过按索引关闭函数。

**技术栈：** Go 1.27.3、现有 NSGo 伪版本 `v0.4.1-0.20261129123930-40d2b3f67a0f`、`nsgotest`、标准库；不升级依赖，不增加第三方模块。

## 全局约束

- 所有构建与测试保持 `CGO_ENABLED=0`；不得引入 cgo、`import "C"`、`go:linkname` 或 Windows 私有标题栏实现。
- 不修改 `.gomodcache`，不升级 NSGo；用 `go mod vendor` 生成项目内依赖副本，仅补丁终端相关文件。
- `vendor/` 不自动包含依赖测试，因此新增一个自包含的 `germ_behavior_test.go`，自带连接与鼠标辅助函数，不依赖上游其他 `_test.go`。
- 不维护独立上游分叉；后续重新生成 `vendor/` 时必须重新应用本计划列出的最小补丁和测试。
- 注释与标识符英文，界面文案中英文同时增加，README/docs 中文。
- 所有自动验证 headless；不主动打开 Germ 窗口，不截图，不运行 `tools/winshot`。
- 工作区不是 Git 仓库：不初始化、不提交，以测试通过作为任务检查点。
- 不修改执行策略、系统 PATH、注册表、ACL 或用户目录权限。
- 像素外观和真实窗口拖动只能标为未人工验证，除非用户之后明确要求截图。

## 文件地图

- `vendor/github.com/nsgo-dev/nsgo/base/terminal/view.go`：新视图选项与选区完成后的自动复制。
- `vendor/github.com/nsgo-dev/nsgo/base/terminal/mouse.go`：中键粘贴和 mouse reporting 优先级。
- `vendor/github.com/nsgo-dev/nsgo/base/terminal/germ_behavior_test.go`：自包含的引擎行为回归测试。
- `internal/config/config.go`、`internal/config/config_test.go`：新字段、默认值、16 色校验和持久化。
- `internal/app/menu_radial.go`、`menu_radial_geometry.go`、`menu_radial_test.go`：tooltip 移除和文字完整显示规则。
- `internal/app/options.go`、`options_test.go`：主题副本、ANSI 覆盖和中键映射。
- `internal/app/settings.go`、`settings_controls_test.go`：即时应用、设置开关和主题重载。
- `internal/app/settings_palette.go`、`settings_palette_test.go`：16 色控件、标准预设、跟随主题。
- `internal/app/app.go`：视图选项接入和标签条挂载。
- `internal/app/tabs.go`、`tabs_test.go`：标签外观、独立关闭、标题栏拖动与安全区。
- `internal/app/remote.go`、`remote_test.go`：统一按索引关闭和配置 patch。
- `internal/app/ui_test.go` 或新的 `clipboard_test.go`：真实终端的菜单、快捷键、焦点与粘贴回归。
- `internal/messages/messages.go`：新设置的中英文案。
- `README.md`：字段表、行为语义和验证说明。

---

### Task 1：建立 NSGo 本地补丁与引擎失败测试

**文件：**
- 生成：`vendor/`
- 新建：`vendor/github.com/nsgo-dev/nsgo/base/terminal/germ_behavior_test.go`
- 后续修改：`view.go`、`mouse.go`

**接口：**
```go
type MiddleClickAction int

const (
    MiddleClickIgnore MiddleClickAction = iota
    MiddleClickPaste
)

type View struct {
    // 既有字段保持不动。
    CopyOnSelect      bool
    MiddleClickAction MiddleClickAction
}
```

- [x] 运行 `go mod vendor`，确认 `vendor/modules.txt` 中 NSGo 版本与 `go.mod` 完全一致，构建未升级任何模块。
- [x] 新增自包含测试辅助类型和函数：`behaviorConn`、`behaviorMouseApp`、`behaviorMouseAt`、`behaviorMouseInput`、`behaviorMouseMode`；语义参考上游 `mouse_test.go`，但不依赖 `recordingConn`。
- [x] 写 `TestGermCopyOnSelect`：普通模式输出 `hello world`，拖选 `hello`，开启时剪贴板包含 `hello`，关闭时不改变已有剪贴板；单击无选区时不清空原剪贴板。
- [x] 写 `TestGermMiddleClickPaste`：普通模式中键得到 `middle\npaste`；`ignore` 不输入。
- [x] 写 `TestGermMiddleClickReportingAndShift`：在 `\x1b[?1000h\x1b[?1006h` 下，中键只产生按下／释放鼠标报告，不粘贴；Shift 中键走本地粘贴且不上报。
- [x] 运行：
  ```sh
  go test -count=1 github.com/nsgo-dev/nsgo/base/terminal -run '^TestGerm'
  ```
  预期 RED：新字段或常量未定义。保留失败输出作为检查点，不先实现生产代码。

### Task 2：配置默认值、自愈和主题映射

**文件：**
- 修改：`internal/config/config.go`
- 修改：`internal/config/config_test.go`
- 修改：`internal/app/options.go`
- 修改：`internal/app/options_test.go`

**接口：**
```go
type Theme struct {
    Name    string   `json:"name,omitempty"`
    Light   string   `json:"light,omitempty"`
    Dark    string   `json:"dark,omitempty"`
    Palette []string `json:"palette,omitempty"`
}

type Config struct {
    // 既有字段保持不动。
    CopyOnSelect bool   `json:"copyOnSelect"`
    MiddleClick  string `json:"middleClick,omitempty"`
}

var MiddleClicks = []string{"paste", "ignore"}
```

- `Default()`：`CopyOnSelect=true`、`MiddleClick="paste"`。
- `Normalize()`：未知中键值回退 `paste`；palette 只保留空或完整 16 个合法 `#RRGGBB`，否则整体清空。
- `themes()`：无自定义色板保持原行为；有覆盖时，空主题分别从 `terminal.LightTheme()` / `DarkTheme()` 的值副本开始，命名主题也先复制再覆盖 `[16]core.Color`，不得修改共享主题。
- 新映射：`middleClick(string) terminal.MiddleClickAction`。

- [x] 写默认值、旧 JSON 缺省为 true、显式 false 往返、未知枚举、空／完整／长度不足／非法色值和切片隔离测试。
- [x] 写主题测试：无覆盖时原主题不变；完整覆盖只改变 `Palette`，前景／背景／光标／选区不变；light/dark 和共享命名主题之间无指针污染。
- [x] 运行：
  ```sh
  go test -count=1 ./internal/config ./internal/app -run 'Test.*(CopyOnSelect|MiddleClick|Palette|Themes)'
  ```
  预期 RED：字段、映射或断言缺失。
- [x] 实现最小配置与映射代码，再运行同一命令至 GREEN。

### Task 3：圆盘菜单移除 tooltip，文字不完整时隐藏

**文件：**
- 修改：`internal/app/menu_radial.go`
- 修改：`internal/app/menu_radial_geometry.go`
- 修改：`internal/app/menu_radial_test.go`

**接口：**
```go
func fitRadialText(text string, width float64, measure func(string) float64) string
```

返回值仅为原文或空字符串；`measure(text) <= width` 显示原文，否则为空。

- [x] 先把省略号测试改为“短文本完整、长文本为空、边界正好相等完整、UTF-8 文本不截断”，运行确认 RED。
- [x] 修改几何函数与绘制调用；空标签不调用 `TextMetrics` / `FillText`，图标、扇区和命中区域保持不变，再运行至 GREEN。
- [x] 把 tooltip 测试改为 hover 和键盘聚焦后均无快捷键提示文本，保留快捷键触发、无障碍 Hint、边中半圆和角落四分之一圆测试。
- [x] 删除 `drawTooltip` 调用及仅为 tooltip 服务的布局辅助函数；不删除键盘快捷键功能。
- [x] 检查点：
  ```sh
  go test -count=1 ./internal/app -run 'Test.*Radial'
  ```

### Task 4：Germ 复制粘贴端到端回归与根因修复

**文件：**
- 新建或修改：`internal/app/clipboard_test.go`
- 按失败结果最小修改：`internal/app/menu.go`、`menu_radial.go`、`app.go`

**测试路径：** 使用真实 `cmd.exe`、`terminal.Terminal` 和 `nsgotest`；仿真器 DLL 不可加载时沿用现有环境规则跳过，不把跳过描述成通过。

- [x] 写菜单复制：向终端 `Feed("germ-copy-marker\r\n")`，`ref.SelectAll()`，分别通过 list 和 radial 菜单点击复制，断言 `app.Clipboard` 包含 marker 和多行文本。
- [x] 写菜单粘贴：剪贴板设为 `echo germ-paste-marker\r`，分别通过两种菜单粘贴，等待 `term.Text()` 出现输出。
- [x] 写 `ctrl+shift+c/v`、空选区复制、空剪贴板粘贴和菜单动作后终端焦点断言。
- [x] 先运行新测试，记录真实失败路径；若现有代码已通过，不虚构 bug 或补丁。
- [x] 只有测试证明焦点或事件路由有问题时才修改对应路径；菜单动作统一调用真实 `terminal.Ref`，必要时在动作结束后恢复 `ref.Focus()`。
- [x] 检查点：
  ```sh
  go test -count=1 ./internal/app -run 'Test.*(Clipboard|Copy|Paste)'
  ```

### Task 5：实现引擎鼠标行为并接入 Germ 设置

**文件：**
- 修改：`vendor/.../base/terminal/view.go`
- 修改：`vendor/.../base/terminal/mouse.go`
- 修改：`internal/app/app.go`
- 修改：`internal/app/settings.go`
- 修改：`internal/app/settings_controls_test.go`
- 修改：`internal/messages/messages.go`

**实现约束：**
- `pressUp` 只在真实 selection release 完成后处理；锁释放后 `redraw()`，再按 `CopyOnSelect` 调用既有 `copy()`；空选区沿用 `copy()` 不写剪贴板的语义。
- 中键在 `t.mu` 下检查 `v.mouseEnabled()`、`!e.Modifiers.Shift`、`t.term.MouseTracking()`；捕获时继续原报告路径，未捕获且配置 paste 时走既有 `paste()` 并立即返回。
- NSGo 零值保持 `CopyOnSelect=false`、`MiddleClickIgnore`；Germ 默认显式开启。
- Germ 设置面板增加“选中后自动复制”开关和“中键行为”选择；配置更新无需重建进程或会话。

- [x] 先运行 Task 1 引擎测试确认 RED，再实现上述最小补丁并运行至 GREEN。
- [x] 在 Germ 设置测试中先增加两个控件、显式 false 保存和运行时 `terminal.View` 属性断言，再接入字段。
- [x] 增加鼠标捕获优先、Shift 绕过和配置即时切换的集成断言，不重复粘贴、不重复换行。
- [x] 检查点：
  ```sh
  go test -count=1 github.com/nsgo-dev/nsgo/base/terminal -run '^TestGerm'
  go test -count=1 ./internal/app -run 'Test.*(Settings|Clipboard|Mouse|CopyOnSelect|MiddleClick)'
  ```

### Task 6：ANSI 16 色设置界面与即时应用

**文件：**
- 新建：`internal/app/settings_palette.go`
- 新建：`internal/app/settings_palette_test.go`
- 修改：`internal/app/settings.go`
- 修改：`internal/messages/messages.go`
- 修改：`internal/app/remote_test.go`

**界面：** 用 `core.Func` 返回 `ui.SettingsItem.Control` 所需 `core.Node`；复用 `ui.ColorWell`，设置 `Picker.NoAlpha=true`，采用 `Stacked` 行容纳 16 色和操作按钮。

**行为：**
- 未配置时控件显示当前 effective light/dark theme 的 16 色，但不写入配置。
- 第一次修改某色时先复制完整 effective palette，再替换该项。
- “恢复标准 16 色”写入固定顺序的完整预设；“跟随主题”清空覆盖。
- palette 变化与主题名称变化都重载主题；`updateConfig` 比较前深拷贝旧切片，使用 `slices.Equal`，防止浅比较漏报。

- [x] 写 16 色顺序、首次编辑、标准预设、跟随主题、主题切换覆盖语义和即时保存测试，先运行确认 RED。
- [x] 实现控件和重载逻辑，再运行至 GREEN。
- [x] 写 MCP `ApplyConfigPatch` 的完整 16 色、非法色板整体自愈、回读和文件持久化测试。
- [x] 检查点：
  ```sh
  go test -count=1 ./internal/app -run 'Test.*(Palette|Settings|Remote|ConfigPatch)'
  ```

### Task 7：标题栏标签、配色和按索引关闭

**文件：**
- 新建：`internal/app/tabs.go`
- 新建：`internal/app/tabs_test.go`
- 修改：`internal/app/app.go`
- 修改：`internal/app/remote.go`
- 修改：`internal/app/app_test.go`
- 修改：`internal/app/remote_test.go`

**接口与结构：**
- 统一 `closeAt(index int) error`；`CloseActive()`、标签关闭按钮和 `CloseSession(index)` 共用。
- 关闭非活动且位于活动标签之前的标签时，活动索引减一；关闭活动标签时沿用邻居选择；关闭最后一个标签沿用现有空状态。
- `Root` 在桌面可用时调用 `desktop.SetTitleBar(cx, desktop.TitleBarHidden, 40)`。
- 标签条根节点设 `TestID:"tab-strip"` 和 `Desktop.WindowDrag=core.WindowDragOn`，高度与 `desktop.TitleBar(cx).Top`、安全区协调。
- 右侧 padding 加 `desktop.TitleBar(cx).Right`，左侧加 `desktop.TitleBar(cx).Left` 与 `core.Insets(cx)`，保留系统窗口控件。
- 标签文字按钮与关闭按钮是兄弟节点，不嵌套；关闭 testid 为 `tab-close-N`，标签仍为 `tab-N`。

**样式：** 用 `base.Button` 的 `StyleFunc` 和 `GroupStyle` 读取 `ui.ColorsOf(cx)` / `cx.Palette()`，活动、非活动、hover、pressed 均跟随 `appearance=auto/light/dark`；ANSI palette 不参与 UI 配色。

- [x] 先写关闭指定索引、不切换非活动标签、关闭前序标签保持同一会话、关闭活动和最后一个标签测试。
- [x] 写标题栏请求、`WindowDragOn`、系统控制区 padding、标签和关闭按钮存在且不嵌套的 `nsgotest` 断言。
- [x] 写 auto/light/dark 下颜色来源和 hover／pressed 样式断言，先运行确认 RED。
- [x] 实现统一关闭与标题栏标签节点，再运行至 GREEN。
- [x] 检查点：
  ```sh
  go test -count=1 ./internal/app -run 'Test.*(Tab|TitleBar|CloseSession|CloseActive)'
  ```

### Task 8：文档与全量验证

**文件：**
- 修改：`README.md`
- 必要时修改：设计文档中“未实现”状态，不新增额外说明文档。

- [x] README 字段表增加 `theme.palette`、`copyOnSelect`、`middleClick`；说明空色板跟随主题、完整 16 色只覆盖 ANSI、显式 false、mouse reporting 优先和 Shift 绕过。
- [x] README 说明标题栏标签、独立关闭、选中自动复制和中键粘贴；测试章节增加 NSGo vendor 行为测试命令。
- [x] 运行格式化和静态检查：
  ```sh
  gofmt -w <本计划修改的 Go 文件>
  go vet ./...
  go test -count=1 github.com/nsgo-dev/nsgo/base/terminal
  go test -count=1 ./...
  ```
- [x] 确认无 cgo 依赖：
  ```sh
  test -z "$(go list -deps . | grep cgo)"
  ```
  若 Windows 环境 `grep cgo` 匹配工具链伪包，改用以实际 `import "C"` / CgoFiles 为准的 `go list` 断言，并明确命令与结果。
- [x] 构建与进程链路：
  ```sh
  cmd //c build.cmd
  ./germ.exe -lib
  ./germ.exe -selfcheck
  go tool nsgo build
  ```
- [x] 核对 `go.mod` / `go.sum` 未升级依赖，产物只在既有忽略目录，未写入用户系统配置。
- [x] 最终只报告实际通过的检查；未运行、跳过和像素级人工检查分别列明，不把 headless 结果描述为肉眼验收。
