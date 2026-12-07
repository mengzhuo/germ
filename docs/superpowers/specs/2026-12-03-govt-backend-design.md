# Germ govt 后端替换设计

## 目标

生成独立的 `germ-govt.exe`，将终端仿真核心从 libghostty-vt 替换为 `github.com/mengzhuo/govt v0.3.0`。保留现有 `germ.exe`，不覆盖原程序。构建和测试全程使用 `CGO_ENABLED=0`，自动化验证不得打开窗口。

## 已选方案

采用直接替换后端，而不是构建标签并存：这个工作副本中的 Germ 使用 govt，现有 `germ.exe` 二进制保持不变。优先复用 NSGo 已公开的终端行为和 Germ 上层功能，不另写一套窗口或交互。

## 架构

适配边界放在 vendored NSGo 的 `base/terminal/internal/vt`。该层当前集中封装 Ghostty 的终端状态、渲染快照、选择、键盘、鼠标和剪贴板协议。适配后，`base/terminal` 的 `Options`、`Terminal`、`View`、`Ref` 等公开 API 保持不变，Germ 的 `internal/app`、配置、菜单和 MCP 不需要知道底层变化。

继续复用 NSGo 的 ConPTY 进程生命周期和输入队列。govt 只负责解析程序输出、维护终端状态和提供渲染数据；它自带的会话与 ConPTY 实现不接入，避免形成两套互相竞争的生命周期。

## 组件与数据流

1. **终端核心**：`vt.Terminal` 持有 `govt.Terminal`，把现有写入、尺寸、模式、标题、目录、颜色、滚动和文本访问映射到 govt。
2. **渲染快照**：`vt.RenderState` 从 `govt/render.Frame` 生成 NSGo 绘制层需要的行、单元格、样式、光标、调色盘、超链接和选择范围。不可变快照继续受 NSGo 现有终端锁保护。
3. **输入编码**：保留 NSGo 的事件入口，将键、鼠标和粘贴事件转换为 `govt/input` 的事件模型，再交给现有输入队列写入 ConPTY。
4. **选择**：把 NSGo 的网格坐标转换为 govt 的历史坐标，使用 `Revision` 和 `RowID` 绑定选择，避免输出和滚动后选中错误文本。
5. **程序应答**：govt 生成的查询应答通过现有 `Effects.WritePTY` 进入输入队列；标题、响铃和同步输出继续触发 NSGo 已有回调。
6. **启动识别**：`terminal.Load` 不再加载 DLL；`terminal.LibraryPath` 返回明确的 `govt v0.3.0 (pure Go)` 描述，使命令行自检不谎称加载了 Ghostty。

## 功能边界

保留普通文本、UTF-8、宽字符与组合字符、16/256/RGB 颜色、样式、主屏／备用屏、滚动历史、resize/reflow、超链接、键盘协议、鼠标、括号粘贴和进程退出的现有入口。

govt v0.3.0 没有提供的 Kitty 图形、完整 Ghostty VT 状态序列化和部分扩展效果使用明确的兼容降级：图像为空、不可恢复的状态镜像返回空结果、无效操作返回 false 或空值。不得把这些降级描述为完整支持。主题切换不得因为缺失扩展而崩溃。

## 错误处理

- 无效尺寸继续夹到合法范围，不触发 panic。
- 已释放终端和空快照的访问返回安全的零值。
- 不支持的扩展保持无操作或明确失败，不向程序伪造成功应答。
- 构建或测试失败时先修复适配层，不通过启用 cgo、打开窗口或修改机器配置绕过。

## 构建

通过 `go tool nsgo build -target windows_x64 -installers=false` 保留 `nsgo.yaml` 的应用标识、版本、图标和发布参数。将打包产物复制为工作区根目录的 `germ-govt.exe`，不覆盖 `germ.exe`，也不要求旁边存在 `ghostty-vt.dll`。

## 验证

- 为适配层添加文本、颜色、宽字符、滚动、resize、键盘、粘贴、选择和释放后的安全访问测试。
- 运行 Germ 现有单元测试和 headless UI 测试，保持菜单、主题、复制粘贴和标签页行为可验证。
- 检查 `go list -deps` 不包含 cgo 文件。
- 运行 `./germ-govt.exe -lib`、`-shells` 和 `-selfcheck`，确认实际报告 govt、发现 shell 并完成真实 ConPTY 回显。
- 不宣称 Ghostty 完全兼容；tmux 和复杂程序仍需后续录制字节流差分验证。
