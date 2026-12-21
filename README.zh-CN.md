# Germ

[English](README.md) · **简体中文**

[![CI](https://github.com/mengzhuo/germ/actions/workflows/ci.yml/badge.svg)](https://github.com/mengzhuo/germ/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mengzhuo/germ.svg)](https://pkg.go.dev/github.com/mengzhuo/germ)
[![Go Report Card](https://goreportcard.com/badge/github.com/mengzhuo/germ)](https://goreportcard.com/report/github.com/mengzhuo/germ)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
![Platform](https://img.shields.io/badge/platform-windows-lightgrey)

[Homepage](https://github.com/mengzhuo/germ) · [Releases](https://github.com/mengzhuo/germ/releases) · [Issues](https://github.com/mengzhuo/germ/issues)

**Windows 上的 Git Bash 替代品：一个纯 Go、零 cgo 的原生终端模拟器。**

Germ 用 [Gio](https://gioui.org) 画窗口和控件、用 [govt](https://github.com/mengzhuo/govt) v0.8.0 的纯 Go 核心解释 VT 序列、用 Windows 的 ConPTY 跑你的 bash。
整条链路上没有一行 C：`go build` 时 `CGO_ENABLED=0`，产物是单个 exe，不需要 Ghostty DLL。

窗口层是 Gio 移植（`app.RunGio`、`gioui.org/app.Window`）。NSGo 模块仍然 vendor 在仓库里，
用于它包着 govt 的终端状态层和共享的设置元数据，不再用于窗口。

![Germ 主窗口](docs/screenshot.png)

## 为什么不是「再写一个终端」

Git Bash 的实际形态是 **MinTTY + MSYS2 bash**，它的痛点是结构性的：

| Git Bash / MinTTY 的问题 | Germ 的做法 |
| --- | --- |
| 交互式程序要 `winpty` 包装，否则死锁或乱屏 | 直接用 ConPTY 伪控制台，**不需要 winpty**：程序以为自己在真终端里跑 |
| 独立的 MinTTY 窗口，不是 Windows 原生窗口 | Gio 原生窗口，GPU 渲染，按 DPI 缩放 |
| 复制粘贴是 Ctrl+Insert / Shift+Insert，和 Windows 习惯冲突 | Ctrl+Shift+C / Ctrl+Shift+V，右键菜单里有新建/关闭标签、复制、粘贴、全选、清屏、字号、设置 |
| 没有标签页 | 原生标签栏，Ctrl+Shift+T / Ctrl+Shift+W / Ctrl+Tab / Ctrl+1..9 |
| 中文字体回退和宽字符常常错位 | 字体回退，按格宽处理宽字符与 grapheme |
| 主题只能靠 `.minttyrc`，字体要改配置文件 | Ghostty 的 **617 个主题**任选，图形化设置面板（Ctrl+,）即改即存，字体/字号/光标/内边距都在一个 JSON 里 |
| 配置语义晦涩 | 一个 JSON，字段就是行为；越界值自愈 |

它仍然是**真的 bash**：启动的是 `git.exe` 旁边那个 `bash.exe`，`/etc/profile`、`MSYSTEM`、`CHERE_INVOKING` 全部按 Git for Windows 的规矩来，你的 `~/.bashrc` 照旧生效。

## 它由什么组成

| 层 | 用什么 | 为什么不需要 cgo |
| --- | --- | --- |
| 窗口与控件 | Gio (gioui.org)，Windows 后端是 Direct3D 11，经纯 Go syscall 绑定 | 没有 cgo；D3D11 后端通过 Go syscall 调用 |
| 终端仿真 | govt v0.8.0 | 纯 Go 实现，不加载 DLL，链接期不碰 C |
| 伪终端 | `kernel32!CreatePseudoConsole` 等 6 个 API | 手写 STARTUPINFOEX 与进程属性列表，纯 `syscall` |
| 标签页 / 主题 / 菜单 / 配置 / MCP | 本项目；MCP 使用官方 `modelcontextprotocol/go-sdk` | 全部是纯 Go，链接期不碰 C |

直接运行时依赖是 Gio、nsgo、govt、`golang.org/x/sys`、`golang.org/x/image` 与 MCP Go SDK，其余传递依赖见 `go.mod`；依赖图里**没有 `runtime/cgo`**：

```console
$ go list -deps . | grep cgo          # 空
$ CGO_ENABLED=0 go build ./...        # 通过
```

> govt 后端目前为实验性：不支持 Kitty 图形协议，终端状态镜像也不等同于完整的 Ghostty VT 状态镜像。Ghostty 仍用于主题集与主题文件格式。
> vendor 里的 govt 是 v0.8.0 加上 `CursorVisibility` 回调接线；nsgo 带着纯 Go 终端后端，并有 `frameRate` 上限、输出突发合并，同步帧在显示光标后结束时先保留上一个稳定光标、等 ConPTY 把帧尾剩下的移动送来（最多等 60 ms），Windows 输入法把 Ctrl/Alt 组合键标成 `VK_PROCESSKEY` 时取回原键再匹配快捷键，以及 TUI 在按下与松开之间重绘时仍打开按下的链接的本地补丁。数据见 [docs/performance.md](docs/performance.md)。

## 安装

从源码构建：vendor 里的 nsgo 带着纯 Go 终端后端这层补丁，所以 `go install` 不是受支持的路径（它会拉到未打补丁的模块）。

```powershell
git clone https://github.com/mengzhuo/germ.git; cd germ
.\build.cmd
```

产物是仓库旁边一个 `germ.exe`：没有安装器、没有 DLL、不需要额外运行时。

## 快速开始

前置：Go 1.27.5+，以及任意一个你想跑的 shell（Git for Windows、MSYS2、PowerShell 都行）。

```powershell
git clone <this repo> germ; cd germ

.build.cmd                # 构建 germ.exe
```

```sh
# Git Bash / MSYS 里是同一个脚本的另一份
bash build.sh
```

```powershell
.germ.exe -shells         # 这台机器上发现了哪些 shell，谁会当默认
.germ.exe -selfcheck      # 不开窗口：仿真器能初始化 + ConPTY 能起 + 键盘能进去
.germ.exe -themes         # 617 个 Ghostty 主题名，挑一个写进配置
.germ.exe                 # 打开窗口

go tool nsgo build         # 打包到 dist/Germ-0.1.0-windows_x64/
```

> **为什么是 %BT%.cmd%BT% 而不是 %BT%.ps1%BT%**：全新的 Windows 默认执行策略是 Restricted，
> %BT%powershell -File build.ps1%BT% 会被直接拒绝（%BT%running scripts is disabled%BT%）。批处理不受这条策略约束，
> 所以 %BT%build.cmd%BT% 是 Windows 上的默认入口。想长期用 PS 脚本，自己执行一次
> %BT%Set-ExecutionPolicy -Scope CurrentUser RemoteSigned%BT%（这是改机器设置，Germ 不会替你做），
> 或者只在这一次调用上加 %BT%-ExecutionPolicy Bypass%BT%。

## 用法

```
germ                     在家目录开一个会话
germ .                   在当前目录开一个会话
germ -shell bash         按名字找程序（走 PATH）
germ -shell "C:/Program Files/Git/bin/bash.exe"
germ -args "--login -i"  覆盖启动参数
germ -dir C:/src         指定起始目录
germ -shells             列出发现的 shell
germ -themes             列出可用的主题名
germ -dump-config        打印当前生效的设置
germ -selfcheck          不开窗口的自检，退出码即结论
germ -mcp                把 MCP 客户端的 stdio 桥接到运行中的窗口
germ -write-config       把当前默认值写进配置文件
germ -config path.json   用别的配置文件
```

## 外观：主题、ANSI 16 色、字体、光标

**主题**来自 Ghostty 自带的那一本，`germ -themes` 会打印全部 617 个名字（连同 `0x96f`、`12-bit Rainbow` 这种冷门配色）。
浅色/深色可以分开指定，`appearance` 是 `auto` 时跟随系统：

```json
{
  "appearance": "auto",
  "theme": { "light": "GitHub Light Default", "dark": "Catppuccin Mocha" }
}
```

只写 `theme.name` 则两边同色。写错名字不会白屏：启动时报告一行，然后退回终端自带配色。

**ANSI 16 色**可在「设置 → 外观」中逐项调整，顺序为黑、红、绿、黄、蓝、品红、青、白及对应的 8 个亮色。
`theme.palette` 是完整的 16 个 `#RRGGBB`；空数组或省略该字段表示跟随当前主题。长度不足、数量不对或任一色值非法时整组覆盖被清空，不会只套用一部分。
自定义色板只覆盖终端的 ANSI 颜色，不改变前景、背景、光标、选区，也不参与标签页等窗口 UI 的配色。
「恢复标准 16 色」写入 Campbell 标准预设，「跟随主题」清空覆盖；首次修改某一项时会先保留当前有效主题的其余 15 色。

**字体**通过可搜索下拉框选择：等宽字体排在前面，其它已安装字体也可搜索，每项直接显示该字体的样式。
清除选择则使用系统等宽字体；已有但未被系统枚举到的字体名称会保留。枚举失败时退回文本输入。
`size` 是点，`italic` 取斜体变体：

```json
{ "font": { "family": "Cascadia Mono", "size": 14, "italic": false, "letterSpacing": 0, "lineSpacing": 0 } }
```

**光标**`block` / `bar` / `underline`，`cursorBlink` 让它闪；程序仍可以用 DECSCUSR 覆盖。`cursorImage` 可以指定一张 PNG/JPEG 图片，聚焦时替代任何形状的光标，按单元格等比缩放显示；设置里用系统文件选择器挑图。
**内边距** `padding.x` / `padding.y`（点），**对比度** `minimumContrast`（1–21，0 保持原色），`glow`（0–100）在文字后面画一层同色的模糊光晕，`hideScrollbar` 收起滚动条但保留滚动。

**语言** `lang` 取 `en` 或 `zh`；首次运行（还没有配置文件时）跟随 Windows 的界面语言，
所以中文系统装好就是中文菜单。

**标签页**位于标题栏内，每个标签都有独立关闭按钮；活动、非活动、悬停和按下颜色跟随 `appearance` 及系统外观。
标签、关闭、新建和设置按钮不会触发窗口拖动，标签条空白处可以拖动窗口，系统窗口控制区始终保留。

**鼠标与剪贴板**：`copyOnSelect` 默认 `true`，拖出非空选区并松开鼠标后自动复制；设为 `false` 时仍可用快捷键或菜单手动复制。
单击没有形成选区时不会清空已有剪贴板。`middleClick` 默认 `paste`：桌面上的中键就是粘贴键，程序捕获鼠标也要不到它；
设为 `ignore` 才把中键交给程序（此时程序会按 mouse reporting 收到它）。

**右键**默认是 Germ 自己的菜单；程序启用 mouse reporting（tmux、vim、opencode 这类 TUI）时，右键先归程序：圆盘样式按住 **Shift+右键**才打开 Germ 的菜单，列表样式此时不打开（需要菜单可切到圆盘样式）。`rightClick` 改成 `paste` / `copy` / `copy-or-paste` / `ignore` 则换成一个动作。
`menuStyle` 可选 `radial`（默认）或 `list`。新安装默认只显示复制、粘贴、全选、清屏，其余内置操作可在设置里开启。空间足够时，圆形菜单以此次右键点为圆心，已配置的操作等角排列，
图标和名称位于一体式扇区内，中心 X、外部点击或 Escape 关闭；方向键循环操作，Tab 包含中心按钮。
`menuItems` 按给定顺序列出要显示的内置 ID，未知和重复项会剔除，空结果恢复默认；隐藏项不会自动补回。
`radialSize` 是圆盘的用户最小外径，默认 230 点，配置范围 1–560；几何层把最小外半径提升到当前终端字号，图标、文字和内边距仍可继续撑大实际外径，因此实际外径可以超过 560 点。默认 13 点字号下实际外径为 230 点。它只影响圆形样式。右键点始终是圆心，靠近边缘时只保留窗口内的可见角度，
所有操作仍等角排列：边中显示半圆，角落显示四分之一圆，不平移也不缩放；极端小窗口保留完整圆盘并允许溢出，焦点项置顶，键盘仍可到达全部操作，不降级为列表。
圆盘文字严格使用终端当前实际字号，包括 `Ctrl+=` / `Ctrl+-` 的临时缩放；只有无效字号回退到 13 点。
`radialPadding` 是扇区内容到边界的最小留白，默认 8 点，范围 0–64；0 表示无额外留白。它同时参与中心与扇区间隔、径向安全空间和文字两侧留白，空间不足时实际外径自动扩展，文字过宽时仍只保留图标。
圆盘不显示悬停 tooltip；文字无法完整放入扇区时只保留图标，不绘制省略号。
菜单打开状态独立于终端重绘：标题或输出刷新不会把它关掉；Escape、点击外部、选择动作或切换标签页会正常关闭，关闭后终端恢复键盘焦点。

| 菜单项 | 快捷键 | 说明 |
| --- | --- | --- |
| 新建标签页 | Ctrl+Shift+T | 在同一个目录再开一个会话 |
| 关闭标签页 | Ctrl+Shift+W | 结束该会话的进程 |
| （分隔线） | | |
| 复制 | Ctrl+Shift+C | 没有选中内容时禁用 |
| 粘贴 | Ctrl+Shift+V | 程序要求时带括号粘贴 |
| 全选 | | |
| 清屏 | | 备用屏（vim、less）里不可用 |
| （分隔线） | | |
| 放大字号 / 缩小字号 / 还原字号 | Ctrl+= / Ctrl+- / Ctrl+0 | 只影响当前视图 |
| （分隔线） | | |
| 设置 | Ctrl+, | 打开设置面板 |

## 设置面板

标签栏右端的齿轮、右键菜单的「设置」或 `Ctrl+,` 打开设置面板：配置文件里的每一项都有对应的控件，
左侧分类（通用 / 外观 / 字体 / 终端 / Shell / 关于），顶部可以按名字搜索。「关于」列出 Germ 版本、Go 运行时版本，以及一张开源组件表（名称 / 版本 / 许可 / 官网）；每一项许可证都能展开看协议原文，同样的文本也随包放在 `germ.exe` 旁边的 `THIRD_PARTY_NOTICES.txt`。

改动**立即保存**到配置文件；主题、ANSI 色板、字体、边距、对比度、鼠标与右键行为、界面语言**立即生效**，
光标、回滚缓冲、Shell 路径这类会话创建时才读取的项标注了「对新会话生效」。
面板里改和手改 JSON 等价，未知值与越界数字同样会被自愈规则夹回合法范围。

「终端」分类可设置滚轮速度与方向、选中后自动复制和中键行为；「右键」后可选择菜单样式、调整圆盘大小和内边距、显示或隐藏十个内置操作（默认只开启复制、粘贴、全选、清屏）、上移/下移可见项并恢复默认操作。
隐藏项仍留在编辑器中；显示后可排序。恢复默认还原操作及顺序（复制、粘贴、全选、清屏），不改变菜单样式、圆盘大小、内边距或右键行为。
所有修改立即保存并生效。

## MCP 外部控制

Germ 窗口默认内嵌一个 MCP 服务，外部 AI 或自动化程序可以列出并操作会话、向终端输入、读取屏幕、调整字号、读写设置，以及查询可用的 shell 和主题。

先正常启动 Germ，再在 MCP 客户端里添加一个 stdio 服务（把命令换成 `germ.exe` 的实际路径）：

```json
{
  "mcpServers": {
    "germ": {
      "command": "C:\\tools\\germ.exe",
      "args": ["-mcp"]
    }
  }
}
```

`germ -mcp` 本身不会再开窗口，它只把客户端的 stdio 桥接到正在运行的 Germ。默认端点文件是 `%APPDATA%/germ/mcp.json`；使用 `-config` 或 `GERM_CONFIG` 指定配置时，端点文件是该配置旁边的 `mcp.json`，桥接命令也要带同一个 `-config` 或环境变量。窗口退出后端点文件会删除。

| 工具 | 作用 |
| --- | --- |
| `sessions_list` | 列出会话编号、标题、目录、退出状态和当前活动项 |
| `session_new` | 新建会话并返回它的编号 |
| `session_close` | 按编号关闭会话 |
| `session_activate` | 切换到指定会话 |
| `session_send` | 向会话输入文本，`enter: true` 时补回车 |
| `session_read` | 读取指定会话的屏幕与回滚文本 |
| `session_zoom` | 对指定会话执行 `in` / `out` / `reset` 字号操作 |
| `settings_get` | 读取当前生效的全部设置 |
| `settings_set` | 用 `patch` 部分 JSON 对象修改、保存并应用设置 |
| `settings_open` | 打开图形化设置面板 |
| `shells_list` | 列出本机发现的 shell |
| `themes_list` | 列出可用的 Ghostty 主题 |

例如，把字体改为 16 点并立即保存，调用 `settings_set` 的参数是：

```json
{ "patch": { "font": { "size": 16 } } }
```

圆形菜单也可以通过同一工具调整：

```json
{ "patch": { "menuStyle": "radial", "radialSize": 440, "radialPadding": 12, "menuItems": ["copy", "paste", "new-tab", "settings"] } }
```

服务只监听本机，桥接程序自动从端点文件取令牌；不要把该文件分享给他人。设置里的「MCP」页有外部控制开关、监听地址（`host:port`，端口 0 自动挑，仍然只绑回环）、令牌，以及一键重新生成令牌的按钮；令牌为空时首次启动生成并写入设置文件，改完下次启动生效。`GERM_MCP=off` 可临时关闭一次运行；端点文件因目录权限等原因写不进去时，Germ 会在 stderr 说明，窗口本身仍正常运行；受限环境里可把 `GERM_CONFIG` 指到可写目录下的配置文件。

## 键位

| 按键 | 作用 |
| --- | --- |
| Ctrl+Shift+T | 新建标签页 |
| Ctrl+Shift+W | 关闭当前标签页 |
| Ctrl+Tab / Ctrl+Shift+Tab | 下一个 / 上一个标签页 |
| Ctrl+1 .. Ctrl+9 | 跳到第 N 个标签页 |
| Ctrl+Shift+C / Ctrl+Shift+V | 复制 / 粘贴 |
| Ctrl+Insert / Shift+Insert | 复制 / 粘贴（Git Bash 习惯） |
| Ctrl+= / Ctrl+- / Ctrl+0 | 放大 / 缩小 / 还原字号 |
| Ctrl+, | 打开设置面板 |
| 鼠标中键 | 默认粘贴，可用 `middleClick` 配置 |
| 右键 | 上面的菜单 |

## 配置

默认位置 `%APPDATA%/germ/config.json`（可用 `GERM_CONFIG` 覆盖，`germ -write-config` 生成一份当前默认值，
`germ -dump-config` 看实际生效的）。全部字段：

```json
{
  "version": 1,
  "shell": "C:/Program Files/Git/bin/bash.exe",
  "args": ["--login", "-i"],
  "dir": "C:/src",
  "env": ["MSYSTEM=MINGW64"],

  "lang": "zh",
  "appearance": "auto",
  "theme": {
    "light": "GitHub Light Default",
    "dark": "Catppuccin Mocha",
    "palette": [
      "#0c0c0c", "#c50f1f", "#13a10e", "#c19c00",
      "#0037da", "#881798", "#3a96dd", "#cccccc",
      "#767676", "#e74856", "#16c60c", "#f9f1a5",
      "#3b78ff", "#b4009e", "#61d6d6", "#ffffff"
    ]
  },
  "font": { "family": "Cascadia Mono", "size": 13, "italic": false, "letterSpacing": 0, "lineSpacing": 0 },
  "cursor": "block",
  "cursorBlink": true,
  "cursorImage": "",
  "rightClick": "menu",
  "copyOnSelect": true,
  "middleClick": "paste",
  "menuStyle": "radial",
  "menuItems": ["copy", "paste", "select-all", "clear"],
  "radialSize": 230,
  "radialPadding": 8,
  "padding": { "x": 6, "y": 4 },
  "hideScrollbar": false,
  "minimumContrast": 4.5,
  "glow": 0,
  "scrollback": 10000,
  "frameRate": 60,
  "redrawRate": 60,
  "wheelSpeed": 1,
  "wheelDirection": "normal",
  "mcpEnabled": true,
  "mcpAddress": "127.0.0.1:0",
  "mcpToken": "",
  "window": { "width": 1180, "height": 760 }
}
```

| 字段 | 取值 | 说明 |
| --- | --- | --- |
| `lang` | `en` `zh` | 界面语言；首次运行跟随系统 |
| `appearance` | `auto` `light` `dark` | `auto` 跟随系统 |
| `theme.name` | Ghostty 主题名 | 两边同色 |
| `theme.light` / `theme.dark` | Ghostty 主题名 | 分开指定，优先于 `name` |
| `theme.palette` | 完整的 16 个 `#RRGGBB` | 空则跟随主题；非法或不完整时整组清空，只覆盖 ANSI 16 色 |
| `font.family` / `size` / `italic` | 字体名 / 点 / 布尔 | 空则用系统等宽字体 |
| `font.letterSpacing` / `lineSpacing` | 0–20 点 | 字间距 / 行间距，加在格子宽度和高度上 |
| `cursor` | `block` `bar` `underline` | 程序可用 DECSCUSR 覆盖 |
| `cursorBlink` | 布尔 | 光标是否闪烁 |
| `cursorImage` | 路径 | PNG/JPEG 图片当方块光标，按单元格等比缩放；空 = 用形状光标 |
| `rightClick` | `menu` `paste` `copy` `copy-or-paste` `ignore` | 见上一节 |
| `copyOnSelect` | 布尔 | 默认 `true`；旧配置省略也为 `true`，显式 `false` 会保留 |
| `clipboardWrite` | 布尔 | 默认 `true`：允许程序用 OSC 52 写系统剪贴板（tmux/vim/ssh 里的复制）；关掉则只有终端自己的选区会进剪贴板 |
| `middleClick` | `paste` `ignore` | 默认 `paste`；mouse reporting 优先，Shift 中键绕过上报 |
| `menuStyle` | `list` `radial` | 仅 `rightClick=menu` 时有效，默认 `radial` |
| `menuItems` | 内置操作 ID 数组 | 显示与顺序；默认 copy、paste、select-all、clear，未知/重复剔除，空结果恢复默认 |
| `radialSize` | 1–560 点 | 用户最小外径，默认 230；最小外半径随当前字号，内容和 padding 可继续扩展，0 恢复默认，手工值不吸附 |
| `radialPadding` | 0–64 点 | 扇区内容的最小留白，默认 8；0 合法并持久化，有限越界值夹回范围，NaN／Inf 回退默认 |
| `padding.x` / `y` | 点 | 网格外留白 |
| `hideScrollbar` | 布尔 | 隐藏滚动条，保留滚动 |
| `minimumContrast` | 0–21 | WCAG 对比度下限，0 保持原色 |
| `glow` | 0–100 | 文字辉光强度，0 关闭 |
| `scrollback` | 行 | 默认 10000 行；任何宽度下都是这个行数。旧版按字节写的文件会在加载时按 120 列换算 |
| `frameRate` | 30–240 Hz | 每秒最多画多少帧，默认 60；显示器刷新率仍是上限，改完下次启动生效 |
| `redrawRate` | 2–240 Hz | 终端输出触发的重绘上限，默认 60；低于这个间隔的输出会合并，最低 2 Hz，立即生效 |
| `wheelSpeed` | 0.1–10 | 滚轮与触控板滚动倍率，默认 1；滚轮、触控板、普通回滚和鼠标上报程序都生效，立即生效 |
| `wheelDirection` | `normal` `inverted` | 滚轮方向，默认 `normal`；`inverted` 反向，立即生效 |
| `mcpEnabled` | 布尔 | 外部控制开关，默认 `true`；改完下次启动生效 |
| `mcpAddress` | `host:port` | 监听地址，默认 `127.0.0.1:0`（自动挑端口）；只绑回环 |
| `mcpToken` | 字符串 | 客户端令牌；空则首次启动生成并保存，可在设置里一键重新生成 |
| `window.width` / `height` | 点 | 初始窗口内容尺寸 |

手改坏了也不会打不开：未知的枚举值回到默认（`lang: "fr"` → `en`），越界数字被夹回合法范围，坏 JSON 只报错不覆盖默认值。

## shell 发现顺序

1. `GERM_SHELL` 环境变量
2. `-shell` 参数
3. 配置文件里的 `shell`
4. Git for Windows（`Program Files/Git`、`LocalAppData/Programs/Git`、scoop，以及 `git.exe` 所在安装的旁支）
5. MSYS2（`C:/msys64` 等，自动判定 UCRT64 / CLANG64 / MINGW64 / MSYS）
6. PATH 上的其它 `bash.exe`（跳过 WSL 的 `System32/bash.exe` 存根）
7. PowerShell，然后 `cmd.exe`，然后 `wsl.exe`

每一步都只做文件系统判断，不启动进程，所以 `-shells` 是瞬时的。

**但「装了这个 bash」不等于「这个 bash 能跑」**：受限令牌下 MSYS2 系的 bash（含 Git Bash）会在初始化时
直接退出（`NtCreateDirectoryObject ... 0xC0000022`）。所以自动选择时 Germ 会**真正试运行**每个 bash——
非交互、立即退出、不开窗口——第一个能正常启动的生效；都不能启动就退回 **cmd.exe**，
并在 stderr 打印跳过了谁、为什么。显式指定的 shell（`GERM_SHELL`、`-shell`、配置里的 `shell`）
不做探测、不做静默替换，坏了就如实报错。

## 目录结构

```
main.go                      命令行、配置、启动窗口与 MCP 服务
internal/shell               发现 shell、构造环境（MSYSTEM 等）
internal/shell/probe.go      启动前试运行 bash，不能跑则退回 cmd
internal/app                 窗口：标签栏、终端视图、右键菜单、键位
internal/app/options.go      设置 → nsgo 的字体/主题/光标/右键动作
internal/app/fonts*.go       系统字体枚举、等宽分组与选择器选项；失败退回文本输入
internal/app/settings.go     设置面板：分类、控件绑定、改动即存即用
internal/app/remote.go       提供给外部控制器的会话与设置操作
internal/mcp                 回环 MCP 服务、随机令牌、端点文件与 stdio 桥接
internal/config              JSON 设置，未知值自愈
internal/messages            界面文案（en / zh）
internal/locale              首次运行跟随系统语言
internal/selfcheck           不开窗口的端到端自检（-selfcheck）
tools/winshot                截图工具（纯 syscall + GDI），按需手动验收
```

## 测试：全部 headless，不开窗口

| 层 | 命令 | 需要桌面吗 |
| --- | --- | --- |
| 纯函数与配置 | `go test ./internal/config ./internal/shell ./internal/locale` | 否 |
| 窗口状态机（注入假会话） | `go test ./internal/app` | 否 |
| 设置映射与菜单结构 | `go test ./internal/app -run "TestFont|TestMenu|TestTheme"` | 否 |
| **右键菜单打开、刷新、关闭与动作** | `go test ./internal/app -run TestContextMenuOpensAndActs` | 否 |
| **NSGo 选区复制、中键与菜单焦点** | `go test -count=1 github.com/nsgo-dev/nsgo/base/terminal -run '^TestGerm'` | 否 |
| **菜单与键盘复制粘贴、焦点恢复** | `go test ./internal/app -run 'Test.*(Clipboard|CopyPaste)'` | 否 |
| **ANSI 16 色与远程配置** | `go test ./internal/app -run 'Test.*(Palette|ConfigPatch)'` | 否 |
| **标题栏标签、配色与按索引关闭** | `go test ./internal/app -run 'Test.*(Tab|TitleBar|CloseSession|CloseActive)'` | 否 |
| **设置面板真的能开** | `go test ./internal/app -run TestSettings` | 否 |
| **每个设置控件都真的能用** | `go test ./internal/app -run TestEverySettingsControl` | 否 |
| **字体搜索、预览、清除与降级** | `go test ./internal/app -run "TestFont|TestNormalizeFonts|TestPlatformFonts"` | 否 |
| **真实终端下换主题不崩** | `go test ./internal/app -run "TestThemeSwitch|TestTitleChangeKeeps"` | 否 |
| **MCP 工具与 stdio 桥接全链路** | `go test ./internal/mcp -v` | 否 |
| 仿真器 + ConPTY + 键盘 | `./germ.exe -selfcheck` | 否 |
| Germ 全部包 | `go test -count=1 -p 1 ./...` | 否 |
| Gio 窗口：快捷键、标签、菜单、设置、主题、滚轮 | `go test ./internal/app -run TestGio` | 否 |

右键那一条用 nsgotest 在**无窗口**的引擎里跑：起一个真实会话，`RightClick("id:terminal")`，
逐个断言 10 个 `germ-menu-*` 项都在；模拟标题刷新后菜单仍在，Escape 能关闭并能再次右键打开；
最后按「新建标签页」，断言 `tab-1` 出现且菜单关闭。列表和圆盘两种样式都会跑，不弹窗、不抢焦点，CI 里可以跑。

`-selfcheck` 在后台起真实 shell、打字、等回显、退出，**不创建任何视图**；退出码 0 就代表整条链路是通的。

跑全量时用 `-p 1`：`internal/app`、`internal/selfcheck`、`internal/mcp` 都会起真实进程，包之间并行会让
会话启动抢不到资源而超时（症状是 `TestContextMenuOpensAndActs` 在整包跑时 15 秒超时、单跑 0.3 秒通过）。

## 已知问题

- **命令行里冒出 `>|govt 0.4.1`**：这是终端对 XTVERSION 查询的应答。应答是 DCS 序列（`ESC P … ESC \\`），
  zsh 的 ZLE 这类行编辑器不解析 DCS，发问的程序一旦先退出，剩下的 `>|govt 0.4.1` 就被当成键入的字面量留在命令行上。
  应答里没有程序认得的终端名，所以 Germ 默认不应答；`GERM_XTVERSION=on` 恢复协议行为（应答照常发给程序）。
- 启动时看到 %BT%the app's directory could not be made: ...\Local\default%BT%：这是用裸 %BT%go build%BT% 编的、没注入应用标识，
  引擎只好按 "default" 建目录。%BT%build.sh%BT% 与 %BT%go tool nsgo build%BT% 都会注入 %BT%dev.germ.terminal%BT%；
  这台机器若仍然拒绝写 %BT%%LocalAppData%%BT%，这条只是警告，窗口照常打开。
- **本仓库的验证环境**（受限令牌的沙箱）里，Git for Windows 与 MSYS2 的 bash 起不来：
  `NtCreateDirectoryObject(\BaseNamedObjects\msys-2.0S5-...): 0xC0000022`。
  这不是 Germ 的问题：**不经过 Germ 直接运行同一个 bash.exe 也报一模一样的错**。
  同一环境下 cmd.exe、PowerShell 和另一个 bash（niubash 5.3.20）都能跑通，
  Germ 的 ConPTY + 渲染 + 键盘 + 右键菜单链路由此得到验证。
- **PowerShell 5.1（zh-CN 控制台）**：一条本地化错误信息会以 OEM 代码页字节混进 UTF-8 流，
  行首多出 `ưm` 之类的乱码，于是自检判它不通过。PowerShell 7 与 cmd.exe 不受影响。
- 打包默认同时产出 arm64 与 x64；不需要 arm64 时把 `nsgo.yaml` 的 `build.targets` 改成 `[windows_x64]`。
- 尚未做：窗口尺寸记忆、分屏、拖拽标签、SSH 远程会话（nsgo 的 `Options.Conn` 已支持，接上即可）。

## 致谢与许可

| 组件 | 版本 | 许可 | 官网 |
| --- | --- | --- | --- |
| [Gio](https://gioui.org) | v0.10.3 | Unlicense OR MIT | https://gioui.org |
| [govt](https://github.com/mengzhuo/govt) | v0.8.0 | MIT | https://github.com/mengzhuo/govt |
| [nsgo](https://github.com/nsgo-dev/nsgo) | v0.7.0 | Apache-2.0 | https://github.com/nsgo-dev/nsgo |
| [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | v1.9.1 | MIT / Apache-2.0 | https://github.com/modelcontextprotocol/go-sdk |
| [Ghostty](https://ghostty.org)（主题集与格式） | 内置 | MIT | https://ghostty.org |
| [Lucide](https://lucide.dev)（图标） | 内置 | ISC | https://lucide.dev |

性能方法论来自 [mengzhuo/go-performance-skills](https://github.com/mengzhuo/go-performance-skills)：先测量、后改动，见 `docs/performance.md`。

Germ 本身是 MIT 许可；见 [LICENSE](LICENSE)。
