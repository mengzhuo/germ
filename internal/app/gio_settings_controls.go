package app

// Gio settings rows and controls: measurement, cards, switches, fields,
// steppers, sliders and search fields.

import (
	"image"
	"math"
	"strconv"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
)

type gioSettingRow struct {
	cat, group, item int
	key              string
	height           int
}

type gioSettingCard struct {
	heading string
	rows    []gioSettingRow
	height  int
}

func (st *gioState) gioSettingCards(gtx layout.Context, s *gioSettings, geom gioSettingsGeom) []gioSettingCard {
	var cards []gioSettingCard
	if q := s.query; q != "" {
		lastCat := -1
		for _, r := range ui.SearchSettings(s.cats, q) {
			if r.Category != lastCat {
				cards = append(cards, gioSettingCard{heading: gioCatTitle(s.cats[r.Category])})
				lastCat = r.Category
			}
			card := &cards[len(cards)-1]
			it := s.cats[r.Category].Groups[r.Group].Items[r.Item]
			row := gioSettingRow{cat: r.Category, group: r.Group, item: r.Item,
				key: s.cats[r.Category].ID + "\x00" + it.ID}
			row.height = st.gioSettingRowHeight(gtx, s, geom, row.key, it)
			card.rows = append(card.rows, row)
			card.height += row.height
		}
		return cards
	}
	cat := s.cats[s.category]
	for gi := range cat.Groups {
		g := &cat.Groups[gi]
		if len(g.Items) == 0 {
			continue
		}
		card := gioSettingCard{heading: gioGroupTitle(*g)}
		for ii := range g.Items {
			it := &g.Items[ii]
			row := gioSettingRow{cat: s.category, group: gi, item: ii, key: cat.ID + "\x00" + it.ID}
			row.height = st.gioSettingRowHeight(gtx, s, geom, row.key, *it)
			card.rows = append(card.rows, row)
			card.height += row.height
		}
		cards = append(cards, card)
	}
	return cards
}

func gioSettingControlHeight(gtx layout.Context, it ui.SettingsItem) int {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	if it.ID == "palette" {
		return dp(98)
	}
	if it.ID == "menu-content" {
		return len(config.AllMenuItems()) * dp(30)
	}
	if it.ID == "cursor-image" {
		return dp(34)
	}
	switch it.Control.(type) {
	case ui.Slider:
		return dp(30)
	case ui.Input:
		return dp(34)
	case ui.Select[string], ui.NumberInput, ui.Button:
		return dp(32)
	case ui.Switch:
		return dp(24)
	case core.Text, ui.Link:
		return dp(20)
	}
	if it.Stacked {
		return dp(30)
	}
	return dp(20)
}

// gioLicenseText returns the text of a collapsible license item, if this
// item is one. The old nsgo Collapsible read a.licenseOpen; the Gio view keeps
// its own expanded map instead.
func gioLicenseText(it ui.SettingsItem) (string, bool) {
	c, ok := it.Content.(ui.Collapsible)
	if !ok {
		return "", false
	}
	in, ok := c.Content.(core.Input)
	if !ok {
		return "", false
	}
	return in.DefaultValue, true
}

func (st *gioState) gioSettingRowHeight(gtx layout.Context, s *gioSettings, geom gioSettingsGeom, key string, it ui.SettingsItem) int {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	tw := geom.textW
	if it.Stacked {
		tw = geom.innerW
	}
	body, collapse := gioLicenseText(it)
	if collapse {
		tw = geom.innerW - dp(26)
	}
	titleSz := gioMeasureText(gtx, st.th, 13.5, gfont.Medium, it.Title, tw, 2)
	textH := titleSz.Y
	if it.Description != "" {
		d := gioMeasureText(gtx, st.th, 12, gfont.Normal, it.Description, tw, 2)
		textH += dp(3) + d.Y
	}
	rh := dp(12) + textH + dp(12)
	if rh < dp(52) {
		rh = dp(52)
	}
	if collapse {
		if s.expanded[key] && body != "" {
			rh += dp(8) + gioMeasureText(gtx, st.th, 11.5, gfont.Normal, body, geom.innerW, 1<<20).Y + dp(6)
		}
		return rh
	}
	if it.Stacked {
		rh = dp(12) + textH + dp(10) + gioSettingControlHeight(gtx, it) + dp(12)
	}
	return rh
}

