package app

// Gio settings overlay. It consumes the same settingsCategories builder as
// the old nsgo dialog; only the widgets around the values are Gio.

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type gioSettings struct {
	cats       []ui.SettingsCategory
	category   int
	scroll     int
	nav        []widget.Clickable
	clicks     map[string]*widget.Clickable
	editors    map[string]*widget.Editor
	editorText map[string]string
}

func (st *gioState) openGioSettings() {
	if st.settings != nil {
		st.settings = nil
		return
	}
	st.settings = &gioSettings{
		cats:       st.a.settingsCategories(st.a.messages().Settings),
		clicks:     make(map[string]*widget.Clickable),
		editors:    make(map[string]*widget.Editor),
		editorText: make(map[string]string),
	}
	st.menuOpen = false
}

func (st *gioState) settingClick(key string) *widget.Clickable {
	if c := st.settings.clicks[key]; c != nil {
		return c
	}
	c := new(widget.Clickable)
	st.settings.clicks[key] = c
	return c
}

func gioSettingText(gtx layout.Context, th *material.Theme, text string, x, y, maxW int, size unit.Sp, col color.NRGBA) layout.Dimensions {
	if maxW < 8 {
		maxW = 8
	}
	ctx := gtx
	ctx.Constraints = layout.Constraints{Max: image.Pt(maxW, 100000)}
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()
	lbl := material.Label(th, size, text)
	lbl.Color = col
	lbl.MaxLines = 1
	lbl.Truncator = "…"
	return lbl.Layout(ctx)
}

// settingClickable is a small clickable label used for switches, selectors,
// steppers, buttons and page navigation inside the settings panel.
func (st *gioState) settingClickable(gtx layout.Context, key, text string, col color.NRGBA) (layout.Dimensions, bool) {
	c := st.settingClick(key)
	clicked := c.Clicked(gtx)
	lbl := material.Label(st.th, unit.Sp(13), text)
	lbl.Color = col
	lbl.MaxLines = 1
	d := c.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return lbl.Layout(gtx) })
	return d, clicked
}

func gioOptionText(o ui.Option[string]) string {
	if o.LabelFunc != nil {
		if s := o.LabelFunc(); s != "" {
			return s
		}
	}
	return o.Label
}

