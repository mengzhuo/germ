# Germ：x/vt 双层验证探针设计

## 1. 目标与边界

构建一个隔离、可重复、全程无窗口的验证工具，用实际结果评估 `github.com/charmbracelet/x/vt` 是否值得进一步接入 Germ。

本轮交付的是探针与验证报告，不是生产仿真核心的替换，也不承诺修复 SSH 远程主机内 tmux 出现 `│?:>|libghostty^[\` 的问题。tmux 问题需要另做真实链路复现；本探针只负责回放相关协议查询，帮助缩小原因范围。

必须满足：

- 同一份字节流分别进入 libghostty 与 x/vt，比较查询应答、可见屏幕和 resize 行为。
- 两个仿真器分别接真实 Windows ConPTY，验证进程命令输出、交互查询应答和 resize。
- `CGO_ENABLED=0`；不打开 Germ 窗口、控制台窗口或其他 GUI。
- 不修改 Germ 根 `go.mod`、`vendor/modules.txt` 或生产仿真核心，不修改机器设置。
- 已知的协议能力差异必须明确报告，不能被当成“全部兼容”，也不能被探针自身的错误掩盖。

## 2. 方案比较与选择

### 方案 A：`tools/vtprobe` 独立 Go module（采用）

实验依赖固定在独立 module 中，Germ 的生产依赖图不变。探针通过一次性的本地模块暂存目录复用 Germ 当前 vendor 中的 nsgo 源码。

优点：隔离最完整，可以同时测试 libghostty 公共封装与 x/vt；后续删除探针不会影响生产构建。
代价：需要一个很小的准备工具生成暂存目录。

### 方案 B：把探针加入 Germ 根 module

直接复用根依赖和 vendor，文件较少。
代价：x/vt、x/conpty 及其传递依赖会进入根 `go.mod` 和 `vendor/modules.txt`，技术预研会改变生产依赖图，因此不采用。

### 方案 C：把探针放进 nsgo 的内部测试

可以复用 nsgo 的 internal ConPTY 和现有测试工具。
代价：实验代码污染第三方封装，x/vt 仍需外部依赖，而且会让 Germ 的 nsgo 补丁与评估工具更难拆分，因此不采用。不会通过相对导入或其他方式绕过 Go 的 internal 边界。

## 3. 依赖与暂存目录

固定使用以下已核实的版本：

- `github.com/charmbracelet/x/vt v0.1.1`
- `github.com/charmbracelet/x/conpty v0.2.0`
- Germ 根 `go.mod` 当前指定的 `github.com/nsgo-dev/nsgo v0.4.1-0.20261129123930-40d2b3f67a0f`

x/conpty 是 MIT 许可，Windows 实现使用 `golang.org/x/sys/windows`，提供 `New`、`Spawn`、`Read`、`Write`、`Resize`、`Size`、`Close`，没有 cgo。`github.com/creack/pty` 的 Windows `StartWithSize` 返回 `ErrUnsupported`，不适用于本任务。

`go mod vendor` 不保留 nsgo 的 `go.mod`，所以不能直接写 `replace => ../../vendor/github.com/nsgo-dev/nsgo`。采用下面的可重复准备流程：

1. `tools/vtprepare` 是只使用标准库的 Go 工具，从 Germ 根 `go.mod` 读取 nsgo 版本。
2. 它定位该版本的模块缓存，读取上游 nsgo 的 `go.mod`、`go.sum` 作为模块元数据。
3. 它把 **Germ 当前 vendor 中的 nsgo 文件**复制到 `tools/vtprobe/.nsgo/`，再复制上述模块元数据。暂存内容以 vendor 源码为准，不使用上游源码覆盖它。
4. `tools/vtprobe/go.mod` 用 `replace github.com/nsgo-dev/nsgo => ./.nsgo` 指向暂存副本。
5. `.nsgo/` 由 `tools/vtprobe/.gitignore` 排除，每次准备时只清理并重建这个专用目录，不删除其他文件。原 vendor 和模块缓存都保持只读。

准备工具必须校验源目录、版本和元数据文件，任何缺失都停止并报告路径；不能悄悄回退到上游 nsgo。实验依赖只写入 `tools/vtprobe/go.mod` 和 `go.sum`。

## 4. 架构与组件

```text
tools/vtprepare                 生成一次性的 nsgo 本地模块副本
        |
        v