func (st *gioState) gioSettingsHeight(gtx layout.Context, s *gioSettings, cards []gioSettingCard) int {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	total := 0
	for i := range cards {
		if cards[i].heading != "" {
			total += dp(24)
		}
		total += cards[i].height
		total += dp(12)
	}
	return total
}

func (st *gioState) drawGioSettingCards(gtx layout.Context, s *gioSettings, t gioColors, geom gioSettingsGeom, cards []gioSettingCard, top, bottom int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	clipBox := image.Rect(geom.mainL, top, geom.mainR, bottom)
	y := top - s.scroll
	for ci := range cards {
		c := &cards[ci]
		if c.heading != "" {
			if y+dp(24) > top && y < bottom {
				gioTextAt(gtx, st.th, c.heading, image.Pt(geom.mainL+dp(2), y+dp(3)), geom.mainR-geom.mainL, 11.5, gfont.Medium, t.muted, 1)
			}
			y += dp(24)
		}
		cardRect := image.Rect(geom.mainL, y, geom.mainL+geom.cardW, y+c.height)
		if cardRect.Overlaps(clipBox) {
			gioFillRound(gtx.Ops, cardRect, dp(10), t.surface)
			gioStrokeRound(gtx.Ops, cardRect, dp(10), 1, t.border)
		}
		ry := y
		for ri := range c.rows {
			r := &c.rows[ri]
			if ry+r.height > top && ry < bottom {
				if ri > 0 {
					gioFillRect(gtx.Ops, image.Rect(geom.mainL+dp(16), ry, geom.mainL+geom.cardW-dp(16), ry+1), t.border)
				}
				st.drawGioSettingRow(gtx, s, t, geom, r, ry)
			}
			ry += r.height
		}
		y += c.height + dp(12)
	}
}

func (st *gioState) drawGioSettingRow(gtx layout.Context, s *gioSettings, t gioColors, geom gioSettingsGeom, r *gioSettingRow, rowY int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	it := s.cats[r.cat].Groups[r.group].Items[r.item]
	x := geom.mainL + dp(16)
	tw := geom.textW
	if it.Stacked {
		tw = geom.innerW
	}
	titleSz := gioMeasureText(gtx, st.th, 13.5, gfont.Medium, it.Title, tw, 2)
	descSz := image.Point{}
	if it.Description != "" {
		descSz = gioMeasureText(gtx, st.th, 12, gfont.Normal, it.Description, tw, 2)
	}
	textH := titleSz.Y
	if it.Description != "" {
		textH += dp(3) + descSz.Y
	}

	if it.Stacked {
		ty := rowY + dp(12)
		gioTextAt(gtx, st.th, it.Title, image.Pt(x, ty), tw, 13.5, gfont.Medium, t.text, 2)
		if it.Description != "" {
			gioTextAt(gtx, st.th, it.Description, image.Pt(x, ty+titleSz.Y+dp(3)), tw, 12, gfont.Normal, t.muted, 2)
		}
		ctrlY := ty + textH + dp(10)
		ctrlH := rowY + r.height - dp(12) - ctrlY
		switch it.ID {
		case "palette":
			st.drawGioPaletteControl(gtx, s, t, r.key, x, ctrlY, geom.innerW, ctrlH)
		case "menu-content":
			st.drawGioMenuEditor(gtx, s, t, r.key, x, ctrlY, geom.innerW, ctrlH)
		case "cursor-image":
			st.drawGioCursorImageControl(gtx, s, t, r.key, x, ctrlY, geom.innerW, ctrlH)
		default:
			st.drawGioSettingControl(gtx, s, t, r.key, it, x, ctrlY, geom.innerW, ctrlH)
		}
		return
	}

	if body, collapse := gioLicenseText(it); collapse {
		tw = geom.innerW - dp(26)
		click := st.settingClick(r.key)
		clicked := click.Clicked(gtx)
		hover := click.Hovered()
		ty := rowY + dp(12)
		titleCol := t.text
		if hover {
			titleCol = t.accent
		}
		gioTextAt(gtx, st.th, it.Title, image.Pt(x, ty), tw, 13.5, gfont.Medium, titleCol, 2)
		arrow := image.Rect(x+tw+dp(4), ty+(titleSz.Y-dp(18))/2, x+tw+dp(22), ty+(titleSz.Y-dp(18))/2+dp(18))
		gioIconChevron(gtx.Ops, arrow, t.muted, 1.4, s.expanded[r.key])
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(tw+dp(22), r.height))
		roff := op.Offset(image.Pt(x, rowY)).Push(gtx.Ops)
		click.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(tw+dp(22), r.height)} })
		roff.Pop()
		if s.expanded[r.key] && body != "" {
			bodyY := ty + textH + dp(8)
			gioTextAt(gtx, st.th, body, image.Pt(x, bodyY), geom.innerW, 11.5, gfont.Normal, t.muted, 1<<20)
		}
		if clicked {
			s.expanded[r.key] = !s.expanded[r.key]
		}
		return
	}

	ty := rowY + (r.height-textH)/2
	gioTextAt(gtx, st.th, it.Title, image.Pt(x, ty), tw, 13.5, gfont.Medium, t.text, 2)
	if it.Description != "" {
		gioTextAt(gtx, st.th, it.Description, image.Pt(x, ty+titleSz.Y+dp(3)), tw, 12, gfont.Normal, t.muted, 2)
	}
	ctrlX := geom.mainL + geom.cardW - dp(16) - geom.ctrlW
	st.drawGioSettingControl(gtx, s, t, r.key, it, ctrlX, rowY, geom.ctrlW, r.height)
}