func (st *gioState) drawGioSettings(gtx layout.Context) {
	s := st.settings
	if s == nil || len(s.cats) == 0 {
		return
	}
	max := gtx.Constraints.Max
	bright := color.NRGBA{R: 235, G: 240, B: 250, A: 255}
	muted := color.NRGBA{R: 143, G: 155, B: 176, A: 255}
	accent := color.NRGBA{R: 122, G: 180, B: 255, A: 255}

	paint.Fill(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 170})
	panel := image.Rect(24, 20, max.X-24, max.Y-20)
	rr := clip.UniformRRect(panel, gtx.Dp(unit.Dp(10))).Push(gtx.Ops)
	paint.Fill(gtx.Ops, color.NRGBA{R: 22, G: 27, B: 36, A: 255})
	rr.Pop()

	m := st.a.messages().Settings
	gioSettingText(gtx, st.th, m.Title, panel.Min.X+20, panel.Min.Y+12, 500, unit.Sp(18), bright)
	closeClick := st.settingClick("close")
	if closeClick.Clicked(gtx) {
		st.settings = nil
		return
	}
	closeCtx := gtx
	closeCtx.Constraints = layout.Constraints{Max: image.Pt(130, 30)}
	closeOff := op.Offset(image.Pt(panel.Max.X-150, panel.Min.Y+12)).Push(gtx.Ops)
	closeClick.Layout(closeCtx, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(st.th, unit.Sp(13), "Close [Esc]")
		lbl.Color = muted
		return lbl.Layout(gtx)
	})
	closeOff.Pop()

	for len(s.nav) < len(s.cats) {
		s.nav = append(s.nav, widget.Clickable{})
	}
	navCtx := gtx
	navCtx.Constraints = layout.Constraints{Max: image.Pt(panel.Dx()-40, 34)}
	navOff := op.Offset(image.Pt(panel.Min.X+20, panel.Min.Y+48)).Push(gtx.Ops)
	var navChildren []layout.FlexChild
	for i := range s.cats {
		i := i
		navChildren = append(navChildren, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c := &s.nav[i]
			clicked := c.Clicked(gtx)
			lbl := material.Label(st.th, unit.Sp(13), s.cats[i].Title)
			if i == s.category {
				lbl.Color = accent
			} else {
				lbl.Color = muted
			}
			d := c.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return lbl.Layout(gtx) })
			if clicked {
				s.category = i
				s.scroll = 0
			}
			return d
		}))
		navChildren = append(navChildren, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(14, 0)}
		}))
	}
	layout.Flex{Axis: layout.Horizontal}.Layout(navCtx, navChildren...)
	navOff.Pop()

	cat := s.cats[s.category]
	var items []ui.SettingsItem
	for _, g := range cat.Groups {
		items = append(items, g.Items...)
	}
	area := image.Rect(panel.Min.X+18, panel.Min.Y+92, panel.Max.X-18, panel.Max.Y-46)
	rowH := gtx.Dp(unit.Dp(48))
	total := len(items) * rowH
	perPage := area.Dy() / rowH
	if perPage < 1 {
		perPage = 1
	}
	maxScroll := total - area.Dy()
	if maxScroll < 0 {
		maxScroll = 0
	}
	if s.scroll < 0 {
		s.scroll = 0
	}
	if s.scroll > maxScroll {
		s.scroll = maxScroll
	}
	areaClip := clip.Rect(area).Push(gtx.Ops)
	for i := range items {
		y := area.Min.Y - s.scroll + i*rowH
		if y+rowH < area.Min.Y || y >= area.Max.Y {
			continue
		}
		it := items[i]
		key := s.cats[s.category].ID + "\x00" + it.ID
		ctrlX := area.Max.X - 340
		textW := ctrlX - area.Min.X - 8
		gioSettingText(gtx, st.th, it.Title, area.Min.X, y+3, textW, unit.Sp(13), bright)
		if it.Description != "" {
			gioSettingText(gtx, st.th, it.Description, area.Min.X, y+23, textW, unit.Sp(10), muted)
		}
		if it.Control != nil {
			ctrlCtx := gtx
			ctrlCtx.Constraints = layout.Constraints{Max: image.Pt(340, rowH)}
			ctrlOff := op.Offset(image.Pt(ctrlX, y)).Push(gtx.Ops)
			st.drawGioSettingControl(ctrlCtx, key, it.Control)
			ctrlOff.Pop()
		}
	}
	areaClip.Pop()

	if len(items) > 0 {
		prev := st.settingClick("page-up")
		next := st.settingClick("page-down")
		up := prev.Clicked(gtx)
		down := next.Clicked(gtx)
		if up {
			s.scroll -= perPage * rowH
			if s.scroll < 0 {
				s.scroll = 0
			}
		}
		if down {
			s.scroll += perPage * rowH
			if s.scroll > maxScroll {
				s.scroll = maxScroll
			}
		}
		upCtx := gtx
		upCtx.Constraints = layout.Constraints{Max: image.Pt(80, 30)}
		upOff := op.Offset(image.Pt(panel.Min.X+20, panel.Max.Y-38)).Push(gtx.Ops)
		prev.Layout(upCtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(st.th, unit.Sp(13), "Page Up")
			lbl.Color = muted
			return lbl.Layout(gtx)
		})
		upOff.Pop()
		downCtx := upCtx
		downOff := op.Offset(image.Pt(panel.Min.X+110, panel.Max.Y-38)).Push(gtx.Ops)
		next.Layout(downCtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(st.th, unit.Sp(13), "Page Down")
			lbl.Color = muted
			return lbl.Layout(gtx)
		})
		downOff.Pop()
		pos := fmt.Sprintf("%d / %d items", s.category+1, len(s.cats))
		_ = pos
	}
}

func gioNumberText(n ui.NumberInput, v float64) string {
	if n.Format != nil {
		return n.Format(v)
	}
	return fmt.Sprintf("%g", v)
}

