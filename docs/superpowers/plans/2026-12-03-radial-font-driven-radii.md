# 圆盘半径完全由字号驱动 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking. 当前项目禁止子代理；全部步骤在当前会话完成，不执行 Git 提交。

**Goal:** 中心关闭圆与整个圆盘的最小尺度由当前字号驱动，取消固定 22 点、280 点和 20 倍图标限制，并把 `radialSize` 默认值改为 230。

**Architecture:** 配置层只负责用户最小外径的默认值和 1–560 点存储范围；几何层将用户外径与 `2 * textSize` 合并为实际最小外径，再用内容和 padding 撑到安全尺寸。中心圆同时容纳字号尺度和关闭图标，现有 `WithMetrics` 接口、resize 和边缘布局不变。

**Tech Stack:** Go、nsgo `core` / `ui`、nsgotest、标准库 `math`；不新增依赖。

## Global Constraints

- `CGO_ENABLED=0`；不得引入 cgo、新模块或修改终端仿真器。
- 所有验证必须 headless，不打开 GUI、不自动截图。
- 不修改机器设置、nsgo vendor 或 Git 历史；不初始化或提交仓库，不分派子代理。
- `radialSize` 默认 230，0 和 NaN 恢复默认，正数存储范围 1–560；几何层最小直径再提升到 `2 * textSize`。
- 中心圆半径为 `max(textSize, closeIconSize/2)`，其中 `closeIconSize = 0.85 * iconSize`。
- 保留实时字号、`radialPadding`、完整显示或隐藏文字、边缘可见弧和 resize metrics 行为。
- 注释与标识符英文，README 和说明文档中文。

---

### Task 1: 默认 230 与可缩小配置范围

**Files:**
- Modify: `internal/config/config.go:20-27`
- Test: `internal/config/config_test.go:145-210`
- Modify: `internal/messages/messages.go` 的英文和中文 `RadialSizeNote`

**Interfaces:**
- Produces: `RadialSizeMin = 1.0`、`RadialSizeDefault = 230.0`，`RadialSizeMax = 560.0` 不变。
- Retains: `Default()`、`Normalize()`、`Config.RadialSize` 的签名与 JSON 名称。
- Consumes: 设置面板现有 `Min: config.RadialSizeMin`，无需新增控件或分支。

- [x] **Step 1: 更新默认值与规范化失败测试**

把 `TestRadialMenuDefaults` 中的默认外径断言改为 230。把 `TestRadialMenuStyleAndSizeNormalize` 的用例表替换为：

```go
tests := []struct {
	style string
	size  float64
	wantS string
	wantN float64
}{
	{style: "", size: 0, wantS: "list", wantN: 230},
	{style: "pie", size: 100, wantS: "list", wantN: 100},
	{style: "radial", size: 1, wantS: "radial", wantN: 1},
	{style: "radial", size: 0.5, wantS: "radial", wantN: 1},
	{style: "radial", size: -2, wantS: "radial", wantN: 1},
	{style: "radial", size: 900, wantS: "radial", wantN: 560},
	{style: "radial", size: 437, wantS: "radial", wantN: 437},
	{style: "list", size: 280, wantS: "list", wantN: 280},
	{style: "radial", size: math.NaN(), wantS: "radial", wantN: 230},
	{style: "radial", size: math.Inf(1), wantS: "radial", wantN: 560},
	{style: "radial", size: math.Inf(-1), wantS: "radial", wantN: 1},
}
```

测试文件已经导入 `math`，无需增加 import。

- [x] **Step 2: 运行配置测试并确认旧默认值导致失败**

Run: `go test ./internal/config -run 'TestRadialMenuDefaults|TestRadialMenuStyleAndSizeNormalize' -count=1`

Expected: FAIL；默认值仍为 400，100 被夹到 280，负数也未夹到 1。

- [x] **Step 3: 修改配置常量和双语范围说明**

在 `internal/config/config.go` 中使用：

```go
RadialSizeMin     = 1.0
RadialSizeDefault = 230.0
RadialSizeMax     = 560.0
```

`Normalize()` 已有 0／NaN 回退及 `min(max(...))` 夹取，无需新增判断。英文说明改为：

```go
RadialSizeNote: "Minimum outer diameter in points, 1–560; the current terminal font and content expand it automatically. Typed values are not snapped.",
```

中文说明改为：

```go
RadialSizeNote: "最小外径，1–560 点；当前终端字号和内容会自动扩展，手工输入不吸附步长。",
```

- [x] **Step 4: 运行配置包回归**

Run: `go test ./internal/config -count=1`

Expected: PASS；旧配置中的合法值保留，默认 230，小正数不再被固定抬到 280。

