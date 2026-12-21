> 历史记录：这份审计写于 Gio 窗口重写之前，引用的 NSGo 窗口层及 vendor 路径已移除。

# 内存审计：上游改进点与本仓库还能做的事（2026-12-18）

这份文档只记录有 profile 数字支撑的点。最完整的测量过程在
[docs/performance.md](performance.md) 的「2026-12-18：TUI 刷新时的堆分配」；行号对应本仓库当前
vendored nsgo v0.7.0 / govt v0.8.0（`e01e49b`）。

## 先看结论

- `-memprofile` 的 18:39 快照：`heap_alloc` 2.7 MB、`heap_sys` 95.8 MB、`heap_idle` 91.1 MB、
  `total_alloc` 235 MB、`num_gc` 32。**活的对象只有约 3 MB**；大头是已释放但没还给系统的 heap 页，
  再加上栈 / Direct2D / COM 等非 Go 内存。
- `redrawRate=10` 保留，不再往下调；`SetMemoryLimit` 相关代码在 `e01e49b` 全部删掉
  （32 MiB 曾让 `num_gc` 到 4745、`peak_working_set` 到 183.7 MB，是失败实验）。
- 19:06 启动的无 Memlimit 进程（`redrawRate=10`）到 19:10 仍到 `WorkingSet64=198.2 MB`、
  `PeakWorkingSet64=203.6 MB`、`PrivateMemorySize64=247.3 MB`（PowerShell `Get-Process`）。
  所以「分配量从 40 GB 降到几百 MB」并没有自动变成更低的驻留内存，这点不能对外说成已解决。
- 18:39 的 222.31 MB sampled allocation 里，按函数看前三组是：canvas pool 冷 miss 约 63.7 MB
  （`Drawing.op` 49.76 + `withPath` 13.96）、动画 ops 的两次整表复制 43.1 MB
  （`changedCanvases.func1` 28.25 + `CanvasOps` 14.82）、文字布局 34.5 MB（`plainLayout`，其中
  `textFormat` 23）。这三组约 141 MB / 222 MB，是下一步最值得动的本地项。

## 上游需要改进的点：nsgo

### N1. COM 包装的 variadic `uintptr` 调用让每个调用点都逃逸一个参数 slice（高）

- 位置：`vendor/github.com/nsgo-dev/nsgo/internal/platform/windows/com.go:73` 的 `call(method int, args ...uintptr)`，
  以及 `com_amd64.go` 的 `callPoint` / `callSize` / `callRange`。`//go:uintptrescapes` 加上可变参数，
  调用方写的 `o.call(m, a, b)` 就会在堆上构造 `[]uintptr`。
- 证据：16:35 profile 里 `comObject.callPoint` 单独 473 MB（占 19%）；`canvasPlayer.brush` 282 MB；
  `pathGeometry` 146 MB。18:39（已打本地补丁后）仍有 `painter.send` 7.5 MB 等处待迁。
- 本地已做原型（7e4db63、ebe6dde）：`sync.Pool` 的 `[16]uintptr` + 固定参数函数的 `call1/call2/call3`、
  `callPoint1`。临时 `testing.AllocsPerRun(200)`（假 vtbl，`GetCurrentProcessId`）实测：
  `call(0,a,a,a)` 1.0 alloc/op → `call3` 0.0；`call1` 0.0。
- 上游建议：给 COM 包装一套免 variadic slice 的调用约定（生成固定参数方法，或由调用者提供可复用参数缓冲），
  把 `//go:uintptrescapes` 的逃逸范围限制在真正需要的指针上，而不是每个调用点。

### N2. `Drawing.FillRect` / `StrokeRect` 每个矩形 `new(Path)`（高）

- 位置：`internal/driver/canvas.go:1738`，`Path.Rect` 一次只加一个 op。
- 证据：16:24 profile `Path.op` 1.46 GB；16:35 `withPath` 2.94 GB。
- 本地已做（6b9286e）：每个 `Drawing` 带一个 scratch `rectPath`，`FillPath` 把 ops 拷贝走后复用其容量；
  新增 `rect_path_reuse_test.go`。上游可直接采用；或者让矩形不走 Path。

### N3. 动画 canvas 的 ops 缓冲被整表复制两次（高）

- 位置：`internal/platform/windows/canvas.go:142` 的 `changedCanvases`：
  `c.last, c.spare = append(c.spare[:0], ops...), last`；同文件 `changedCanvases` 前一行先调用
  `animator.CanvasOps`（`internal/driver/animator.go:825`），后者还会 `append(c.ops[:0], d.Ops...)` 一份。
- 证据：18:39 `changedCanvases.func1` 28.25 MB、`Animator.CanvasOps` 14.82 MB。
- 上游建议：Animator 内维护双缓冲并按「上一个/当前 ops」交换所有权，`changedCanvases` 就无需再复制一份；
  或让 `CanvasOps` 写入调用者给出的 buffer，再直接比较两份。只改变存储所有权，不改 damage 语义。

