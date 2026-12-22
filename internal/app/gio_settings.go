package app

// The Gio settings dialog: a sidebar of categories, one page per category,
// live search, and native Gio controls for every value. The category metadata
// still comes from settingsCategories, so the old dialog and this one edit
// the same settings.

import (
	"image"
	"image/color"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	ui "github.com/mengzhuo/germ/internal/settingsui"
)

type gioSettings struct {
	cats       []ui.SettingsCategory
	lang       string // language the cached category labels were built in
	category   int
	scroll     int
	nav        []widget.Clickable
	clicks     map[string]*widget.Clickable
	editors    map[string]*widget.Editor
	editorText map[string]string
	floats     map[string]*widget.Float
	expanded   map[string]bool

	search      widget.Editor
	query       string
	searchReady bool

	picker    *gioPicker
	colorEdit *gioColorEdit

	scrim   widget.Clickable
	blocker widget.Clickable
}

// gioPicker is the dropdown anchored to the select field that opened it.
// A long list (themes, installed fonts) gets a search field in the popup.
type gioPicker struct {
	key               string
	title             string
	anchor            image.Rectangle // the select field's rect is the dropdown anchor
	rect              image.Rectangle // last drawn dropdown panel
	placeholder       string
	searchPlaceholder string
	empty             string
	options           []ui.Option[string]
	value             string
	searchable        bool
	onChoose          func(string)
	onClear           func()

	editor    widget.Editor
	query     string
	scroll    int
	rowClicks []widget.Clickable

	scrim      widget.Clickable
	blocker    widget.Clickable
	close      widget.Clickable
	clearClick widget.Clickable
}

func (st *gioState) openGioSettings() {
	if st.settings != nil {
		st.settings = nil
		return
	}
	s := &gioSettings{
		cats:       st.a.settingsCategories(st.a.messages().Settings),
		lang:       st.a.config().Lang,
		clicks:     make(map[string]*widget.Clickable),
		editors:    make(map[string]*widget.Editor),
		editorText: make(map[string]string),
		floats:     make(map[string]*widget.Float),
		expanded:   make(map[string]bool),
	}
	s.search.SingleLine = true
	s.searchReady = true
	st.settings = s
	st.menuOpen = false
}

func (st *gioState) settingClick(key string) *widget.Clickable {
	c := st.settings.clicks[key]
	if c != nil {
		return c
	}
	c = new(widget.Clickable)
	st.settings.clicks[key] = c
	return c
}

// refreshGioSettingsLanguage rebuilds the cached category/item metadata after
// the Language select changes. Titles and descriptions are captured in cats
// at open time, so without this only the labels that read messages() live
// would switch language. The selected category and editor state survive; an
// open picker/search from the old language is dismissed.
func (st *gioState) refreshGioSettingsLanguage(s *gioSettings) {
	lang := st.a.config().Lang
	if s.lang == lang {
		return
	}
	oldID := ""
	if s.category >= 0 && s.category < len(s.cats) {
		oldID = s.cats[s.category].ID
	}
	s.lang = lang
	s.cats = st.a.settingsCategories(st.a.messages().Settings)
	s.category = 0
	for i := range s.cats {
		if s.cats[i].ID == oldID {
			s.category = i
			break
		}
	}
	s.picker = nil
	if s.query != "" {
		s.query = ""
		s.search.SetText("")
	}
}

func gioOptionLabel(o ui.Option[string]) string {
	if o.LabelFunc != nil {
		if s := o.LabelFunc(); s != "" {
			return s
		}
	}
	if o.Label != "" {
		return o.Label
	}
	return o.Value
}

func gioCatTitle(c ui.SettingsCategory) string {
	if c.TitleFunc != nil {
		if s := c.TitleFunc(); s != "" {
			return s
		}
	}
	return c.Title
}

func gioGroupTitle(g ui.SettingsGroup) string {
	if g.TitleFunc != nil {
		if s := g.TitleFunc(); s != "" {
			return s
		}
	}
	return g.Title
}

