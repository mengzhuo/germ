# 圆盘半径完全由字号驱动设计

日期：2026-12-03
状态：用户已选择并批准“完全由字号驱动”方案

## 目标

中心关闭圆和整个圆盘外圆都不再使用与字号无关的固定几何下限。字号是最小尺度的来源，图标、文字和内边距继续决定实际安全尺寸。

## 已确认的行为

- 中心关闭圆取消固定 22 点半径下限。
- 整个圆盘取消 `20 * iconSize` 的固定外径倍率。
- `radialSize` 仍是用户最小外径，默认 230 点、0 恢复默认、配置上限 560 点不变。
- `radialSize` 允许更小的正数，配置正数下限从 280 改为 1 点；几何层再把实际最小外径提升为 `2 * textSize`，因此最小外半径的来源是当前字号。
- 默认 13 点字号、默认 `radialSize = 230` 时，实际外径从原来的 480 点变为 230 点。
- 小字号、小 `radialSize`、0 padding 时允许进一步缩小，但不得裁掉关闭图标、操作图标或完整显示的文字。
- `radialPadding`、实时终端字号、边缘可见弧和 resize 保留 metrics 的既有行为不变。

## 几何公式

沿用现有规范化后的 `textSize`、`iconSize` 和 `padding`：

```text
closeIconSize = 0.85 * iconSize
closeRadius = max(textSize, closeIconSize / 2)
inner = closeRadius + padding
contentHeight = iconTop + textBaseline + textSize / 4
userDiameter = clamp(radialSize, 1, 560)  // 0 在配置层恢复 230
minimumDiameter = max(userDiameter, 2 * textSize)
outer = max(minimumDiameter / 2, inner + 2 * padding + contentHeight)
diameter = 2 * outer
```

中心圆的半径可以降到字号；若关闭图标需要更多空间，则优先保证图标完整。外圆的字号下限只是最小值，内容和 padding 可以把实际外径继续撑大。

## 配置与界面

- `RadialSizeMin` 改为 1.0，设置面板数字输入同步使用这一范围。
- `Default()` 使用 230；`Normalize()` 仍把 0 和 NaN 恢复为默认，把有限正数夹到 1–560。
- 正无穷按现有夹取规则得到 560，负值和负无穷得到 1。
- `MinimumDiameter` 保存几何层最终采用的最小外径；resize 继续使用它，不重读配置或终端字号。
- 不新增配置项，不改变 MCP 接口结构。

## 测试与文档

- 配置测试覆盖小正数保留、0 恢复默认、负数夹到 1、超过上限夹到 560。
- 几何测试覆盖中心圆字号下限、关闭图标容纳、默认外径 230、小字号紧凑布局，以及内容和 padding 撑大外径。
- 更新 resize 期望：32 点字号、19 点 padding、用户最小外径 437 时保持 437，不再期待固定倍率产生的 800。
- 运行全部无窗口测试、静态检查、无 cgo 检查、三个构建入口、Windows x64 打包和进程自检。
- README 更新 `radialSize` 范围、字号驱动的最小半径以及默认实际外径；不宣称已做 GUI 像素人工验收。

## 非目标

不调整图标与字号的现有比例，不改变菜单动作、主题、键盘操作或边缘裁剪策略，不引入新依赖，不修改终端仿真器。