### N4. 无绑定 slot 时丢掉 `acanvas` 的 `c.ops`（中）

- 位置：`internal/driver/animator.go:756` 的 `BindCanvas` 遇 `len(slots)==0` 会 `delete(a.canvases, view)`；
  下一帧又新建 `&acanvas{}`，丢掉 `c.ops` 的容量。
- 证据：16:35 profile `CanvasOps` 579 MB，修复后 19.6 MB。本地已做（6b9286e）：保留 acanvas，
  `slots=nil` 时 `CanvasOps` 直接返回 `d.Ops`，`ChangedCanvases` 跳过无 slot 项。上游可直接采用。

### N5. Canvas pool 冷 miss 的 `Drawing` 从零容量开始成长（高，待本地实验）

- 位置：`core/canvas.go:169-190` `maxCanvasPool` / `nextDrawing`：miss 时 `driver.NewPooledDrawing` 是空画布。
- 证据：18:39 只有 4 次 miss（hits 184），但 `Drawing.op` 49.76 MB + `withPath` 13.96 MB；
  18:44 是 40 次 miss（hits 204）并计 40 次 grow。ops/path 的 append 从 0 开始反复翻倍，
  一次 miss 能把整个画布的容量成本重新付一遍。
- 建议：`nextDrawing` 新增 Drawing 时从同 node 已有 drawing 的 `cap(Ops)` / path 容量初始化（或单独保留一个
  容量模板）；同时把 `grow` 的命名/口径改清楚（`len(pool)<max` 不等于池没满，它是「还允许扩容」）。

### N6. 每个文字 draw 都新建 DirectWrite TextFormat（高）

- 位置：`internal/platform/windows/canvas.go:1114` `plainLayout` 每次 `textFormat(font)`；
  `text.go:455` `textFormat` 每次 `dwCreateTextFormat`、查询 fallback、axis，用完 `release`。
- 证据：18:39 `plainLayout` cum 34.5 MB，其中 `textFormat` 23 MB；`utf16.Encode([]rune(text))` 另有分配。
- 建议：按 `driver.Font`（family/size/weight/italic/fallback/axis）缓存不可变 TextFormat；
  不要在缓存对象上每次 `formatSetWordWrapping`（建缓存时设一次即可）；文本 UTF-16 转换用可复用 buffer。
  若同一文本在连续帧重复，TextLayout 也可做有界 cache（先测命中率再决定）。

### N7. 每次 fill/text 都创建 `c.paint(func…)` 闭包（中）

- 位置：`canvasPlayer.text` 1040 行附近和 `fill` 的 `c.paint(func(dc *comObject, base matrix) {...})`。
- 证据：18:39 `canvasPlayer.fill.func1` 7.5 MB、`canvasPlayer.text.func1` 6.5 MB。
- 本地已经把 `geometry` 的闭包改成 `addGeometry`（6b9286e），同样手法可用于 text/fill：
  把回调改成对 player 的方法 + 参数，或让 `paint` 接收 struct/枚举。

### N8. nsgo 适配层用 `Screen.HistoryRow` 深拷贝读屏（中）

- 位置：`base/terminal/internal/vt/terminal.go:608/639/688/692` `historyRef`、`ScreenRowText`、`ScreenRowWraps`、`cell`；
  以及 `semantic.go` 的 `ScreenRowInfo`。`govt.Screen.HistoryRow` 会复制整行 `[]Cell` 并对每个 cell 做
  `Combining.Clone()`（`vendor/github.com/mengzhuo/govt/history.go:81`）。
- 证据：16:58 profile `govt.(*Screen).HistoryRow` 61 MB，调用方是 ScreenRowWraps 23.7 / ScreenRowText 17.7 /
  cell 10.1 / historyRef 9.6 MB。
- 本地已做（ebe6dde）：这些只读访问改用已有的 `HistoryRowRef`（与 `render.FrameBuffer` 同样的借用语义），
  这些分配从 top 消失。上游应对齐；并在 profile 里保留 `Screen.HistoryRow` 一项作为回归检查。

### N9. `RenderState` 用 `render.Tracker.Capture` 而不是 FrameBuffer（中，govt + nsgo 两边）

- 位置：`base/terminal/internal/vt/render.go:15/35`（本地现在是 `govtrender.BufferedTracker`）；
  上游的 `govt/render/render.go:236` 的 `Tracker.Capture` 走 `capture()`，每次 make 新 `Rows`、`Cells`、`Dirty`。
- 证据：16:35 `captureInto` 1.42 GB、`govt.Screen.HistoryRow` 0.77 GB；govt 已经有 `FrameBuffer`，
  但 Tracker 不用它。本地在 govt 新增 `render.BufferedTracker`（双 FrameBuffer 轮换，帧只保到两次 capture）。