func (st *gioState) openGioSelect(key, title string, c ui.Select[string], anchor image.Rectangle) {
	if st.settings == nil {
		return
	}
	options := c.Options
	if c.OptionsFunc != nil {
		options = c.OptionsFunc()
	}
	msg := st.a.messages().Settings
	p := &gioPicker{
		key:               key,
		title:             title,
		anchor:            anchor,
		placeholder:       c.Placeholder,
		searchPlaceholder: c.SearchPlaceholder,
		empty:             c.Empty,
		options:           options,
		value:             c.Value(),
		searchable:        c.Searchable || len(options) > 10,
		onChoose:          c.OnChange,
		onClear:           c.OnClear,
	}
	if p.searchPlaceholder == "" {
		p.searchPlaceholder = msg.SearchPlaceholder
	}
	if p.empty == "" {
		p.empty = msg.Empty
	}
	p.editor.SingleLine = true
	st.settings.picker = p
}

// gioSettingsGeom is the column geometry shared by measuring and drawing.
type gioSettingsGeom struct {
	mainL, mainR int
	cardW        int
	innerW       int
	ctrlW        int
	textW        int
}

func (st *gioState) gioSettingsGeometry(gtx layout.Context, mainL, mainR int) gioSettingsGeom {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	cardW := mainR - mainL - dp(12)
	innerW := cardW - 2*dp(16)
	ctrlW := innerW * 38 / 100
	if ctrlW > dp(260) {
		ctrlW = dp(260)
	}
	if ctrlW < dp(120) {
		ctrlW = dp(120)
	}
	textW := innerW - ctrlW - dp(20)
	if textW < dp(130) {
		ctrlW = innerW - dp(130) - dp(20)
		if ctrlW < dp(84) {
			ctrlW = dp(84)
		}
		textW = innerW - ctrlW - dp(20)
	}
	return gioSettingsGeom{mainL: mainL, mainR: mainR, cardW: cardW, innerW: innerW, ctrlW: ctrlW, textW: textW}
}

