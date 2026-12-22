# Germ 界面重设计（Gio）

2026-12-21 · `gio-port` · 适用于 `app.RunGio` 的窗口

上一版 Gio 窗口是迁移占位：颜色写死、控件是文字按钮、设置面板横排分类并用
「点击循环」换主题。本次把窗口 chrome、设置、选择器、右键菜单和终端绘制放在
一套设计 token 上重新设计，同时保留原有的 `settingsCategories` 元数据、配置
文件和 `App` 会话状态。

![深色终端](screenshot.png)

## 改了什么

| 以前 | 现在 |
| --- | --- |
| 深蓝灰硬编码；把 UI 颜色从终端快照推算，两套主题混在一起 | UI chrome 有自己固定的 light/dark UI 主题；终端字符只取 Ghostty 主题，两者互不推导 |
| 标签栏 40 dp，`Settings` 是文字链接，`+` 和 `×` 是字体 glyph | 44 dp 标签栏，量过宽度的标签、激活标签采样终端页面底色 + accent 下划线、悬停才出现的关闭键、矢量图标、快捷键提示 |
| 设置是单块面板：横排分类、固定行高、Page Up/Down | 1040×720 对话框：左栏导航、页标题与说明、全局搜索、内容自适应行高、卡片分组、真实滚动条 |
| 下拉靠点击循环，617 个主题就点 617 次 | 可搜索的选择器（同一条元数据），选中打勾，`Esc` 先关选择器 |
| 开关/数字是 `On ⇄`、`− 13 +` 文本 | 绘制出来的开关、带 ± 的分段步进器、可拖动的滑块、带焦点边的输入框 |
| 右键菜单是平铺的 250 px 文本块 | 分组菜单：分隔线、快捷键键帽、禁用态、悬停态、方向键 + Enter 操作 |
| 终端忽略 Padding、字号间距、粗体/斜体/下划线等属性 | 边距真正生效；单元格属性按样式分组绘制；选区/光标文字遵循终端主题；方块/竖线/下划线光标；滚动条 |
| 退格到没有标签后是一片空 | 有「无会话」空状态和新建按钮 |
| 设置里的 ANSI 色板、菜单内容、光标图片、许可证正文是空白 | palette 色块 + 十六进制编辑器、菜单项显隐/排序、光标路径输入、可展开许可证正文 |

## 设计语言

### 两套主题：UI 的归 UI，终端字符的归终端

这是关键区分：**窗口 chrome 的主题和终端字符的主题是两套东西**。

| 层 | 来源 | 管什么 |
| --- | --- | --- |
| UI theme | `gio_theme.go` 固定的两套 UI seed。dark：`#14171C` / `#D8DEE9` / `#4D8DFF`；light：`#F4F5F7` / `#1F2328` / `#1A5FD0` | 标签栏、设置对话框、选择器、右键菜单、tooltip、滚动条、空状态 |
| terminal theme | `config.Theme` 的 Ghostty 主题（Name / Light / Dark）；未配置时 `terminal.DarkTheme()` / `LightTheme()` | 终端网格的 bg/fg、ANSI 16/256 色、光标色、Selection / SelectionText / CursorText |

- `appearance`（auto / light / dark）只负责选亮暗：UI 选 light/dark UI 主题，终端默认色也选亮暗版。
  除激活标签外，两边的色值不会互相采样：激活标签的底色采样终端页面的 `snapshot.Background`（含 OSC 11 等程序覆盖），
  并按该底色重算标签文字、关闭键与 accent 的对比度；其他 chrome 不做终端色的对比度修正。
- 换 Ghostty 主题改终端字符颜色，也会通过页面底色采样反映到激活标签；其余 chrome 仍是固定的 UI 主题。换 UI 亮暗也不会改终端主题。
  回归测试：`TestGioUIThemeIndependentOfTerminalSnapshot`。
- `appearance=auto` 读 Windows 的 `AppsUseLightTheme`（缓存 2 秒，只读）。每个终端实例
  分别应用终端主题；切 tab 不会掉回默认配色。
- 选择任一 Ghostty 主题（包括再次点当前主题）时清掉旧的 16 色 palette 覆盖，否则之前
  「恢复标准 16 色」留下的 Campbell 覆盖会挡住主题的 ANSI 配色；同一笔同时改主题与色板时
  保留色板中的显式值。