---

### Task 2: 字号驱动的中心圆与外圆几何

**Files:**
- Modify: `internal/app/menu_radial_geometry.go:79-105`
- Test: `internal/app/menu_radial_test.go:55-157,786-828`

**Interfaces:**
- Retains: `newRadialLayoutWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64) radialLayout`。
- Retains: `radialLayout.MinimumDiameter`、`CloseRadius`、`CloseIconSize`、`OuterRadius` 和 `Diameter` 字段。
- Consumes: Task 1 的 `RadialSizeMin` / `RadialSizeDefault` / `RadialSizeMax`。

- [x] **Step 1: 更新几何期望并增加紧凑圆盘失败测试**

在 `TestRadialGeometryFontSizeControlsMetrics` 中使用以下用例；无效字号仍回退 13：

```go
{name: "below minimum", fontSize: 4, diameter: 280, wantText: 4, wantIcon: 8, wantMinimum: 280, wantDiameter: 280},
{name: "default and 230", fontSize: 13, diameter: 230, wantText: 13, wantIcon: 24, wantMinimum: 230, wantDiameter: 230},
{name: "default and 280", fontSize: 13, diameter: 280, wantText: 13, wantIcon: 24, wantMinimum: 280, wantDiameter: 280},
{name: "default and 437", fontSize: 13, diameter: 437, wantText: 13, wantIcon: 24, wantMinimum: 437, wantDiameter: 437},
{name: "default and 560", fontSize: 13, diameter: 560, wantText: 13, wantIcon: 24, wantMinimum: 560, wantDiameter: 560},
{name: "sixteen", fontSize: 16, diameter: 280, wantText: 16, wantIcon: 29, wantMinimum: 280, wantDiameter: 280},
{name: "maximum", fontSize: 24, diameter: 280, wantText: 24, wantIcon: 40, wantMinimum: 280, wantDiameter: 280},
{name: "above maximum", fontSize: 72, diameter: 560, wantText: 72, wantIcon: 40, wantMinimum: 560, wantDiameter: 560},
{name: "fractional user minimum", fontSize: 10, diameter: 437, wantText: 10, wantIcon: 18, wantMinimum: 437, wantDiameter: 437},
{name: "zero", fontSize: 0, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
{name: "negative", fontSize: -8, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
{name: "NaN", fontSize: math.NaN(), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
{name: "infinite", fontSize: math.Inf(1), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
```

把中心半径期望改为：

```go
wantCloseRadius := math.Max(tc.wantText, 0.85*tc.wantIcon/2)
```

保留 `CloseRadius >= CloseIconSize/2` 的隐式安全断言，并新增：

```go
func TestRadialGeometryCompactDiskUsesFontDrivenMinima(t *testing.T) {
	layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 10, 1, 4, 0)
	if !closeFloat(layout.CloseRadius, 4) || !closeFloat(layout.MinimumDiameter, 8) {
		t.Fatalf("font-driven minima = close %v, diameter %v; want 4/8", layout.CloseRadius, layout.MinimumDiameter)
	}
	wantOuter := 18.2 // close 4 + iconTop 7.2 + baseline 6 + text descent 1
	if !closeFloat(layout.OuterRadius, wantOuter) || !closeFloat(layout.Diameter, 36.4) {
		t.Fatalf("compact outer/diameter = %v/%v, want %v/36.4", layout.OuterRadius, layout.Diameter, wantOuter)
	}
	if layout.CloseRadius < layout.CloseIconSize/2 {
		t.Fatal("the compact center clips its close icon")
	}
}
```

在 `TestRadialGeometryConfigurablePadding` 中把固定外半径下界 240 改为默认字号和 400 点用户外径对应的 200：

```go
wantOuter := math.Max(200, layout.InnerRadius+2*tc.want+contentHeight)
```

在 `TestRadialMotionResizeIsImmediateAndStable` 中把最终 `Diameter` 期望从 800 改为 437；其余 32 点字号、19 点 padding 和 437 点最小外径断言保持不变。

- [x] **Step 2: 运行几何测试并确认旧固定倍率导致失败**

Run: `go test ./internal/app -run 'TestRadialGeometry|TestRadialMotionResizeIsImmediateAndStable' -count=1`

Expected: FAIL；中心圆仍有 22 点下限，默认 230 和 24 点字号用例仍被 `20 * iconSize` 撑大，resize 仍得到 800。

- [x] **Step 3: 实现字号驱动的几何公式**

保留 `newRadialLayoutWithMetrics` 的 count 和各项输入规范化，把核心计算替换为：