// drawGioSettings paints the settings dialog and, on top of it, the open
// select picker.
func (st *gioState) drawGioSettings(gtx layout.Context) {
	s := st.settings
	if s == nil {
		return
	}
	st.refreshGioSettingsLanguage(s)
	if len(s.cats) == 0 {
		return
	}
	t := st.gioColorsFor()
	m := st.a.messages().Settings
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	max := gtx.Constraints.Max

	// Dim the terminal behind the dialog. Clicking the dim area closes it.
	paint.Fill(gtx.Ops, color.NRGBA{A: 150})
	if s.scrim.Clicked(gtx) && s.picker == nil {
		st.settings = nil
		return
	}
	s.scrim.Layout(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: max} })

	// Dialog bounds: at most 1040 x 720, centred, with room on every side.
	dw := max.X - dp(80)
	if dw > dp(1040) {
		dw = dp(1040)
	}
	if dw < 200 {
		dw = max.X - dp(16)
	}
	dh := max.Y - dp(64)
	if dh > dp(720) {
		dh = dp(720)
	}
	if dh < 160 {
		dh = max.Y - dp(16)
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	rect := image.Rect((max.X-dw)/2, (max.Y-dh)/2, (max.X-dw)/2+dw, (max.Y-dh)/2+dh)
	rad := dp(14)

	// A soft halo plus a hairline gives the dialog a clear edge without
	// relying on a drop shadow implementation the toolkit lacks.
	gioFillRound(gtx.Ops, gioExpand(rect, dp(8)), rad+dp(8), color.NRGBA{A: 46})
	gioFillRound(gtx.Ops, gioExpand(rect, dp(3)), rad+dp(3), color.NRGBA{A: 48})
	gioFillRound(gtx.Ops, rect, rad, t.raised)
	gioStrokeRound(gtx.Ops, rect, rad, 1, t.border)

	// Consume clicks on the dialog itself so only the dim area closes it.
	dctx := gtx
	dctx.Constraints = layout.Exact(rect.Size())
	s.blocker.Clicked(dctx)
	doff := op.Offset(rect.Min).Push(gtx.Ops)
	s.blocker.Layout(dctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: rect.Size()} })
	doff.Pop()

	dialogClip := clip.UniformRRect(rect, rad).Push(gtx.Ops)

	// ---- sidebar ----
	sbW := dp(232)
	sb := image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+sbW, rect.Max.Y)
	gioFillRect(gtx.Ops, sb, t.surface)
	gioFillRect(gtx.Ops, image.Rect(sb.Max.X-dp(1), sb.Min.Y, sb.Max.X, sb.Max.Y), t.border)

	brandX, brandY := sb.Min.X+dp(22), sb.Min.Y+dp(22)
	logo := image.Rect(brandX, brandY, brandX+dp(24), brandY+dp(24))
	gioFillRound(gtx.Ops, logo, dp(7), t.accentSoft)
	mark := gioMeasureText(gtx, st.th, 13, gfont.SemiBold, "G", dp(24), 1)
	gioTextAt(gtx, st.th, "G", image.Pt(logo.Min.X+(dp(24)-mark.X)/2, logo.Min.Y+(dp(24)-mark.Y)/2), dp(24), 13, gfont.SemiBold, t.accent, 1)
	gioTextAt(gtx, st.th, "Germ", image.Pt(logo.Max.X+dp(8), brandY+dp(3)), dp(90), 14, gfont.SemiBold, t.text, 1)

	titleY := brandY + dp(40)
	gioTextAt(gtx, st.th, m.Title, image.Pt(brandX, titleY), sbW-2*dp(22), 19, gfont.SemiBold, t.text, 1)

	navTop := titleY + dp(38)
	navW := sbW - dp(20)
	navH := dp(34)
	navGap := dp(2)
	if len(s.nav) < len(s.cats) {
		s.nav = append(s.nav, make([]widget.Clickable, len(s.cats)-len(s.nav))...)
	}
	for i := range s.cats {
		i := i
		navY := navTop + i*(navH+navGap)
		c := &s.nav[i]
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(navW, navH))
		clicked := c.Clicked(cctx)
		hover := c.Hovered()
		noff := op.Offset(image.Pt(sb.Min.X+dp(10), navY)).Push(gtx.Ops)
		if i == s.category {
			gioFillRound(gtx.Ops, image.Rect(0, 0, navW, navH), dp(8), t.accentSoft)
			gioFillRound(gtx.Ops, image.Rect(0, dp(9), dp(3), navH-dp(9)), dp(1), t.accent)
		} else if hover {
			gioFillRound(gtx.Ops, image.Rect(0, 0, navW, navH), dp(8), t.hover)
		}
		lc := t.muted
		wt := gfont.Normal
		if i == s.category {
			lc = t.accent
			wt = gfont.Medium
		} else if hover {
			lc = t.text
		}
		catTitle := gioCatTitle(s.cats[i])
		sz := gioMeasureText(gtx, st.th, 13, wt, catTitle, navW-dp(24), 1)
		gioTextAt(gtx, st.th, catTitle, image.Pt(dp(14), (navH-sz.Y)/2), navW-dp(24), 13, wt, lc, 1)
		c.Layout(cctx, func(layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(navW, navH)}
		})
		noff.Pop()
		if clicked {
			s.category = i
			s.scroll = 0
			s.query = ""
			s.search.SetText("")
			s.picker = nil
		}
	}

	// Footer hint: Esc closes the dialog.
	footY := sb.Max.Y - dp(38)
	kw := gioKeycap(gtx, st.th, t, "Esc", image.Pt(sb.Min.X+dp(22), footY), dp(20))
	gioTextAt(gtx, st.th, m.Close, image.Pt(sb.Min.X+dp(22)+kw+dp(8), footY+dp(3)), sbW-dp(44)-kw-dp(8), 11.5, gfont.Normal, t.muted, 1)

	// ---- main pane ----
	mainL := sb.Max.X + dp(28)
	mainR := rect.Max.X - dp(28)
	mainW := mainR - mainL
	topY := rect.Min.Y + dp(26)
	closeS := dp(28)
	closeX := mainR - closeS
	closeY := topY + dp(2)
	searchW := dp(220)
	if mainW < dp(620) {
		searchW = dp(170)
	}
	searchH := dp(32)
	searchX := closeX - dp(8) - searchW
	titleMax := searchX - mainL - dp(12)
	if titleMax < dp(80) {
		titleMax = dp(80)
	}

	// Search: one editor, re-used for every keystroke while the dialog is open.
	if q := s.search.Text(); q != s.query {
		s.query = q
		s.scroll = 0
	}
	headerTitle := gioCatTitle(s.cats[s.category])
	if strings.TrimSpace(s.query) != "" {
		headerTitle = m.ResultsTitle
	}
	titleSize := gioMeasureText(gtx, st.th, 21, gfont.SemiBold, headerTitle, titleMax, 1)
	gioTextAt(gtx, st.th, headerTitle, image.Pt(mainL, topY+(searchH-titleSize.Y)/2), titleMax, 21, gfont.SemiBold, t.text, 1)

	st.drawGioSearchField(gtx, &s.search, t, m.SearchPlaceholder, image.Rect(searchX, topY, searchX+searchW, topY+searchH))

	closeC := st.settingClick("close")
	closed := closeC.Clicked(gtx)
	closeHover := closeC.Hovered()
	cc := gtx
	cc.Constraints = layout.Exact(image.Pt(closeS, closeS))
	toff := op.Offset(image.Pt(closeX, closeY)).Push(gtx.Ops)
	if closeHover {
		gioFillCircle(gtx.Ops, image.Rect(1, 1, closeS-1, closeS-1), t.hover)
	}
	xc := t.muted
	if closeHover {
		xc = t.text
	}
	gioIconCross(gtx.Ops, image.Rect(0, 0, closeS, closeS), xc, 1.6)
	closeC.Layout(cc, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(closeS, closeS)} })
	toff.Pop()
	if closed {
		dialogClip.Pop()
		st.settings = nil
		return
	}

	bodyY := topY + searchH + dp(8)
	if strings.TrimSpace(s.query) == "" {
		cat := s.cats[s.category]
		if cat.Description != "" {
			descW := mainW
			descDims := gioMeasureText(gtx, st.th, 12.5, gfont.Normal, cat.Description, descW, 2)
			gioTextAt(gtx, st.th, cat.Description, image.Pt(mainL, bodyY), descW, 12.5, gfont.Normal, t.muted, 2)
			bodyY += descDims.Y + dp(10)
		}
	}
	gioFillRect(gtx.Ops, image.Rect(mainL, bodyY, mainR, bodyY+1), t.border)
	scrollTop := bodyY + dp(14)
	scrollBottom := rect.Max.Y - dp(22)
	if scrollBottom-scrollTop < dp(60) {
		scrollBottom = scrollTop + dp(60)
	}
	viewH := scrollBottom - scrollTop

	geom := st.gioSettingsGeometry(gtx, mainL, mainR)
	cards := st.gioSettingCards(gtx, s, geom)
	totalH := st.gioSettingsHeight(gtx, s, cards)
	maxScroll := totalH - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if s.scroll < 0 {
		s.scroll = 0
	}
	if s.scroll > maxScroll {
		s.scroll = maxScroll
	}

	areaClip := clip.Rect(image.Rect(mainL, scrollTop, mainR, scrollBottom)).Push(gtx.Ops)
	st.drawGioSettingCards(gtx, s, t, geom, cards, scrollTop, scrollBottom)
	areaClip.Pop()

	if totalH > viewH && viewH > 0 {
		thumbH := viewH * viewH / totalH
		if thumbH < dp(28) {
			thumbH = dp(28)
		}
		y := scrollTop
		if maxScroll > 0 {
			y += (viewH - thumbH) * s.scroll / maxScroll
		}
		gioFillRound(gtx.Ops, image.Rect(mainR-dp(4), y, mainR, y+thumbH), dp(2), gioWithAlpha(t.accent, 110))
	}

	if strings.TrimSpace(s.query) != "" && len(ui.SearchSettings(s.cats, s.query)) == 0 {
		gioTextAt(gtx, st.th, m.Empty, image.Pt(mainL, scrollTop+dp(18)), mainW, 13, gfont.Normal, t.muted, 2)
	}

	dialogClip.Pop()

	if s.picker != nil {
		st.drawGioPicker(gtx, s.picker, t)
	} else if s.colorEdit != nil {
		st.drawGioColorEdit(gtx, s)
	} else {
		st.gioScrollCatcher(gtx, image.Rect(mainL, scrollTop, mainR, scrollBottom))
	}
}
