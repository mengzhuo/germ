# 圆盘菜单实际字号与可调内边距 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking. 当前项目禁止子代理；全部步骤在当前会话完成，不执行 Git 提交。

**Goal:** 让圆盘文字严格使用终端当前实际字号，并新增可持久化、可即时调整的 `radialPadding`，统一控制扇区内容的最小留白。

**Architecture:** 配置层负责 `radialPadding` 的默认值、规范化与零值持久化；几何层用统一的 metrics 入口计算字号、padding、半径和文字宽度。打开圆盘时读取一次配置与终端实际字号，resize 只使用布局中保存的值；设置、JSON 与 MCP 继续共用同一份 `config.Config`。

**Tech Stack:** Go、nsgo `core` / `terminal` / `ui`、nsgotest、标准库 `math`；不新增依赖。

## Global Constraints

- `CGO_ENABLED=0` 是项目前提；不得引入 cgo、`import "C"` 或新模块。
- 所有自动化验证必须 headless；不得打开 GUI 或自动截图。
- 不修改机器设置、nsgo vendor、生产终端仿真器或 Git 历史；不初始化或提交仓库，不分派子代理。
- 配置版本保持 1；`radialPadding` 默认 8、范围 0–64，0 是合法值且必须持久化。
- 正且有限的终端实际字号原样用于圆盘文字；只有零、负数、NaN、Inf 回退 13 点。
- 图标仍为 `min(40, ceil(1.8 × textSize))`；文字只完整显示或隐藏，不缩放成其他字号。
- 保留用户最小外径、边缘可见弧、主题、禁用状态、键盘和既有菜单动作。
- resize 保留打开菜单时的字号、padding 和用户最小外径，不重读配置或终端。
- 注释与标识符使用英文，README 和说明文档使用中文。

---

### Task 1: 配置字段、默认值与零值持久化

**Files:**
- Modify: `internal/config/config.go:20-27,99-106,174-193,240-275`
- Test: `internal/config/config_test.go:1-8,143-161,187-226`

**Interfaces:**
- Produces: `RadialPaddingMin`、`RadialPaddingDefault`、`RadialPaddingMax` 常量。
- Produces: `Config.RadialPadding float64`，JSON 名为 `radialPadding`，不带 `omitempty`。
- Consumes: 现有 `Default()`、`Normalize()`、`Save()`、`LoadFile()`，不改变其签名。

- [x] **Step 1: 写入失败的首值、规范化与零值往返测试**

在 `internal/config/config_test.go` 的 import 中加入 `math`，并新增：

