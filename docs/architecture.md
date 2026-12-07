# 架构

## 一句话

**键盘 → nsgo 视图 → Terminal.Send → ConPTY 的输入管道 → bash；bash 的输出 → ConPTY → 读协程 → govt → RenderState → Direct2D。**

```
 ┌──────────── nsgo 窗口进程（纯 Go） ──────────────────────────────┐
 │                                                                  │
 │  键盘/鼠标 ──► terminal.View ──► Terminal.Send ──► PTY.Write ──┐  │
 │                                                                 │  │
 │  Direct2D  ◄── RenderState ◄── vt.Terminal ◄── Terminal.read ◄─┼──┼── outR
 │      ▲                                                          │  │
 │      └──── nsgo 布局/绘制 ──── App.Root（标签栏 + 视图）          │  │
 │                                                                 │  │
 └─────────────────────────────────────────────────────────────────┼──┘
                                                                   │
                                              CreatePseudoConsole ─┴──► bash.exe（子进程）
```

## 组件

| 文件 | 职责 |
| --- | --- |
| `main.go` | 解析参数、读配置、解析 shell、决定开窗口还是自检 |
| `internal/shell` | 发现 Git for Windows / MSYS2 / PowerShell，构造 `MSYSTEM`、`CHERE_INVOKING` 等环境 |
| `internal/app` | 标签页状态机（Open / CloseActive / Activate / Cycle）、视图树、键位 |
| `internal/app/options.go` | 设置 → nsgo 的字体、主题、光标、内边距、右键动作；右键菜单的节点 |
| `internal/messages` | 界面文案（en / zh），首次运行由 `internal/locale` 决定语言 |
| `internal/config` | JSON 设置，读坏自愈 |
| `internal/selfcheck` | 不开窗口的端到端探针：加载仿真器 → 起 shell → 等提示符 → 打字 → 等标记 |
| `tools/winshot` | 验收用截图工具（user32/gdi32 + DWM，全 syscall） |

## 为什么这条链路不需要 cgo

三处「通常要 C」的地方各自有纯 Go 的替代：

1. **窗口与绘制**。nsgo 的 Windows 后端用 `syscall.NewLazyDLL` 调 Direct2D / DirectWrite / COM，没有 C 头文件、没有 `#cgo`。
2. **终端仿真**。govt v0.5.0 直接以纯 Go 解释 VT 序列并维护屏幕状态，不加载 DLL，也不经过 C ABI。
3. **伪终端**。`base/terminal/internal/pty/pty_windows.go` 手写 `STARTUPINFOEX`：
   - `CreatePipe` × 2 拿到 in/out 管道
   - `CreatePseudoConsole(size, inR, outW, 0, &hpc)`
   - `InitializeProcThreadAttributeList` + `UpdateProcThreadAttribute(PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE)`
   - `CreateProcess` 带 `EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT`
   - 三个标准句柄设成 `InvalidHandle`，避免子进程继承父进程的重定向

   这正是 Windows Terminal 的做法；`winpty` 之所以存在，是因为 MSYS 程序需要一套额外的伪终端桥接，而 ConPTY 把它们变成「普通的控制台程序」。

## 线程模型

- 每个会话一个读协程：`proc.Read → Terminal.write → vt.Terminal.Write`，在 `t.mu` 保护下更新仿真器状态。
- 视图只在引擎线程读 `RenderState`。
- 程序设置标题（OSC 0/2）、退出（进程结束）时回调在**非引擎线程**上发生，所以 `App.setTitle` / `setExited` 只改自身状态，再用 `cx.Post` 把一次信号自增投递回引擎线程重绘。
- 关闭标签页时先摘除标签、再 `Close()` 会话，避免回调落到已关闭的 App 上（`closed` 标志兜底）。

## 测试分层

| 层 | 怎么测 | 需要窗口吗 |
| --- | --- | --- |
| 发现 / 配置 / 工具函数 | `go test ./internal/...` | 否 |
| 标签页状态机 | `go test`，注入假 `Session`（`Options.Open` 钩子） | 否 |
| 仿真器 + ConPTY + 键盘 | `germ -selfcheck`（退出码即结论） | 否 |
| 右键菜单能开、能选 | `go test ./internal/app -run TestContextMenuOpensAndActs`（nsgotest，无窗口） | 否 |
| 像素级外观 | `winshot.exe -title Germ` | 是（人工验收时才开） |

假会话的存在是刻意的：窗口行为可以在 CI 里测，不需要桌面、不需要启动 shell、不会弹出任何窗口。