tools/vtprobe
  引擎适配器 ------------------- 同步采集器与用例表
  - Ghostty adapter              - 字节流用例
  - x/vt adapter                 - 结构化结果与断言
        |
        +----------------------- ConPTY 会话层（仅 Windows）
                                  - x/conpty 进程与管道
                                  - 无窗口 Console helper
```

### 4.1 公共引擎适配器

为共同行为定义最小接口：写入程序输出、读取仿真器回写、resize、读取尺寸、取得可比较的规范化文本、关闭。输入事件和特有状态使用明确的扩展接口，不强迫两个引擎暴露相同内部结构。

- **Ghostty adapter**：使用 `base/terminal.Terminal`，通过 `Options.Conn` 注入双向连接，不启动生产窗口。`Feed` 是同步处理入口；`Text`、`Size`、`Resize`、`Send`、`Paste` 使用现有公共 API。DLL 只从显式 `NSGO_GHOSTTY_VT` 或 Germ 可执行文件旁已验证的位置加载，避免向用户缓存解压。
- **x/vt adapter**：使用 `NewSafeEmulator(cols, rows)`；程序输出经 `Write` 进入仿真器，回写由独立 goroutine 通过 `Read` 持续采集。使用 `String`、`Bounds`、`Resize`、`Paste` 等现有 API。

两者的尺寸都从同一用例尺寸开始。`Text()` 包含 Ghostty 的回滚区，而 x/vt `String()` 是当前屏幕且会裁去空白，不能伪称它们天然表示同一范围。公共逐行对比只使用新实例和不会滚出当前屏的固定内容，使 Ghostty 回滚区为空；规范化仅移除每行行尾及末尾空白行，保留行顺序和内部空格，不能把整块输出任意 Trim 后比较。需要真实滚动回滚的用例只作为 x/vt 补充能力报告，不做公共逐行相等断言。

SGR 用例在公共层验证可见文本与后续 marker 的位置，确认样式序列不产生可见泄漏；光标位置通过后续 marker 的输出位置间接验证。颜色单元格、直接光标状态和备用屏内部标志不属于 Ghostty 当前公共只读接口，不宣称比较了这些内部状态。

### 4.2 同步采集器

每个引擎都有独立回写采集器，支持带锁累计、按标记切分和带截止时间等待。

Ghostty 的应答先进入异步 `inputQueue`，再写入 Conn。因此 `Feed` 返回后调用 `Send(marker)` 作为写队列屏障，一直读取到 marker；marker 之前的累计字节才是本次应答。x/vt 用同一采集语义，以其输入 pipe 的顺序保证 marker 之前的应答已经取走。

禁止用固定 sleep 后立即清空缓冲区来判断“有应答”或“无应答”。必要响应等待到协议帧完成或明确截止时间；预期无响应的可选用例必须预先声明，并记录有界静默窗口。采集器还要限制报告缓冲大小，避免失控输出耗尽内存。

每个用例使用全新引擎实例，防止模式、屏幕和回写互相污染。分片用例对同一语料分别执行“整块输入”和“逐字节输入”，比较最终行为，不依赖 goroutine 恰好如何调度。

### 4.3 结果分类

每个用例记录引擎、输入名称、原始回写十六进制、规范化屏幕、尺寸、状态和原因：

- `PASS`：满足该用例明确写出的协议或屏幕断言。
- `DIFF`：两个引擎的可观察行为不同，或某引擎不满足共同协议要求。已知的 Kitty keyboard / CSI u 等差距也归在这里，但标为预期差异，不能算 PASS。
- `UNSUPPORTED`：只用于事先声明的可选协议能力，或有字节流对照证据证明的 ConPTY 传输过滤，并附证据；缺少 Windows、ConPTY、DLL 等必测前置条件属于 `FAIL`，不能归入此类。
- `FAIL`：探针自身的进程、同步、资源清理或断言执行错误。

默认 Go 测试在 `DIFF` 或 `FAIL` 时失败；只有 `PASS` 或明确可选的 `UNSUPPORTED` 才能通过。`go test -v` 输出结构化文本，保留原始十六进制，避免把不可见应答误读成屏幕乱码。

## 5. 字节流验证层

| 用例 | 输入与操作 | 共同断言 |
| --- | --- | --- |
| XTVERSION | 分别发送 `CSI > q`、`CSI > 0 q`，不能混为一个查询 | 应答是完整 DCS 帧并完整回写；允许终端名称与版本不同；屏幕上没有应答文本 |
| DA1 / DA2 | 分别发送 `CSI c`、`CSI > c` | 应答的 CSI 结构、最终字节和参数类型合法，完整回写且不污染屏幕 |
| 分片解析 | 对普通文本、UTF-8、CSI、OSC、DCS 分别整块及逐字节输入 | 两种分片方式的应答和最终屏幕一致，无半截序列可见 |
| 备用屏 | 主屏写入固定 marker，进入备用屏写临时内容，再退出 | 主屏 marker 恢复，临时内容不泄漏；记录实际屏幕差异 |
| SGR 与 Unicode | 标准 16 色、扩展属性、中英文、宽字符和组合字符 | 可见字符及后续 marker 的位置符合用例预期，无控制序列文本泄漏；不伪称比较了私有颜色 API |
| resize / reflow | 从 80×24 改为 40×10、100×30，再恢复；输入长短行及 Unicode | 引擎报告正确尺寸，文本不丢失，软换行与后续 marker 的位置满足明确预期；差异保留快照 |
| bracketed paste | 关闭及开启 mode 2004 后粘贴含换行文本 | 开启时带 `CSI 200~` / `CSI 201~`，关闭时不带，回写内容一致 |
| 传统键鼠 | 启用传统鼠标模式和 SGR 鼠标模式，发送同样的方向键、Enter、点击与释放事件 | 编码字节符合协议，粘贴和鼠标模式不互相串扰 |

Ghostty 的键鼠编码需要通过现有 `nsgotest` 无窗口视图驱动，不能拿 `Send` 直接写原始字节冒充键鼠测试。x/vt 使用对应语义的 `SendKey`、`SendMouse`。x/vt `key.go` 已注明 Kitty、CSI u、modifyOtherKeys 尚未支持，这些另列扩展用例，不放进共同传统键鼠的 PASS 条件。

## 6. 真实 ConPTY 验证层

### 6.1 会话拓扑

每个引擎各创建一套新的 x/conpty 会话，绝不复用同一个 PTY：

```text
ConPTY stdout -> 原始字节 tee -> 引擎 Feed / Write -> 规范化屏幕
                                      |
                                      v
                                  回写采集器
                                      |
