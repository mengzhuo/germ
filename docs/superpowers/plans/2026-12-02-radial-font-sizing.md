# 圆盘菜单字号联动 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking. 当前项目禁止子代理；全部步骤在当前会话完成。

**Goal:** 让圆盘菜单使用当前终端字号推导文字、图标和最小外径，同时保留用户尺寸、边缘扇区和既有交互。

**Architecture:** 几何层集中规范化字号并计算所有尺寸，保留默认字号包装函数以避免无关调用改动。打开菜单时从活动 `terminal.Ref` 读取即时字号，未挂载时回退配置；resize 只使用布局中保存的字号和用户最小外径重建可见扇区。

**Tech Stack:** Go、nsgo `core` / `terminal`、nsgotest、标准库 `math`；不新增依赖。

## Global Constraints

- `CGO_ENABLED=0` 是项目前提；不得引入 cgo、`import "C"` 或新模块。
- 所有自动化验证必须 headless；不得打开 GUI 或自动截图。
- 不修改机器设置、nsgo vendor、生产终端仿真器、配置版本或 JSON 字段。
- `radialSize` 配置仍夹到 280–560；它表示用户最小外径，实际外径可以因字号超过 560。
- 菜单文字夹在 10–24 点，仅影响菜单；不回写配置，不改变终端实际字号。
- 保留全圆、半圆、四分之一圆、完整标签或隐藏标签、主题、禁用状态和键盘行为。
- 注释与标识符使用英文，README 和说明文档使用中文。
- 当前目录不是 Git 仓库；不要初始化 Git、创建提交或分派子代理。

---

### Task 1: 字号驱动的纯几何布局

**Files:**
- Modify: `internal/app/menu_radial_geometry.go:11-117,161-171`
- Test: `internal/app/menu_radial_test.go:55-128,239-251`

**Interfaces:**
- Produces: `normalizeRadialTextSize(size float64) float64`
- Produces: `newRadialLayoutWithFontSize(origin core.Point, count int, diameter, fontSize float64) radialLayout`
- Produces: `newRadialLayoutInWindowWithFontSize(origin core.Point, count int, diameter, fontSize float64, window core.Size) radialLayout`
- Retains: `newRadialLayout(origin, count, diameter)` 和 `newRadialLayoutInWindow(origin, count, diameter, window)` 作为默认 13 点包装函数。
- Produces: `radialLayout.MinimumDiameter float64`，保存夹到 280–560 的用户最小外径；`Diameter` 保存实际外径。

- [x] **Step 1: 写入按新公式失败的测试**

用下面两个测试替换 `TestRadialGeometrySizesScaleContent`，并新增 `radialDrawnIconSizes` 辅助函数：

