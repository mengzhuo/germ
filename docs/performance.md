> 历史记录：本文的测量横跨 Gio 窗口重写之前与之后。重写前条目引用的 NSGo 窗口层已移除；路径/命令只代表当时的版本。

# 性能与测量

遵守 [go-performance-skills](https://github.com/mengzhuo/go-performance-skills) 的三条铁律：
先问要不要做、不测量不优化、标准库优先。**下面每个数字都有出处；没测过的项明确标成「未测」。**

## 2026-12-28：Gio 文字轮廓缓存的字节预算

**症状**：用户正在运行的 `germ.exe`（12/25 19:25 构建，`govt v0.8.6`）跑了约 3 天后，`Get-Process` 报
`WorkingSet64=335,638,528`、`PrivateMemorySize64=415,707,136`。该进程在取 profile 前已退出，所以下面的数字来自
同一台机器上按当前源码重建的 headless 复现，不是那次进程的堆快照。

**复现**：`internal/app` 的一次性测试（未提交），`uipreview` 构建标签，headless D3D11 1180×760；配置与用户相同：
AdwaitaMono Nerd Font Mono 14、10,000 行回滚、单标签；终端 120×36，先灌满 10,000 行彩色历史，然后每帧整屏
重写 36 行带 CJK 的彩色 TUI，连跑 3,000 帧（能跑多快跑多快，不是 60 Hz）。每次采样前 `runtime.GC()`；
WorkingSet/峰值/PagefileUsage 用 `K32GetProcessMemoryInfo`（与 `Get-Process` 同口径）。

| 3,000 帧后 | 基线 | 字节预算后 |
| --- | ---: | ---: |
| `heap_alloc` | 59.0 MB | 28.6 MB |
| `heap_sys` | 143.6 MB | 107.6 MB |
| `heap_idle` / `heap_released` | 77.3 / 15.0 MB | 74.4 / 42.5 MB |
| Working Set（稳态） | 244.5 MB | 181.0 MB |
| 峰值 Working Set | 255.0 MB | 207.6 MB |
| PagefileUsage（提交量） | 337.1 MB | 281.6 MB |
| `num_gc` | 578 | 1271 |
| 3,000 帧墙钟 | 38.5 s | 43.0 s |

基线在 5 帧时 WS 已 197.3 MB、100 帧 240.2 MB；预算后 5 帧 171.9 MB、100 帧 182.8 MB，之后基本持平。

**证据**：基线收尾的 `inuse_space` 采样（pprof 合计 69.25 MB）里，`gioui.org/internal/ops.WriteMulti` 占
**35.70 MB（51.56%）**；调用链是 `gioState.gioRecordRow → material.Label.Layout → text.Shaper.Shape →
clip.Path.Quad/Line → ops.WriteMulti`。它属于 Gio 的 `text.pathCache`：1024 个槽的直接映射缓存，键是一整段
已排版文字的 glyph 列表，值是 `clip.PathSpec` 指向的 `op.Ops`（整行字形的矢量轮廓）。槽数有上限，**每个槽的字节数没有上限**；
一帧改一屏时缓存很快被 1024 段不同的长行填满，每段几十 KB。`gpu.drawOps.writeVertCache` 另有 10.07 MB，是当前帧
顶点数据的高水位（复测随预算降到 10.31 MB，说明它不是这次改动的目标）。VT 回滚与字体解析在 profile 里都只有 MB 级：
`historylog.appendRecord`/`pushLine` 合计约 2.5 MB，字体相关表约 6 MB。

**改动**（vendored Gio）：`internal/ops` 的 `PC.Diff`、`op.CallOp.EncodedSize`、`clip.PathSpec.EncodedSize` 暴露
已编码操作字节数；`text.glyphLRU` 增加 `weight`/`budget`/`used`，`Put` 在同一槽被替换时不重复计费，超过预算时清空
整张直接映射表（它没有可用的新旧顺序，未命中只是重算派生值），单个值大于预算则不缓存。`text.Shaper.init` 给路径缓存
设 8 MiB、位图 glyph 缓存设 4 MiB；layoutCache 仍保持 1024 槽（profile 中不到 1 MB）。已记录进其他 `op.Ops` 的
`CallOp` 会通过自己的引用保住旧的 `pathOps`，清缓存不会让已录制的帧悬空。新增单元测试
`vendor/gioui.org/text/lru_budget_test.go` 覆盖替换、增长、超限清空与超大单值。

代价是活堆变小后 GOGC 按比例更早触发 GC：这份每帧整屏改写的合成负载里 GC 次数约 2.2 倍、墙钟 +12%；
真实帧率下的 CPU 开销**未测**。

**验证**：

```sh
go test gioui.org/text -run TestGlyphLRUByteBudget -v -count=1
go test ./...
go vet ./...
go test -tags uipreview ./internal/app -count=1
```

全部通过；另以当前源码构建 `.tmp/germ-memfix.exe`，`-lib` 报 `govt v0.8.7 (pure Go)`，`-selfcheck` 退出码 0，
`go list -deps .` 中没有 `runtime/cgo`。

**真实窗口复测（同日 10:53 构建，修复已包含）**：用户重建并启动了 `germ.exe`（PID 36704，10:53:38，窗口标题
`Germ — tmux`）。启动约 2 分钟后连续采样 40 秒（2 秒间隔，未用 `-memprofile`）：

| 指标 | 40 秒采样范围 |
| --- | ---: |
| Working Set | 179.5–187.9 MiB |
| PrivateMemorySize | 259.9–290.7 MiB |
| GPU Dedicated Usage | 51.4–55.2 MiB |
| GPU Shared Usage | 10.8–13.6 MiB |
| GPU Local Usage | 66.3–66.4 MiB |
| GPU Total Committed | 66.1–73.0 MiB |

采样期间 tmux 持续活动（进程 CPU 累计时间每秒约增 0.2 秒），Working Set 在区间内起伏，没有继续上涨；
与上表修复后的 headless 结果（稳态 Working Set 181 MB、活堆 28.6 MB、提交 281.6 MB）同量级。GPU 数字来自 `Get-Counter` 的
`\GPU Process Memory(pid_36704_...)\*` 实例。

**带 `-memprofile` 的真实窗口复测（同日 11:20 启动，PID 34812）**：用户在 11:20 以
`.\germ.exe -memprofile .tmp\germ-heap.pprof` 重新启动（窗口标题仍为 `Germ — tmux`）；11:37–11:39 读取
`.stats` 与 pprof：

| 指标 | 值 |
| --- | ---: |
| `heap_alloc` | 45.5–46.9 MiB（45 秒内 45.6–45.9） |
| `heap_sys` / `heap_idle` / `heap_released` | 95.4 / 36.3–38.1 / 12.7–14.0 MiB |
| `next_gc` | 88.3–90.7 MiB |
| `num_gc` / `gc_cpu_fraction` | 259→275 / 约 0.00011 |
| Working Set / 峰值 | 161.8–163.1 / 174.1 MiB |
| Working Set - Private（任务管理器「内存」） | 119.6 MiB |
| Private Bytes（提交量） | 234.3–240.3 MiB |
| 句柄 | 660，45 秒内不变 |

45 秒内 `heap_alloc` 与 Working Set 持平，两次 pprof 的 `inuse_space` 差只有 0.17 MB。
`inuse_space` 合计约 49 MB（采样）：`ops.WriteMulti`（`Shaper.Shape` 的文字轮廓）13.75 MB 最大，
`gpu.drawOps.writeVertCache` 10.31 MB，字体解析各项合计约 9 MB，`govt` 行/快照约 4 MB。
轮廓缓存的 8 MiB 预算按编码后的长度计，`op.Ops` 切片的容量余量使实际背衬可高于 8 MiB。
同期 GPU 计数器：Dedicated 44.5 MiB、Shared 10.0 MiB、Local 44.5 MiB、Total Committed 55.5 MiB。
**仍未完全确认**：旧的 12/25 二进制进程在分析期间退出，只留下 `WorkingSet64=335,638,528` B（约 320.1 MiB）、
`PrivateMemorySize64=415,707,136` B（约 396.4 MiB），没有它的 profile。10:53 启动的 PID 36704 没有带
`-memprofile`；11:20 启动的 PID 34812 的 Go 堆/GC 数据已在上表。D3D11/DXGI 内部构成和真实帧率下的 CPU 开销仍未
拆开测量。可以确定的是：shader 与输出面固定，并不代表整进程内存固定；这次找到的是随内容增长、每次整屏刷新
都会被填满的文字轮廓缓存，外层还有 Go 运行时的 GC 余量、文字/顶点缓存和 D3D11 的驱动/显存计数。
当前 GC CPU 占比只有约 0.01%，若继续压低内存，可调的下一项是 GOGC/软上限（会换取更频繁的 GC）以及让轮廓
预算覆盖切片容量；都需要单独复测。
### 同日后续：文字解码、路径缓存与索引优化（15:xx）

**起点（2 小时真实窗口 profile）**：11:20–13:13 的 PID 34812 累计分配 11.21 GB，其中每 5 秒写 heap profile 的
`runtime/pprof.writeHeapInternal` 约 2.38 GB。剔除采样工具后约 8.83 GB：`text.Shaper.Shape` 3.40 GB（38.5%）、
`text.Shaper.Bitmaps` 1.17 GB（13.3%）、`gpu` 的 `stroke.StrokePathCommands` 3.63 GB（41.2%），合计约 93%。
同期活堆最终只有约 28–29 MB，所以这些是重复分配，不是常驻泄漏。注意：该进程同时每 5 秒强制 GC 写 profile，
因此 alloc_space 不是纯生产 CPU 记录。

**改动**：

- `text.Shaper.ShapeWithBitmaps`：一次 `GlyphData` 解码同时生成轮廓路径和 bitmap ops；Label 改为调用它，
  不再先 `Shape` 再 `Bitmaps` 把每个 glyph 解码两遍。轮廓字体的 bitmap 结果为空时不生成空 macro。
- `text.glyphDataCache`：按 `GlyphID`（face/ppem/gid）缓存解码后的 `GlyphData`，直接映射 2048 槽，4 MiB 字节
  预算；命中置 hot 位，超预算时用 CLOCK 淘汰冷项。它消除了每行每帧重复的 `getPointsForGlyphRec` 和
  `buildSegments`。
- 字节权重改为 `op.Ops` 的实际背衬容量（`CallOp.EncodedCapacity` / `PathSpec.EncodedCapacity`），不再只按
  已用长度计；`glyphLRU` 的超预算处理从清空整张直接映射表改成按字节权重的 CLOCK（命中置位，第二圈才淘汰），
  并保证插入超大值不会挤掉原槽。
- `op.Ops.Grow` + `shaperImpl.estimateOutlineBytes`：路径 op 缓冲区按缓存字形 segment 数预估总字节，一次
  预留到位，避免每个 `Quad/Line` 的 append 增长；权重同步按预留后的容量计。
- GPU `pathCache` 改为内容寻址：`opKey` 增加 `pathContent/pathHash`，从编码后的 `TypePath` 取 clip 路径哈希，
  与 strokeWidth、outline、transform 一起作为 key；`opCache` 改用 `opKey.equal`。主 `op.Ops` 每帧 Reset 会递增
  version，旧的 op 身份键永远 miss；内容键让每帧重录但几何不变的顶栏描边路径复用已三角化的 `pathData`。
- 顶栏图标 paint ops 缓存（`internal/app/gio_iconcache.go`）：按 kind/rect/color/width/up 记录稳定的 `op.CallOp`，
  上限 128 项；clickable 和 `ActionInputOp` 仍每帧注册。row cache 改为 `rowIndex`（开放寻址语义的 map）按
  `gioRowKey` 直接定位，`gioAcquireRowSlot` 只在复用槽时更新索引；新增 `TestGioRowCacheIndexStaysConsistent`。

**基准**：新增 `BenchmarkGioTUIUpdate`（`internal/app/gio_tui_bench_test.go`，`uipreview` headless D3D11，1180×760，
`previewState`；每帧把 36 行整屏改写成带 CJK 的彩色 TUI，300 次 ×3 轮，同机同负载）：

| 阶段 | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| 基线 | 10.19–10.70 ms | 6.61–7.29 MB | 10,415–11,384 |
| `ShapeWithBitmaps` 合并 | 10.29–10.57 ms | 5.01–5.24 MB | 7,059–7,204 |
| `glyphDataCache` + CLOCK/容量权重 | 8.40–8.72 ms | 2.69–2.94 MB | 2,390–2,465 |
| GPU pathCache 内容寻址 | 8.06–8.62 ms | 2.62–2.85 MB | 2,108–2,332 |
| 顶栏图标 ops 缓存 + rowIndex | 8.12–8.42 ms | 2.77–3.06 MB | 2,200–2,328 |
| `op.Ops.Grow` 预估预分配 | **7.54–7.65 ms** | **0.97–0.99 MB** | **1,673–1,733** |

最终相对基线：耗时约 **−26%～−29%**，分配字节约 **−85%～−87%**，分配次数约 **−83%～−85%**。中间“图标缓存 + rowIndex”
这一行的 B/op 比上一行高是运行噪声，不能单独归因于这两项；它们保留是因为结构上消除了每帧重录的图标路径和行查询的
线性扫描，但该合成负载看不出稳定收益。分配数字不是 CPU 时间：尚未用 `-profile` 取这组改动后的真实窗口 CPU profile。

**剩余**：收尾时 `BenchmarkGioTUIUpdate` 的 300 轮 alloc_space 约 492 MB，其中 `ops.Grow` 约 219 MB（44.6%）、
`HarfbuzzShaper.shape` 累计约 85 MB、`toGioGlyphs` 约 51 MB。`Grow` 是每帧改写的每行文字仍需重新编码的轮廓路径；
继续大幅减少需要把终端文字从“每行整段矢量路径”改为字形级缓存绘制或字形图集。后者需要自定义 Gio GPU op/shader
与纯 Go 光栅器，本轮**未实现**；当前 Gio 的 material 纹理 shader 不支持纹理着色，直接按 glyph 建纹理又会变成每字一次
绘制（`gpu.drawOps` 的每个 `imageOp` 发一次 DrawArrays），预计得不偿失。也试过把长文本段按空白/24 列切成小块再送
同一路径缓存：PASS，基准 7.06–7.61 ms/op、0.93–1.01 MB/op、1786–1900 allocs/op，分配与分配次数没有稳定收益
（次数反而高于切块前），并可能改变跨块的 shaping，已回退。

**验证**：`go test gioui.org/text`、`go test gioui.org/gpu`、`go test ./...`、`go vet ./...`、
`go test -tags uipreview ./internal/app -count=1` 通过。headless `TestUIPreview` 连续两次输出确定；
`terminal-dark/light`、空状态、菜单等 14 张与 12/25 旧图的 SHA-256 相同。6 张设置页与旧图有 46–272 像素差，
差异簇在版本号/滚动条/设置项所在的小区域（旧图生成于 12/25 15:05，早于 govt v0.8.7 与设置项更新）；
未能在不改动前源码的前提下对每张图逐像素归因。真实窗口运行内存/CPU 未用本轮二进制复测；用户当前进程仍是旧构建。
## 2026-12-25：事件驱动的行级绘制缓存

**旧路径**：`gioState.frame` 每帧都 `Execute(op.InvalidateCmd{At: now+1/RedrawRate})`，空闲也按默认 60 Hz 跑帧；`drawTerminal` 每帧重写整屏 Snapshot，并对全部 120×40 个 cell 重新建 run、`material.Label` 和 Gio ops。底层 RenderState 的 dirty 信息从未被 Gio 消费。

**新路径**：

- `Terminal.SetRedraw` 把终端的 redraw 需求接到 `gio.Window.Invalidate`；终端的输出、滚动、选择、输入等状态改变才唤醒窗口。帧尾不再无条件排下一帧；只有可见闪烁光标会在下一个 530 ms 相位边界排一次帧。
- `ScreenSnapshot.RowKeys` 带 govt 的稳定 RowID。Gio 按 RowID（wrap 段另加 part）缓存每行独立的 `op.Ops` 与 `CallOp`，缓存坐标相对行原点，帧内只用 `op.Offset` + `CallOp.Add` 重放。滚动时同一行的 ops 复用，只重建新露出的行。
- 每行缓存保存行 cell 副本，`slices.Equal` 才算命中；光标移动会推高 govt 的 Row.Gen 但不改变 cell，所以缓存键不能用 Gen。字体、配色/palette、字号度量或窗口尺寸变化会清空全部行缓存；仅选择变化或单 cell 输出只重建受影响行。
- 行缓存用固定长度的 `rowRing`（`max(8, 2×rows)` 个槽位）替代 map：按 RowID+Cell 内容命中，未命中时由环形游标找本帧未占用的槽位（跳过本帧已引用的 `op.Ops`），同 RowID 内容变化的旧槽优先复用。槽位地址稳定保证 `CallOp` 有效；不建 map、不每帧 delete，也不会随长会话增长。`TestGioRowRingStaysBounded` 连续 80 帧滚动后 ring 长度保持不变。

**验证**（`go test -tags uipreview ./internal/app -run TestGioRowCacheIncremental -count=1 -v`，真实 D3D11 headless）：内容不变连跑 2 帧，重建 0 行、复用 2×Rows 行；只移动光标重建 0 行；改一个 cell 重建 1 行；滚动一行最多重建新露出的 1 行。`TestGioTerminalOutputWakesWindow` 验证 Feed 会调用 wake 且光标闪烁会排下一帧。全量 `go test ./...`、`go vet ./...`、`go test -tags uipreview ./internal/app`、`go test -tags uipreview ./internal/app -run TestUIPreview` 通过。

**基准**（`BenchmarkGioSoak`，同一 headless 窗口、同一不变化画面，`-count=3`）：改造前 74.5 KB/op、375 allocs/op、约 1.26 ms/op；改造后 67.3 KB/op、318 allocs/op、约 1.02 ms/op。这个基准强制每轮都调用 frame（所以仍包含 Gio 窗口 chrome 的圆角描边分配），不能代表事件驱动后的空闲帧数；空闲时不再排帧是结构性变化，未用真实窗口 Working Set 测。

**光标 hold 复活**：Gio 迁移后 `Terminal.cursorHold` 只 armed 了计时器，Snapshot 却从未消费它，导致 ConPTY 分段同步帧在帧尾位置闪一下。现在 Terminal 保存 `shownCursor`（上一次稳定的可见光标），Snapshot 在 `cursorHold` 时复用旧位置，没有稳定光标则隐藏；非 hold 才更新 shownCursor。`TestSnapshotCursorHoldKeepsShownPosition` 和 `TestSnapshotCursorHoldWithoutStableCursorIsHidden` 通过真实 2026 sync + ?25l/?25h toggle 顺序验证。另外，2026 同步输出里 btop 这类程序会移动光标但不切换光标显隐，旧条件不会 armed hold；现在 write 比较写前后的光标位置，sync mode 中的光标移动也进入 hold，sync 结束时续期。`TestSnapshotCursorHoldCoversSynchronizedCursorMove` / `TestSnapshotCursorHoldSynchronizedMoveAcrossWrites` 验证同步帧移动（单次或跨写入）期间仍显示上一个稳定输入位置，显隐切换后才释放。

**清理**：`RedrawRate` 与旧 NSGo 窗口遗留的 `FrameRate` 都已没有消费者，已从 config 类型/default/Normalize、设置 UI、消息、翻译和现行 README 字段表删除。旧 JSON 中的未知字段由 `json.Unmarshal` 忽略，升级不受影响。

**字体映射 ring**：原来的 `gioFontViews sync.Map` 按已访问字体路径永久保留 mmap。现在换成 `gioFontViewCache`：固定 8 槽 ring + 每槽 `refs`，`gioAcquireFontLease` 返回 lease，`gioFontFacesFor` 把本次 shaper 的 leases 交给 `gioState`；重建 shaper 时先 acquire 新 leases、换上新 Shaper，再 Release 旧 leases。槽满且全部仍被引用时退回 `os.ReadFile` 的堆拷贝（可 GC）；只有 `refs==0` 的槽位才 `UnmapViewOfFile` 供环形游标复用。`TestGioFontViewRingIsBounded` 验证 8 槽引用计数、pinned fallback、释放后复用和 unmap；`TestGioAcquireFontLeaseSharesView` 验证同一路径共享映射、lease 持有期间 GC 不失效。`go test ./...`、`go vet ./...`、headless uipreview 通过；没有用真实窗口 Working Set 复测。

**按需字形缓存**：go-text 的 `lazyGlyf` 原来每个 Font 实例各自 2048 槽、shaper 重建即丢。现在 `Font.SetGlyphCacheKey` 在 app 的真实字体加载路径给字体注册 `path#faceIndex` 命名空间；`sharedGlyphFont.index` 是一张按 gid 直接索引的 `[]int32`（值=ring 槽位+1，0=miss），**glyph 命中路径没有 map 哈希，也不走前缀树**。共享槽是 16384 项 ring；miss 时才用 `loca` 从 mmap 的 glyf 字节解这一个 glyph 并放入槽位，淘汰时把旧 font.index[gid] 清零。`gioState.fontConfig` 比较完整的 `config.Font`（family/size/italic/letterSpacing/lineSpacing），任一项变化时调用 `fontapi.ClearGlyphCache()`（先清零所有旧索引，再丢 slots/fonts）、重建 shaper 与 leases，并清空行缓存——即整个缓存重建。`TestSharedGlyphCacheAcrossFonts` 验证同一 key 的第二个 Font（清空 loca 后）仍命中 shared glyph，`ClearGlyphCache` 后 miss；`TestSharedGlyphCacheRingIsBounded` 验证 16384 槽淘汰和旧索引清零。

仍保留的限制：`ParseCollection` 仍会 eager 解析每个候选字体的 cmap/hmtx/GSUB 等表，所以这层只让 **decoded glyph outlines** 真正按需/跨 shaper 复用；要连表本身也只在缺字时读，需要继续把 `font.Font` 的表访问抽象成 virtual face（下一步）。

**其余状态 map 清理**：`RenderState.styleIDs` 从 `map[govt.Style]uint16` 改为小 slice 线性查；`Terminal.modes/defaultMode` 从两个 `map[Mode]bool` 改为小 slice of `{mode,on}`，Reset 复用底层数组；`specialKeys` 变 switch；`keyRune` 每次按键构造的 `map[Key]rune` 字面量变 switch；US-shift 表从 map 变 21 项 slice；Mirror 的 styles 临时 map 与 cursor shape map 字面量也改为 slice/switch。设置面板按控件 ID 的 widget 字典、MCP conns、静态键名表等仍是 map——它们是真正按 string 键查表的字典，不属于用错结构。

**vendor map 清理**：`gioui.org/gpu` 的 `opCache.index map[opKey]int` 改为开放寻址扁平表（`[]int32`，0 空/-1 tombstone/正值 cache+1），新增 `ops.Key.Hash()`；77% 负载 rehash，frame 清 key 同步删 index。`gioui.org/text` 的 `layoutCache/pathCache/bitmapShapeCache` 从 map+链表 LRU 改 1024 槽 direct-mapped hash cache（冲突只 miss 重算）。go-text `shaping.fontLRU`（≤32）改有序槽位数组、`fontscan.runeLRU`（4096）改 direct-mapped 槽位并复用 families slice、`gotext.faceToIndex` 改小 slice。对应测试：`gioui.org/gpu TestOpCacheFlatIndex`、`go-text/typesetting/shaping TestFontLRU`、`fontscan TestRuneLRUDirectMapped`；全量测试/vet 通过。`BenchmarkGioSoak` 改前 67.3 KB/op、318 allocs/op、约 1.02 ms；改后同量级（约 67.3 KB/op、318 allocs、1.02 ms），稳态 pathCache 命中的 soak 看不出这项收益，但不再每帧做 runtime map 查找。


## 2026-12-25：govt v0.8.7

govt 升级到 **v0.8.7**（上游提交 `a34e5d7` / release `e829e48`，紧跟 v0.8.6 的 `7fb65d3`）。该版把 `mode.Values` 的三个 map 改为按 mode 表的 bitset（未知 mode 走 lazy overflow map），`ModeFromInt`/`DefaultConfigurable` 改 direct index；OSC 8 link id 改用可复用 slot slice，新增链接不再复制整张 hyperlinks 快照 map，prune 复用 buffer；render 捕获只从可见行引用构建链接快照。

Germ 同步更新 `go.mod`、vendor（411 个 .go 文件逐一哈希一致）、`vendor/modules.txt`、`internal/app/about.go`。验证：Germ 全量 `go test ./...` / `go vet ./...` / uipreview 通过；vt 仓库 `go test ./...` 全绿；`.tmp/germ-v087.exe -lib` 输出 `govt v0.8.7 (pure Go)`，`-selfcheck` 通过。

## 已测

| 指标 | 值 | 怎么测的 |
| --- | --- | --- |
| 打包体积（x64） | 20.5 MB，单个 `Germ.exe`（govt 后端不再附带 `ghostty-vt.dll`） | `go tool nsgo build -target windows_x64` + `ls -l dist/` |
| 体积构成 | `.rdata` 10.2 MiB、`.text` 9.0 MiB、`.data` 1.2 MiB，其余 0.5 MiB | `debug/pe` 读 dist 产物 |
| 体积预算 | Go 运行时 1.6 MB；MCP SDK（含 net/http、crypto/tls）6.1 MB；nsgo + 终端 + 业务 13.2 MB | 空 main 与只引 MCP SDK 的 main 各构建一次，差值与上表相减 |
| 开发构建 `germ.exe` | 24.7 MB（未裁剪调试信息） | `go build -o germ.exe .` |
| shell 提示符出现 | **76–179 ms**（多次运行） | `germ -selfcheck` 的 `timings` 行 |
| 一次键入往返（写入 PTY → 回显到屏幕） | **76–102 ms**；cmd.exe 为 **25–26 ms** | 同上 |
| 自检屏幕尺寸 | 100×30 | 同上 |
| 终端输出吞吐（4000 行彩色 / 120 列 / 10000 行预算） | **42.8–43.5 MB/s**，5 次分配/轮 | `go test ./tools/gbench -bench ColouredOutput -count 3` |
| 整行擦除吞吐 | **40.2–40.4 MB/s，0 分配** | `go test ./tools/gbench -bench Erase` |
| 80k 行回滚上限下的输出吞吐 | **36.6–37.2 MB/s**（0.5.1 之前 0.08） | `go test ./tools/gbench -bench Scroll` |
| 依赖数量 | 无 `runtime/cgo` | `go list -deps .` |

```
$ ./germ.exe -selfcheck
  emulator  ok    govt v0.8.0 (pure Go) (loaded in 0s)
  shells    ok    6 found
  [ok]   Bash             ...\bash.exe
         prompt 76ms, echo round trip 78ms, screen 100x30
  [--]   Git Bash         C:\Program Files\Git\bin\bash.exe
         NtCreateDirectoryObject(...msys-2.0S5...): 0xC0000022 (the sandbox blocks MSYS2's runtime)
  result    3 of 6 shells ran a program, drew it and answered a keystroke
```

76 ms 这个数字包含：写管道、ConPTY 转发、bash 执行 `echo`、回显、VT 解析、下一次绘制。
它不是终端「渲染延迟」的纯净度量（没有单独插桩 Direct2D 帧），只说明交互手感这个量级没有问题。

## 2026-12-24：govt v0.8.4 连续历史日志

govt 已升级到 **v0.8.4**（`go.mod`、`vendor/modules.txt`、`internal/app/about.go` 同步）。回滚区改为 64 KiB 分块 UTF-8 文本日志 + 行偏移元数据 + 样式/字素游程，并配有界解码缓存；活动视口仍使用 Cell。编码后立即回收当前行切片，清空/重填和稳态滚动分配为 0。

同一台机器（Windows amd64、Intel Xeon Gold 6240、Go 1.27.5）以 120×40、MaxScrollback=N、`full-GC - released-GC` 口径复测：

| 内容 | v0.8.3 / 10000 行 | v0.8.4 / 10000 行 |
| --- | ---: | ---: |
| 短 ASCII | 47.224 MiB | 2.554 MiB |
| 满宽 ASCII | 47.224 MiB | 3.680 MiB |
| 富样式 | 47.224 MiB | 8.407 MiB |
| CJK | 47.224 MiB | 4.243 MiB |

验证：`go test ./...`、`go vet ./...`、`go test -tags purego ./...`、`go test github.com/mengzhuo/govt{,/render,/search,/selection,/internal/historylog}`、`build.cmd`、`germ.exe -lib`（govt v0.8.4）、`germ.exe -selfcheck` 全部通过。govt 上游提交 `3c9e96a`、`15069f3`（release: v0.8.4），未推送远程。

## 2026-12-24：govt v0.8.6 读取路径

govt 升级到 **v0.8.6**（上游提交 `7fb65d3` / release `b274b0e`）。该版把历史元数据读取、文本/单 cell 读取、搜索、selection、render 和 reflow 的 dense 行解码改为直接读压缩日志或复用 scratch，并修复 decode cache 并发写。Germ 同步更新 `go.mod`、vendor（407 个源码文件逐一校验一致）、`vendor/modules.txt`、`internal/app/about.go`。

Germ 适配层同时接上 v0.8.6 的新接口：`ScreenRowTextInto` 用 `ReadView.HistoryRowInto` 复用 `govt.Cell` scratch；`ScreenRowInfo` 用 `RowPrompt` / `HistoryRowWrapped` 读元数据，不再解码整行。

| 基准 | v0.8.4 | v0.8.6 |
| --- | ---: | ---: |
| Terminal.Text / 2,000 行软换行 | 11.5 MB/op、约 12 ms | 1.69 MB/op、约 3 ms |
| Terminal.Text / 2,000 行普通行 | 9.57 MB/op | 18.9 KB/op |
| SearchBuffer / ASCII 2,000 行 | 11.5 MB/op、3,976 allocs | 1.70 MB/op、62 allocs |
| SearchBuffer / CJK 1,000 行 | 8.63 MB/op、2,003 allocs | 3.78 MB/op、89 allocs |

10,000 行 retained：短 ASCII 2.554→1.696 MiB、满宽 ASCII 3.680→2.822 MiB、CJK 4.243→3.783 MiB、富样式 8.407→7.948 MiB（`tools/gbench TestScrollbackRetained`，`-count=1 -v`，Windows amd64、Go 1.27.5）。

`go test -count=1 -p=1 ./...`、`go vet ./...`、`git diff --check` 通过。真实窗口 Working Set 未测。

## 2026-12-24：OSC 133 有界降级、Terminal.Text 与搜索索引

三项均为 Germ 自有适配层修复，没有修改 govt。

- **OSC 133 无界 pending**：未终止的 OSC 133 以前在 `oscPending` 中持续增长，且每次写入全量拼接。现在每 64 KiB 分块处理，pending 上限 64 KiB；超限后把 pending 写回 govt 并发 CAN 静默取消，既不触发语义事件，也不留下 govt 的 OSC 缓冲。实测 16 MiB 未终止输出以前让 pending 增长到 16,384,007 B、堆增 16.95 MiB、耗时 36.8 s；修复后每 4 KiB 约 8.7–8.9 µs、0 allocs/op，回归测试确认堆增长有界且后续有效 OSC 133 仍正常触发。
- **Terminal.Text 平方复制**：改为 `[]byte` 线性累积，按 `row.Wrapped` 在逻辑行边界原位裁尾空格，最后一次性转字符串；不再每行 `+=` 或先构造行字符串数组。2,000 行软换行基线 257.5 MB/op、约 360 ms → 11.5 MB/op、约 12 ms。剩余 B/op 主要来自 govt v0.8.4 的 `HistoryRowText` 仍逐行解码 dense cells，属于 govt 侧限制，本轮不改。
- **搜索索引按字节建对象**：`buildSearchBuffer` 以前每个 UTF-8 字节存一个 16 B `gridCell`，现在按行存偏移；普通 ASCII 行直接由字节偏移算列，只有宽字符/组合字素等不规则行才存 per-rune 列映射。另加 `ScreenRowTextInto` 复用逐行 `[]rune`/`[]int` scratch。ASCII 2,000 行：39.7 MB/op、33,991 allocs → 11.5 MB/op、3,976 allocs；CJK 1,000 行：21.5 MB/op、14,988 allocs → 8.6 MB/op、2,003 allocs。剩余仍是 govt 行解码成本。

新增基准：`BenchmarkTerminalText`、`BenchmarkBuildSearchBuffer`、`BenchmarkWriteSemanticUnterminated`；新增映射/换行/OSC 回归测试。`go test -count=1 -p=1 ./...`、`go vet ./...`、`git diff --check` 通过；真实窗口 Working Set 未测。

## 2026-12-23：Gio 快照分配与样式表生命周期

**范围**：这轮降低的是每帧分配、RGB 样式表的保留和缩屏后的旧快照容量；没有减少回滚行数，也没有加
`GOMEMLIMIT`。真实窗口的 Working Set / Private Bytes / GPU-driver 内存**未测**，不能把下面的分配降幅直接当成
任务管理器降幅。

**基线与复测**：Windows amd64、Intel Xeon Gold 6240、Go 1.27.5，headless `pipe Conn + Terminal.Feed`，
120×40 个非空单元格。每项 `-count=10`；下列均为 10 次范围。基线 profile 的 `alloc_space` 中
`RenderState.RowCells` 占 79.92%、`Terminal.Snapshot` 占 18.62%。

| 基准 | 基线 | 改后 | 分配变化 |
| --- | ---: | ---: | ---: |
| Snapshot / SharedStyle | 640–711 µs；101,449–101,470 B/op；4,840 allocs/op | 374–425 µs；59–71 B/op；**0 allocs/op** | 行转换和 ASCII 字符串分配消除 |
| Snapshot / UniqueStyles | 712–741 µs；101,446–101,458 B/op；4,840 allocs/op | 371–391 µs；59–70 B/op；**0 allocs/op** | 不再为 Gio 快照建立样式 ID 表 |
| 120-cell 同样式 run | 7.42–7.93 µs；8,032 B/op；119 allocs/op | 1.81–1.92 µs；128 B/op；1 alloc/op | 二次拼接改为一次 `Grow` + 线性写入 |

`0 allocs/op` 下仍有约 60–70 B/op 的读数属于测试进程记账噪声量级，不据此宣称还有快照堆分配。

复现命令：

```sh
go test ./internal/terminal -run '^$' -bench '^BenchmarkTerminalSnapshot$' -benchmem -count=10
go test ./internal/app -run '^$' -bench '^BenchmarkGioCellRun$' -benchmem -count=10
```

**改动**：

- `RenderState.NextRow` 绑定当前 raw row，新增 `CellWide`；`Terminal.Snapshot` 直接读取文本、样式和宽度，
  不再为每行构造 Mirror 专用的 `[]Cell`。Mirror 仍走 `RowCells`，SGR 去重语义不变。
- 单 rune 的可打印 ASCII（32–126）使用进程内共享不可变字符串；非 ASCII、DEL 和组合字素仍按原路径转换。
- `RowCells` 在转换一行前 `clear(styleIDs)`。样式 ID 只需在 `readLine` 的单行内稳定，不再跨行/跨帧积累；
  Gio 快照路径则不创建这张表。
- `ScreenSnapshot.Cells` 在尺寸不变时复用 backing array，尺寸变化时按新 `cols*rows` 重新分配；缩屏后旧数组及
  其字符串可由 GC 回收。连续 resize 的额外分配未单独测。
- `gioCellRun` 先计算整段字节数，再用 `strings.Builder.Grow` 一次分配并线性写入；单 cell 和 wide cell 仍直接返回。

**验证**：新增 ASCII/DEL/Unicode/组合字素、真实 wide/cont、同尺寸复用、缩屏容量、行/帧样式生命周期和
Mirror 多样式输出测试。`go test -count=1 -p=1 ./...`、`go vet ./...`、`build.cmd`、`germ.exe -lib`、
`germ.exe -selfcheck` 通过；`runtime/cgo` 为 0。沙箱拒绝向用户模块缓存下载 benchstat，因此**未跑 benchstat / 未计算 p 值**，
上表保留全部 10 次范围而不是宣称统计显著性。

### 同日后续：旧字符串、行 scratch 与 cursor timer 复用

这轮没有引入全局大对象池，而是复用已有所有者的对象：快照复用上一帧同一格的字符串，`RenderState` 复用单行
scratch，Mirror 直接比较已有 VT bytes，cursor-hold 复用每个 Terminal 的单个 timer。输入队列原本就是有界 ring，未重写。

| 基准（各 10 次） | 改前 | 改后 |
| --- | ---: | ---: |
| Snapshot / CJK | 19,243–19,245 B/op；2,400 allocs/op | **0 B/op；0 allocs/op** |
| Snapshot / Emoji | 19,243–19,245 B/op；2,400 allocs/op | **0 B/op；0 allocs/op** |
| Snapshot / Combining | 38,478–38,480 B/op；4,800 allocs/op | **0 B/op；0 allocs/op** |
| RenderState.RowCells / 120×40、复用同一 rs | 82,082–82,084 B/op；40 allocs/op | **0 B/op；0 allocs/op** |
| Mirror 行比较 | 32 B/op；1 alloc/op；36.9–38.6 ns/op | **0 B/op；0 allocs/op**；6.43–6.65 ns/op |
| cursor-hold rearm | 136 B/op；2 allocs/op；280–305 ns/op | **0 B/op；0 allocs/op**；103–111 ns/op |

`RowCells` 的 0 alloc 是复用同一 `RenderState` 的基准口径。生产 Mirror 每帧新建 rs，因此直接收益是 40 行从每行一次
降为每个 rs/帧首个非空行一次，**不是生产 Mirror 跨帧 0**。真正重绘时 `line.key()` 仍返回独立拷贝供历史帧保存，只有比较路径免分配。

快照的字符串复用只读取 `previous[i]`，然后才覆盖该格；变化内容仍创建新字符串，不增加 glyph cache 或常驻容量。
timer 使用 deadline 过滤旧回调，不能共享回调后继续比较 generation；`Close` 停止并释放 timer，关闭后的 hold 不再 arm。

验证：cursor-hold 测试 20 轮、`go test -count=1 -p=1 ./...`、`go vet ./...` 通过。另测 stale callback、未来/过去 deadline、
真实到期、Close 后禁止 rearm、空 VT wrap 变化和跨行 VT 独立性。本轮 `build.cmd` / `germ.exe -selfcheck` **未复测**：
用户正在运行的 `germ.exe` 占用目标文件；未结束用户进程，也未强行覆盖。benchstat 仍因模块缓存限制未安装，表中为原始范围。

## 2026-12-18：TUI 刷新时的堆分配

上游 issue 候选与本地剩余优化清单见 [docs/memory-audit.md](memory-audit.md)。

**症状**：tmux / opencode / btop 这类 TUI 在刷新时，Germ 的 `heap_sys` 到 200 MB 左右，GC 持续跑；
而 `heap_alloc` 只有 3 MB 上下，滚动缓冲并不在堆上反复分配。

**测法**：新增 `-memprofile <path>`，运行中每 5 秒原子写一份 heap profile 和一行 stats（关窗再写一次）。
stats 里同时记录堆计数、`num_gc`、`total_alloc`、canvas pool 的 hits/misses/grow/full。
分析工具：`go install github.com/google/pprof@latest`（仓库 `.tmp/pprof.exe`）。数据来自带 `-memprofile` 的
真实 TUI 运行；各次运行时长并不完全相同，看量级、分配源与前后同项比较。

| 采样 | heap_sys | total_alloc | num_gc | canvas 重绘（hits+misses） | 当时主要分配源 |
| --- | ---: | ---: | ---: | ---: | --- |
| 16:15（标题修复后，CanvasOps 复用之前） | 238.5 MB | 40.33 GB | 918 | 2746 | changedCanvases.func1 10.27 GB、CanvasOps 9.97 GB、Drawing.op 7.11 GB、withPath 6.98 GB |
| 16:21（BindCanvas / setDrawing 保留缓冲） | 205 MB | 10.34 GB | 224 | 2329 | Drawing.op 3.07 GB、withPath 2.94 GB、captureInto 1.04 GB |
| 16:24（canvas pool 从 4 扩到 8） | 234.4 MB | 6.20 GB | 123 | 3073 | Path.op 1.46 GB、captureInto 1.42 GB、CanvasOps 0.58 GB |
| 16:35（rect Path 复用、BufferedTracker、slotless CanvasOps） | 188.2 MB | 2.52 GB | 59 | 3496 | 转到 Windows Direct2D 播放路径 |
| 16:58（callPoint 池化、去 geometry 闭包；`redrawRate=10`） | 112.7 MB | 668 MB | 55 | 406 | addGeometry 66 MB、Screen.HistoryRow 61 MB、brush 52.5 MB |
| 17:11（固定参数 call、brush/pushLayer/geometry scratch、HistoryRowRef） | **100.1 MB** | **371 MB** | 28 | 385 | Drawing.op 57.8 MB、withPath 33.4 MB、changedCanvases.func1 24.4 MB、brush 23 MB |

关键根因都与滚动缓冲无关，是每帧重建的绘制中间对象：

- nsgo `Drawing.FillRect/StrokeRect` 每个矩形 `new(Path).Rect`（`Path.op` 1.46 GB）。
  改为每个 `Drawing` 一个 scratch `rectPath`，`FillPath` 拷贝 ops 后可复用它的容量。
- govt `render.Tracker.Capture` 每次重读 rows/cells 并 make 新片（`captureInto` 1.42 GB）。
  新增 `render.BufferedTracker`，用两个 `FrameBuffer` 交替捕获；`vt.RenderState` 改用它，dirty 行语义不变。
- 动画 canvas 无 slot 时 `BindCanvas` 删除整个 `acanvas`，丢掉 `c.ops`（`CanvasOps` 0.58 GB）；保留它，`CanvasOps` 在无 slot 时直接返回 `d.Ops`。
- Windows 的 COM 封装每次调用把 `uintptr` 参数切片逃逸到堆：`callPoint` 的 473 MB（`//go:uintptrescapes` + variadic）。
  用 `sync.Pool` 的 `[16]uintptr` 做参数缓冲，并新增固定参数个数的 `call1/call2/call3`、`callPoint1`。
  临时基准（`testing.AllocsPerRun(200)`，用 `GetCurrentProcessId` 的函数指针当 vtbl）：`call` 1.0 alloc/op，
  `call1`/`call3` 0.0 alloc/op。
- `canvasPlayer.geometry` 的捕获闭包改成 `canvasPlayer.addGeometry`，cubic 的 `bezierSegment` 与 geometry 输出指针
  改为 `canvasPlayer` 的 scratch 字段，不再每个路径逃逸一组局部变量。
- `canvasPlayer.brush` 的 `props` 只放进 gradient 分支（solid brush 不再分配），solid brush 创建改 `call3`；
  `pushLayerRaw` 的 `layerParameters1` 改成 `painter.layerParams`，改 `call2`。
- `vt.Terminal` 的 `ScreenRowText`、`ScreenRowWraps`、`cell`、`historyRef` 等只读访问改用 `govt` 已有的
  `HistoryRowRef`（它本来就是给 `render.FrameBuffer` 省拷贝用的）；原先每个 `HistoryRow` 都复制整行 cells（61 MB）。
- `redrawRate` 设置（2–240 Hz，默认 60，最低 2）：每次输出触发的 `view.draw` 按间隔排队，间隔内的输出合并等待；
  view 首次 layout 之前的请求仍然立即重绘。10 Hz 下重绘次数从 3496 降到 406。

17:11 复测证实这组带来的分配下降：`total_alloc` 668 → 371 MB，`num_gc` 55 → 28；
`addGeometry`（66 MB）和 `Screen.HistoryRow`（61 MB）已经不在 top，`brush` 52.5 → 23 MB，`pushLayerRaw`/geometry 也消失。

**但用户的任务管理器峰值仍是 128 MB**。这是下一个问题：17:11 的 `heap_alloc` 只有 2.95 MB，`heap_idle` 95.3 MB，
`heap_released` 只有 18.9 MB——Go 运行时仍握着 76 MB 已空闲的 span 没有还给系统；`heap_sys` 只从 112.7 降到 100.1 MB。
继续削 `total_alloc` 不会让已经长出来的高水位自动下降。因此入口处加了 Go 软内存上限：
`debug.SetMemoryLimit(64 << 20)`（环境已设 GOMEMLIMIT 时尊重用户值），让 runtime 在接近上限时更积极地 GC 和 scavenge。
18:39 复测：`heap_released` 18.9 → 45.1 MB，但 `heap_sys` 95.8 MB、`heap_alloc` 2.7 MB、`heap_idle` 91.1 MB。
64 MiB 没压住，是因为 Go 的 limit 比较的是 `MemStats.Sys - HeapReleased`；45 MB 已归还后这个差值约在 64 MiB 附近，
`heap_sys` 里还有 46 MB 没还的 idle。把 limit 降到 **32 MiB**，并在 stats 加 `sys/heap_inuse/stack_sys/gc_sys/other_sys` 来核对。
同批加入 `working_set` / `peak_working_set`（`K32GetProcessMemoryInfo`，与任务管理器相同的口径），以后的统计直接对齐用户看到的数字。
18:44 复测（32 MiB）：`num_gc` 32 → **4745**、`gc_cpu_fraction` 0.00046 → **0.0325**，`heap_released` 94.6 MB、`heap_sys` 99.9 MB、`working_set` 83.3 MB，**`peak_working_set` 183.7 MB**。
限制设得太低会让 GC 抖到每秒几十次，峰值反而更高。64 MiB 回退后按用户要求**去掉了全部 Memlimit 调用**（`memory_limit` 字段也从 stats 移除）；stats 的 `working_set` 仍保留，后续按它分解，不再调 limit。

## 2026-12-21：Gio 字体 mmap 与堆高水位

**症状**：Gio 的终端文字背景修好后，用户看到 `germ.exe` 约 270 MB；当时 `Get-Process` 采到
`WorkingSet64` 332.6 MB。先按旧路查了堆：字体解析占大头，不是逐帧泄漏。

**测量口径**：`go test -tags uipreview -run TestZZMemRuntime`（临时探针，已删）模拟 RunGio 的单 shaper：
1180×760、AdwaitaMono Nerd Font Mono 15、`minimumContrast=4.5`、256 色测试卡，warmup 10 帧后 `runtime.GC()`；
working_set 用与任务管理器相同的 `K32GetProcessMemoryInfo`。

| 阶段 | heap_alloc | heap_sys | total_alloc | working_set |
| --- | ---: | ---: | ---: | ---: |
| 改前：`os.ReadFile`、每个 style/weight 变体各一个 face | 95.3 MB | 192.4 MB | 182.6 MB | 未记 |
| 共享 face 后、mmap 前 | 84.1 MB | 179.9 MB | 171.4 MB | 未记 |
| mmap 字体、尚未 FreeOSMemory，warmup 后 | 84.1 MB | 137.9 MB | 141.2 MB | 261.7 MB |
| 再在 `syncGioFonts` 后执行一次 `debug.FreeOSMemory`，warmup 后 | 84.2 MB | 133.7 MB | 141.2 MB | 227.2 MB |

**证据**：改前 inuse heap profile：`SimpleGlyph.parsePoints` 35.5 MB、`Loader.findTableBuffer` 30.0 MB、
`font.NewFace` 2.65 MB（后来合并 face 前是 13.9 MB）；`gioCellRun` 等渲染循环不是常驻大头。
直接对 mmap 字节做 `ParseCollection` 后 heap 仍是 78.0 MB，与 `os.ReadFile` 相同——说明 mmap 省掉的不是
解析结果，而是读文件那 20–30 MB 瞬时副本；单加载 YaHei 的 `heap_sys` 从 192.5 降到 87.6 MB。

**改动**（`gio_run.go`、`gio_fontmmap_windows.go`、`gio_fontmmap_other.go`）：
- `gioReadFontFile` 在 Windows 用 `CreateFile` → `CreateFileMapping(PAGE_READONLY)` → `MapViewOfFile`；
  同一路径缓存一份 view，进程生命期内不 unmapped（解析结果会保留指向 view 的切片）；非 Windows 回退 `os.ReadFile`。
- `gioFontFaceVariants` 为同一源字体的 8 个 style/weight 变体共享一个 `*fontapi.Face`（`gioSharedFace` + `sync.OnceValue`），
  避免 `NewFace` 给每个变体各开一份按 glyph 数分配的 extents 表。live heap 95.3 → 84.1 MB，`NewFace` 13.9 → 2.65 MB。
- （历史）`syncGioFonts` 曾调用一次 `debug.FreeOSMemory()`；2026-12-22 按用户要求连同 `debug.SetMemoryLimit` 一起移除。

**复测**：warmup 后 heap_alloc 84.2 MB、heap_sys 133.7 MB、working_set 227.2 MB；再跑 200 帧 heap_alloc 仍 83.9 MB
（`total_alloc` 只增 44.1 MB，没有逐帧泄漏）。这是单 shaper 的 RunGio-like 测量，不是打开窗口的回放。
**真实窗口复核（未解决）**：重建后重启的 germ.exe（PID 55972，19:17:41 启动）用 `Get-Process` 看到
WorkingSet 333 MB → 349 MB（10 s）→ 366 MB（约 1 min），PrivateMemory 450 MB，仍在上涨；
所以 headless 122 MB 的下降没有转化成真实窗口的同样降幅，WorkingSet 的大头还在动态帧/GPU/Windows 计数里，
不能把这次提交当成 270 MB 问题的完结。

已测：`go test -count=1 -p 1 ./...`、vendored 终端 / vt / windows / driver 测试、`go vet ./...`。## 2026-12-22：Gio 堆的 GOGC 高水位（108 MiB soft limit）

**症状**：mmap/共享 face 后，`ParseCollection` 的 84 MB live heap 是地面；但真实 Germ 进程
WorkingSet 仍 360 MB 且长时间不降（09:05 采样，360→360 MB；PrivateWS 219 MB）。

**复现**：headless 1500 帧、15 fps、1180×760、AdwaitaMono 15sp、minimumContrast 4.5、256 色内容（临时 TestZZPlateau，已删）：

| 设置 | heap_alloc | heap_sys | next_gc | numgc | working_set |
| --- | ---: | ---: | ---: | ---: | ---: |
| 默认 GOGC=100 | 109.8 MB | 179.9 MB | 169.0 MB | 10 | 310.4 MB |
| 默认后强制 runtime.GC | 83.9 MB | 179.9 MB | — | 11 | 310.5 MB |
| GOGC=50 | 115.8 MB | 133.7 MB | 126.6 MB | 20 | 280.2 MB |
| GOMEMLIMIT=128MiB | 85.9 MB | 125.3 MB | 114.4 MB | 18 | 262.2 MB |
| GOMEMLIMIT=112MiB | 93.3 MB | 108.6 MB | 99.2 MB | 30 | 239.5 MB |
| GOMEMLIMIT=108MiB | 85.1 MB | 104.4 MB | 94.8 MB | 40 | 232.9 MB |
| GOMEMLIMIT=104MiB | 87.6 MB | 100.1 MB | 91.3 MB | 59 | 232.7 MB |
| GOMEMLIMIT=100MiB | 84.4 MB | 100.1 MB | 86.0 MB | 182 | 226.3 MB |
| GOMEMLIMIT=96MiB | 84.5 MB | 99.4 MB | 84.5 MB | **4097** | 226.1 MB |

默认 GOGC 的 310 MB WorkingSet 不是逐帧泄漏：强制 GC 后 heap_alloc 回 83.9 MB，
1500 帧 total_alloc 470 MB（线性）。高一截来自 GOGC 把 next-GC 目标抬到 169 MB 的余量；
96 MiB 以下会像以前 32 MiB 一样 GC 抖动（32s 测试墙钟、4097 次 GC）。

**改动**：在 `main()` 中仅当 `debug.SetMemoryLimit(-1) == math.MaxInt64`（用户没设 GOMEMLIMIT）时
`debug.SetMemoryLimit(108 << 20)`。选 108 是因为它是此负载下距 thrash 约 12 MB 的低点，
WorkingSet 310→233 MB、GC 10→40 次；没有切字体、没有回退 mmap。

**未完成**：真实窗口需要重启后复测；headless WorkingSet 232.9 MB 与用户实际 219 MB PrivateWS
不是一个口径。另：剩余 84 MB live（go-text 解析字体表）+ Windows GPU/运行时常驻仍在，这是下一个下限。

### 后续：字形按需解析（lazy glyf）——把最大头砍半

**改动**：go-text 的 `font.NewFont` 对静态字体不再 `tables.ParseGlyf` 整张表，改为 `lazyGlyf` 保存
`glyf` bytes + `loca`，按 gid 只解析用到的 Glyph；度量路径 (`getExtentsFromGlyf`) 只读 10-byte 头部来算 extents，
轮廓路径才 `tables.ParseGlyph`。解码结果放进每字体 **2048 项有界环形缓存**（`lazyGlyf.cache`），避免浏览大量 CJK 后缓存重新长回全量；
有 `fvar` 的变量字体仍走 eager 路径（gvar 需要完整点集）。vendored 文件：`vendor/github.com/go-text/typesetting/font/{font,glyphs,metrics,renderer,lazy_glyf}.go`。

**同一 headless 口径复测**（1180×760、AdwaitaMono 15sp、minimumContrast 4.5、256 色内容、1500 帧 15fps）：

| 阶段 | heap_alloc（warmup GC 后） | heap_alloc（1500 帧峰值） | heap_sys | working_set | numgc |
| --- | ---: | ---: | ---: | ---: | ---: |
| lazy 前，GOMEMLIMIT=108MiB | 84.2 MB | 85.1 MB | 104.4 MB | 232.9 MB | 40 |
| lazy 后，GOMEMLIMIT=108MiB | **40.7 MB** | 62.6 MB | 91.8 MB | 219.9 MB | 14 |
| lazy 后，GOMEMLIMIT=64MiB（当前） | **40.7 MB** | 43.3–47.9 MB | 62–67 MB | **190–196 MB** | 33–34 |

因此 `SimpleGlyph.parsePoints`（旧 28.5 MB inuse）和 `Glyph.parseData`（旧 11.5 MB）从 live heap 中消失；
剩余大头是 `findTableBuffer` 里仍保留的原始 glyf bytes（28.9 MB）和 go-text 的其它字体表。
文本效果预览图的 PNG 哈希在 lazy 前后一致（85309d3…），中文/日文/韩文/组合/框线/方块字形渲染未变。

期间 `main()` 的 GOMEMLIMIT 一度从 108 MiB 调到 **64 MiB**；随后的 lazy＋ResourceSlicer 让 next_gc 只有 21.9 MB，该限制不再约束，最终按用户要求删除（见下）。

#### 再后续：backport 上游 PR #299 `ResourceSlicer`（表格零拷贝）


查上游发现：v0.3.5 之后，go-text 在 PR #299（2026-10-25 合入 main）为 `Loader.RawTable` 加了可选接口
`ResourceSlicer`——如果 `Resource` 实现 `Slice(start,end)`，未压缩的字体表直接返回输入 bytes 的切片，不再复制。
这正是上一行还剩下的 28.9 MB `findTableBuffer` 的来源；上游 issue/PR 说以 Apple Color Emoji 为例可以 193 MB→11 MB。

**本地 backport**：`vendor/github.com/go-text/typesetting/font/opentype/reader.go` 加 `ResourceSlicer` / `NewSlicedResource`
并在 `findTableBuffer` 走 Slice；`vendor/gioui.org/font/opentype/opentype.go` 的 Parse / ParseCollection 从
`bytes.NewReader(src)` 改成 `NewSlicedResource(src)`。字体表直接指向只读映射。
（上游同样提醒：视图在被 face 引用时不能 unmapped；2026-12-25 起由 `gioFontViewCache` 的 lease/refs 保证只在无人引用时释放。）

**同口径复测（lazy + ResourceSlicer，GOMEMLIMIT=64MiB）**：warmup GC 后 heap_alloc **10.6 MB** / heap_sys 28.9 MB /
working_set **119.6 MB**；1500 帧后 heap_alloc 19.5 MB / heap_sys 33.1 MB / next_gc 21.9 MB / working_set **129.9 MB** /
numgc 38 / total_alloc 357.6 MB。相比最初 lazy 前 84 MB live / 233 MB WorkingSet：live −87%，WorkingSet −44%。
此时 64MiB limit 已不约束（next_gc 21.9 MB < 64 MiB）。

**最终：移除所有代码级内存限制**：按用户要求删掉 `main()` 的 `debug.SetMemoryLimit(64<<20)` 和 `syncGioFonts` 的 `debug.FreeOSMemory()`。
同口径无任何 limit 复测：warmup GC 后 heap_alloc 10.6 MB / heap_sys 24.7 MB / working_set 80.7 MB；1500 帧后
heap_alloc 20.7 MB / heap_sys 28.9 MB / next_gc 21.9 MB / working_set **129.9 MB** / numgc 37 / total_alloc 357.5 MB。
去掉限制后与之前持平或更低——节省来自 lazy glyf 与 ResourceSlicer，不靠调 GC。

**参考**：go-text PR #58「Lower memory usage」（关闭，未合入；作者说 14MB 的 GoNoto 70→24MB）、
#60（GPOS 部分已合入）、#299（ResourceSlicer，已合入 main，v0.3.5 尚无）；`golang.org/x/image/font/sfnt` 的 TrueType
读取也是 `GlyphData` 时才 `loadGlyf` 按 gid 解码，佐证按需解析而不是全表展开的做法。



## 2026-12-07：发布产物的体积

`dist/Germ.exe` 已经是符号剥离后的产物：nsgo 的 build 命令固定带 `-trimpath -buildvcs=false` 与
`-s -w`（`cmd/nsgo/commands.go`），产物里 `.symtab` 为 0、没有 DWARF。实测再压缩的余地：

| 尝试 | 结果 |
| --- | --- |
| `-ldflags "-s -w"`（显式再加一次） | 0 字节，本来就是 |
| `-ldflags "-s -w -buildid="` | 0 字节 |
| `-tags nsgo_noshader` | −2 KB（着色器编译器本来就没链进来） |

要再小只能动功能或压缩：MCP 栈约 6.1 MB（去掉外部控制）、UPX 约可再省一半（代价是杀软误报与冷启动解压）。

## 2026-12-07：空闲时的 60 Hz 空转

**症状**：窗口放着不动，单核占用 12–25%（`Get-Process` 的 CPU 时间差，10/15/20 秒窗口多次采样；
最小化后不变，关掉光标闪烁也不变，子进程 bash 为 0%）。

**诊断**（临时加的 `NSGO_TICK_TRACE` 跟踪，现已删除）：10 秒里 `nsgo-tick 600`——整整 600 帧；
同时 `live=0 frames=0 panel=false hud=false wanted=false`，唯一在跑的是
`runs=1 run[id=3 forever=true rate=2]`：光标闪烁是一条 2 Hz 的**无限动画**，它把 60 Hz 的帧时钟
永远撑开，于是每帧都走一遍动画、布局与重绘。

**修复**（vendored nsgo，`internal/platform/windows/animate.go`）：只有当没有帧客户端、没有视图过渡、
没有面板动画、没有 HUD 时，才按 `Animator.FrameRate()` 给 tick 定速（`frameDue`）；其余情况仍每帧都跑。
2 Hz 的光标闪烁因此从 60 帧/秒降到 2 帧/秒，而任何真正需要每帧的东西不受影响。

**验证**：`TestFrameDue`（headless 单元测试）、`go test ./...`、
`go test github.com/nsgo-dev/nsgo/internal/platform/windows`、`germ -selfcheck` 全部通过。
**修复后的端到端 CPU 数字未测**（需要一次开窗口的采样）；按帧数推算应降到原来的 1/30 量级。

## 2026-12-08：渲染帧率可调

`frameRate`（30–240 Hz，默认 60）经 `nsgo.FrameRate` 传到 Windows 后端的帧时钟：帧时钟仍由 DwmFlush 跟随合成器，
但会跳过与上一帧间隔不足 `1/rate` 的那些合成，60 Hz 屏上设 30 就是隔帧画；高于显示器刷新率不产生额外帧。
数值在窗口创建时生效，改完要下次启动。

验证：`TestFrameRateNormalize`、`TestEverySettingsControl`（写入 120 并回读）、`go test -count=1 -p 1 ./...`。
端到端的 CPU/功耗下降**未测**（需要开窗口采样）。

## 2026-12-07：把一次输出并成一帧

全屏 TUI（btop 这类）会把一整帧拆成多次写入。每来一次写入就画一帧时，屏幕会露出“画到一半”的中间态，
看上去就是闪烁；程序的 2026（同步输出）能让行内持住整帧，但并不是每个程序、每条链路都带它。

现在 `applyBatches` 记下最后一次内容变更的时间，`ticked()` 在变更后 4 ms 内先不画，等这一批落齐再一起画；
上限 24 ms（`paintSettled`），持续输出时不会把帧饿死。有 2026 的行内持有逻辑不变。

验证：`TestPaintSettled`（并帧窗口的三条分支）、`TestFrameDue`、`go test -count=1 -p 1 ./...`、`germ -selfcheck`。
端到端的闪烁是否消失需要开窗口人眼确认，标为**未测**。

## 2026-12-14：同步输出帧尾的光标

**症状**：全屏 TUI（Codex、Claude Code 这类）在状态行或正文中间闪出一个光标，位置在输入框与状态行/正文之间跳。

**根因**：Windows ConPTY 会重新排版并再次发送 VT。一个 DEC 2026 帧可以在 `ESC[?25h ESC[?2026l` 处结束，光标显示在该帧最后一次 diff 写到的位置；
真正的 `ESC[?25l ESC[<y>;<x>H ESC[?25h` 落在下一次 ConPTY 输出里，间隔 17–23 ms（慢机器 ≥42 ms）。
终端如果每读到一块输出就画一帧，就会把这个中间状态显示 1–2 帧。仅靠 2026 持有帧也挡不住：帧已经完整结束，括号是配对的。

**修复**（vendored nsgo 与 govt 的回调）：

- govt 增加 `CursorVisibility` 回调；nsgo 跨多次写入记录一帧内是否切换过光标显隐。同步帧结束时若光标处于显示状态且该帧切换过显隐，
  就进入 cursor hold：不采用这个新位置，继续绘制上一个稳定位置的光标；直到后续输出真的改变了光标显隐（或画面里的光标）才解除，
  其他不碰光标的输出不会解除，最多等 60 ms。
  屏幕内容仍立即绘制，只有光标位置被延后确认。这层只在 Windows 生效（ConPTY 分块问题）。
- 没有按显示帧合并终端重绘。试过 `RequestAnimationFrame` 合并（xterm.js 的 RenderDebouncer 风格），
  但终端输出会多等一帧才被合成；30 Hz 的 `frameRate` 下交互明显变慢，已去掉。光标 hold 本身已经消除闪烁。

**验证**：`go test github.com/nsgo-dev/nsgo/base/terminal -run TestGermSynchronizedCursorWaitsForRestore`（帧被拆成多块写入时，第一帧不画状态行光标，restore 后画到新位置，无 restore 时 60 ms 后补画）；
`go test ./...`、`go vet ./...`、`germ.exe -selfcheck`。
**开窗人眼确认未测**。

## 2026-12-08：文字辉光

`glow` 用画布的 `SetShadow`（真高斯模糊）给每段文字画一层同色光晕。开销是**每段一次离屏模糊**，
不是每个字一次；40 行 × 几段 ≈ 每帧几十次。**未测**：真机 60 Hz 下的帧时间与 GPU 占用，需要在窗口里用
`glow` 0 / 50 / 100 各跑一段输出再测；目前只验证了绘制路径与配置映射。

## 2026-12-14：govt v0.8.0

0.8.0 增加了 `HistoryRowRef`、`render.FrameBuffer` 和 `KeyEncoder.EncodeTo` 等复用/免拷贝接口，修复了 `render.Diff`
在只有 `Semantic`/`Protected` 变化时漏标脏行、`Parser.Reset` 重置 OSC 上限、ConPTY 子进程等待与句柄竞态，
以及 Linux PTY 的行规程；`Terminal.Hyperlinks` 改为共享的不可变快照。解析器、终端和屏幕代码进一步拆成小函数以满足
圈复杂度门槛。nsgo 适配层不需要改动；新增的 `FrameBuffer`/`EncodeTo` 尚未接入（未测其在本项目里的收益）。

本机复测（amd64；基线是在 `git worktree` 里跑同一提交的 v0.7.0，避免代码切换的误差）：

| 基准 | 0.7.0 | 0.8.0 |
| --- | --- | --- |
| 彩色输出（4000 行 / 120 列） | 45.3–46.8 MB/s | 41.1–42.6 MB/s |
| 整行擦除 | 39.2–40.7 MB/s | 32.2–32.4 MB/s |
| 80k 行上限回滚滚动 | 38.0–39.0 MB/s | 34.5–35.9 MB/s |

上表是实测回归：写入路径慢了约 8–18%，这轮拆函数没有把分配优化带进 `gbench` 的写入路径。
复测命令：`go test ./tools/gbench -bench 'ColouredOutput|Erase|Scroll' -count 3`。
验证：`go vet ./...`、`go test ./...`、`go test github.com/nsgo-dev/nsgo/base/terminal github.com/nsgo-dev/nsgo/base/terminal/internal/vt github.com/mengzhuo/govt`、`germ.exe -selfcheck`。

## 2026-12-18：TUI 里的 Ctrl+点击链接

**症状**：tmux/opencode 这类全屏 TUI 里带颜色的下划线链接，按住 Ctrl 悬停时鼠标会变成手型，但点击不打开。

**根因**：链接按下时只记下目标 URL，松开时重新在当前屏幕查找同一格的链接，并要求目标相同。TUI 会在按下与松开之间重绘；
尤其是程序开启 any-event mouse tracking 时，鼠标移动会收到 motion report 并重绘，链接格在重绘中短暂消失或改变，
松开时的比较失败，于是静默不打开。

**修复**（vendored nsgo `base/terminal/view.go`）：按下时同时记录链接所在格，松开仍在同一格时直接打开按下时记下的目标；
松开在不同格仍要求当前链接目标一致，保留移开后不打开、拖选的语义。headless 测试覆盖纯文本/OSC 8 链接、滚动历史、
备用屏、鼠标捕获、真实 `mouse-down → press-down` 事件顺序，以及按下后 TUI 重绘再松开。
验证：`go test ./...` 与 vendored 终端包测试；真实 tmux/opencode 点击打开浏览器仍需人工确认。

## 2026-12-18：nsgo v0.7.0（正式版）

nsgo 出了正式版 `v0.7.0`（2026-12-17），从 `v0.6.1-nightly.20261216` 升级过来，不再跟 nightly。
这一版主要是内置签名更新器（替换 Sparkle/WinSparkle）、GPU compute 与 ray query、摄像头/屏幕/语音、
应用内 DevTools，以及大量 core / 组件更新；终端侧包含 `CursorPainter`、`SmoothBlink`、`LabelFunc`、
OSC 9/777 通知和 DEC 2048 in-band resize，Windows 修复了 TSF 输入法合成与候选窗。
上游的破坏性 API 变更（如 `Terminal.Send`/`Paste` 返回 `bool`、`RegisterFont` 返回值）本项目调用点
已经兼容，不需要改业务代码。vendored nsgo 的纯 Go 终端后端、`frameRate` 上限、输出突发合并、
同步帧 cursor hold、备用屏退出清鼠标上报、以及输入法 `VK_PROCESSKEY` 的 Ctrl/Alt 快捷键恢复补丁
全部重新应用；纯 Go vt 端口的 OSC 22 鼠标形状、`SetImageMediums`、Kitty 动画 tick、
in-band resize 仍只是空实现（上游新 `mouse_shape.go` 不参与构建）。

本机实测（amd64）：`Germ.exe` 20.5 MB（上一版 20.3 MB）；`dist` 版 `-selfcheck` 的 cmd 会话
prompt 76ms、echo round-trip 26ms（单次，波动范围内）。
验证：`go vet ./...`、`go test ./...`、
`go test github.com/nsgo-dev/nsgo/base/terminal github.com/nsgo-dev/nsgo/base/terminal/internal/vt github.com/nsgo-dev/nsgo/internal/platform/windows github.com/mengzhuo/govt`、
`go tool nsgo build -target windows_x64 -installers=false`、`Germ.exe -lib`、`Germ.exe -selfcheck`。
真实输入法 + 远程 tmux 的 Ctrl+B 序列仍需人工开窗确认。

## 2026-12-16：nsgo v0.6.1-nightly.20261216

Windows 输入法部分修了两件事：TSF 输入法只往无窗口 RichEdit 里写合成文本、不经过 IMM32 消息，之前
`OnCompositionChange` 从不触发；这次把 TSF 合成上报补上，并给隐藏光标的输入补了 `CompositionBox`，
让候选窗守在光标格子上、合成不会被滚动或位置查询卡住。此前本地补丁让 `HideCaret` 的输入绕开 RichEdit
走 IMM32 来拿合成事件；上游现在能处理隐藏输入了，这条补丁已删除，中文输入法切回英文后 Ctrl+B 失效的问题
走新的 TSF/RichEdit 路径。

新 nightly 还带来 `CompositionClause`（输入法下划线样式）、`CursorPainter`/`SmoothBlink`、
Kitty 图像的 file/temp/shm 传输通道、OSC 22 鼠标形状、Kitty 动画 tick，以及镜像与编辑器相关修复。
纯 Go 端口的适配：`vt.Terminal.MouseShape` 仍恒返回默认形状（无 OSC 22 状态）、
`SetImageMediums` 为空实现、`AnimationTick` 仍恒 false、`ModeInBandResize` 仍只是常量；
`go-sdk` 随 nsgo 升到 v1.9.1。vendored nsgo 仍保留本地补丁：纯 Go 终端后端、`frameRate` 上限、
输出突发合并、同步帧光标 hold 和 resize 后重绘。`CompositionBox`、Clause 样式与 TSF 合成的实际中文
输入体验**未测**（需要开窗和真实输入法）。

同时补了两处终端侧问题：cursor hold 不再被不碰光标的后续输出提前解除，按住到光标显隐再次变化
（最多 60 ms）；纯 Go 端口在离开备用屏时清掉在该备用屏内打开的鼠标上报，避免全屏程序退出后
滚轮把 SGR 序列发进 shell 提示符（进入备用屏前就已打开的鼠标上报保持不动）。

Windows 键盘再补一条：输入法把 Ctrl/Alt 组合键标成 `VK_PROCESSKEY` 时，先用 `ImmGetVirtualKey`
取回真实键（失败则用扫描码），再交给 nsgo 的快捷键匹配。这样输入法激活时终端自己的
`Ctrl+B`、`Ctrl+O` 以及 `Ctrl+B` 后再按 `o` 这类 tmux 序列不会被吞掉；普通字符仍走输入法。
真实输入法和 tmux 序列**未在本机无窗口验证**，需要人工确认。

本机实测：单个 `Germ.exe` 20.3 MB（上一版 19.3 MB）；`germ.exe -selfcheck` 的 cmd 会话
prompt 104ms、echo round-trip 25ms（单次，波动范围内）。
验证：`go vet ./...`、`go test ./...`、
`go test github.com/nsgo-dev/nsgo/base/terminal github.com/nsgo-dev/nsgo/base/terminal/internal/vt github.com/nsgo-dev/nsgo/internal/platform/windows github.com/mengzhuo/govt`、
`germ.exe -selfcheck`。

## 2026-12-15：nsgo v0.6.1-nightly.20261213

新 nightly 带来行缓存渲染、带选项的搜索（大小写、正则、整词）、终端行缓存与帧时钟的动画定速
（`frameclock.go` 的 `animationFramePace`）、`Terminal.Send` 的输入背压返回值、同步提交的呈现序号、
in-band resize 模式与 Kitty 图形动画钩子。Go 下限升到 1.27.5。
纯 Go 端口的适配：`Terminal.Send` 改为返回是否入队，Germ 的 `Session` 接口与测试桩同步；
`vt.Terminal` 补上 `AnimationTick`（无 Kitty 动画，恒 false）和 `ModeInBandResize` 常量，
这两个上游特性在纯 Go 端口仍是空实现（未测）。vendored nsgo 仍带本地补丁：纯 Go 终端后端、
`frameRate` 上限、输出突发合并、同步帧光标 hold 和 resize 后重绘；旧的 `frameDue` 由上游帧时钟的
动画定速取代并删除，配置的帧率上限保留在 `frameclock.go`，测试改为 `TestFrameRateDue`。

本机实测（amd64，`build.cmd`）：单个 `Germ.exe` 19.3 MB（更新前 18.3 MB）；
`germ.exe -selfcheck` 的 cmd 会话：prompt 77ms、echo round-trip 27ms。
验证：`go vet ./...`、`go test ./...`、
`go test github.com/nsgo-dev/nsgo/base/terminal github.com/nsgo-dev/nsgo/base/terminal/internal/vt github.com/nsgo-dev/nsgo/internal/platform/windows github.com/mengzhuo/govt`、
`germ.exe -selfcheck`。**开窗口的帧时间与 CPU 数字未测**（需要窗口采样）。

## 2026-12-09：govt v0.7.0

0.7.0 把输入编码、DCS 能力表、字符集转换、键名和模式表里的固定 map 换成了 switch 辅助函数（按键事件不再分配 map），
DEC 私有模式和 ANSI 模式改用定长 bool 数组；SGR/DA1 响应改用 `strings.Builder`；默认 256 色调色板变成共享不可变单例，
`render.Frame.Palette` 变成指针，调色板修改走写时复制；`Row` 加了代数戳（`Row.Gen`），`render.Diff` 对未变化的行快速跳过；
`rowRing` 的环绕用条件加减代替取模，`rowBlank` 按 64 位字检查。破坏性变更：结构体字段重排、`Cell` 字段顺序变化，
nsgo 适配层只需要把 `resolvedRGB` 的调色板参数改成指针。

本机复测（amd64，相对 0.6.3）：

| 基准 | 0.6.3 | 0.7.0 |
| --- | --- | --- |
| 彩色输出（4000 行 / 120 列） | 42.6–42.8 MB/s | **46.1–46.8 MB/s** |
| 整行擦除 | 38.7–39.1 MB/s | 39.6 MB/s |
| 回滚滚动 | 35.7–36.6 MB/s | **37.1–39.8 MB/s** |

回滚与 TUI 的堆行为不变：120 列 10000 行上限仍约 49 MB，满容量后 2 万行不再增长；2000 帧 TUI 重绘 +0.17 MB。

## 2026-12-08：govt v0.6.3

0.6.3 补上了 0.6.2 剩下的那处不一致：`ESC[3J` 现在也保留回滚环和复用池，不再整块释放再重建。
复测（120 列、10000 行上限）：满容量 49,175 KiB → `ESC[3J` 后 **49,456 KiB（不回落）** → 再填 12,000 行 49,466 KiB；
`ClearHistory()` API 同样保持在 49,481 KiB。另新增 `HistoryRowLen`/`HistoryRowWrapped` 的免拷贝行元数据，reflow 复用活动行切片。

吞吐（amd64）与 0.6.2 持平：彩色输出 42.6–42.8 MB/s、整行擦除 38.7–39.1 MB/s、回滚滚动 35.7–36.6 MB/s。

## 2026-12-08：govt v0.6.2

0.6.2 收掉了上一轮提的几条：`ClearHistory` 保留环形缓冲并把行单元格放进复用池、`SetScrollbackMaxBytes` 用免分配的 `rowByteLen`、
`Truncate`/`KeepLast` 回收被删行的单元格；新增 `Callbacks.SynchronizedOutput`、`Options.SuppressXTVERSION` 和 `ScrollbackBytes`/`ReleaseScrollback`。

本机复测（120 列、10000 行上限，堆采样）：

- 满容量后继续写 2 万行，堆稳定在 49.2 MB；
- `ClearHistory()` API 之后堆 **49.4 MB 不回落**，再填 12,000 行仍 49.4 MB（不再整块重建）；
- 但程序发的 `ESC[3J` 仍走 `Screen.eraseDisplay(3)`（`screen.go:1080` 直接 `scrollback.Clear()`），堆会掉到 1.2 MB 再涨回 49.2 MB——与 `ClearHistory()` 的行为不一致，是上游还可以修的一处。

吞吐（amd64）与 0.6.1 持平：彩色输出 40.6–42.2 MB/s、整行擦除 40.3–41.7 MB/s、回滚滚动 34.6–36.6 MB/s。

## 2026-12-08：govt v0.6.1

0.6.1 的性能项主要不在 amd64：arm64 的单元格填充 / ASCII 填充 / 清零换成 NEON，riscv64 用 32 字节块扫描、
RGBA 填充一次写 8 像素；整屏擦除（CSI 2J）按行直接置空白位，不再逐格重扫。本机（amd64）复测与 0.6.0 持平：

| 基准 | 0.6.0 | 0.6.1 |
| --- | --- | --- |
| 彩色输出（4000 行 / 120 列） | 42.8–43.5 MB/s | 40.6–42.2 MB/s |
| 整行擦除 | 40.2–40.4 MB/s | 40.3–41.7 MB/s |
| 回滚滚动 | 36.6–37.2 MB/s | 34.6–36.6 MB/s |

差异在噪声范围内；`Cell` 的破坏性变更与 nsgo 适配层已在 0.6.0 完成。复测：`go test ./tools/gbench -bench 'ColouredOutput|Erase|Scroll' -count 2`。

## 2026-12-07：govt v0.6.0

0.6.0 把 `Cell` 从 56 字节缩到 40 字节，并新增了按行设置回滚上限的 `SetScrollbackMaxRows`：

- 行填充、滚动、擦除的带宽因此少约 29%，SIMD 内核改成 40 字节步长。
- `Combining` 从 `[]rune` 改为不可变的 `*Grapheme`，配套 `CombiningLen` / `CombiningAt` / `CombiningRunes`；
  nsgo 适配层里四处按 rune 遍历的地方改成了不分配的索引循环。
- `SetScrollbackMaxRows` 让 Germ 可以把回滚缓冲按**行**设置：配置项 `scrollback` 从字节改成行，
  默认 10000 行，任何列宽下都是这个行数；旧配置里的字节值在加载时按 120 列换算（16 MiB → 2496 行）。

| 基准 | 0.5.3 | 0.6.0 |
| --- | --- | --- |
| 彩色输出（4000 行 / 120 列） | 37.4–38.3 MB/s，5–6 次分配/轮 | **42.8–43.5 MB/s**，5 次分配/轮 |
| 整行擦除 | 37.8–39.5 MB/s | **40.2–40.4 MB/s**，0 分配 |
| 回滚滚动 | 31.2–32.8 MB/s | **36.6–37.2 MB/s** |

复测：`go test ./tools/gbench -bench 'ColouredOutput|Erase|Scroll' -count 2`；`go test -count=1 -p 1 ./...`、
`go test github.com/mengzhuo/govt`、`germ -selfcheck`（`govt v0.6.0 (pure Go)`）全部通过。

## 2026-12-07：govt v0.5.3

0.5.3 是一次实打实的性能版本，也把我们 0.5.2 上那处本地补丁收进了上游：

- **回滚缓冲改成定长行环形缓冲**（新增 `rowring.go`）：压入一行是摊还 O(1)，不再整表搬移，`Row` 存储按配置上限预分配。
- **ASCII 行记录 `HasWide`**，纯 ASCII 行跳过逐格宽字符扫描。
- **整行擦除**在受保护单元不可能残留时直接置空白位，省掉第二遍扫描（下面 Erase 的数就是这项）。
- **字节记账只在设置字节预算时维护**，并用免分配的 UTF-8 长度遍历——正是本仓库此前打在 0.5.2 上的那处补丁。

因此 `vendor/github.com/mengzhuo/govt` 现在是**原样的 v0.5.3**，govt 这层不再有本地补丁；仓库里剩下的唯一 vendor 补丁是 nsgo 的帧时钟定速。

| 基准 | 0.5.2 + 本地补丁 | 0.5.3 原样 |
| --- | --- | --- |
| 彩色输出（4000 行 / 120 列 / 16 MiB 预算） | 35.5 MB/s，18 次分配/轮 | **37.4–38.3 MB/s**，5–6 次分配/轮 |
| 整行擦除 | 16.2 MB/s | **37.8–39.5 MB/s**，0 分配 |
| 回滚 1,000 / 5,000 / 20,000 行 | 28–35 MB/s | 38.8–39.9 / 33.1–34.2 / 31.6–32.8 MB/s |

复测：`go test ./tools/gbench -bench 'ColouredOutput|Erase|RowCaps' -count 3`；
`go test github.com/mengzhuo/govt`、`go test -count=1 -p 1 ./...`、`germ -selfcheck`（`govt v0.5.3 (pure Go)`）全部通过。

## 2026-12-07：govt v0.5.2 与字节记账

0.5.2 的 CHANGELOG 把 12-06 我们打的那处补丁收了进去（"scrollback eviction now advances the slice and
appends"，并引用了同一组 0.08 → ~25 MB/s 的数字），本地那处搬移补丁因此删除。但 0.5.2 为字节预算
新加的行内记账在**每条滚入行**上调用 `rowText()`（构造字符串）：

| 版本 | 彩色输出吞吐 | 分配 |
| --- | --- | --- |
| 0.5.1 + 本地搬移补丁 | 33.8 MB/s | 12 次/轮 |
| 0.5.2 原样 | **10.4 MB/s** | **45,305 次/轮、8.4 MB** |
| 0.5.2 + 条件记账（本仓库） | **35.5 MB/s** | 18 次/轮 |

记账只服务于 `SetScrollbackMaxBytes`，而 Germ 用的是行数上限。改法是：只在设置了字节预算时记账，
开启时用已有的 `rebuildScrollbackBytes()` 补齐；`rowByteLen` 不再构造字符串，改为按单元计字节
（与 `len(rowText(r))` 等价）。0.5.2 自带的 `scrollback_bytes_cache_test.go` 相应改成在字节预算模式下
验证——这条用例原本依赖“始终记账”，属于上游假设，不是行为要求。

## 2026-12-06：govt v0.5.1 与回滚缓冲

**基线**（`go test ./tools/gbench -bench RowCaps -count 3`，4000 行彩色输出、120 列、每轮约 260 KB）：

| 回滚上限 | govt v0.5.1 原样 | 本仓库补丁后 |
| --- | --- | --- |
| 1,000 行 | 22.5 MB/s | 32.1–33.2 MB/s |
| 5,000 行 | 8.4 MB/s | 32.0–33.0 MB/s |
| 20,000 行 | 2.8 MB/s | 30.0–30.7 MB/s |
| 80,000 行 | **0.08 MB/s** | 27.7–28.1 MB/s |

两个根因都在移植层，不在解析器：

1. `vendor/github.com/mengzhuo/govt/screen.go` 的 `pushScrollback`：回滚满了以后每滚一行做一次
   `copy(s.scrollback, s.scrollback[1:])`，是 O(行数) 的指针搬移，持续输出于是变成二次方。
   改成前移切片再 `append`（append 自带余量，摊还 O(1)）。80k 行下 **0.08 → 28 MB/s（约 350×）**。
2. nsgo 适配层把「字节预算」按 `/80` 换算成行数：默认 16 MiB 变成 209,715 行，120 列时是约 1.3 GB 的单元格。
   改成 `bytes / (cols × 56)`（单元格 56 字节，与 cellfill 的 stride 同源），16 MiB 在 120 列下是 2,496 行、
   约 16.8 MB，并且由 `TestGovtScrollbackBudgetFollowsWidth` 固定住。

**上游 0.5.1 的 AVX2 没有成为瓶颈**：`internal/cellfill/fill_amd64.s`、`color/blend_amd64.s`、
`internal/ascii/ascii_amd64.s` 是手写汇编，经 `internal/cpu.HasAVX2` 分派；但整行擦除基准在 0.5.0 与 0.5.1
都是 **16.2 MB/s、0 分配**，说明这条路径由解析而非填充决定。所以没有再加自写 SIMD 内核——没有数据的汇编
只会扩大维护面。

**未做**：`SetScrollbackMaxBytes` 的字节路径每滚一行重扫全部回滚行（`scrollbackBytes()`），比行数上限慢一个量级；
Germ 不用它，因此未修，留作上游问题。

## 未测（不做没有数据的优化）

- **端到端大流量吞吐**：仿真内核已测（见上表与下一节），`cat` 一个 100 MB 文件时 PTY→屏幕的 MB/s 与掉帧仍未测。
- **滚动缓冲深度**对内存的影响（当前默认 10000 行）。
- **超宽字符/emoji** 密集行的布局耗时。
- **冷启动**与杀毒软件介入后的启动时间。
- 多标签（>8）同时输出时的调度行为。

要补这些，最省事的入口是在 `internal/selfcheck` 里加一个 `-throughput` 模式：起一个 `cmd.exe /c type bigfile.txt` 的会话，
从第一块输出到最后一行到达计时，同时记录 `runtime.ReadMemStats` 与 `GODEBUG=gctrace=1`。这比凭感觉「优化一下缓冲」有意义。

## 已经做过的取舍（有依据的）

1. **不自己写 VT 解析器**。govt 已经覆盖 24-bit 色、grapheme、宽字符、备用屏、Kitty 键盘协议、OSC 52 等；
   自己写意味着几万行代码和无数边缘 bug。依赖评估四问：
   - 能否不引入？不能，标准库没有 VT 仿真。
   - 是否活跃？govt 与 nsgo 都在活跃开发。
   - 代价多大？govt 是约 400 KB 的纯 Go 源码（v0.8.0 模块 zip 387 KB），无 cgo、无 DLL、无运行时网络。
   - 风险如何？MIT；API 由本地 vendor 固定，nsgo 的纯 Go 端口已封装。
2. **不自己写窗口层**。Direct2D 的最小可用封装就是几千行 COM 样板；nsgo 已经做了，且有 `nsgotest` 帮忙做无窗口测试。
3. **shell 发现只做文件系统判断**，不 `exec` 探测版本：启动路径上不允许多花 200 ms 去问每个候选「--version」。
4. **标签页状态用一把互斥锁**，不用无锁结构：临界区是一次 slice 追加，锁竞争不是瓶颈，简化带来了可测性（假会话测试）。