// drawGioSearchField draws a rounded search box with a magnifier and editor.
func (st *gioState) drawGioSearchField(gtx layout.Context, ed *widget.Editor, t gioColors, placeholder string, r image.Rectangle) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	if ed.SingleLine == false {
		ed.SingleLine = true
	}
	border := t.border
	if gtx.Focused(ed) {
		border = t.accent
	}
	gioFillRound(gtx.Ops, r, dp(8), t.base)
	gioStrokeRound(gtx.Ops, r, dp(8), 1, border)
	cx, cy := r.Min.X+dp(13), r.Min.Y+r.Dy()/2
	gioStrokeCircle(gtx.Ops, image.Rect(cx-dp(4), cy-dp(4), cx+dp(4), cy+dp(4)), 1.3, t.faint)
	gioLine(gtx.Ops, float32(cx+dp(3)), float32(cy+dp(3)), float32(cx+dp(7)), float32(cy+dp(7)), 1.3, t.faint)

	ctx := gtx
	ctx.Constraints = layout.Constraints{Min: image.Pt(r.Dx()-dp(38), 0), Max: image.Pt(r.Dx()-dp(38), r.Dy()-dp(8))}
	off := op.Offset(image.Pt(r.Min.X+dp(28), r.Min.Y+dp(6))).Push(gtx.Ops)
	es := material.Editor(st.th, ed, placeholder)
	es.TextSize = unit.Sp(13)
	es.Color = t.text
	es.HintColor = t.faint
	es.SelectionColor = gioWithAlpha(t.accent, 0x60)
	es.Layout(ctx)
	off.Pop()
}

// ---- controls ----