```go
func TestRadialGeometryFontSizeControlsMetrics(t *testing.T) {
	for _, tc := range []struct {
		name        string
		fontSize    float64
		diameter    float64
		wantText    float64
		wantIcon    float64
		wantMinimum float64
		wantDiameter float64
	}{
		{name: "below minimum", fontSize: 4, diameter: 280, wantText: 10, wantIcon: 18, wantMinimum: 280, wantDiameter: 360},
		{name: "default and 280", fontSize: 13, diameter: 280, wantText: 13, wantIcon: 24, wantMinimum: 280, wantDiameter: 480},
		{name: "default and 400", fontSize: 13, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 480},
		{name: "default and 437", fontSize: 13, diameter: 437, wantText: 13, wantIcon: 24, wantMinimum: 437, wantDiameter: 480},
		{name: "default and 560", fontSize: 13, diameter: 560, wantText: 13, wantIcon: 24, wantMinimum: 560, wantDiameter: 560},
		{name: "sixteen", fontSize: 16, diameter: 280, wantText: 16, wantIcon: 29, wantMinimum: 280, wantDiameter: 580},
		{name: "maximum", fontSize: 24, diameter: 280, wantText: 24, wantIcon: 40, wantMinimum: 280, wantDiameter: 800},
		{name: "above maximum", fontSize: 72, diameter: 560, wantText: 24, wantIcon: 40, wantMinimum: 560, wantDiameter: 800},
		{name: "fractional user minimum", fontSize: 10, diameter: 437, wantText: 10, wantIcon: 18, wantMinimum: 437, wantDiameter: 437},
		{name: "zero", fontSize: 0, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 480},
		{name: "negative", fontSize: -8, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 480},
		{name: "NaN", fontSize: math.NaN(), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 480},
		{name: "infinite", fontSize: math.Inf(1), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := newRadialLayoutWithFontSize(core.Point{X: 400, Y: 300}, 10, tc.diameter, tc.fontSize)
			if !closeFloat(layout.TextSize, tc.wantText) || !closeFloat(layout.IconSize, tc.wantIcon) {
				t.Fatalf("text/icon = %v/%v, want %v/%v", layout.TextSize, layout.IconSize, tc.wantText, tc.wantIcon)
			}
			if !closeFloat(layout.MinimumDiameter, tc.wantMinimum) || !closeFloat(layout.Diameter, tc.wantDiameter) {
				t.Fatalf("minimum/diameter = %v/%v, want %v/%v", layout.MinimumDiameter, layout.Diameter, tc.wantMinimum, tc.wantDiameter)
			}
			wantCloseRadius := math.Max(22, 1.25*tc.wantIcon)
			if !closeFloat(layout.CloseRadius, wantCloseRadius) ||
				!closeFloat(layout.InnerRadius, wantCloseRadius+math.Max(6, tc.wantIcon/3)) ||
				!closeFloat(layout.CloseIconSize, 0.85*tc.wantIcon) ||
				!closeFloat(layout.IconTop, 0.90*tc.wantIcon) ||
				!closeFloat(layout.TextBaseline, 0.75*tc.wantIcon) {
				t.Fatalf("derived geometry does not match the icon metrics: %+v", layout)
			}
		})
	}
}

func TestRadialGeometryTextWidthUsesIconMetrics(t *testing.T) {
	for _, fontSize := range []float64{10, 13, 24} {
		layout := newRadialLayoutWithFontSize(core.Point{X: 600, Y: 400}, 10, 280, fontSize)
		contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
		textRadius := contentRadius + 0.60*layout.IconSize
		padding := math.Max(8, layout.IconSize/3)
		for i, sector := range layout.Sectors {
			wantWidth := math.Max(0, 2*textRadius*math.Sin((sector.End-sector.Start)/2)-2*padding)
			if !closeFloat(sector.TextWidth, wantWidth) {
				t.Errorf("font %v sector %d text width = %v, want %v", fontSize, i, sector.TextWidth, wantWidth)
			}
			measure := func(text string) float64 { return float64(utf8.RuneCountInString(text)) * layout.TextSize }
			const label = "Reset text size"
			fitted := fitRadialText(label, sector.TextWidth, measure)
			if fitted != "" && fitted != label {
				t.Errorf("font %v sector %d fitted %q is neither complete nor hidden", fontSize, i, fitted)
			}
			if fitted == label && measure(fitted) > sector.TextWidth+0.001 {
				t.Errorf("font %v sector %d label exceeds its width", fontSize, i)
			}
		}
	}
}

func radialDrawnIconSizes(t *testing.T, app *nsgotest.App) (float64, float64) {
	t.Helper()
	var scales []float32
	for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
		if op.Kind == core.DrawScale && op.X == op.Y {
			scales = append(scales, op.X)
		}
	}
	if len(scales) < 2 {
		t.Fatalf("recorded only %d icon scales", len(scales))
	}
	return float64(scales[0]) * 24, float64(scales[len(scales)-1]) * 24
}
```

用下面的测试替换 `TestRadialIconsScaleWithDiameter`。它明确断言默认 13 点对应 24 点动作图标和 20.4 点关闭图标，不再按直径反推图标：