ConPTY stdin  <-----------------------+
```

Ghostty 仍经 `Options.Conn` 接入；其 `Resize` 同时更新仿真器并异步通知 Conn。x/vt 适配器保持相同的顺序：先调整仿真器，再调整 ConPTY，并等待真实子进程确认，不假设调用返回就已完成。

### 6.2 无窗口 helper

测试进程使用同一测试二进制的子进程模式作为 helper，不启动 Germ。父进程通过专用环境变量选择 helper 模式，子进程不进入测试 runner。helper 直接调用 Windows Console API，输出只含固定 ASCII 标记与十六进制，不依赖 cmd / PowerShell 的本地化文本。

helper 提供：

- `READY <cols> <rows>`：启动后报告实际控制台窗口尺寸。
- `QUERY <id> <hex>`：向 ConPTY stdout 写原始查询，随后从 stdin 捕获终端回写；按该查询的 DCS / CSI 帧结束条件等待，返回带 ID 的应答或无应答原因。
- `ECHO <marker>`：确认一条经引擎写入的命令已穿过 ConPTY 到达 helper，并输出 `BARRIER <marker>`。
- `WAIT_SIZE <id> <cols> <rows>`：在明确截止时间内检查 `GetConsoleScreenBufferInfo` 的 `srWindow` 实际宽高。
- `PRINT <id> <hex>`：输出已知文本，用于检查最终屏幕与命令输出。
- `EXIT`：正常退出。

结果统一编码为 `RESULT <id> <status> <四位十六进制长度><载荷十六进制>`，不靠 ConPTY 可能重绘的文本行分帧；原始输出仍独立保留。helper 将控制台输入切到原始模式并启用 `ENABLE_VIRTUAL_TERMINAL_INPUT`，命令与查询应答分时解析；不能用全局 sleep 猜测应答是否结束。父进程对每条命令也有独立截止时间和输出上限。若 Windows 或受限环境不能创建 ConPTY，测试明确报告 `FAIL: probe environment`，不修改权限或系统设置。

### 6.3 必测流程

1. 以 80×24 创建 PTY 并启动 helper，两个引擎都收到 `READY`，报告尺寸一致。
2. 执行固定的 `cmd.exe /d /c echo GERM_VTPROBE_COMMAND_OK` 进程冒烟用例，验证真实命令的退出与可见输出；它不代替交互 helper。
3. 每种引擎的每个查询使用独立 helper 会话，分别执行 XTVERSION、DA1、DA2，记录三层原始数据：子进程 stdout、引擎回写、子进程 stdin。随后通过引擎写入 `ECHO` 屏障，证明此前引擎回写已经收齐，且子进程能收到后续输入。捕获到的应答必须是完整帧，且不能出现在最终可见屏幕。
4. resize 到 100×30，再改为 40×10，最后恢复 80×24；等待异步 Conn resize 后，同时断言仿真器尺寸、ConPTY 请求尺寸和 helper 的实际 Console API 尺寸，并检查 Unicode 的可见文本。独立长行 reflow 用例不被此处的尺寸同步结果覆盖。
5. 每个会话都验证正常退出与资源释放；多个用例连续运行，避免全局 DLL 状态或上次 PTY 影响下一次结果。

若 ConPTY 在两侧都先行代答，且屏障证明引擎没有回写，则报告 `UNSUPPORTED` 的传输层限制，不能冒记为引擎应答。若只有一侧收到引擎应答，则为 `DIFF`。不能把“没有应答”一律归罪于仿真器，也不能一律归罪于 ConPTY。

## 7. 错误处理与资源清理

- 所有外部等待都有截止时间；超时报告正在等待的标记、已收字节和十六进制，不用空断言。
- `Close` 幂等；测试清理同时关闭采集端、引擎、ConPTY 和 helper 进程，避免 Windows 句柄或 goroutine 泄漏。
- 启动失败、DLL 不可加载、helper 协议错误、输出超限都属于 `FAIL`，消息写明下一步检查项。
- 不用 panic 作为协议差异的常规控制流；解析错误保留输入分片位置。
- 不自动修改 PowerShell 执行策略、PATH、注册表、ACL、用户缓存或全局环境变量。
- 构建、测试缓存继续指向工作区内的 `.gomodcache`、`.gocache`、`.gotmp`，并启用 `CGO_ENABLED=0`。

## 8. 测试与验收

探针自身采用表驱动测试，先验证采集器屏障、分片、超时、帧解析和 helper 协议，再跑两个引擎。测试必须证明“无应答”判定不会被异步队列抢先返回，也必须证明关闭一个会话不会留下阻塞 reader。

执行顺序：

1. 准备暂存 nsgo，确认其源码来自 Germ vendor，并检查 `go.mod` 元数据。
2. 在 `tools/vtprobe` 运行 `go test ./...`、`go vet ./...`，检查依赖中无 cgo。
3. 单独运行字节流层，保留每个协议用例的 PASS / DIFF / UNSUPPORTED / FAIL 和原始应答。
4. 单独运行 ConPTY 层，验证命令、查询、三级尺寸与 resize；重复运行至少两次检查同步稳定性。
5. 若未改生产代码，不把历史 Germ 全量回归当作本轮新结果；若后续修改生产代码，再按 Germ 的检查清单重新运行完整单元测试、vet、构建、`-lib`、`-selfcheck` 和打包。

验收不是要求 x/vt 当前已经全绿，而是结果可重复、差异可归因、失败不伪报。报告至少回答：

- 基础协议与文本行为是否达到可比较水平。
- XTVERSION / DA 的应答是否完整，以及是否可能解释 tmux 的异常可见文本。
- ConPTY 下命令、查询和 resize 是否与纯字节流结果一致。
- 哪些差异是 x/vt 已声明的未实现能力，哪些才是阻断后续接入的缺陷。

## 9. 明确不在本轮

- 不替换 `internal/app` 或生产终端的仿真器，不删除 libghostty。
- 不修改现有 `germ_xtversion_test.go`；其中的查询同步问题由新探针避免，后续单独清理。
- 不承诺真实 SSH、远端 tmux 或用户特定 bash 环境已验证；没有对应环境时明确标注未测。
- 不实现 Kitty keyboard / CSI u / modifyOtherKeys，不为追求全绿而跳过差异。
- 不截图、不启动 GUI、不增加机器级配置。
