# Gio 移植：现存问题与移植计划（2026-12-21）

> 界面重设计见 [ui-design.md](ui-design.md)。本文记录迁移过程与剩余项；下文的「现状」是 14:00 左右的快照。

分支：gio-port（从 main 的 71ba9ba 切出）。
当前窗口代码是 `internal/app/gio_run.go` 的 `RunGio`，`main.go` 只调用它（`gioui.org/app.Window`）。
旧 nsgo 窗口 UI（`App.Root` 等）还在 `internal/app/*.go` 里但没有被调用；Gio 设置仍读取
`nsgo/ui` 的 settings 元数据类型，终端仍用 `nsgo/base/terminal` 对 govt 的封装。
**这不是完成态（Phase 4 才删旧实现），不能合回 main。**

最近提交：UI 重设计 35b167e，滚轮方向 0159b22，终端主题色 7a15bf0，UI/终端主题分离 3514ebd。

## 2026-12-21 12:xx 进展（Phase 0 第一批）

已完成并带 headless 测试：

- **快捷键的真正原因**：Gio 0.10 的 key.Filter 中 Optional 是“允许的修饰键全集”，之前 Optional=0，所以所有带 Ctrl/Shift 的事件都不匹配（只有无修饰键打字能进）。现在统一允许 Ctrl/Command/Shift/Alt/Super，快捷键与未修饰键都能收到；FocusCmd 改为每帧重申，tab 点击后焦点不会丢。新增 gio_input_test.go 的 TestGioKeyboardFocusShortcuts，用 input.Router 真实队列测过 Ctrl+Shift+T/W、Ctrl+Tab、Ctrl+1。
- **tab bar**：替换掉 material.Button 的最小实现。新 Gio tab：40px 高、左右 8px、tab 间 4px、68–220px 宽、active 圆角底色与文字色、关闭 × 按钮（24px 可点）、+ 按钮；用 snapshot()/label() 保留旧标签格式和尾省略。
- **点击不工作的原因**：Clickable.Layout 内的 update 会消费点击，之前在其后调用 Clicked(gtx) 永远拿不到。现在所有 tab/关闭/+/menu 项都在 Layout 之前调 Clicked，并加了 TestGioTabStripClicks（tab 切换、关闭、+ 新增）。
- **右键列表菜单第一版**：终端区域 pointer.Press 右键 → menuActions(tb) + configuredMenuActions(config.MenuItems) → Gio 列表 overlay（250px 宽、文字+快捷键、disabled 颜色、靠边夹紧）；点击动作后关闭；Escape 关闭；menu 外点击关闭。新增 TestGioContextMenuList（打开菜单、渲染、new-tab 动作）。

仍未做（已记在下方 Phase 0-4）：radial menu/menu settings、settings 面板、新的菜单快捷键 Ctrl+Shift+C/V、Ctrl+=/-/0、Ctrl+,、选择/滚动、IME、字体/主题、旧 nsgo UI 清理等。


## 2026-12-21 13:xx 进展（Phase 2 第一批）

- **Gio settings 面板**：Ctrl+, 或 tab bar 右下 Settings / 菜单里 Settings 打开；用 a.settingsCategories(a.messages().Settings) 的同一份元数据，分类导航 + 每页滚动（Page Up/Down，无滚轮）。适配 ui.Select(点击循环)、ui.Switch、ui.NumberInput/Slider(±)、ui.Input(Gio Editor，焦点交给编辑器)、ui.Button、core.Text、ui.Link(文本)；ui.Link 未真正打开链接，core.Func/core.View/core.Dynamic/ui.Collapsible 仍没画（palette、cursor-image、menu-content、license 正文、About 以外这些行是空白）。
- 打开设置时不再把焦点抢回终端；Esc / Ctrl+, 关闭。
- 新增 TestGioSettingsDrawsEveryCategory / TestGioSettingsSelectCycles；快捷键测试补了 Ctrl+, 开与 Esc 关。

## 2026-12-21 13:xx 进展（Phase 1 第一批）