```go
func TestRadialIconsFollowDefaultFontMetrics(t *testing.T) {
	for _, diameter := range []float64{280, 560} {
		t.Run(fmt.Sprintf("diameter-%v", diameter), func(t *testing.T) {
			cfg := config.Default()
			cfg.MenuStyle, cfg.RadialSize = config.MenuStyleRadial, diameter
			cfg.MenuItems = []string{"new-tab"}
			a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
				return &fakeSession{lastOpt: o}, nil
			}})
			t.Cleanup(a.Close)
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a.cx = cx
				a.rev = core.NewSignal(cx, 0)
				a.menuOpen = core.NewSignal(cx, true)
				return a.radialOverlay(cx, &tab{}, core.Point{X: 600, Y: 400})
			}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
			app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
			var iconAt, textAt radialPoint
			var foundIcon, foundText bool
			for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
				switch {
				case op.Kind == core.DrawTranslate && !foundIcon:
					iconAt, foundIcon = radialPoint{X: float64(op.X), Y: float64(op.Y)}, true
				case op.Kind == core.DrawFillText && !foundText:
					textAt, foundText = radialPoint{X: float64(op.X), Y: float64(op.Y)}, true
				}
			}
			actionIcon, closeIcon := radialDrawnIconSizes(t, app)
			if !closeFloat(actionIcon, 24) || !closeFloat(closeIcon, 20.4) {
				t.Errorf("action/close icons = %v/%v, want 24/20.4", actionIcon, closeIcon)
			}
			layout := newRadialLayout(core.Point{X: 600, Y: 400}, 1, diameter)
			content := layout.Sectors[0].Content
			wantIcon := radialPoint{X: content.X - layout.IconSize/2, Y: content.Y - layout.IconTop}
			if !foundIcon || !closeFloat(iconAt.X, wantIcon.X) || !closeFloat(iconAt.Y, wantIcon.Y) {
				t.Errorf("action icon origin = %+v (found %v), want %+v", iconAt, foundIcon, wantIcon)
			}
			if !foundText || !closeFloat(textAt.Y, content.Y+layout.TextBaseline) {
				t.Errorf("label baseline = %v (found %v), want %v", textAt.Y, foundText, content.Y+layout.TextBaseline)
			}
		})
	}
}
```

默认圆盘从 400 增至 480 后，把 `TestRadialWindowLayoutChangesAnglesContinuously` 中空间充足的横坐标从 200 改为 240，保持该用例原本的“空间充足”意图：

```go
comfortable := newRadialLayoutInWindow(core.Point{X: 240, Y: 400}, 10, 400, window)
```

- [x] **Step 2: 运行测试并确认因缺少新接口而失败**

Run: `go test ./internal/app -run 'TestRadialGeometryFontSizeControlsMetrics|TestRadialGeometryTextWidthUsesIconMetrics' -count=1`

Expected: FAIL，编译错误包含 `undefined: newRadialLayoutWithFontSize`。

- [x] **Step 3: 实现统一几何公式**

把 `radialTextSize` 常量替换为：

```go
const radialDefaultTextSize = 13.0
```

在 `radialLayout` 中增加用户最小外径：

```go
type radialLayout struct {
	Center          radialPoint
	MinimumDiameter float64
	Diameter        float64
	OuterRadius     float64
	InnerRadius     float64
	CloseRadius     float64
	TextSize        float64
	IconSize        float64
	IconTop         float64
	TextBaseline    float64
	CloseIconSize   float64
	FullCircle      bool
	Sectors         []radialSector
}
```

用下面的实现替换 `newRadialLayout`，保留原函数作为默认字号包装：