- 上游建议：正式提供带明确生命周期的可复用 Tracker（或文档明说 Tracker 不能复用）；并让 `Diff` 不再
  每次都 `make(Dirty)`。本地原型可直接合并；注意现有 `Tracker` 测试要求旧帧在多帧后仍可读，所以不能直接把
  `Tracker` 改成复用，要保留旧类型或改契约。

### N10. 零碎的每帧文本/字体分配（低，但加起来 ~14 MB）

- 18:39：`syscall.UTF16FromString` 6 MB、`windows.fallbackNames` 5 MB、`driver.FontFamilies` 3 MB。
- 建议：font family / fallback 名列表按 font key 缓存；UTF-16 输入放在带 buffer 的转换函数里。
  这些是较独立的低风险上游 PR。

### N11. 其它待确认（未测，不列数字）

- `render.Diff` 的 `Dirty` slice 每 capture 都 make；`FrameBuffer.Capture` 只能全 dirty，不能按 diff 复用。
- `RenderState.RowCells`（18:39 7 MB）与 `frame.buildRow` 的行文字/换行计算仍有小分配，但没有拆到单行调用。
- `canvasPlayer.geometry` 的闭包、`bezierSegment`、`pathGeometry` 回调在本地已经改了一部分（7e4db63）；
  上游可以验收同款改动。

## 上游需要改进的点：govt

1. **`render.Tracker` 不可复用**（N9）：`Tracker.Capture` 每次都 `capture()` 分配 rows/cells；已有的
   `FrameBuffer` 没被用上。建议提供官方的 buffered tracker，或给 `Tracker` 加一个明确不同生命周期的方法。
2. **`Screen.HistoryRow` 是唯一方便的行读取 API，且默认深拷贝**（N8）：`HistoryRowRef` 存在但调用者需
   自己保持「下一次 mutation 前用完」。建议补一个只读的 `RowText` / 属性读取 API（或把 ref 的生效期
   做成显式 borrow），让普通读取不必付整行 copy。
3. **`HistoryRowRef` 的生命周期只写在注释里**：`Cells` 直接别 screen 存储；`ScreenRowText` 等从
   `HistoryRow` 改成 `HistoryRowRef` 后，必须保证在同一个 t.mu 临界区。可在文档/类型名上强化，或用
   `go vet` 能发现的括号 API。
4. **`render.Diff` 分配 `Dirty []bool`**（未单独测）：可以接受调用者的 scratch，或者把 dirty 做成
   `FrameBuffer` 自带的 field。
5. **`RowView.Text` 是 string builder 且每条 row 都可重复构造**：最终文本帧构建里反复算，可考虑缓存
   或由调用者提供 builder（这项未拆到 profile，先测再动）。

## 本仓库还能继续做的（按 18:39 profile 的金额排序）

1. **Canvas pool 冷 miss 预热** — 63.7 MB：在 `core/canvas.go` 的 `nextDrawing` 里复用已有 Drawing 的
  容量（N5）。本地可直接改并加一个测试（miss 后 `cap(Ops) >= 前一画布 cap`）。
2. **动画 ops 双缓冲** — 43.1 MB：`changedCanvases` 的 append + `CanvasOps` 的 append（N3）。
   可以先在 `Animator` 加两份 c.ops 轮换，去掉 `changedCanvases` 的整表复制；再测 `CanvasDamage` 是否等价。
3. **TextFormat 缓存** — 34.5 MB：本地 `windows.textFormat` 加按 font key 的 cache，UTF-16 用可复用 buffer。
   必须 handle `formatSetWordWrapping` 的 setter 不再每次改共享对象。
4. **fill/text 闭包** — 14 MB：和已经做过的 `addGeometry` 一样，改成 canvasPlayer 的方法。
5. **剩余的 `comObject.call` 调用点** — 至少 `painter.send` 7.5 MB：继续迁 `call1/call2/call3`。
   用 grep 找「参数地址要逃逸 + 参数个数固定」的热点，不要无脑全改。
6. **`RenderState.RowCells` / `frame.buildRow` 的小分配** — 7 MB 级：需要先看 `RowCells` 的调用和生命周期，
   能从 `BufferedTracker` 的 cell buffer 直接借就读，不能就复用一行 slice。
7. **字体名/U16 的缓存** — ~14 MB（N10），低风险的后补项。

**发布/用户可见口径**：这些改动都还没有重新量 `working_set` / `peak_working_set`。改完必须用
`./germ.exe -memprofile "$PWD/.tmp/germ-heap.pprof"` 再复测，并对照 `.stats` 的 `working_set` /
`peak_working_set`（字段从 18:41 的构建起有；`memory_limit` 已按用户要求删除）。
在拿到新数字前，不要再宣称「内存解决了」。