UI token 由 UI seed 用 `gioMix` 向白（dark）或黑（light）走几步得到，只用于 chrome：

| token | 用途 | 规则 |
| --- | --- | --- |
| `base` | UI 窗口底、输入区底 | UI seed 的 bg |
| `bar` / `surface` / `raised` / `overlay` | 标签栏 / 侧栏与卡片 / 对话框等 raised 表面 / 菜单与选择器 | `base` 逐步向对比色混合 3.5%–10% |
| `text` / `muted` / `faint` | 主文字 / 说明 / 占位 | 对 `base` 至少 7:1 / 4.5:1 / 3:1；激活标签会按页面底色重算 |
| `accent` | 强调文字、焦点、开关、滑块 | UI accent seed，保证对 `base` ≥ 4.5:1 |
| `accentSoft` | 选中行、侧栏激活项 | 最浅但仍让 `accent` 文字达到 4.5:1 的那一档 |
| `border` / `borderStrong` | 发丝线 / 可交互边界 | 混合 16% / 30% |
| `hover` / `pressed` | 悬停 / 按下 | 透明叠色；激活标签的悬停色按页面底色单独选深浅 |

> 终端单元格完全不用这些 token：普通格直接使用终端 theme 解析出来的 snapshot `FG` / `BG`。

### 节奏与层级

- 间距按 4 dp 网格：4 / 8 / 12 / 16 / 22 / 28。对话框外边距 40，内边距 28。
- 字号：21 页标题 / 17 选择器标题 / 13.5 行标题 / 12.5 正文 / 12 说明 / 11.5 小标题 / 10.5 键帽。
- 圆角：8（控件）/ 10（卡片）/ 14（对话框）/ 999（开关）。
- 图标是 `gioLine` / `gioEllipse` 的矢量笔画：加号、叉号、下拉箭头、对勾、滑杆设置图标；不依赖字体里有没有对应 glyph。

### 标签栏

- 高 40 dp；标签顶对齐、高 36 dp。激活标签只有上面两个角圆角 8 dp，底部两角是直角，直接贴合页内背景；激活标签的底色用终端快照 `Background`（即页内实际画的背景色，
  含程序通过 OSC 11 覆盖后的颜色；首帧用终端主题背景回退），不是 UI `raised` 色；底部内缩处有一条 2 dp、
  按页面底色保证对比度的 `accent` 指示线。没有终端时仍回退 UI `raised`。
- 标签宽度由 `gioMeasureText` 实测（不是 `rune 数 × 8`）：最小 96、最大 232、间隔 2。
  放不下时整体压到 72 dp，再放不下就按激活标签对齐做水平窗口化，不把激活标签留在屏幕外。
- 关闭键只在激活 / 悬停时出现，22 dp 圆角热区；`+`、设置图标各 26 dp，悬停有背景与快捷键 tooltip。`+` 紧跟最后一个标签（间隔 2 dp），不再挤在右侧设置按钮旁。
- 激活标签文字 medium 字重，颜色按页面底色取到至少 7:1（无法达到时取黑白中可达到的最高对比），关闭键至少 4.5:1；非激活 muted；悬停提亮。
- **窗口无原生标题栏**：`gio.Decorated(false)`，标签栏就是标题栏（Chrome 式 title-less）。最右侧是 36 dp 宽的自绘 `−` / `□`（最大化后变还原）/ `×` 按钮，走 Gio `Perform(ActionMinimize/Maximize/Unmaximize/Close)`；最大化状态由 `ConfigEvent.Mode` 更新。
  标签条空白区（`+` 之后到设置按钮之间）是 `ActionInputOp(ActionMove)` 拖动区，双击最大化/还原；标签、关闭、新建、设置和三个窗口按钮都在拖动区之外；标签溢出时 `+` 停在设置按钮左侧预留的位置，点击不会被 `HTCAPTION` 吃掉。设置/菜单打开时不注册拖动区。Gio 的 custom-decoration hit test 仍保留边缘缩放；任务栏/Alt+Tab 的窗口标题仍随活动标签更新。

![浅色终端](ui/terminal-light.png)

### 设置

![设置：General](ui/settings-general.png)