```go
func normalizeRadialTextSize(size float64) float64 {
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		return radialDefaultTextSize
	}
	return min(max(size, 10), 24)
}

// newRadialLayout uses Germ's default font size for geometry-only callers.
func newRadialLayout(origin core.Point, count int, diameter float64) radialLayout {
	return newRadialLayoutWithFontSize(origin, count, diameter, radialDefaultTextSize)
}

// newRadialLayoutWithFontSize creates equal annular sectors; the first bisector points up.
func newRadialLayoutWithFontSize(origin core.Point, count int, diameter, fontSize float64) radialLayout {
	if count < 1 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	minimumDiameter := min(max(diameter, config.RadialSizeMin), config.RadialSizeMax)
	textSize := normalizeRadialTextSize(fontSize)
	iconSize := math.Min(40, math.Ceil(1.8*textSize))
	diameter = math.Max(minimumDiameter, 20*iconSize)
	center := radialFromCore(origin)
	outer := diameter / 2
	closeRadius := math.Max(22, 1.25*iconSize)
	inner := closeRadius + math.Max(6, iconSize/3)
	step := 2 * math.Pi / float64(count)
	layout := radialLayout{
		Center: center, MinimumDiameter: minimumDiameter, Diameter: diameter, OuterRadius: outer,
		InnerRadius: inner, CloseRadius: closeRadius,
		TextSize: textSize, IconSize: iconSize,
		IconTop: 0.90 * iconSize, TextBaseline: 0.75 * iconSize, CloseIconSize: 0.85 * iconSize,
		FullCircle: true, Sectors: make([]radialSector, count),
	}
	layout.fillSectors(-math.Pi/2-step/2, 3*math.Pi/2-step/2)
	return layout
}
```

保留 `fillSectors` 的扇区构造，仅把内容半径、文字半径和宽度部分改为以下完整函数：

```go
// fillSectors distributes every action over one contiguous visible arc.
func (layout *radialLayout) fillSectors(start, end float64) {
	count := len(layout.Sectors)
	step := (end - start) / float64(count)
	contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
	textRadius := contentRadius + 0.60*layout.IconSize
	textPadding := math.Max(8, layout.IconSize/3)
	for i := 0; i < count; i++ {
		mid := start + (float64(i)+0.5)*step
		sectorStart, sectorEnd := mid-step/2, mid+step/2
		var polygon []radialPoint
		if layout.FullCircle && count == 1 {
			mid = -math.Pi / 2
			for j := 0; j < 32; j++ {
				polygon = append(polygon, radialPolar(layout.Center, layout.OuterRadius, float64(j)*2*math.Pi/32))
			}
			sectorStart, sectorEnd = -math.Pi, math.Pi
		} else {
			gap := math.Min(2*math.Pi/180, step/8)
			sectorStart += gap / 2
			sectorEnd -= gap / 2
			segments := max(2, int(math.Ceil((sectorEnd-sectorStart)/(math.Pi/12))))
			for j := 0; j <= segments; j++ {
				angle := sectorStart + (sectorEnd-sectorStart)*float64(j)/float64(segments)
				polygon = append(polygon, radialPolar(layout.Center, layout.OuterRadius, angle))
			}
			// A straight inner chord keeps the collision polygon convex.
			polygon = append(polygon,
				radialPolar(layout.Center, layout.InnerRadius, sectorEnd),
				radialPolar(layout.Center, layout.InnerRadius, sectorStart))
		}
		textWidth := math.Max(0, 2*textRadius*math.Sin((sectorEnd-sectorStart)/2)-2*textPadding)
		if layout.FullCircle && count == 1 {
			textWidth = layout.OuterRadius
		}
		layout.Sectors[i] = radialSector{
			Polygon: polygon, Content: radialPolar(layout.Center, contentRadius, mid),
			Start: sectorStart, End: sectorEnd, TextWidth: textWidth,
		}
	}
}
```

用下面的实现替换 `newRadialLayoutInWindow`，保留默认字号包装和原有可见角裁剪：

