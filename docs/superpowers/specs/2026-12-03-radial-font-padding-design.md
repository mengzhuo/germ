# 圆盘菜单实际字号与可调内边距设计

## 背景

圆盘文字当前从终端实际字号取值，但被夹在 10–24 点，因此终端字号超出此范围时不再一致。扇区文字两侧留白使用 `max(8, iconSize/3)`，中心与扇区间隔也使用固定公式，用户无法调整。

本次采用一个独立的 `radialPadding` 设置，并让圆盘文字严格使用终端当前实际字号。终端网格的 `padding.x/y` 不参与圆盘布局。

## 目标

- 圆盘文字与终端当前实际字号一致，包括 Ctrl + / Ctrl - 临时缩放后的值。
- 新增一个同时控制扇区径向和切向最小留白的设置。
- 保留用户最小外径、边缘可见弧、完整标签或隐藏标签、图标比例、主题、键盘和窗口 resize 行为。
- 设置面板、JSON 和 MCP 使用同一份配置，修改后立即生效。

## 非目标

- 不增加独立横向／纵向 padding，不复用终端网格 padding。
- 不改变菜单动作、默认顺序、配置版本或终端实际字号。
- 不重做圆盘视觉样式，不引入新依赖，不修改 nsgo vendor。
- 不让文字缩成其他字号来适应扇区；空间不足时仍完整显示或隐藏文字。

## 配置

新增：

```go
RadialPadding float64 `json:"radialPadding"`
```

字段语义：

- 单位是点，默认 8，合法范围 0–64。
- 它表示扇区内容到边界的最小留白；用户提供更大的圆盘时，实际留白可以更大。
- 0 是合法值，表示无额外留白，不表示恢复默认。
- 缺失字段沿用默认值 8；NaN、Inf 等无效值回退 8；有限越界值夹到 0–64。
- JSON 标签不带 `omitempty`，确保显式配置的 0 保存并重新加载后仍为 0。
- 配置版本保持 1；旧配置缺少该字段时无需迁移。

常量集中在 `internal/config`：`RadialPaddingMin = 0`、`RadialPaddingDefault = 8`、`RadialPaddingMax = 64`。

## 字号规则

`normalizeRadialTextSize` 只处理无效输入：正且有限的字号原样返回；零、负数、NaN、Inf 回退到 13 点。不再把有效字号夹到 10–24 点。

打开圆盘时继续调用 `radialFontSize(tb, cfg.Font.Size)`：有效的 `terminal.Ref.FontSize()` 优先，未挂载或值无效时才使用配置字号。配置自身的合法范围不变。

图标继续按 `min(40, ceil(1.8 × textSize))` 推导；本次只取消文字字号限制，不取消图标上限。标签必须完整放入可用区域才绘制，极端字号或窄扇区可以隐藏标签，但不得把标签改成别的字号。

## 几何布局

新增统一的布局入口：

```go
newRadialLayoutWithMetrics(origin, count, diameter, fontSize, padding)
newRadialLayoutInWindowWithMetrics(origin, count, diameter, fontSize, padding, window)
```

现有 `newRadialLayout`、`newRadialLayoutWithFontSize` 及对应的窗口布局函数保留为默认 8 点 padding 的包装，减少无关调用改动。

`radialLayout` 新增 `Padding float64`，保存规范化后的用户值。布局规则为：

- `textSize` 使用未经 10–24 点夹取的终端实际字号。
- 中心与扇区的间隔改为 `inner = closeRadius + padding`。
- 内容中心仍位于内外半径的中点，保持全圆和边缘扇区的现有定位方式。
- 径向内容估算高度为 `IconTop + TextBaseline + TextSize/4`，其中最后一项覆盖文字下延。外半径至少为 `inner + 2×padding + 该高度`，不足时自动扩大；用户最小外径仍是另一个下界。
- 文字可用宽度仍为文字半径处弦宽减去两侧 padding，即 `max(0, chordWidth - 2×padding)`。
- 单项菜单的现有特殊宽度和完整圆盘处理保持不变。
- 可见弧裁切完成后重新执行同一套扇区布局，因此半圆和四分之一圆使用相同 padding。

打开菜单时由 `radialOverlay` 一次读取配置并传入 `cfg.RadialPadding`。resize 使用布局中已保存的 `TextSize`、`Padding` 和 `MinimumDiameter` 重建可见扇区，不重新读取终端或配置。

## 设置、MCP 与文档

设置面板「右键」分类在「圆盘大小」后增加「圆盘内边距」：

- 使用 `ui.NumberInput`，范围 0–64，步长 1，允许手工输入小数，不吸附步长。
- 仅在 `menuStyle = radial` 时可用，与圆盘大小一致。
- 修改通过现有 `updateConfig` 保存并立即应用。
- 搜索关键词补充「内边距」「间距」和「padding」。
- 恢复默认操作仍只还原操作及顺序，不改变圆盘大小或内边距。

中英文消息和 README 同步说明实际字号、最小留白、0 的语义、范围及自动扩展。README 的配置示例和字段表加入 `radialPadding`。

MCP 的 `settings_get` / `settings_set` 已通用读写 `config.Config`，无需新增工具或专用分支；通过部分 JSON 修改 `radialPadding` 即可，并经过同一套 Normalize 和设置应用流程。

## 异常与边界

- 无效字号不会导致崩溃或零尺寸字体，回退到 13 点。
- padding 的 NaN／Inf 回退默认，负数夹到 0，超过 64 夹到 64。
- padding 为 0 时允许内容接近边界，但不引入负宽度、负半径或 NaN 坐标。
- 极大字号保持原值；标签放不下时隐藏，图标、中心关闭按钮和键盘操作仍可用。
- 圆盘靠近边缘时仍只保留窗口内可见角度，不平移右键圆心。
- resize 保留打开菜单时的字号和 padding；下次打开才读取新的配置或终端字号。

## 验证

采用测试先行：

1. 配置测试覆盖默认值、0、负数、上限、越界、NaN／Inf，以及 0 的 JSON 保存／加载往返。
2. 几何测试覆盖小于和大于原 10–24 范围的精确字号、padding 为 0／8／64、最小外径自动扩展、文字可用宽度和非有限输入。
3. 无窗口绘制测试断言实际终端缩放后的字号和 padding 被使用，文字仍只完整绘制或隐藏。
4. resize 测试使用非默认字号与非默认 padding，断言二者及用户最小外径均被保留。
5. 设置面板测试覆盖新控件的禁用状态、修改保存和立即生效；既有菜单交互测试全部保留。
6. 最后运行 `go test -count=1 ./...`、`go vet ./...`、无 cgo 检查、三个构建脚本、`germ.exe -lib`、`germ.exe -selfcheck` 和 Windows 打包。

所有自动化验证保持 headless，不打开 GUI；像素外观只能由用户人工确认。