- 对话框 1040×720（随窗口收缩），圆角 14，外圈两层半透明 halo + 1 px 边线。
- 左栏 232 dp：Germ 标记、Settings 标题、六个分类（激活 = `accentSoft` 药丸 + 左边 3 dp 强调条），
  底部是 `Esc  Close` 键帽提示。
- 右栏：21 sp 页标题、搜索框、分类说明；下方是可滚动卡片区，右侧有主题色滚动条。
- 行高由内容量出来：标题最多两行、说明最多两行，是否带说明决定 52→70 dp；stacked 控件单独加高。
- 同一组的行放在一个 10 dp 圆角卡片里，行间是内缩到 16 dp 的发丝线。
- 搜索调用 `ui.SearchSettings`（标题、说明、关键词、分类说明都参与），结果按分类分组，
  直接带可操作控件；无结果时显示 metadata 的 Empty 文案。
- 滚动：滚轮、PageUp/PageDown、滚动条指示。模态里的滚轮经过一个 `PassOp` 的
  `scrollTag` 捕获器，避免「点哪里能滚」这种依赖鼠标位置的行为。

![设置：Terminal 的颜色](ui/settings-terminal-colors.png)

颜色配置在 **Terminal → Colors** 里：浅色/深色 Ghostty 主题、文字辉光、ANSI 16 色。
原来的 Appearance 分类已移除；General 里的「外观」只决定 UI 和终端的亮暗（auto/light/dark）。

控件：

- `Select` → 带边框的字段，点击在字段**下方**打开下拉列表（空间不够就向上翻），宽度跟着字段，
  不做居中对话框、不加遮罩。列表是 34 dp 行，当前项 `accentSoft` + 对勾；`OnClear` 在顶部给出默认项。
  长列表（617 个主题、系统字体）的搜索框在下拉列表内部顶部，边打字边过滤。点击外部/Esc 关闭。
- `Switch` → 40×22 的轨道 + 18 dp 圆钮；开 = accent，关 = border，悬停变亮。
- `NumberInput` → 右侧对齐的分段步进器：− / 格式化的数值 / +，支持 Min/Max/Step。
- `Slider` → `widget.Float` 的真实拖动，轨道填色 + 圆钮，右侧显示数值。
- `Input` → 有圆角边框和 focus accent 边的 `widget.Editor`，失焦/聚焦都清楚。
- `Button` → 药丸形 tonal 按钮，hover/pressed/disabled 都有状态；`Link` → 带下划线的强调文字，可打开。
- `core.Text` → 右对齐的只读值；`ui.Collapsible` → 可展开的许可证正文。
- ANSI 色板 → 16 个圆角色块 + 恢复标准色 / 跟随主题两个按钮；点色块打开十六进制编辑器，
  有预览、错误提示、取消 / 应用。
- 菜单内容 → 每个内置动作的勾选框 + 上移/下移箭头（来自 `menuEditorOrder` / 移动辅助）。
- 光标图片 → 路径输入框 + 清除。

![可搜索选择器](ui/settings-picker.png)

![ANSI 色板编辑器](ui/palette-editor.png)

### 右键菜单

![右键菜单](ui/context-menu.png)

- 宽 224–360 dp 自适应，6 dp 内边距，圆角 10，带 3 层 halo。行高 32 dp，圆角 6 的悬停背景。
- 相邻 action 的 `group` 变了就画一条内缩的发丝线，不是每项之间都画。
- 快捷键渲染成小键帽（`Ctrl+Shift+C`），不是原来的小字。
- 禁用条件与旧实现共用（`copy` 看选区，`paste` / `select-all` / `clear` 始终可用）。
- 键盘：↑ / ↓ 跳过禁用项循环，Enter 执行，Esc 关闭；鼠标悬停也高亮。
- `MenuStyle=radial`（默认，恢复自旧 NSGo 实现）：以右键点为圆心画等角环形扇区，中心是关闭按钮；窗口边缘只保留可见角度（边为半圆、角为四分之一圆），不移动圆心也不缩放，过小窗口保留完整圆盘；标签框按实际锚点做扇区多边形包含判定（含配置的 padding），放不下时按既定规则只留图标，绝不跨扇区分隔线；悬停、按下和键盘焦点共用同一套几何/选择状态；← → ↑ ↓ 循环，Tab 把关闭按钮纳入循环，Enter / Space 执行，Esc / 点击外部关闭。

### 终端与空状态