```go
// newRadialLayoutInWindow uses Germ's default font size for geometry-only callers.
func newRadialLayoutInWindow(origin core.Point, count int, diameter float64, window core.Size) radialLayout {
	return newRadialLayoutInWindowWithFontSize(origin, count, diameter, radialDefaultTextSize, window)
}

// newRadialLayoutInWindowWithFontSize keeps the click fixed and removes only hidden angles.
func newRadialLayoutInWindowWithFontSize(origin core.Point, count int, diameter, fontSize float64, window core.Size) radialLayout {
	layout := newRadialLayoutWithFontSize(origin, count, diameter, fontSize)
	start, end, ok := radialVisibleArc(layout, window)
	if !ok || end-start >= 2*math.Pi-0.000001 {
		return layout
	}
	layout.FullCircle = false
	layout.fillSectors(start, end)
	return layout
}
```

- [x] **Step 4: 运行圆盘测试并确认通过**

Run: `go test ./internal/app -run 'TestRadial|TestFitRadialText' -count=1`

Expected: PASS；需要仿真器 DLL 的真实视图用例在 DLL 不可加载时按现有约定跳过。

- [x] **Step 5: 运行整个 app 包回归**

Run: `go test ./internal/app -count=1`

Expected: PASS，无旧的 `diameter / 400` 内容比例断言残留。

---

### Task 2: 打开圆盘时读取当前终端字号

**Files:**
- Modify: `internal/app/menu_radial.go:1-8,222-225`
- Test: `internal/app/menu_radial_test.go`

**Interfaces:**
- Consumes: `newRadialLayoutWithFontSize` 和 `radialDrawnIconSizes`。
- Produces: `radialFontSize(tb *tab, configured float64) float64`，有效即时字号优先，否则返回配置值。

- [x] **Step 1: 写入即时缩放和配置回退测试**

新增以下测试。第一条通过真实无窗口终端视图发送 `ctrl+=`，第二条使用未挂载的 `tab{}` 验证配置回退：

```go
func TestRadialOverlayUsesCurrentTerminalFontSize(t *testing.T) {
	a, app := startRadialUI(t)
	app.Press("id:germ-menu-close")
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	app.Focus("id:terminal")
	app.Key("ctrl+=")
	app.Settle()
	var current float64
	app.Post(func() {
		tb, err := a.tabAt(0)
		if err == nil && tb.ref != nil {
			current = float64(tb.ref.FontSize())
		}
	})
	if current != 14 {
		t.Fatalf("current terminal font size = %v, want 14 after ctrl+=", current)
	}
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	actionIcon, _ := radialDrawnIconSizes(t, app)
	if want := math.Ceil(1.8 * current); !closeFloat(actionIcon, want) {
		t.Fatalf("action icon = %v, want %v from the current terminal font", actionIcon, want)
	}
}

func TestRadialOverlayFallsBackToConfiguredFontSize(t *testing.T) {
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleRadial
	cfg.RadialSize = 280
	cfg.Font.Size = 16
	cfg.MenuItems = []string{"new-tab"}
	a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
		return &fakeSession{lastOpt: o}, nil
	}})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.cx = cx
		a.rev = core.NewSignal(cx, 0)
		a.menuOpen = core.NewSignal(cx, true)
		return a.radialOverlay(cx, &tab{}, core.Point{X: 600, Y: 400})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	actionIcon, closeIcon := radialDrawnIconSizes(t, app)
	if !closeFloat(actionIcon, 29) || !closeFloat(closeIcon, 24.65) {
		t.Fatalf("action/close icons = %v/%v, want 29/24.65 from configured 16-point text", actionIcon, closeIcon)
	}
}
```

- [x] **Step 2: 运行测试并确认旧接线失败**

Run: `go test ./internal/app -run 'TestRadialOverlayUsesCurrentTerminalFontSize|TestRadialOverlayFallsBackToConfiguredFontSize' -count=1`

Expected: FAIL；即时字号用例得到 24 而非 26，配置回退用例得到 24 而非 29。仿真器不可加载时第一条按现有约定跳过，第二条仍必须失败。

- [x] **Step 3: 接入当前字号并保留配置回退**

在 `menu_radial.go` 的 import 中加入 `math`，并增加：