```go
minimumDiameter := min(max(diameter, config.RadialSizeMin), config.RadialSizeMax)
textSize := normalizeRadialTextSize(fontSize)
minimumDiameter = math.Max(minimumDiameter, 2*textSize)
padding = normalizeRadialPadding(padding)
iconSize := math.Min(40, math.Ceil(1.8*textSize))
closeIconSize := 0.85 * iconSize
closeRadius := math.Max(textSize, closeIconSize/2)
iconTop := 0.90 * iconSize
textBaseline := 0.75 * iconSize
inner := closeRadius + padding
contentHeight := iconTop + textBaseline + textSize/4
outer := math.Max(minimumDiameter/2, inner+2*padding+contentHeight)
step := 2 * math.Pi / float64(count)
layout := radialLayout{
	Center: radialFromCore(origin), MinimumDiameter: minimumDiameter, Diameter: 2 * outer,
	OuterRadius: outer, InnerRadius: inner, CloseRadius: closeRadius,
	Padding: padding, TextSize: textSize, IconSize: iconSize,
	IconTop: iconTop, TextBaseline: textBaseline, CloseIconSize: closeIconSize,
	FullCircle: true, Sectors: make([]radialSector, count),
}
layout.fillSectors(-math.Pi/2-step/2, 3*math.Pi/2-step/2)
return layout
```

不得保留 `math.Max(22, ...)` 或 `20 * iconSize`。窗口可见弧和 `radialMotion.Resize` 不改签名，也不重读配置或终端。

- [x] **Step 4: 运行圆盘与设置回归**

Run: `go test ./internal/app -run 'TestRadial|TestFitRadialText|TestMenuSettings' -count=1`

Expected: PASS；真实终端用例实际执行或仅因既有 DLL 条件明确跳过，边缘和 resize 行为保持。

---

### Task 3: 文档、格式化与交付验证

**Files:**
- Modify: `README.md` 的圆盘行为、配置示例和字段表
- Format: `internal/config/config.go`, `internal/config/config_test.go`, `internal/messages/messages.go`, `internal/app/menu_radial_geometry.go`, `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: Task 1–2 的最终配置和几何行为。
- Produces: 与实现一致的用户文档和重新构建的 Windows x64 可执行文件／安装包。

- [x] **Step 1: 更新 README**

圆盘行为段明确写出：

```markdown
`radialSize` 是圆盘的用户最小外径，默认 230 点，配置范围 1–560；几何层把最小外半径提升到当前终端字号，图标、文字和内边距仍可继续撑大实际外径，因此实际外径可以超过 560 点。默认 13 点字号下实际外径为 230 点。它只影响圆形样式。
```

配置示例改为 `"radialSize": 230`。字段表改为：

```markdown
| `radialSize` | 1–560 点 | 用户最小外径，默认 230；最小外半径随当前字号，内容和 padding 可继续扩展，0 恢复默认，手工值不吸附 |
```

MCP 非默认示例 440 保持不变。

- [x] **Step 2: 格式化并运行完整测试和静态检查**

Run:

```sh
gofmt -w internal/config/config.go internal/config/config_test.go internal/messages/messages.go internal/app/menu_radial_geometry.go internal/app/menu_radial_test.go
go test -count=1 ./...
go vet ./...
go list -deps -f '{{if .CgoFiles}}{{.ImportPath}}: {{.CgoFiles}}{{end}}' .
```

Expected: gofmt、vet 和 cgo 检查无输出；全部测试 PASS，只允许既有 DLL 条件触发的明确跳过；cgo 检查不列出源文件。

- [x] **Step 3: 验证三个构建入口、安装包和进程链路**

依次运行：

```sh
bash build.sh
cmd.exe //c build.cmd
powershell.exe -NoProfile -ExecutionPolicy Bypass -File build.ps1
go tool nsgo build -target windows_x64
./germ.exe -lib
./germ.exe -selfcheck
```

Expected: 三个脚本均输出 `with icon` 并成功暂存 DLL；打包生成 `dist/Germ-0.1.0-windows_x64/Germ.exe` 和 x64 安装包；`-lib` 指向可加载的工作区 DLL；`-selfcheck` 退出码 0。已知受限 shell 的权限／编码失败逐项保留，任一 shell 跑通即符合项目自检约定。

- [x] **Step 4: 最终规格复查**

逐项确认：默认 230；中心圆不再使用 22；整个圆盘不再使用 280 或 20 倍图标下限；4 点字号、1 点用户外径、0 padding 时中心半径为 4、最小直径为 8、内容安全外半径为 18.2；默认 13 点实际外径为 230；resize 保留 32 点字号、19 点 padding 和 437 点外径。不得宣称像素外观已经人工验证。