```go
func TestRadialPaddingNormalize(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  float64
	}{
		{name: "zero is valid", value: 0, want: 0},
		{name: "fractional", value: 12.5, want: 12.5},
		{name: "negative", value: -1, want: 0},
		{name: "maximum", value: 64, want: 64},
		{name: "above maximum", value: 100, want: 64},
		{name: "NaN", value: math.NaN(), want: 8},
		{name: "positive infinity", value: math.Inf(1), want: 8},
		{name: "negative infinity", value: math.Inf(-1), want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.RadialPadding = tt.value
			cfg.Normalize()
			if cfg.RadialPadding != tt.want {
				t.Fatalf("padding = %v, want %v", cfg.RadialPadding, tt.want)
			}
		})
	}
}

func TestRadialPaddingZeroRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Default()
	want.RadialPadding = 0
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"radialPadding":0`)) {
		t.Fatalf("zero padding was omitted: %s", data)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RadialPadding != 0 {
		t.Fatalf("loaded padding = %v, want explicit zero", got.RadialPadding)
	}
}
```

该测试还使用 `bytes`，因此在 import 中加入 `bytes`。把 `TestRadialMenuDefaults` 的条件改为同时检查默认值：

```go
if cfg.Version != 1 || cfg.MenuStyle != MenuStyleList || cfg.RadialSize != 400 || cfg.RadialPadding != 8 {
	t.Fatalf("defaults = version %d, style %q, size %v, padding %v", cfg.Version, cfg.MenuStyle, cfg.RadialSize, cfg.RadialPadding)
}
```

在 `TestRadialMenuConfigRoundTrip` 中设置并断言一个非默认值：

```go
want.RadialPadding = 12.5
```

把最后的条件改为：

```go
if got.MenuStyle != want.MenuStyle || got.RadialSize != want.RadialSize ||
	got.RadialPadding != want.RadialPadding || !reflect.DeepEqual(got.MenuItems, want.MenuItems) {
	t.Fatalf("round trip = %+v, want menu %+v", got, want)
}
```

- [x] **Step 2: 运行配置测试并确认新字段不存在**

Run: `go test ./internal/config -run 'TestRadialPadding|TestRadialMenuDefaults|TestRadialMenuConfigRoundTrip' -count=1`

Expected: FAIL，编译错误包含 `unknown field RadialPadding` 或 `cfg.RadialPadding undefined`。

- [x] **Step 3: 实现配置常量、字段、默认值与自愈**

在 `internal/config/config.go` 的圆盘常量块中加入：

```go
RadialPaddingMin     = 0.0
RadialPaddingDefault = 8.0
RadialPaddingMax     = 64.0
```

在 `RadialSize` 后加入：

```go
// RadialPadding is the minimum room between radial-sector content and its edges.
// It is not omitempty: an explicit zero must survive a save/load round trip.
RadialPadding float64 `json:"radialPadding"`
```

在 `Default()` 的 `RadialSize` 后加入：

```go
RadialPadding: RadialPaddingDefault,
```

在 `Normalize()` 的 `RadialSize` 规范化后加入：

```go
if math.IsNaN(c.RadialPadding) || math.IsInf(c.RadialPadding, 0) {
	c.RadialPadding = def.RadialPadding
}
c.RadialPadding = min(max(c.RadialPadding, RadialPaddingMin), RadialPaddingMax)
```

不得写成 `if c.RadialPadding == 0 { c.RadialPadding = def.RadialPadding }`，因为 0 是用户明确选择的合法值。

- [x] **Step 4: 运行配置包回归**

Run: `go test ./internal/config -count=1`

Expected: PASS；旧配置缺失字段时由 `Default()` 提供 8，显式 0 的往返测试通过。

---

### Task 2: 字号与 padding 驱动的纯几何布局

**Files:**
- Modify: `internal/app/menu_radial_geometry.go:33-132,177-192`
- Test: `internal/app/menu_radial_test.go:55-121`

**Interfaces:**
- Consumes: Task 1 的 `config.RadialPaddingMin`、`RadialPaddingDefault`、`RadialPaddingMax`。
- Produces: `radialLayout.Padding float64`。
- Produces: `newRadialLayoutWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64) radialLayout`。
- Produces: `newRadialLayoutInWindowWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64, window core.Size) radialLayout`。
- Retains: 原有布局函数作为默认 8 点 padding 的包装。

- [x] **Step 1: 更新旧字号断言并写入 padding 失败测试**

把 `TestRadialGeometryFontSizeControlsMetrics` 中 `below minimum` 的 `wantText` 从 10 改为 4，把 `above maximum` 的 `wantText` 从 24 改为 72，并把派生几何中的内半径断言改为：

```go
!closeFloat(layout.InnerRadius, wantCloseRadius+config.RadialPaddingDefault) ||
```

在 `TestRadialGeometryTextWidthUsesIconMetrics` 中删除固定的 `padding := math.Max(8, layout.IconSize/3)`，文字宽度统一使用 `layout.Padding`：

```go
wantWidth := math.Max(0, 2*textRadius*math.Sin((sector.End-sector.Start)/2)-2*layout.Padding)
```

新增以下测试：

```go
func TestRadialGeometryConfigurablePadding(t *testing.T) {
	for _, tc := range []struct {
		name    string
		padding float64
		want    float64
	}{
		{name: "zero", padding: 0, want: 0},
		{name: "default", padding: 8, want: 8},
		{name: "fractional", padding: 12.5, want: 12.5},
		{name: "maximum", padding: 64, want: 64},
		{name: "negative", padding: -5, want: 0},
		{name: "above maximum", padding: 100, want: 64},
		{name: "NaN", padding: math.NaN(), want: 8},
		{name: "infinite", padding: math.Inf(1), want: 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 10, 400, 13, tc.padding)
			if !closeFloat(layout.Padding, tc.want) || !closeFloat(layout.InnerRadius, layout.CloseRadius+tc.want) {
				t.Fatalf("padding/inner = %v/%v, want %v/%v", layout.Padding, layout.InnerRadius, tc.want, layout.CloseRadius+tc.want)
			}
			contentHeight := layout.IconTop + layout.TextBaseline + layout.TextSize/4
			wantOuter := math.Max(240, layout.InnerRadius+2*tc.want+contentHeight)
			if !closeFloat(layout.OuterRadius, wantOuter) || !closeFloat(layout.Diameter, 2*wantOuter) {
				t.Fatalf("outer/diameter = %v/%v, want %v/%v", layout.OuterRadius, layout.Diameter, wantOuter, 2*wantOuter)
			}
			for i, sector := range layout.Sectors {
				contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
				textRadius := contentRadius + 0.60*layout.IconSize
				wantWidth := math.Max(0, 2*textRadius*math.Sin((sector.End-sector.Start)/2)-2*tc.want)
				if !closeFloat(sector.TextWidth, wantWidth) {
					t.Errorf("sector %d width = %v, want %v", i, sector.TextWidth, wantWidth)
				}
			}
		})
	}
}
```

- [x] **Step 2: 运行几何测试并确认缺少 metrics 接口**

Run: `go test ./internal/app -run 'TestRadialGeometryFontSizeControlsMetrics|TestRadialGeometryTextWidthUsesIconMetrics|TestRadialGeometryConfigurablePadding' -count=1`

Expected: FAIL，编译错误包含 `undefined: newRadialLayoutWithMetrics` 或 `layout.Padding undefined`。

- [x] **Step 3: 实现统一 metrics 几何入口**

在 `radialLayout` 的 `TextSize` 前加入：

```go
Padding float64
```

把 `normalizeRadialTextSize` 改为：

```go
func normalizeRadialTextSize(size float64) float64 {
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		return radialDefaultTextSize
	}
	return size
}