```go
func radialFontSize(tb *tab, configured float64) float64 {
	if tb != nil && tb.ref != nil {
		size := float64(tb.ref.FontSize())
		if size > 0 && !math.IsNaN(size) && !math.IsInf(size, 0) {
			return size
		}
	}
	return configured
}
```

把 `radialOverlay` 原有的 `actions`、`layout`、`state` 三行替换为以下四行，从下一行 `state.offsets = ...` 开始的原有代码逐字保留：

```go
cfg := a.config()
actions := configuredMenuActions(a.menuActions(tb), cfg.MenuItems)
layout := newRadialLayoutWithFontSize(origin, len(actions), cfg.RadialSize, radialFontSize(tb, cfg.Font.Size))
state := &radialMenuState{app: a, actions: actions, layout: layout, stopAnimation: func() {}}
```

- [x] **Step 4: 运行新增测试并确认通过**

Run: `go test ./internal/app -run 'TestRadialOverlayUsesCurrentTerminalFontSize|TestRadialOverlayFallsBackToConfiguredFontSize' -count=1`

Expected: PASS，或仅真实仿真器用例因 DLL 不可加载而明确跳过；配置回退用例必须 PASS。

- [x] **Step 5: 运行整个 app 包回归**

Run: `go test ./internal/app -count=1`

Expected: PASS。

---

### Task 3: resize 保留字号和用户最小外径

**Files:**
- Modify: `internal/app/menu_radial_physics.go:24-35`
- Test: `internal/app/menu_radial_test.go:605-643`

**Interfaces:**
- Consumes: `radialLayout.MinimumDiameter`、`radialLayout.TextSize` 和 `newRadialLayoutInWindowWithFontSize`。
- Retains: `radialMotion.Resize(size core.Size)` 的签名和零偏移行为。

- [x] **Step 1: 把 resize 测试改为 24 点字号和 437 点用户最小外径**

完整替换 `TestRadialMotionResizeIsImmediateAndStable`：

```go
func TestRadialMotionResizeIsImmediateAndStable(t *testing.T) {
	var motion *radialMotion
	draws := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		layout := newRadialLayoutWithFontSize(core.Point{X: 12, Y: 12}, 10, 437, 24)
		value := core.NewSignalFunc(cx, make([]radialPoint, 10), nil)
		motion = newRadialMotion(cx, value, layout)
		motion.Resize(core.Size{Width: 1200, Height: 800})
		return core.Canvas{
			TestID: "motion-probe", Style: core.Style{Width: core.Pt(1200), Height: core.Pt(800)},
			Draw: func(d *core.Drawing, size core.Size) { value.Get(); draws++ },
		}
	})
	app.Settle()
	before := draws
	app.Advance(50 * time.Millisecond)
	app.Settle()
	if draws != before {
		t.Fatal("static edge placement kept producing animation frames")
	}
	app.Post(func() { motion.Resize(core.Size{Width: 800, Height: 600}) })
	app.Settle()
	origin := core.Point{X: 12, Y: 12}
	size := core.Size{Width: 800, Height: 600}
	wantLayout := newRadialLayoutInWindowWithFontSize(origin, 10, 437, 24, size)
	wantOffsets := make([]radialPoint, 10)
	if got := motion.Offsets(); !reflect.DeepEqual(got, wantOffsets) {
		t.Fatalf("resize offsets = %+v, want zeros", got)
	}
	if !reflect.DeepEqual(motion.layout, wantLayout) {
		t.Fatal("resize did not preserve the current font and user minimum diameter")
	}
	if motion.layout.TextSize != 24 || motion.layout.IconSize != 40 ||
		motion.layout.MinimumDiameter != 437 || motion.layout.Diameter != 800 {
		t.Fatalf("resize lost font metrics: %+v", motion.layout)
	}
	app.Post(motion.Stop)
	app.Settle()
	motion.Resize(core.Size{Width: 640, Height: 480})
	if !motion.stopped || !reflect.DeepEqual(motion.Offsets(), wantOffsets) || !reflect.DeepEqual(motion.layout, wantLayout) {
		t.Fatal("Stop did not leave the last visible arc undisturbed")
	}
}
```