func (st *gioState) drawGioSettingControl(gtx layout.Context, s *gioSettings, t gioColors, key string, it ui.SettingsItem, x, y, w, h int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	ctrl := it.Control
	if ctrl == nil {
		return
	}
	switch c := ctrl.(type) {
	case ui.Select[string]:
		fh := dp(32)
		if fh > h {
			fh = h
		}
		fy := y + (h-fh)/2
		click := st.settingClick(key)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(w, fh))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		options := c.Options
		if c.OptionsFunc != nil {
			options = c.OptionsFunc()
		}
		val := c.Value()
		label := c.Placeholder
		found := false
		for _, o := range options {
			if o.Value == val {
				label = gioOptionLabel(o)
				found = true
				break
			}
		}
		textCol := t.text
		if !found {
			textCol = t.faint
			if label == "" {
				label = "—"
			}
		}
		border := t.border
		if hover {
			border = t.borderStrong
		}
		off := op.Offset(image.Pt(x, fy)).Push(gtx.Ops)
		gioFillRound(gtx.Ops, image.Rect(0, 0, w, fh), dp(8), t.base)
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, w, fh), dp(8), 1, border)
		click.Layout(cctx, func(lctx layout.Context) layout.Dimensions {
			maxW := w - 32
			if maxW < 8 {
				maxW = 8
			}
			sz := gioMeasureText(lctx, st.th, 12.5, gfont.Normal, label, maxW, 1)
			gioTextAt(lctx, st.th, label, image.Pt(12, (fh-sz.Y)/2), maxW, 12.5, gfont.Normal, textCol, 1)
			gioIconChevron(lctx.Ops, image.Rect(w-24, 6, w-8, fh-6), t.muted, 1.4, false)
			return layout.Dimensions{Size: image.Pt(w, fh)}
		})
		off.Pop()
		if clicked {
			st.openGioSelect(key, it.Title, c)
		}

	case ui.Switch:
		sw, sh := dp(40), dp(22)
		if sw > w {
			sw = w
		}
		sx := x + w - sw
		syy := y + (h-sh)/2
		click := st.settingClick(key)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(sw, sh))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		checked := c.Checked()
		off := op.Offset(image.Pt(sx, syy)).Push(gtx.Ops)
		track := t.border
		if checked {
			track = t.accent
		} else if hover {
			track = t.borderStrong
		}
		gioFillRound(gtx.Ops, image.Rect(0, 0, sw, sh), sh/2, track)
		knobD := sh - 4
		kx := 2
		if checked {
			kx = sw - 2 - knobD
		}
		knobCol := t.text
		if checked {
			knobCol = t.onAccent
		}
		gioFillCircle(gtx.Ops, image.Rect(kx, 2, kx+knobD, 2+knobD), knobCol)
		click.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(sw, sh)} })
		off.Pop()
		if clicked {
			c.OnChange(!checked)
		}

	case ui.NumberInput:
		fw := w
		if fw > dp(150) {
			fw = dp(150)
		}
		fh := dp(32)
		if fh > h {
			fh = h
		}
		fx := x + w - fw
		fy := y + (h-fh)/2
		minus := st.settingClick(key + ":minus")
		plus := st.settingClick(key + ":plus")
		mctx := gtx
		mctx.Constraints = layout.Exact(image.Pt(dp(30), fh))
		pctx := gtx
		pctx.Constraints = layout.Exact(image.Pt(dp(30), fh))
		minusClicked := minus.Clicked(mctx)
		minusHover := minus.Hovered()
		plusClicked := plus.Clicked(pctx)
		plusHover := plus.Hovered()
		off := op.Offset(image.Pt(fx, fy)).Push(gtx.Ops)
		gioFillRound(gtx.Ops, image.Rect(0, 0, fw, fh), dp(8), t.base)
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, fw, fh), dp(8), 1, t.border)
		mw := dp(30)
		mo := op.Offset(image.Pt(0, 0)).Push(gtx.Ops)
		if minusHover {
			gioFillRound(gtx.Ops, image.Rect(2, 2, mw-2, fh-2), dp(6), t.hover)
		}
		gioLine(gtx.Ops, float32(mw/2-5), float32(fh/2), float32(mw/2+5), float32(fh/2), 1.5, t.muted)
		minus.Layout(mctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(mw, fh)} })
		mo.Pop()
		po := op.Offset(image.Pt(fw-mw, 0)).Push(gtx.Ops)
		if plusHover {
			gioFillRound(gtx.Ops, image.Rect(2, 2, mw-2, fh-2), dp(6), t.hover)
		}
		gioLine(gtx.Ops, float32(mw/2-5), float32(fh/2), float32(mw/2+5), float32(fh/2), 1.5, t.muted)
		gioLine(gtx.Ops, float32(mw/2), float32(fh/2-5), float32(mw/2), float32(fh/2+5), 1.5, t.muted)
		plus.Layout(pctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(mw, fh)} })
		po.Pop()
		v := c.Value()
		shown := gioNumberText(c, v)
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Normal, shown, fw-2*mw, 1)
		gioTextAt(gtx, st.th, shown, image.Pt(mw+(fw-2*mw-sz.X)/2, (fh-sz.Y)/2), fw-2*mw, 12.5, gfont.Normal, t.text, 1)
		off.Pop()
		step := c.Step
		if step <= 0 {
			step = 1
		}
		if minusClicked || plusClicked {
			dir := 1.0
			if minusClicked {
				dir = -1
			}
			nv := v + dir*step
			if c.Max > c.Min {
				if nv < c.Min {
					nv = c.Min
				}
				if nv > c.Max {
					nv = c.Max
				}
			}
			c.OnChange(nv)
		}

	case ui.Slider:
		v := c.Value()
		lo, hi, step := c.Min, c.Max, c.Step
		if c.MinFunc != nil {
			lo = c.MinFunc()
		}
		if c.MaxFunc != nil {
			hi = c.MaxFunc()
		}
		if c.StepFunc != nil {
			step = c.StepFunc()
		}
		if hi <= lo {
			hi = lo + 100
		}
		if step <= 0 {
			step = (hi - lo) / 20
		}
		fg := s.floats[key]
		if fg == nil {
			fg = new(widget.Float)
			s.floats[key] = fg
		}
		if !fg.Dragging() {
			fg.Value = float32((v - lo) / (hi - lo))
		}
		shown := gioSliderText(c, v)
		sw := gioMeasureText(gtx, st.th, 12.5, gfont.Normal, shown, dp(70), 1).X
		if sw < dp(24) {
			sw = dp(24)
		}
		if sw > dp(70) {
			sw = dp(70)
		}
		sliderW := w - sw - dp(12)
		if sliderW < dp(30) {
			sliderW = dp(30)
		}
		st.sliderStyle(gtx, fg, t, image.Pt(x, y+(h-dp(30))/2), image.Pt(sliderW, dp(30)))
		gioTextAt(gtx, st.th, shown, image.Pt(x+w-gioMeasureText(gtx, st.th, 12.5, gfont.Normal, shown, dp(70), 1).X, y+(h-dp(16))/2), dp(70), 12.5, gfont.Normal, t.muted, 1)
		nv := lo + float64(fg.Value)*(hi-lo)
		snap := lo + math.Round((nv-lo)/step)*step
		if snap < lo {
			snap = lo
		}
		if snap > hi {
			snap = hi
		}
		if math.Abs(snap-v) > step*0.01 {
			c.OnChange(snap)
		}

	case ui.Input:
		ed := s.editors[key]
		if ed == nil {
			ed = new(widget.Editor)
			ed.SingleLine = true
			if c.Masked {
				ed.Mask = '•'
			}
			ed.SetText(c.Value())
			s.editors[key] = ed
			s.editorText[key] = ed.Text()
		}
		fh := dp(34)
		if fh > h {
			fh = h
		}
		fy := y + (h-fh)/2
		border := t.border
		if gtx.Focused(ed) {
			border = t.accent
		}
		off := op.Offset(image.Pt(x, fy)).Push(gtx.Ops)
		gioFillRound(gtx.Ops, image.Rect(0, 0, w, fh), dp(8), t.base)
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, w, fh), dp(8), 1, border)
		ectx := gtx
		ectx.Constraints = layout.Constraints{Min: image.Pt(w-20, 0), Max: image.Pt(w-20, fh-dp(6))}
		eo := op.Offset(image.Pt(10, dp(7))).Push(gtx.Ops)
		es := material.Editor(st.th, ed, c.Placeholder)
		es.TextSize = unit.Sp(13)
		es.Color = t.text
		es.HintColor = t.faint
		es.SelectionColor = gioWithAlpha(t.accent, 0x60)
		es.Layout(ectx)
		eo.Pop()
		off.Pop()
		if txt := ed.Text(); txt != s.editorText[key] {
			s.editorText[key] = txt
			c.OnChange(txt)
		}

	case ui.Button:
		text := c.Text
		if c.TextFunc != nil {
			text = c.TextFunc()
		}
		disabled := c.Disabled != nil && c.Disabled()
		tw := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, text, w-24, 1).X
		bw := tw + dp(26)
		if bw > w {
			bw = w
		}
		bh := dp(30)
		if bh > h {
			bh = h
		}
		bx := x + w - bw
		by := y + (h-bh)/2
		click := st.settingClick(key)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(bw, bh))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		pressed := click.Pressed()
		off := op.Offset(image.Pt(bx, by)).Push(gtx.Ops)
		bg := t.accentSoft
		fgc := t.accent
		if disabled {
			bg = t.surface
			fgc = t.faint
		}
		gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), bg)
		if !disabled && hover {
			gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), t.hover)
		}
		if pressed {
			gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), t.pressed)
		}
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, text, bw-24, 1)
		gioTextAt(gtx, st.th, text, image.Pt((bw-sz.X)/2, (bh-sz.Y)/2), bw-16, 12.5, gfont.Medium, fgc, 1)
		click.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(bw, bh)} })
		off.Pop()
		if clicked && !disabled && c.OnPress != nil {
			c.OnPress()
		}

	case core.Text:
		text := c.Content
		if c.ContentFunc != nil {
			text = c.ContentFunc()
		}
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Normal, text, w, 2)
		tx := x + w - sz.X
		if tx < x {
			tx = x
		}
		gioTextAt(gtx, st.th, text, image.Pt(tx, y+(h-sz.Y)/2), w, 12.5, gfont.Normal, t.muted, 2)

	case ui.Link:
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Normal, c.Text, w, 1)
		bw := sz.X
		if bw > w {
			bw = w
		}
		bh := sz.Y
		if bh > h {
			bh = h
		}
		bx := x + w - bw
		by := y + (h-bh)/2
		click := st.settingClick(key)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(bw, bh))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		off := op.Offset(image.Pt(bx, by)).Push(gtx.Ops)
		lc := t.accent
		if hover {
			lc = t.text
		}
		gioTextAt(gtx, st.th, c.Text, image.Pt(0, 0), bw, 12.5, gfont.Normal, lc, 1)
		gioFillRect(gtx.Ops, image.Rect(0, bh-1, bw, bh), gioWithAlpha(lc, 130))
		click.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(bw, bh)} })
		off.Pop()
		if clicked {
			if c.OnPress != nil {
				c.OnPress()
			} else if c.Href != "" {
				gioOpenURL(c.Href)
			}
		}
	}
}