func normalizeRadialPadding(padding float64) float64 {
	if math.IsNaN(padding) || math.IsInf(padding, 0) {
		return config.RadialPaddingDefault
	}
	return min(max(padding, config.RadialPaddingMin), config.RadialPaddingMax)
}
```

用以下包装和主函数替换现有 `newRadialLayout` / `newRadialLayoutWithFontSize`：

```go
// newRadialLayout uses Germ's default font size and padding for geometry-only callers.
func newRadialLayout(origin core.Point, count int, diameter float64) radialLayout {
	return newRadialLayoutWithMetrics(origin, count, diameter, radialDefaultTextSize, config.RadialPaddingDefault)
}

// newRadialLayoutWithFontSize uses the default padding for compatibility with geometry callers.
func newRadialLayoutWithFontSize(origin core.Point, count int, diameter, fontSize float64) radialLayout {
	return newRadialLayoutWithMetrics(origin, count, diameter, fontSize, config.RadialPaddingDefault)
}

// newRadialLayoutWithMetrics creates equal annular sectors; the first bisector points up.
func newRadialLayoutWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64) radialLayout {
	if count < 1 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	minimumDiameter := min(max(diameter, config.RadialSizeMin), config.RadialSizeMax)
	textSize := normalizeRadialTextSize(fontSize)
	padding = normalizeRadialPadding(padding)
	iconSize := math.Min(40, math.Ceil(1.8*textSize))
	closeRadius := math.Max(22, 1.25*iconSize)
	iconTop := 0.90 * iconSize
	textBaseline := 0.75 * iconSize
	inner := closeRadius + padding
	contentHeight := iconTop + textBaseline + textSize/4
	outer := math.Max(math.Max(minimumDiameter, 20*iconSize)/2, inner+2*padding+contentHeight)
	step := 2 * math.Pi / float64(count)
	layout := radialLayout{
		Center: radialFromCore(origin), MinimumDiameter: minimumDiameter, Diameter: 2 * outer,
		OuterRadius: outer, InnerRadius: inner, CloseRadius: closeRadius,
		Padding: padding, TextSize: textSize, IconSize: iconSize,
		IconTop: iconTop, TextBaseline: textBaseline, CloseIconSize: 0.85 * iconSize,
		FullCircle: true, Sectors: make([]radialSector, count),
	}
	layout.fillSectors(-math.Pi/2-step/2, 3*math.Pi/2-step/2)
	return layout
}
```

在 `fillSectors` 中把：

```go
textPadding := math.Max(8, layout.IconSize/3)
```

改为：

```go
textPadding := layout.Padding
```

保留其余扇区、碰撞多边形和单项菜单逻辑不变。

- [x] **Step 4: 保留窗口布局包装并接入 metrics**

用以下函数替换现有三个窗口布局函数：

```go
// newRadialLayoutInWindow uses Germ's default font size and padding for geometry-only callers.
func newRadialLayoutInWindow(origin core.Point, count int, diameter float64, window core.Size) radialLayout {
	return newRadialLayoutInWindowWithMetrics(origin, count, diameter, radialDefaultTextSize, config.RadialPaddingDefault, window)
}