- Gio 鼠标选区：pointer Press/Move/Drag/Release 接 vt.Gesture（通过新增 terminal.SelectionGesture），拖拽/双击词/三击行沿用 govt selection；ScreenSnapshot 带 Selected，Gio 画选区高亮。
- 滚轮：pointer.Scroll 调 Terminal.ScrollByLines；settings 打开时滚轮滚设置；Page Up/Down 仍在。
- 剪贴板：Ctrl+Shift+C 写 Gio clipboard (application/text)，Ctrl+Shift+V 发 clipboard.ReadCmd 并接 transfer.DataEvent → Terminal.Paste；copyOnSelect 在释放后复制；菜单 copy/paste/select-all/clear 在 Gio 里改走 Terminal 直接实现（不再用没有 View 的 terminal.Ref）。
- 新增 terminal 的选中/滚动辅助函数 gio_input.go 与 TestGioTerminalSelectionAndScroll。

仍未做：search/link hover、光标形状/闪烁、wide/Cont、颜色样式、主题字体配置、radial 菜单/menu settings、IME、部分 settings 自定义控件（palette/cursor-image/menu-content/license/About 链接）、旧 nsgo UI 清理。

## 2026-12-21 13:xx 进展（主题）

- Gio 终端现在通过 Terminal.ApplyTheme（调用旧 View 同一个 useTheme 路径）应用 a.lightTheme / a.darkTheme，颜色快照因此跟随主题设置；Appearance=light 用浅色，其余用深色。

## 2026-12-21 14:xx CJK 修复

- 中文方块原因：Gio shaper 用 gofont 的 Go Mono（不含 CJK）且 NoSystemFonts。现在 gioFontFaces() 在 Go fonts 后加载 C:\Windows\Fonts\msyh.ttc（回退 simhei/Deng），Gio 文本 fallback 能取到 Microsoft YaHei。
- ScreenSnapshot 增加 Wide/Cont；Gio 画宽字符时单个 glyph 占 2 列、跳过 continuation cell，不再把宽字符后的文字按 1 列偏移。新增 TestGioFontFacesCoverChinese / TestGioSnapshotWideCells。

## 用户现存反馈（先按用户看到的现象记）

1. 快捷键没有了（Gio 窗口里怎么按都没反应/只有少数）
2. tab 布局没有了（旧版的 tab bar 样式、关闭按钮、排列）
3. 右键菜单全部没有了（列表菜单、圆形菜单、菜单设置、菜单编辑器）
4. 上一轮“渲染全乱了”已改字体（Go Mono）、裁剪、snapshot 取值；需用户复测确认。

## 现状清单（按用户可见 / 优先级）