// sliderStyle lays out a widget.Float and paints the themed track and thumb.
func (st *gioState) sliderStyle(gtx layout.Context, fg *widget.Float, t gioColors, at, size image.Point) {
	ctx := gtx
	ctx.Constraints = layout.Exact(size)
	off := op.Offset(at).Push(gtx.Ops)
	fg.Layout(ctx, layout.Horizontal, unit.Dp(10))
	mid := size.Y / 2
	track := image.Rect(4, mid-2, size.X-4, mid+2)
	gioFillRound(gtx.Ops, track, 2, t.border)
	fillW := int(float32(size.X-8) * fg.Value)
	if fillW > 0 {
		gioFillRound(gtx.Ops, image.Rect(4, mid-2, 4+fillW, mid+2), 2, t.accent)
	}
	thumb := 14
	tx := 4 + fillW - thumb/2
	if tx < 0 {
		tx = 0
	}
	if tx+thumb > size.X {
		tx = size.X - thumb
	}
	gioFillCircle(gtx.Ops, image.Rect(tx, mid-thumb/2, tx+thumb, mid-thumb/2+thumb), t.accent)
	gioFillCircle(gtx.Ops, image.Rect(tx+3, mid-thumb/2+3, tx+thumb-3, mid-thumb/2+thumb-3), t.base)
	off.Pop()
}

func gioNumberText(n ui.NumberInput, v float64) string {
	if n.Format != nil {
		return n.Format(v)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func gioSliderText(c ui.Slider, v float64) string {
	if c.ValueText != nil {
		return c.ValueText(v)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}