- [x] **Step 2: 运行测试并确认 resize 丢失字号**

Run: `go test ./internal/app -run TestRadialMotionResizeIsImmediateAndStable -count=1`

Expected: FAIL，`resize did not preserve the current font and user minimum diameter`。

- [x] **Step 3: 只使用已保存的布局参数重建**

把 `Resize` 中的布局重建行改为：

```go
m.layout = newRadialLayoutInWindowWithFontSize(
	radialToCore(m.layout.Center), len(m.layout.Sectors),
	m.layout.MinimumDiameter, m.layout.TextSize, size,
)
```

不得在这里重读配置或 `terminal.Ref.FontSize()`。

- [x] **Step 4: 运行 resize 与边缘布局回归**

Run: `go test ./internal/app -run 'TestRadialMotionResizeIsImmediateAndStable|TestRadialWindowLayout|TestRadialEdgeLayout' -count=1`

Expected: PASS。

---

### Task 4: 设置说明、格式化和完整验证

**Files:**
- Modify: `internal/messages/messages.go:169-170,258-259`
- Modify: `README.md:136-140,287-290`
- Format: `internal/app/menu_radial_geometry.go`, `internal/app/menu_radial.go`, `internal/app/menu_radial_physics.go`, `internal/app/menu_radial_test.go`

**Interfaces:**
- Retains: 配置字段名、数值范围和所有菜单接口；只更新用户可见说明。

- [x] **Step 1: 同步中英文最小外径说明**

英文消息改为：

```go
RadialSize:     "Radial diameter",
RadialSizeNote: "Minimum outer diameter in points, 280–560; larger terminal text expands it automatically. Typed values are not snapped.",
```

中文消息改为：

```go
RadialSize:     "圆盘大小",
RadialSizeNote: "最小外径，280–560 点；终端字号增大时自动扩展，手工输入不吸附步长。",
```

README 第 138 行改为：

```markdown
`radialSize` 是圆盘的用户最小外径，默认 400 点，配置范围 280–560；实际外径会随当前终端字号自动扩展，因此可以超过 560 点。它只影响圆形样式。右键点始终是圆心，靠近边缘时只保留窗口内的可见角度，
```

README 字段表中的 `radialSize` 行改为：

```markdown
| `radialSize` | 280–560 点 | 用户最小外径，默认 400；字号增大时实际外径自动扩展，0 恢复默认，范围内手工值不吸附 |
```

- [x] **Step 2: 格式化所有修改过的 Go 文件**

Run: `gofmt -w internal/app/menu_radial_geometry.go internal/app/menu_radial.go internal/app/menu_radial_physics.go internal/app/menu_radial_test.go`

Expected: 命令成功，无输出。

- [x] **Step 3: 运行完整测试和静态检查**

Run: `go test ./...`

Expected: PASS；只允许现有 DLL 条件触发的明确跳过。

Run: `go vet ./...`

Expected: PASS，无输出。

Run: `test -z "$(go list -deps . | grep cgo)"`

Expected: PASS，无 cgo 依赖输出。

- [x] **Step 4: 标准构建和进程自检**

Run: `./build.cmd`（Windows CMD 或 PowerShell 中使用 `.\build.cmd`）

Expected: 构建成功，应用标识注入完成，`ghostty-vt.dll` 位于 `germ.exe` 旁边。

Run: `./germ.exe -selfcheck`

Expected: 退出码 0；按既有规则，发现到的前 6 个 shell 任一跑通即通过，逐项失败原因保留在输出中。

- [x] **Step 5: 最终复查**

确认 `README.md` 不再把 `radialSize` 描述为固定外径，代码不再用 `diameter / 400` 推导文字或图标。不得宣称像素外观已经人工验证；本次证据仅限几何、绘制操作、无窗口交互、构建和进程自检。
