# 架构

## 一句话

**键盘 / 鼠标 → Gio 窗口 → Terminal.Send → ConPTY → bash；bash 的输出 → govt → RenderState → ScreenSnapshot → Gio 的 op list → GPU（Windows 上是 Direct3D 11）。**

```
 ┌────────────────────── Gio 窗口进程（纯 Go） ──────────────────────┐
 │                                                                  │
 │  键盘/鼠标 ──► gioState ──► Terminal.Send ──► PTY.Write ───────┐  │
 │                    │                                             │  │
 │  GPU (D3D11) ◄─ Gio op list ◄─ ScreenSnapshot ◄─ vt.Terminal ◄─┼──┼── outR
 │                    ▲                                             │  │
 │                    └── 标签栏 / 设置 / 右键菜单（Gioui 绘制）       │  │
 └──────────────────────────────────────────────────────────────────┼──┘
                                                                    │
                                          CreatePseudoConsole ──────┴──► bash.exe
```

## 组件

| 文件 / 目录 | 职责 |
| --- | --- |
| `main.go` | 解析参数、读配置、解析 shell、决定开窗口还是自检 |
| `internal/shell` | 发现 Git for Windows / MSYS2 / PowerShell，构造 `MSYSTEM`、`CHERE_INVOKING` 等环境 |
| `internal/app` | 标签页状态、Gio 窗口与输入路由、标签栏、菜单、设置对话框、终端渲染 |
| `internal/app/gio_theme.go` | UI 主题 token 与对比度；与终端主题分开 |
| `internal/terminal` | 终端引擎：govt 包装、ConPTY、snapshot、主题、选区、滚动 |
| `internal/terminal/internal/vt` | 把 govt 的 RenderState 接到 Germ 的终端 API |
| `internal/settingsui` | 设置元数据模型（分类、组、行、控件描述），不含任何 UI 框架 |
| `internal/messages` | 界面文案 schema + `locales/*.po`；`lang=auto` 由 `internal/locale` 解析系统语言 |
| `internal/i18n` | gettext PO 解析、msgctxt→Go 字段路径应用、缺文案时回退英文 |
| `internal/config` | JSON 设置，读坏自愈 |
| `internal/selfcheck` | 不开窗口的端到端探针：加载仿真器 → 起 shell → 等提示符 → 打字 → 等标记 |
| `tools/winshot` | 验收用截图工具（user32/gdi32 + DWM，全 syscall） |

## 为什么这条链路不需要 cgo

1. **窗口与绘制**。Gio 的 Windows 后端用纯 Go 的 D3D11 / DXGI syscall 绑定；文本由
   go-text/typesetting shaping。没有 C 头文件、没有 `#cgo`。
2. **终端仿真**。govt v0.8.7 直接以纯 Go 解释 VT 序列并维护屏幕状态。
3. **伪终端**。`internal/terminal/internal/pty` 手写 `STARTUPINFOEX`：
   `CreatePseudoConsole(size, inR, outW, 0, &hpc)`、`InitializeProcThreadAttributeList`、
   `UpdateProcThreadAttribute(PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE)`、`CreateProcess`。
   这正是 Windows Terminal 的做法；不需要 winpty。

## 线程模型

- Gio 的窗口 goroutine 处理事件并调 `gioState.frame`；`frame` 构建整个场景的 op list。
  终端通过 `Terminal.SetRedraw` → `Window.Invalidate` 在状态变化时唤醒窗口；空闲不排帧，只有可见闪烁光标在下一次相位边界排帧。
  终端行按稳定 RowID 缓存 Gio ops，滚动复用、只有 cell 变化的行重建。
- 每个会话有一个读协程：`proc.Read → Terminal.read → vt.Terminal.Write`，在 `t.mu` 保护下
  更新仿真器状态；`Snapshot` 把视口复制到 `ScreenSnapshot` 后，Gio 在窗口 goroutine 里绘制。
- App 的标签状态由 `App.mu` 保护。`OnTitle` / `OnExit` 在终端 goroutine 上只改 App 状态，
  下一帧即可读到，不需要信号或视图重建。
- 设置修改走 `updateConfig`：规范化、必要时重新加载终端主题、保存 JSON；下一帧 Gio 读新值。
- 文本输入只取 `key.EditEvent`（可打印的 `key.Event` 不再 `SendKey`，避免 Shift+2 的 `@` 双发）。
  IME preedit 存在 `gio_ime.go` 的影子文本里，不进终端；组合提交时才 `Send` 一次，并用
  `SelectionCmd` / `SnippetCmd` 把终端光标和影子文本同步给 Gio 的 Windows IME。
- 关标签先摘除状态，再 `Close()` 会话；`closed` 标志兜底迟到的回调。
- MCP 的 `settings_open` 通过原子标志交给窗口 goroutine 打开对话框。

## 主题是两套

- **UI 主题**：`internal/app/gio_theme.go` 的固定 light/dark 种子 → 标签栏、设置、菜单、滚动条。
- **终端主题**：`config.Theme` 的 Ghostty 主题（或默认 `terminal.DarkTheme()` / `LightTheme()`）→
  终端网格的 bg/fg、ANSI 色、光标与选区。

两边不会互相取色；`appearance` 只负责选亮暗。详见 [ui-design.md](ui-design.md)。

## 测试分层

| 层 | 怎么测 | 需要窗口吗 |
| --- | --- | --- |
| 发现 / 配置 / 工具函数 | `go test ./internal/...` | 否 |
| 标签页状态机 | `go test`，注入假 `Session`（`Options.Open` 钩子） | 否 |
| Gio 窗口 / 菜单 / 设置 / 主题 / 滚轮 | `go test ./internal/app -run TestGio`（input router） | 否 |
| 外观预览 | `GERM_UI_PREVIEW=1 go test -tags uipreview ./internal/app -run TestUIPreview`（D3D11 headless） | 否 |
| 仿真器 + ConPTY + 键盘 | `germ -selfcheck`（退出码即结论） | 否 |
| 像素级外观 | `winshot.exe -title Germ` | 是（人工验收时才开） |

窗口行为可以在 CI 里测，不需要桌面、不需要启动 shell、不会弹出任何窗口；假会话让标签状态机不依赖进程。