func (st *gioState) gioNumberStepper(gtx layout.Context, key, shown string, onStep func(float64)) layout.Dimensions {
	var minus, plus bool
	accent := color.NRGBA{R: 122, G: 180, B: 255, A: 255}
	d := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d, c := st.settingClickable(gtx, key+":minus", "−", accent)
			minus = c
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return gioSettingText(gtx, st.th, shown, 0, 0, 110, unit.Sp(13), color.NRGBA{R: 235, G: 240, B: 250, A: 255})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d, c := st.settingClickable(gtx, key+":plus", "+", accent)
			plus = c
			return d
		}),
	)
	if minus {
		onStep(-1)
	} else if plus {
		onStep(1)
	}
	return d
}

func (st *gioState) drawGioSettingControl(gtx layout.Context, key string, ctrl core.Node) layout.Dimensions {
	bright := color.NRGBA{R: 235, G: 240, B: 250, A: 255}
	muted := color.NRGBA{R: 143, G: 155, B: 176, A: 255}
	accent := color.NRGBA{R: 122, G: 180, B: 255, A: 255}
	switch c := ctrl.(type) {
	case ui.Select[string]:
		opts := c.Options
		if c.OptionsFunc != nil {
			opts = c.OptionsFunc()
		}
		val := c.Value()
		cur, text := -1, c.Placeholder
		for i, o := range opts {
			if o.Value == val {
				cur, text = i, gioOptionText(o)
				break
			}
		}
		d, clicked := st.settingClickable(gtx, key, text+"  ›", accent)
		if clicked {
			if len(opts) > 0 {
				for n := 1; n <= len(opts); n++ {
					i := (cur + n + len(opts)) % len(opts)
					if opts[i].Disabled != nil && opts[i].Disabled() {
						continue
					}
					c.OnChange(opts[i].Value)
					break
				}
			}
		}
		return d
	case ui.Switch:
		checked := c.Checked()
		text := "Off"
		if checked {
			text = "On"
		}
		d, clicked := st.settingClickable(gtx, key, text+"  ⇄", accent)
		if clicked {
			c.OnChange(!checked)
		}
		return d
	case ui.NumberInput:
		v := c.Value()
		step := c.Step
		if step <= 0 {
			step = 1
		}
		return st.gioNumberStepper(gtx, key, gioNumberText(c, v), func(dir float64) {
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
		})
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
		shown := fmt.Sprintf("%g", v)
		if c.ValueText != nil {
			shown = c.ValueText(v)
		}
		return st.gioNumberStepper(gtx, key, shown, func(dir float64) {
			nv := v + dir*step
			if nv < lo {
				nv = lo
			}
			if nv > hi {
				nv = hi
			}
			c.OnChange(nv)
		})
	case ui.Input:
		ed := st.settings.editors[key]
		if ed == nil {
			ed = new(widget.Editor)
			ed.SingleLine = true
			if c.Masked {
				ed.Mask = '•'
			}
			ed.SetText(c.Value())
			st.settings.editors[key] = ed
			st.settings.editorText[key] = ed.Text()
		}
		es := material.Editor(st.th, ed, c.Placeholder)
		es.TextSize = unit.Sp(13)
		es.Color = bright
		d := es.Layout(gtx)
		if txt := ed.Text(); txt != st.settings.editorText[key] {
			st.settings.editorText[key] = txt
			c.OnChange(txt)
		}
		return d
	case ui.Button:
		text := c.Text
		if c.TextFunc != nil {
			text = c.TextFunc()
		}
		disabled := c.Disabled != nil && c.Disabled()
		col := accent
		if disabled {
			col = muted
		}
		d, clicked := st.settingClickable(gtx, key, text, col)
		if clicked && !disabled && c.OnPress != nil {
			c.OnPress()
		}
		return d
	case core.Text:
		text := c.Content
		if c.ContentFunc != nil {
			text = c.ContentFunc()
		}
		return gioSettingText(gtx, st.th, text, 0, 0, 330, unit.Sp(12), bright)
	case ui.Link:
		return gioSettingText(gtx, st.th, c.Text, 0, 0, 330, unit.Sp(12), accent)
	}
	return layout.Dimensions{}
}
