# AGENTS.md

给在这个仓库里工作的编码代理，以及第一次接手的人。**用户向**文档在 [README.md](README.md)，
这里写的是约束、流程和踩过的坑。

## 一、这是什么，以及三条硬约束

Germ 是用 [nsgo](https://github.com/nsgo-dev/nsgo) 写的 Windows 终端：Ghostty 的仿真核心 + ConPTY，
用来替代 Git Bash（MinTTY + MSYS2 bash）。

改代码前请先接受这三条，违反任何一条都会被回退：

1. **`CGO_ENABLED=0` 是项目前提**。引入任何需要 cgo 的依赖（或自己写 `import "C"`）等于取消这个项目的意义。
   验证：`go list -deps . | grep cgo` 必须是空。
2. **不要为了验证 UI 去打开窗口**。所有自动化验证必须 headless（见第五节）。窗口只由用户自己开；
   唯一例外是用户明确说"截个图给我看"。
3. **不要替用户改机器设置**：PowerShell 执行策略、PATH、注册表、`%APPDATA%` 的 ACL。
   需要时给出命令和影响，让用户自己决定。

## 二、构建

| 命令 | 用途 | 备注 |
| --- | --- | --- |
| `.\build.cmd` | Windows 默认 | 批处理不受执行策略限制 |
| `bash build.sh` | Git Bash / MSYS | |
| `powershell -ExecutionPolicy Bypass -File build.ps1` | 想用 PS 时 | 默认策略是 Restricted，不带 Bypass 一定失败 |
| `go tool nsgo build` | 出安装包 | 写 `dist/`，含 `setup.exe` |

三个构建脚本做同样三件事，改动时请同步：

1. `CGO_ENABLED=0` + `-trimpath -s -w`；
2. 注入应用标识 `-X github.com/nsgo-dev/nsgo/core.appName=Germ` 等四项（与 `nsgo.yaml` 保持一致）。
   缺了它引擎会按 `default` 建数据目录，窗口标题也会变成 `NSGo`；
3. 把 `ghostty-vt.dll` 复制到 `germ.exe` 旁边：先找 `dist/Germ-*-windows_x64/`，再找 `$(go env GOMODCACHE)` 里 nsgo 模块自带的那份。

**不要给用户手写 `go build -o germ.exe .` 的交付指令**——那样会丢掉 2 和 3。

## 三、运行与自检（全部不开窗口）

| 命令 | 作用 |
| --- | --- |
| `./germ.exe -shells` | 列出发现的 shell，第一个是默认 |
| `./germ.exe -lib` | 实际使用的仿真器 DLL 路径 + 能否加载 |
| `./germ.exe -selfcheck` | 起真实 shell、打字、等回显；退出码即结论 |
| `./germ.exe -themes` | 617 个 Ghostty 主题名（不需要 DLL） |
| `./germ.exe -dump-config` | 当前生效的设置 |
| `./germ.exe -write-config` | 生成配置文件 |

自检会跑发现到的前 6 个 shell，**任一跑通即返回 0**，并逐条报告失败的与原因——机器坏了一个 shell 不该让 CI 红。

## 四、代码结构

```
main.go                    命令行、配置、启动窗口；-lib/-themes/-selfcheck/-dump-config/-mcp
internal/shell             发现 Git/MSYS2/PowerShell/cmd/WSL，构造 MSYSTEM 等环境
internal/shell/probe.go    自动选择时试运行 bash（无窗口、立即退出），都不能跑则退回 cmd
internal/app               标签页状态机、视图树、右键菜单、键位；Session 接口可注入假会话
internal/app/menu*.go      共享动作注册表、列表/圆形菜单、几何物理、设置编辑器
internal/app/options.go    设置 → nsgo 的字体/主题/光标/内边距/右键动作；styled 菜单与受控打开状态
internal/app/fonts*.go     系统字体枚举、等宽分组与选择器选项；失败退回文本输入
internal/app/settings.go   设置面板；控件经 cfgRev 响应式读值，面板只在语言变化时重建（会话标题变化不得重建面板，否则弹层被销毁）
internal/app/remote.go     外部控制器的会话与设置操作；MCP 协议层只做参数转换
internal/mcp               回环 MCP 服务、每次运行随机令牌、端点文件、stdio 桥接
internal/config            JSON 设置；未知值自愈（Normalize）
internal/messages          界面文案 en / zh
internal/locale            首次运行跟随系统语言
internal/selfcheck         端到端探针（-selfcheck）
tools/winshot              截图工具（syscall + GDI + DWM），按需手动用
docs/                      architecture / gitbash / performance
```

## 五、测试

**铁律：测试与代理都不许弹窗。**

| 层 | 命令 | 说明 |
| --- | --- | --- |
| 单元 | `go test ./...` | 配置自愈、发现顺序、映射、标签命名、消息解析 |
| 菜单端到端 | `NSGO_GHOSTTY_VT=<ghostty-vt.dll> go test ./internal/app -run TestContextMenuOpensAndActs` | nsgotest 无窗口引擎：右键 → 10 项 → 标题刷新仍在 → Escape → 再次打开 → 新建标签页 → `tab-1` 且菜单关闭 |
| 圆形菜单 | `go test ./internal/app -run 'TestRadial|TestContextMenuOpensAndActs'` | 几何、四边四角、极端窗口、固定圆心可见弧形（边中半圆、角落四分之一圆）、键盘/鼠标、真实终端生命周期，全部无窗口 |
| 菜单设置与外部控制 | `go test ./internal/app -run 'TestMenuSettings|TestApplyConfigPatch'` | 大小、隐藏、排序、恢复默认、patch 回读与持久化 |
| MCP 全链路 | `go test ./internal/mcp -v` | 假会话 + 真实回环连接：12 个工具、设置持久化、坏令牌拒绝、stdio 桥接 |
| 进程链路 | `./germ.exe -selfcheck` | ConPTY + VT + 键盘 |

- UI 断言用 testid：`id:terminal`、`germ-menu-copy`、`tab-0`、`new-tab`。
- 窗口状态机用 `Options.Open` 注入 `fakeSession`，不启进程、不需要引擎。
- 需要真实终端视图的 UI 测试会起一个 `cmd.exe`（headless，无窗口）；沙箱里 DLL 不可加载时自动 `t.Skip`。
- 像素外观只能人眼验：`go run ./tools/winshot -title Germ -out shot.png`，**只在用户要求时跑**。

## 六、约定

- **注释与标识符英文**；`README.md` 是英文主文档，`README.zh-CN.md` 是它的中文版（两份要互相同步），`docs/` 中文。新概念要先能一句话说清。
- 错误一律 `germ: ` 前缀、写 stderr、一次说清"怎么办"（例：仿真器加载失败的三种修法）。
- 配置**未知值自愈**：枚举值回默认、数字夹回范围、坏 JSON 只报错不覆盖默认。
  不要因为一个字段写错就拒绝启动。
- 新增一个设置要同时改五处，漏一处就算没做完：`config` 结构 → `Normalize` → `app/options.go` 映射
  → 测试 → README 字段表。菜单相关新字段还必须覆盖 README 完整 JSON 示例、
  `menu_settings_test.go` 和 `remote_test.go`；菜单 ID 必须同时存在于 `config` 默认表和 `menuAction` 注册表。
- 依赖政策：stdlib → `golang.org/x` → 第三方。新依赖要写清维护度、体积、是否需要 cgo、许可证。
  能不加就不加。MCP 使用直接依赖 `github.com/modelcontextprotocol/go-sdk v1.8.0`：MCP 官方项目维护，
  源码模块约 3 MB，纯 Go、不需要 cgo；许可证处于 MIT → Apache-2.0 过渡，以其模块内 `LICENSE` 为准。
- 性能：**先测量再改**（[go-performance-skills](https://github.com/mengzhuo/go-performance-skills) 的三条铁律）。
  没有数字的"更快"不要提；基线、证据、改动、复测写进 `docs/performance.md`，未测项要标注"未测"。

## 七、环境坑（不是代码 bug，别乱改）

- **PowerShell 执行策略**：客户端 Windows 默认 Restricted，`powershell -File build.ps1` 会在读取脚本前被拒绝。
  用 `.\build.cmd`，或 `-ExecutionPolicy Bypass`。
- **`%LocalAppData%` 不可写**（沙箱、漫游配置锁定）：NSGo 会尝试把内置仿真器解压到那里。
  修法：DLL 放 exe 旁边（构建脚本会做）或设 `NSGO_GHOSTTY_VT`；`germ -lib` 告诉你实际用的是哪个。
- **裸 `go build` 没有应用标识**：日志里会出现 `mkdir ...\Local\default: Access is denied`，窗口标题变成 `NSGo`。
- **受限令牌下 MSYS2 的 bash 起不来**：`NtCreateDirectoryObject(...msys-2.0S5...): 0xC0000022` 或
  `couldn't create signal pipe, Win32 error 5`。**先直接用同一个 bash.exe 跑一遍**：
  如果同样失败，就是环境问题，不要去改 ConPTY 代码。
- **PowerShell 5.1 中文版**：一条本地化错误会以 OEM 代码页字节混进 UTF-8 流，屏幕上行首出现 `ưm` 之类乱码。
  不是解析器的问题；给会话设 `[Console]::OutputEncoding` 或改用 pwsh。
- **模块缓存不可写**：把 `GOMODCACHE` / `GOCACHE` 指到仓库内（`.gomodcache` / `.gocache`，已 gitignore），
  命令形如 `export GOMODCACHE="<abs>/.gomodcache" GOCACHE="<abs>/.gocache" GOSUMDB=off`。
  注意必须是绝对路径（Windows 风格），相对路径 Go 会拒绝。

## 八、提交前检查

```sh
go vet ./...
go test ./...
./germ.exe -lib            # 指向可加载的 DLL
./germ.exe -selfcheck      # exit 0
go tool nsgo build         # 打包通过
```

外加：README 与实际行为一致；性能数字有出处；目录里没有 `dist/`、`*.exe`、`ghostty-vt.dll`、`.gomodcache`。

## 九、不要做

- 为了"让它跑起来"而打开 cgo、vendored C 库或 `//go:linkname` 之类的黑魔法。
- 悄悄修改用户的执行策略、环境变量、系统目录权限。
- 为了演示或"确认一下"启动 GUI 窗口——用户明确反感。
- 在没有测量的情况下宣称性能改进。