- `Font.Family` 已接通：从 Windows Fonts 注册表找到所选 family 的 regular 字体文件，载入 Gio shaper；切换字体重建 shaper、清空 cell 度量后重排，CJK 仍走 YaHei/Segoe UI Symbol 回退。找不到文件时留在 Go Mono，不请求未知 family（避免 Gio 退成比例 Go Regular 破坏网格）。

- **TUI 鼠标上报**：程序开启 mouse tracking 时，Gio 的 Press/Release/Move 经 `Terminal.SendMouse` → `vt.MouseEncoder` 发回程序（button/motion/wheel、mods、SGR/-color/-pixel 等协议）。Shift+左键保留本地选区；捕获时右键归程序、Shift 才按 `rightClick`；中键 `paste` 仍优先，只有 `ignore` 才上报；`1000/1002/1003` 的 wheel 优先于本地回滚。没有 mouse tracking 时左键仍选区、右键仍走 `rightClick`、滚轮仍回滚。

- `Padding.X/Y` 现在是网格的真正内边距；背景仍铺满整个区域。
- 单元格 run 按 FG/BG/Selected/bold/italic/underline/strikethrough/faint/invisible/overline
  分组，不再是「同色就拼一样」；粗体/斜体取所选字体家族的对应变体（默认 Go Mono）。
- 同一 style 的连续 run 一次画出，背景和选区矩形覆盖**整个 run**（之前只覆盖第一格：btop 等大面积背景只剩一列可见，反色文字只有第一个字符有背景）。样式变化才拆 run；宽字符的 2 格算进同一 span。`TestGioCellRunSpanCoversStyleRun` 锁住这一点。
- **终端文字颜色不经过这套 UI token**：普通格使用 snapshot 的 `ScreenCell.FG` / `BG`，
  但像旧 terminal 视图一样应用 `minimumContrast`（>1）：在该格真实背景上把前景朝白/黑移动，
  直到达到 WCAG 比例；`Faint` 先与该格背景 50% 混合，选区先合成 `Selection` 背景，
  文字取 `SelectionText`（未设时用原前景）；方块/边框/emoji 沿用旧 `graphicsRune`/`emojiRune` 范围不调整。
  `minimumContrast<=1` 保留程序原色。块光标字色取 `CursorText`（未设时用背景）；
  光标支持 block / bar / underline、闪烁和宽字符。
- 有滚动历史时右侧画 4 dp 的滚动条；离开底部变 `accent`，回到底部变 muted。
- 滚动条/选区坐标都已计入 padding / termLeft。
- 滚轮按 Windows 约定：向下滚看较新的输出，向上滚看历史；`wheelDirection=inverted` 反转方向，`wheelSpeed` 缩放步长，触控板的小数增量会累积。
- 所有标签关掉后显示居中的 Germ 标记、`No sessions` 和 `New session` 按钮。
- **文本输入只走 `key.EditEvent`。** Gio 会把 Shift+2 同时报成 `key.Event{Name: "@"}` 和
  `key.EditEvent{Text: "@"}`；可打印的 `key.Event` 现在不再交给 `SendKey`，否则每个字符都会输入两次。
  命名键（回车、Tab、方向键、Backspace）和带 Ctrl/Alt 的组合仍走 `key.Event`。
- **IME 组合输入。** preedit 只留在影子文本里，不进终端；`CompositionEvent` 结束且这轮有
  提交的 `EditEvent` 时，提交文本只发一次。每帧用 `SelectionCmd`（跟随终端光标的像素 Caret）与
  `SnippetCmd` 同步影子文本，否则 Gio 的 Windows IME 会因选择区不一致而取消组合。

![空状态](ui/empty-state.png)

## 代码位置