| # | 现状 | 位置 | 补救方向 | 优先 |
| --- | --- | --- | --- | --- |
| 1 | **快捷键没接对**：Gio 里只写了 Ctrl+Shift+T/W、Ctrl+Tab、Ctrl+1–9 的 handleShortcut，但 key.FocusCmd 只在第一次 frame 发一次；点 tab（widget.Clickable）可能把 key focus 移走，之后所有快捷键/输入失效。终端 Ctrl+Shift+C/V、Ctrl+=/-/0、Ctrl+, 也没有。 | gio_run.go 的 handleKeys/handleShortcut/frame | 每帧/在 pointer 后重申 terminal focus；统一 shortcut 表（App 级 vs terminal 级）；做 input router 的 headless 测试；补 copy/paste/zoom/settings 快捷键 | P0 |
| 2 | **旧 tab 布局全没迁**：现在只有 material.Button 的标签 + 一个 “+”（tabStrip），没有 active 样式、关闭按钮、tab 宽度计算/截断、溢出滚动、拖动排序、中间键关闭等；标签栏高度 34px 的 headless 测试能过（gio_tab_test.go），但用户仍看不到旧体验。 | gio_run.go:125 tabStrip；旧版 tabs.go 的 tabButton/closeAt | 从 a.snapshot() 自己用 Gio op 画 tab 矩形/文字/关闭按钮；建立命中测试；实现 closeAt、溢出、active、重排；按旧 tabs.go 逐项对照 | P0 |
| 3 | **右键菜单未移植**：列表菜单/圆形菜单/菜单设置/菜单编辑器全部还是 nsgo core.Node（menu.go、menu_radial*.go、menu_settings.go）。终端右键没有处理，menuAllowed、鼠标捕获（mouse reporting）、menuOrigin 等入口也没接。 | 旧 internal/app/menu*.go；gio_run.go 目前没有 pointer 事件处理 | 在 Gio 里做一个模态 overlay：读 a.menuActions(tb) 的命令表（含 shortcut）；列表菜单 → 垂直 Gio widget；圆形菜单 → menu_radial_geometry.go 的几何 + Gio 绘制；处理右键/Shift/捕获规则；菜单设置与编辑器也要跟 | P1 |
| 4 | **设置面板未移植**：settings.go 有两万多字节，全依赖 nsgo ui 控件；OpenSettings 只设 a.settingsOpen signal，而 RunGio 没调用 a.Root，这个 signal 是 nil。主题/字体/色板/Glow/边距/滚动条/scrollback/contrast/wheel/MCP/Shell/About/licenses 全打不开。 | internal/app/settings.go（旧 core.Node） | 新建 Gio settings modal；优先直接用 a.settingsCategories(m) 的标题/描述/回调，按控件类型 (number/select/toggle/text/button) 做适配件；theme/palette 等特例单独写；搜索/分类；即时保存；每一类都列验收 | P1 |
| 5 | **选区/复制粘贴/中键/自动复制未迁**：无 pointer 选择、drag、双击词、Shift 扩展；copyOnSelect、middleClick、clipboardWrite、OSC 52 全未接。 | gio_run.go 无 pointer；旧 view 的 selection/clipboard | 用 Gio pointer + terminal.Terminal 的方法做选区；接 Gio Clipboard；补 Ctrl+Shift+C/V；做 headless 测试 | P1 |
| 6 | **滚轮/滚动条/搜索/链接/hover 未迁**：无 scrollback、无 scroll indicator；搜索与搜索高亮、URL/OSC8 链接、Ctrl+点击打开链接全部不在。 | 旧 view.go 的状态/代码 | 先做 wheel + scrollback（需要 terminal 的 scroll API，补导出）；再做 search；最后 links/hover | P1 |
| 7 | **终端样式和光标退化**：renderer 只按 FG/BG 分组，没用 Bold/Italic/Underline/Strikethrough/Inverse/Faint/Blink/Invisible/Overline；只画方块光标，无闪烁、宽字符尾、bar/underline 形状、光标色；扫描宽字符 Cont 时按空格画，CJK 对齐会错。 | gio_run.go drawTerminal；snapshot.go | snapshot 补 Wide/Cont；按 cell 属性绘制；实现光标 blink timer；CJK/grapheme 走正确 cell；之后再做与 nsgo 画面对比的 headless 截图测试 | P1 |
| 8 | **字体设置未生效**：目前把所有终端字都强制 Go Mono + gofont collection（因为 Gio 的 system-font scan 在这一版找不到 monospace）。cfg.Font.Family 被忽略（size 仍然用了）。 | gio_run.go RunGio/drawTerminal | 用 Gio text.NewShaper 加载 Windows 字体（Cascadia Mono 等）；失败再回退 Go Mono；按 config.Font 映射 font weight/italic；设置面板可改 | P1 |
| 9 | **主题/配置多数未生效**：RunGio 未调用 a.Root，a.cx 为 nil → notify()、setTitle 响应式更新、settingsOpen、cfgRev/langRev 都不工作；窗口标题靠 10Hz 轮询刷新。Theme/Appearance/Glow/Contrast/Padding 等没应用到 Gio 画面。 | App.Root vs App.RunGio | 新建 Gio 状态桥/自定义断点；or 改造 App 去掉 nsgo signal 依赖；先把高频用到的 config (theme/font/padding) 接入 Gio 绘制，再统一每项 | P1 |
| 10 | **输入法/IME 未接**：key.EditEvent 只把 Text 原样发送，无候选框位置、无 composing 高亮、无 composing 光标管理；TextInput 相关的窗口坐标/焦点也没做。 | gio_run.go handleKeys 末尾 | 按 Gio widget.Editor / key input 协议建立 IME state；key.SelectionCmd/Caret 等；补中文输入与候选测试 | P1 |
| 11 | **旧 nsgo UI 还挂在仓库里**：app.Root、tabs/menu/settings 的 core.Node 代码、30+ 个 nsgotest 测试仍在。go test ./... 的 UI 测试实际在测旧实现，不会抓 Gio 回归；go mod 还依赖 nsgo 的 UI/核心大量代码。 | internal/app/*.go（除 gio_run.go/gio_render_test.go）；go.mod vendor | 功能逐项迁完后，把 nsgo UI 文件/测试移除或 build-tag 隔离；用 Gio headless 测试替换；最后移除 nsgo 非 terminal 依赖；更新 README/docs/architecture.md | P2 |
| 12 | **MCP 的 settings_open 等路径可能坏**：MCP 仍用旧 App 方法/信号（a.cx==nil）。其它读屏/发键方法可能可用但未验证。 | internal/mcp, internal/app/remote.go | 列 MCP 工具逐个跑：session_* / settings_get/set / settings_open / themes / shells；把 Gio settings 打开接到回调 | P2 |
| 13 | **新引入的 per-frame 分配**：snapshot 每帧把每个 cell 的 rune 转成 string；drawTerminal 逐 group 用 text += 拼字符串。可能重演 nsgo 的分配问题。 | snapshot.go；drawTerminal | 先测，再改成 []rune/共享 buffer；这是新引入的 per-frame 分配，不能忽略 | P2 |
| 14 | **测试只有两个新增的 headless 用例**：TestGioTerminalSnapshotDraws（snapshot→draw→resize 的基本）和 TestGioTabStripHasHeight；没有输入、tab 点击、快捷键的自动化测试。 | gio_render_test.go, gio_tab_test.go | 做 input.Router 事件注入 harness，覆盖 focus、快捷键、tab click/close、settings modal、菜单。 | P0 |

## 当前已知具体 bug / 风险（可直接开工）

- **焦点丢失**：gioState.focused 只允许 key.FocusCmd 发一次；点击 tab 的 widget.Clickable 后 focus 可能已不在 keyTag。每帧重申 key.FocusCmd（或在 tab click 后重发）前，不能相信快捷键测试。
- **快捷键覆盖窄**：handleShortcut 只处理 Ctrl+Shift+T/W、Ctrl+Tab、Ctrl+1..9。旧菜单里的 Ctrl+Shift+C/V、Ctrl+=/-/0、Ctrl+, 都未实现，用户当然觉得「快捷键没有了」。
- **tab bar 只有最小实现**：material.Button 的标签 + “+”；无 tabs.go 的关闭按钮/溢出/布局细节。不要把它当“已移植 tab”。
- **所有 nsgo menu/settings 节点没有 Gio 等价物**，不是「没绑定快捷键」而是**整块没实现**。
- **状态事件**：RunGio 未调用 a.Root，a.cx 等为 nil，所以 App 的 notify/updateConfig 到不了 Gio；当前靠 100ms 轮询，任何依赖信号的操作都可能无效。
- **宽字符/Cont 被当空格**、**颜色属性 (bold/italic 等) 丢失**：终端会错位。
- **theme/font/padding 配置没映射**：现在固定深色 + Go Mono。

## 移植计划（按可验收的纵切）

### Phase 0：把现有 Gio 窗口变成可用的核心（先让用户能操作）

1. **输入焦点与快捷键（P0）**：修 focus 重设（每帧或 focus event 后）；建 input.Router headless 测试 harness，模拟 key 事件；把 App 级快捷键表与 terminal 级输入分开；实现全部现有菜单快捷键（Ctrl+Shift+C/V、Ctrl+=/-/0、Ctrl+,）。
   验收：在 headless 中给 key.Event{Name:"T",Modifiers:Ctrl|Shift} 能新建 tab；给 Ctrl+1 能切 tab；给 Ctrl+Shift+C 能复制；go test ./internal/app 有回归。
2. **Tab bar 完整移植（P0）**：从 tabs.go 的 tabView.label/fullLabel、tabButton、closeAt 移植布局和逻辑：active 指示、宽度限制、关闭按钮、新建、溢出滚动、tab index/激活、标题刷新，拖拽排序后补。
   验收：headless tab layout 返回正确高度、tab 点击可切换、关闭按钮可关闭、Ctrl+Tab 高亮正确；不用 nsgotest。
3. **鼠标/pointer 入口与菜单框架（P0-P1）**：接 pointer.Filter（move/press/release/scroll）；先做右键事件，按 menuAllowed 区分 program mouse report/Shift。

### Phase 1：终端交互补齐（P1）

- 选区（点击/拖动/双击词/三击行/Shift 扩选）、copy/paste（Ctrl+Shift+C/V、中键、OSC52）、copyOnSelect。
- 滚轮滚动/scroll bar visibility、滚轮速度/方向配置；搜索与高亮、链接 hover/Ctrl-click、鼠标形状。
- 光标 blink/style/wide-tail、渲染样式（bold/italic/underline/反色等）、CJK/Cont 对齐、theme/font/padding 配置。

验收：逐项有 headless 测试（除了必须开窗的视觉项）；用临时截图或用户确认。

### Phase 2：settings 与 menus 全部移植（P1）

- **Settings**：用 a.settingsCategories(a.messages().Settings) 的 metadata + 回调，按类型适配 Gio widgets；覆盖 general/appearance/font/terminal/shell/mcp/about 的全部控件和搜索；打开/关闭、即时保存、语言切换。
- **Menus**：列表菜单（menu.go 的 menuActions、图标/快捷键/分组）、圆形菜单（menu_radial_geometry/physics 的几何状态机）、menu settings（menuItems 可见性/排序/恢复默认）、右键行为。
- 菜单的确认/弹出 popup 焦点回 terminal。

验收：所有菜单动作、设置项能点击生效并写入配置；headless 测试替代已有的 nsgo 测试。

### Phase 3：IME、字体、无障碍与 MCP（P1-P2）

- Gio key EditEvent / IME composition：候选框定位、composition 文本、隐藏输入；中文/日文输入测试。
- Windows 字体加载（Cascadia Mono/Consolas/系统字体），config.Font、theme/palette、padding 全部映射。
- Accessibility semantic tree 与 screen reader（能复用多少，评估 Gio 的语义 API）。
- 逐个验证 MCP：settings_open 要连到 Gio settings；settings_set/read 等旧 App 依赖 cx 的路径适配 Gio state。

### Phase 4：清退 nsgo UI（P2）

- 删除/tag 隔离旧的 nsgo core.Node 文件（app.go Root/tabs/menu/settings 等）、nsgotest 测试，替换为 Gio headless 测试。
- 只保留 nsgo terminal.Terminal 的会话/PTY/输入 encode 后端（未来也可评估替换）。
- go mod vendor 清理，更新 README.md、README.zh-CN.md、docs/architecture.md，最终跑全量测试、-selfcheck、build。

## 我建议的下一步（按这个顺序做）

1. **先修 focus + 快捷键并用 input.Router 自动化测试**（否则用户感觉“什么都没了”）。
2. **把 tab bar 按旧 tabs.go 做完整**（含关闭、active、宽/溢出）；这是用户直接指出来的。
3. **右键菜单/列表菜单**（先把 menuActions + overlay 接上），随后 settings。
4. 终端选区和主题字体这些可以并行补，但必须按 Phase 1 的验收项测试。

别再在没完成面前声称「所有功能迁完」；对外状态以本文件和用户手动开窗验证为准。