// newRadialLayoutInWindowWithFontSize uses the default padding for compatibility with geometry callers.
func newRadialLayoutInWindowWithFontSize(origin core.Point, count int, diameter, fontSize float64, window core.Size) radialLayout {
	return newRadialLayoutInWindowWithMetrics(origin, count, diameter, fontSize, config.RadialPaddingDefault, window)
}

// newRadialLayoutInWindowWithMetrics keeps the click fixed and removes only hidden angles.
func newRadialLayoutInWindowWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64, window core.Size) radialLayout {
	layout := newRadialLayoutWithMetrics(origin, count, diameter, fontSize, padding)
	start, end, ok := radialVisibleArc(layout, window)
	if !ok || end-start >= 2*math.Pi-0.000001 {
		return layout
	}
	layout.FullCircle = false
	layout.fillSectors(start, end)
	return layout
}
```

- [x] **Step 5: 运行圆盘几何回归**

Run: `go test ./internal/app -run 'TestRadialGeometry|TestRadialWindowLayout|TestRadialEdgeLayout|TestFitRadialText' -count=1`

Expected: PASS；默认 8 点保持既有默认布局，字号 4 和 72 原样保留，padding 64 可按公式扩大外径。

---

### Task 3: 打开圆盘与 resize 使用同一组 metrics

**Files:**
- Modify: `internal/app/menu_radial.go:224-243`
- Modify: `internal/app/menu_radial_physics.go:24-37`
- Test: `internal/app/menu_radial_test.go:181-248,725-767`

**Interfaces:**
- Consumes: Task 2 的两个 `WithMetrics` 布局函数和 `radialLayout.Padding`。
- Retains: `radialFontSize(tb *tab, configured float64) float64`、`radialMotion.Resize(size core.Size)` 的签名。

- [x] **Step 1: 加强无窗口绘制与 resize 失败测试**

在 `TestRadialOverlayUsesCurrentTerminalFontSize` 的图标断言后增加实际文字字号断言：

```go
foundLabel := false
for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
	if op.Kind == core.DrawFillText && op.Text != "" {
		foundLabel = true
		if !closeFloat(float64(op.Font.Size), current) {
			t.Fatalf("label font size = %v, want current terminal size %v", op.Font.Size, current)
		}
	}
}
if !foundLabel {
	t.Fatal("the one-action radial menu did not draw its label")
}
```

在 `TestRadialOverlayFallsBackToConfiguredFontSize` 的设置中加入：

```go
cfg.RadialPadding = 19
```

在该测试的图标断言后加入：

```go
layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 1, 280, 16, 19)
content := layout.Sectors[0].Content
wantIcon := radialPoint{X: content.X - layout.IconSize/2, Y: content.Y - layout.IconTop}
for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
	if op.Kind == core.DrawTranslate {
		got := radialPoint{X: float64(op.X), Y: float64(op.Y)}
		if !closeFloat(got.X, wantIcon.X) || !closeFloat(got.Y, wantIcon.Y) {
			t.Fatalf("icon origin = %+v, want %+v with padding 19", got, wantIcon)
		}
		break
	}
}
```

在 `TestRadialMotionResizeIsImmediateAndStable` 中，把初始布局和期望布局分别改为：

```go
layout := newRadialLayoutWithMetrics(core.Point{X: 12, Y: 12}, 10, 437, 32, 19)
```

```go
wantLayout := newRadialLayoutInWindowWithMetrics(origin, 10, 437, 32, 19, size)
```

把最终 metrics 断言改为：

```go
if motion.layout.TextSize != 32 || motion.layout.IconSize != 40 || motion.layout.Padding != 19 ||
	motion.layout.MinimumDiameter != 437 || motion.layout.Diameter != 800 {
	t.Fatalf("resize lost font or padding metrics: %+v", motion.layout)
}
```

- [x] **Step 2: 运行新增断言并确认 padding 接线失败**

Run: `go test ./internal/app -run 'TestRadialOverlayUsesCurrentTerminalFontSize|TestRadialOverlayFallsBackToConfiguredFontSize|TestRadialMotionResizeIsImmediateAndStable' -count=1`

Expected: FAIL；打开圆盘的图标位置仍使用默认 8，resize 的布局也丢失 19 点 padding。真实终端用例仅在 DLL 不可加载时按既有约定跳过。

- [x] **Step 3: 打开菜单时传入配置 padding**

把 `radialOverlay` 中的布局行改为：

```go
layout := newRadialLayoutWithMetrics(origin, len(actions), cfg.RadialSize, radialFontSize(tb, cfg.Font.Size), cfg.RadialPadding)
```

配置仍只在打开时读取一次，不在绘制函数中重复读取。

- [x] **Step 4: resize 使用布局保存的 padding**

把 `radialMotion.Resize` 中的布局重建改为：

```go
m.layout = newRadialLayoutInWindowWithMetrics(
	radialToCore(m.layout.Center), len(m.layout.Sectors),
	m.layout.MinimumDiameter, m.layout.TextSize, m.layout.Padding, size,
)
```

不得在这里读取 `a.config()` 或 `terminal.Ref.FontSize()`。

- [x] **Step 5: 运行打开、边缘与 resize 回归**

Run: `go test ./internal/app -run 'TestRadialOverlay|TestRadialWindowLayout|TestRadialEdgeLayout|TestRadialMotion' -count=1`

Expected: PASS，或仅真实仿真器用例因 DLL 不可加载而明确跳过；padding 19 在打开和 resize 后一致。

---

### Task 4: 设置面板、中英文说明与完整验证

**Files:**
- Modify: `internal/app/menu_settings.go:70-103`
- Modify: `internal/messages/messages.go:76-84,166-174,255-263`
- Modify: `internal/app/menu_settings_test.go:11-40,116-121`
- Modify: `internal/app/settings_real_test.go:26`
- Test: `internal/mcp/server_test.go:219-261`
- Modify: `README.md:135-140,163-168,210-214,262-290`
- Format: `internal/config/config.go`, `internal/config/config_test.go`, `internal/app/menu_radial_geometry.go`, `internal/app/menu_radial.go`, `internal/app/menu_radial_physics.go`, `internal/app/menu_radial_test.go`, `internal/app/menu_settings.go`, `internal/app/menu_settings_test.go`, `internal/app/settings_real_test.go`, `internal/messages/messages.go`

**Interfaces:**
- Consumes: `Config.RadialPadding` 及 Task 1 的范围常量。
- Produces: 设置控件 testid `set-radial-padding`，设置项 ID `radial-padding`。
- Retains: MCP `settings_get` / `settings_set` 的通用配置接口，不增加新工具。

- [x] **Step 1: 写入设置面板失败测试**

新增：

```go
func TestMenuSettingsRadialPaddingPersistence(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "terminal")
	if app.Enabled("id:set-radial-padding") {
		t.Fatal("radial padding is enabled for list style")
	}
	choose(t, app, "set-menu-style", 1)
	app.WaitUntil(2*time.Second, func() bool { return app.Enabled("id:set-radial-padding") })
	app.Clear("id:set-radial-padding")
	app.Type("id:set-radial-padding", "0")
	app.Submit("id:set-radial-padding")
	if got := a.config().RadialPadding; got != 0 {
		t.Fatalf("radial padding = %v, want explicit zero", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RadialPadding != 0 {
		t.Fatalf("saved radial padding = %v, want zero", loaded.RadialPadding)
	}
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-padding") })
	if a.config().RadialPadding != 0 {
		t.Fatal("switching presentation erased the padding")
	}
}
```

在 `TestMenuSettingsSearchKeywords` 末尾加入：

```go
app.Find("id:settings-terminal-radial-padding")
```

在 `settings_real_test.go` 的控件 ID 列表中加入 `"set-radial-padding"`。在 `TestMenuSettingsHideShowReorderAndRestore` 设置完圆盘大小后，通过界面设置非默认 padding：

```go
app.Clear("id:set-radial-padding")
app.Type("id:set-radial-padding", "19")
app.Submit("id:set-radial-padding")
```

在恢复默认操作的断言中检查 `a.config().RadialPadding == 19` 与 `loaded.RadialPadding == 19`，证明恢复动作不重置 padding。

在 `internal/mcp/server_test.go` 的 `TestSettingsEndToEnd` 中，把设置 patch 改为：

```go
call(t, cs, "settings_set", map[string]any{
	"patch": map[string]any{"font": map[string]any{"size": 21}, "lang": "zh", "radialPadding": 0},
}, &got)
```

在 `after.Settings` 中加入：

```go
RadialPadding float64 `json:"radialPadding"`
```

把读回断言改为：

```go
if after.Settings.Lang != "zh" || after.Settings.Font.Size != 21 || after.Settings.RadialPadding != 0 {
	t.Fatalf("after the patch: %+v", after.Settings)
}
```

这条协议测试直接证明通用 MCP 接口能把默认 8 改成显式 0，无需修改服务实现。

- [x] **Step 2: 运行设置测试并确认控件不存在**

Run: `go test ./internal/app -run 'TestMenuSettingsRadialPaddingPersistence|TestMenuSettingsSearchKeywords|TestMenuSettingsHideShowReorderAndRestore' -count=1`

Expected: FAIL，找不到 `set-radial-padding` 或 `settings-terminal-radial-padding`。

Run: `go test ./internal/mcp -run TestSettingsEndToEnd -count=1`

Expected: PASS；Task 1 的通用配置字段已经让 MCP 支持显式零值。

- [x] **Step 3: 添加中英文消息与设置控件**

在 `messages.SettingsText` 的 `RadialSizeNote` 后加入：

```go
RadialPadding     string
RadialPaddingNote string
```

英文消息加入：

```go
RadialPadding:     "Radial padding",
RadialPaddingNote: "Minimum room between sector content and its edges, 0–64 points; zero is allowed and larger disks may have more room.",
```

中文消息加入：

```go
RadialPadding:     "圆盘内边距",
RadialPaddingNote: "扇区内容到边界的最小留白，0–64 点；0 表示无额外留白，更大的圆盘实际留白可更大。",
```

在 `menuSettingsItems` 的 `keywords` 中加入 `"内边距", "间距", "padding"`，并在圆盘大小项后插入：

```go
{
	ID: "radial-padding", Title: m.RadialPadding, Description: m.RadialPaddingNote, Keywords: keywords,
	Control: ui.NumberInput{
		Value:    func() float64 { return a.configLive().RadialPadding },
		OnChange: func(value float64) { a.updateConfig(func(c *config.Config) { c.RadialPadding = value }) },
		Min:      config.RadialPaddingMin, Max: config.RadialPaddingMax, Step: 1, NoSnap: true,
		Disabled: func() bool { return a.configLive().MenuStyle != config.MenuStyleRadial },
		Label:    m.RadialPadding, TestID: "set-radial-padding",
	},
},
```

- [x] **Step 4: 更新 README 配置与行为说明**

在圆盘行为段 `radialSize` 说明后增加：

```markdown
圆盘文字严格使用终端当前实际字号，包括 Ctrl + / Ctrl - 的临时缩放；只有无效字号回退到 13 点。
`radialPadding` 是扇区内容到边界的最小留白，默认 8 点，范围 0–64；0 表示无额外留白。它同时参与中心与扇区间隔、径向安全空间和文字两侧留白，空间不足时实际外径自动扩展，文字过宽时仍只保留图标。
```

把设置面板说明改为「调整圆盘大小和内边距」，并明确恢复默认操作不改变这两项。MCP 示例改为：

```json
{ "patch": { "menuStyle": "radial", "radialSize": 440, "radialPadding": 12, "menuItems": ["copy", "paste", "new-tab", "settings"] } }
```

配置示例在 `radialSize` 后加入：

```json
"radialPadding": 8,
```

字段表加入：

```markdown
| `radialPadding` | 0–64 点 | 扇区内容的最小留白，默认 8；0 合法并持久化，有限越界值夹回范围，NaN／Inf 回退默认 |
```

- [x] **Step 5: 格式化并运行设置与完整单元测试**

Run: `gofmt -w internal/config/config.go internal/config/config_test.go internal/app/menu_radial_geometry.go internal/app/menu_radial.go internal/app/menu_radial_physics.go internal/app/menu_radial_test.go internal/app/menu_settings.go internal/app/menu_settings_test.go internal/app/settings_real_test.go internal/messages/messages.go`

Expected: 命令成功，无输出。

Run: `go test -count=1 ./...`

Expected: PASS；只允许既有 DLL 条件触发的明确跳过。

Run: `go vet ./...`

Expected: PASS，无输出。

Run: `go list -deps -f '{{if .CgoFiles}}{{.ImportPath}}: {{.CgoFiles}}{{end}}' .`

Expected: PASS，无 cgo 源文件输出。

- [x] **Step 6: 验证三个构建入口、安装包和进程链路**

依次运行：

```sh
bash build.sh
cmd.exe //c build.cmd
powershell.exe -NoProfile -ExecutionPolicy Bypass -File build.ps1
go tool nsgo build -target windows_x64
./germ.exe -lib
./germ.exe -selfcheck
```

Expected: 三个脚本均输出 `with icon` 并成功暂存 DLL；打包生成 `dist/Germ-0.1.0-windows_x64/Germ.exe` 和 x64 安装包；`-lib` 指向可加载的工作区 DLL；`-selfcheck` 退出码 0。受限环境中 Git Bash、PowerShell、WSL 的已知权限／编码失败逐项保留，任一 shell 跑通即符合项目自检约定。

- [x] **Step 7: 最终规格复查**

逐项确认：字号 4 和 72 不再被改写；终端临时缩放反映到 `DrawFillText`；`radialPadding` 的 0 保存后仍为 0；padding 参与内半径、外半径下界和文字宽度；resize 保留 32 点字号和 19 点 padding；设置禁用状态、搜索、持久化及恢复默认动作均通过；MCP 无需新增分支即可读写该字段。不得宣称像素外观已经人工验证。