| 文件 | 内容 |
| --- | --- |
| `internal/app/gio_theme.go` | token、取色/对比度算法、矢量 primitives、文字测量、tooltip、键帽 |
| `internal/app/gio_theme_windows.go` / `_other.go` | Windows 浅色外观读取（只读注册表，2 秒缓存） |
| `internal/app/gio_tabs.go` | 标签栏、悬停 tooltip、宽度与溢出 |
| `internal/app/gio_terminal.go` | 终端 snapshot 绘制、属性、光标的 padding、滚动条 |
| `internal/app/gio_menu.go` | 右键菜单、禁用条件、键盘导航 |
| `internal/app/gio_settings.go` | 设置对话框、侧栏、搜索、滚动、行计划 |
| `internal/app/gio_settings_controls.go` | 行测量/绘制、switch/stepper/select/slider/input/button/link |
| `internal/app/gio_settings_picker.go` | 可搜索选择器 |
| `internal/app/gio_settings_palette.go` | ANSI 16 色 + 十六进制编辑器 |
| `internal/app/gio_menu_editor.go` | 菜单项显隐/排序 |
| `internal/app/gio_settings_cursor.go` | 光标图片路径字段 |
| `internal/app/gio_scroll.go` | 模态滚轮捕获（`PassOp`） |
| `internal/app/gio_empty.go` | 无会话空状态 |
| `internal/app/gio_run.go` | 窗口循环、事件路由、焦点、绑定 |
| `internal/app/gio_ime.go` | 文本与 IME 输入：EditEvent、preedit 影子、SelectionCmd/SnippetCmd |
| `internal/terminal/gio_input.go` | 新增 `Terminal.ScrollInfo()`（滚动条只用得到这一个只读量） |
| `vendor/gioui.org/gpu/headless` | 离线、无窗口的预览用 Gio 头less 后端 |

## 验证

```powershell
go test ./...
go vet ./...
```

外观只能靠人眼判断，但渲染过程仍可 headless：`gio_uipreview_test.go` 用
`gioui.org/gpu/headless` 的 D3D11 后端把真实 op 列表画成 PNG，不创建窗口。

```powershell
$env:GERM_UI_PREVIEW = '1'
$env:GERM_UI_PREVIEW_DIR = "$PWD\docs\ui"   # 不设则写到 .tmp/ui-preview
go test -tags uipreview ./internal/app -run TestUIPreview -v -count=1
```

它会渲染终端（深/浅）、专门的 256 色测试卡（全部 256 个 SGR 索引，分别画成背景块和前景块）、
字符效果测试卡（bold / italic / faint / line / inverse / invisible / blink / ANSI 16 / 256 / 24-bit / CJK / combining / box / block）、
各设置分类、选择器、搜索、色板编辑、滚动后的菜单编辑器、展开的许可证、右键菜单和空状态。
截图在 `docs/ui/`，主图更新 `docs/screenshot.png`。

已加入的常规测试：

- `TestGioSnapshot256ColorPalette`：逐个喂入 256 个 SGR 38;5;N / 48;5;N，并逐个验证 FG/BG 映射到 theme palette。
- `TestGioSnapshotTextAttributes`：SGR bold/italic/underline/strike/overline/inverse/invisible/faint/blink 都进入 snapshot。
- `TestGioThemeTextContrast`：文本/弱化/accent/accentSoft 对比度下限。
- `TestGioThemeFollowsTerminalColors`：深色向白、浅色向黑，亮暗标志正确。
- `TestGioSettingsWheelScrollsBehindScrim`：模态遮罩上的滚轮仍能滚动设置；向下滚增加偏移。
- `TestGioTerminalWheelDirection`：终端滚轮向下走向新输出、向上走向历史；inverted 与 speed 生效。
- `TestGioSettingsSelectOpensPickerAndChooses`：点 select 打开下拉列表，点在外部关闭，再打开并点选项后写回配置。
- `TestGioPickerBoundsAnchorsBelowAndFlipsAbove`：下拉贴着字段，窗口底部向上翻，右边被夹回窗口内。
- 既有 Gio 测试保留：快捷键焦点、标签点击/关闭/新建、菜单动作、每个设置分类可绘、
  终端 snapshot/宽字符/字体。
- `TestGioRadialGeometryEqualSectorsAndClipping` / `TestGioRadialHitAndFit` / `TestGioRadialMenuOpenHoverClickAndKeys`：等角扇区、边/角可见弧度、中心命中、标签放不下隐藏、键盘循环。
- `TestGioAtIsTypedOnce` / `TestGioShiftedLetterIsTypedOnce`：Shift+2 的 `@` 只进终端一次；
  `TestGioIME*` 覆盖 preedit 不进终端、候选只提交一次、取消不提交、提交后同一帧开始下一轮组合。

## 这次没做的

- `Glow`、光标图片实际绘制等终端高级外观项。
- 片状/滚动条拖动、搜索高亮；无障碍语义树。