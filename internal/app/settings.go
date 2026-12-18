// Germ's settings panel: every setting the JSON file holds, edited with
// the engine's own controls. Changes are remembered at once; most of them
// show at once too, and the rest take effect in new sessions, which the
// row says.
package app

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
)

// OpenSettings shows the settings panel. It is safe before the window
// builds: without one there is nothing to show.
func (a *App) OpenSettings() {
	a.mu.Lock()
	open := a.settingsOpen
	a.mu.Unlock()
	if open != nil {
		open.Set(true)
	}
}

// config is the settings in effect: the ones the panel edits and new
// sessions read.
func (a *App) config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// configLive is the settings in effect as a control's binding: reading
// it subscribes the control to changes, so a control shows the new value
// without the dialog around it being rebuilt.
func (a *App) configLive() config.Config {
	a.mu.Lock()
	rev := a.cfgRev
	a.mu.Unlock()
	if rev != nil {
		rev.Get()
	}
	return a.config()
}

// messages is the window's current words.
func (a *App) messages() messages.Messages {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.msgs
}

// updateConfig applies a change to the settings: it keeps them valid,
// remembers them, and asks for a frame so what the change touches shows.
// The panel's controls call it; a change they make is one the user just
// made, so saving at once is right.
func (a *App) updateConfig(change func(*config.Config)) {
	a.mu.Lock()
	before := a.cfg
	before.Theme.Palette = slices.Clone(before.Theme.Palette)
	change(&a.cfg)
	a.cfg.Normalize()
	// Loading a theme parses a palette, so reload for a changed name or override.
	if a.cfg.Theme.NameFor(false) != before.Theme.NameFor(false) ||
		a.cfg.Theme.NameFor(true) != before.Theme.NameFor(true) ||
		!slices.Equal(a.cfg.Theme.Palette, before.Theme.Palette) {
		a.lightTheme, a.darkTheme, a.themeErr = themes(a.cfg)
	}
	langChanged := a.cfg.Lang != before.Lang
	a.msgs = messages.For(a.cfg.Lang)
	cfg := a.cfg
	a.mu.Unlock()

	if path := a.opts.ConfigPath; path != "" {
		if err := config.Save(path, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		}
	}

	// Everything reactive happens on the window's goroutine: the views
	// rebuild, the panel's controls re-read their value, and only a new
	// language rebuilds the panel itself.
	a.mu.Lock()
	cx, cfgRev, langRev, rev, bodyRev := a.cx, a.cfgRev, a.langRev, a.rev, a.bodyRev
	a.mu.Unlock()
	if cx == nil || rev == nil {
		return // no window yet: the change stands for when it builds
	}
	cx.Post(func() {
		// "auto" leaves the system's appearance, as at startup.
		if ap, ok := appearance(cfg.Appearance); ok {
			cx.SetAppearance(ap)
		}
		if cfgRev != nil {
			cfgRev.Update(func(n int) int { return n + 1 })
		}
		if langChanged && langRev != nil {
			langRev.Update(func(n int) int { return n + 1 })
		}
		rev.Update(func(n int) int { return n + 1 })
		if bodyRev != nil {
			bodyRev.Update(func(n int) int { return n + 1 })
		}
	})
}

// settingsOverlay is the settings dialog, mounted beside the sessions so
// it opens over them. The signals belong to Root's scope, which builds
// them; here they are only read.
//
// The dialog rebuilds only for a new language: its controls read their
// values through configLive, so a settings change, and still less a
// session's title change, never remounts it. Rebuilding it under an open
// theme picker would close the popup and race the engine's overlays.
func (a *App) settingsOverlay(cx *core.Scope) core.Node {
	a.langRev.Get()
	a.mu.Lock()
	open, category, query := a.settingsOpen, a.settingsCategory, a.settingsQuery
	a.mu.Unlock()
	if open == nil {
		return core.Group(nil)
	}
	m := a.messages().Settings
	return ui.SettingsDialog{
		Open:         open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		OnClose:      func() { open.Set(false) },
		Label:        m.Title,
		TestID:       "germ-settings",
		Content: func(narrow func() bool) core.Node {
			return ui.Settings{
				Categories:        a.settingsCategories(m),
				Category:          category,
				Query:             query,
				Narrow:            narrow,
				Title:             m.Title,
				SearchLabel:       m.SearchLabel,
				SearchPlaceholder: m.SearchPlaceholder,
				ResultsTitle:      m.ResultsTitle,
				EmptyText:         m.Empty,
				OnClose:           func() { open.Set(false) },
				CloseLabel:        m.Close,
				TestID:            "germ-settings-panel",
			}
		},
	}
}

// settingsCategories describes the panel: five categories holding a row
// per setting, the control editing it bound to the live settings.
func (a *App) settingsCategories(m messages.SettingsText) []ui.SettingsCategory {
	field := core.Style{Width: core.Pt(200)}

	option := func(value, label string) ui.Option[string] {
		return ui.Option[string]{Value: value, Label: label}
	}
	// choose edits a string setting with a Select.
	choose := func(id, label string, get func() string, set func(*config.Config, string), options ...ui.Option[string]) ui.Select[string] {
		return ui.Select[string]{
			Options: options,
			Value:   get,
			OnChange: func(v string) {
				a.updateConfig(func(c *config.Config) { set(c, v) })
			},
			Label:  label,
			TestID: "set-" + id,
		}
	}
	// number edits a numeric setting with a NumberInput.
	number := func(id, label string, min, max, step float64, get func() float64, set func(*config.Config, float64)) ui.NumberInput {
		return ui.NumberInput{
			Value: get,
			OnChange: func(v float64) {
				a.updateConfig(func(c *config.Config) { set(c, v) })
			},
			Min: min, Max: max, Step: step,
			Label:  label,
			TestID: "set-" + id,
		}
	}
	// toggle edits a boolean setting with a Switch.
	toggle := func(id, label string, get func() bool, set func(*config.Config, bool)) ui.Switch {
		return ui.Switch{
			Checked: get,
			OnChange: func(v bool) {
				a.updateConfig(func(c *config.Config) { set(c, v) })
			},
			Label:  label,
			TestID: "set-" + id,
		}
	}
	// text edits a string setting with an Input.
	slider := func(id, label string, get func() float64, set func(*config.Config, float64)) ui.Slider {
		return ui.Slider{
			Value: get,
			OnChange: func(v float64) {
				a.updateConfig(func(c *config.Config) { set(c, v) })
			},
			Min: 0, Max: 100, Step: 5,
			Label:  label,
			TestID: "set-" + id,
			Style:  core.Style{Width: core.Pt(260)},
		}
	}
	text := func(id, label, placeholder string, get func() string, set func(*config.Config, string)) ui.Input {
		return ui.Input{
			Value: get,
			OnChange: func(v string) {
				a.updateConfig(func(c *config.Config) { set(c, v) })
			},
			Placeholder: placeholder,
			Label:       label,
			TestID:      "set-" + id,
			Style:       field,
		}
	}
	// font searches installed families when available, but never removes the
	// ability to enter a family directly if enumeration failed.
	font := func(id, label string, get func() string, set func(*config.Config, string)) core.Node {
		if len(a.fonts()) == 0 {
			return text(id, label, "Cascadia Mono", get, set)
		}
		pick := choose(id, label, get, set)
		pick.Options = nil
		pick.OptionsFunc = func() []ui.Option[string] {
			return makeFontOptions(a.fonts(), get(), m)
		}
		pick.Placeholder = m.FontSystemDefault
		pick.Searchable = true
		pick.SearchPlaceholder = m.FontSearchPlaceholder
		pick.OnClear = func() {
			a.updateConfig(func(c *config.Config) { set(c, "") })
		}
		pick.Style = core.Style{Width: core.Pt(280)}
		return pick
	}
	// theme picks one appearance's Ghostty theme, or with the first,
	// empty option the terminal's own colors.
	theme := func(id, label string, get func() string, set func(*config.Config, string)) ui.Select[string] {
		names := terminal.GhosttyThemes()
		sort.Strings(names)
		options := make([]ui.Option[string], 0, len(names)+1)
		options = append(options, option("", m.ThemeDefault))
		for _, name := range names {
			options = append(options, option(name, name))
		}
		pick := choose(id, label, get, set, options...)
		pick.Searchable = true
		pick.SearchPlaceholder = m.SearchPlaceholder
		return pick
	}

	categories := []ui.SettingsCategory{
		{
			ID: "general", Title: m.CatGeneral,
			Groups: []ui.SettingsGroup{{
				ID: "general",
				Items: []ui.SettingsItem{
					{
						ID: "language", Title: m.Language,
						Keywords: []string{"language", "lang", "语言"},
						Control: choose("language", m.Language,
							func() string { return a.configLive().Lang },
							func(c *config.Config, v string) { c.Lang = v },
							option("en", "English"), option("zh", "中文")),
					},
					{
						ID: "appearance", Title: m.Appearance,
						Keywords: []string{"appearance", "dark", "light", "外观"},
						Control: choose("appearance", m.Appearance,
							func() string { return a.configLive().Appearance },
							func(c *config.Config, v string) { c.Appearance = v },
							option("auto", m.AppearanceAuto), option("light", m.AppearanceLight), option("dark", m.AppearanceDark)),
					},
				},
			}},
		},
		{
			ID: "appearance", Title: m.CatAppearance, Description: m.AppearanceNote,
			Groups: []ui.SettingsGroup{{
				ID: "themes",
				Items: []ui.SettingsItem{
					{
						ID: "light", Title: m.ThemeLight,
						Keywords: []string{"theme", "light", "主题"},
						Control: theme("theme-light", m.ThemeLight,
							func() string { return a.configLive().Theme.Light },
							func(c *config.Config, v string) { c.Theme.Light = v }),
					},
					{
						ID: "dark", Title: m.ThemeDark,
						Keywords: []string{"theme", "dark", "主题"},
						Control: theme("theme-dark", m.ThemeDark,
							func() string { return a.configLive().Theme.Dark },
							func(c *config.Config, v string) { c.Theme.Dark = v }),
					},
					{
						ID: "glow", Title: m.Glow, Description: m.GlowNote,
						Keywords: []string{"glow", "blur", "辉光", "发光"},
						Stacked:  true,
						Control: slider("glow", m.Glow,
							func() float64 { return float64(a.configLive().Glow) },
							func(c *config.Config, v float64) { c.Glow = int(v) }),
					},
					a.paletteSettingsItem(m),
				},
			}},
		},
		{
			ID: "font", Title: m.CatFont,
			Groups: []ui.SettingsGroup{{
				ID: "font",
				Items: []ui.SettingsItem{
					{
						ID: "family", Title: m.FontFamily, Description: m.FontFamilyNote,
						Keywords: []string{"font", "family", "字体"},
						Control: font("font-family", m.FontFamily,
							func() string { return a.configLive().Font.Family },
							func(c *config.Config, v string) { c.Font.Family = v }),
					},
					{
						ID: "size", Title: m.FontSize,
						Keywords: []string{"font", "size", "字号"},
						Control: number("font-size", m.FontSize, 6, 72, 1,
							func() float64 { return a.configLive().Font.Size },
							func(c *config.Config, v float64) { c.Font.Size = v }),
					},
					{
						ID: "letter-spacing", Title: m.LetterSpacing,
						Keywords: []string{"spacing", "letter", "字距", "字间距"},
						Control: number("letter-spacing", m.LetterSpacing, 0, 20, 0.5,
							func() float64 { return a.configLive().Font.LetterSpacing },
							func(c *config.Config, v float64) { c.Font.LetterSpacing = v }),
					},
					{
						ID: "line-spacing", Title: m.LineSpacing,
						Keywords: []string{"spacing", "line", "行距", "行间距"},
						Control: number("line-spacing", m.LineSpacing, 0, 20, 0.5,
							func() float64 { return a.configLive().Font.LineSpacing },
							func(c *config.Config, v float64) { c.Font.LineSpacing = v }),
					},
					{
						ID: "italic", Title: m.FontItalic,
						Keywords: []string{"font", "italic", "斜体"},
						Control: toggle("font-italic", m.FontItalic,
							func() bool { return a.configLive().Font.Italic },
							func(c *config.Config, v bool) { c.Font.Italic = v }),
					},
				},
			}},
		},
		{
			ID: "terminal", Title: m.CatTerminal,
			Groups: []ui.SettingsGroup{
				{
					ID: "cursor", Title: m.CursorStyle,
					Items: []ui.SettingsItem{
						{
							ID: "cursor", Title: m.CursorStyle, Description: m.NewSessionsNote,
							Keywords: []string{"cursor", "光标"},
							Control: choose("cursor", m.CursorStyle,
								func() string { return a.configLive().Cursor },
								func(c *config.Config, v string) { c.Cursor = v },
								option("block", m.CursorBlock), option("bar", m.CursorBar), option("underline", m.CursorUnderline)),
						},
						{
							ID: "blink", Title: m.CursorBlink, Description: m.NewSessionsNote,
							Keywords: []string{"cursor", "blink", "闪烁"},
							Control: toggle("cursor-blink", m.CursorBlink,
								func() bool { return a.configLive().CursorBlink },
								func(c *config.Config, v bool) { c.CursorBlink = v }),
						},
						{
							ID: "cursor-image", Title: m.CursorImage, Description: m.CursorImageNote,
							Keywords: []string{"cursor", "image", "picture", "光标", "图片"},
							Stacked:  true,
							Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
								Children: a.cursorImageControls(m, a.configLive().CursorImage)},
						},
					},
				},
				{
					ID: "view", Title: m.CatTerminal,
					Items: []ui.SettingsItem{
						{
							ID: "right-click", Title: m.RightClick,
							Keywords: []string{"right", "click", "menu", "右键"},
							Control: choose("right-click", m.RightClick,
								func() string { return a.configLive().RightClick },
								func(c *config.Config, v string) { c.RightClick = v },
								option("menu", m.RightClickMenu), option("paste", m.RightClickPaste),
								option("copy", m.RightClickCopy), option("copy-or-paste", m.RightClickEither),
								option("ignore", m.RightClickIgnore)),
						},
						{
							ID: "clipboard-write", Title: m.ClipboardWrite, Description: m.ClipboardWriteNote,
							Keywords: []string{"clipboard", "osc52", "tmux", "paste", "剪贴板", "粘贴"},
							Control: toggle("clipboard-write", m.ClipboardWrite,
								func() bool { return a.configLive().ClipboardWrite },
								func(c *config.Config, v bool) { c.ClipboardWrite = v }),
						},
						{
							ID: "copy-on-select", Title: m.CopyOnSelect,
							Keywords: []string{"copy", "select", "selection", "复制", "选中"},
							Control: toggle("copy-on-select", m.CopyOnSelect,
								func() bool { return a.configLive().CopyOnSelect },
								func(c *config.Config, v bool) { c.CopyOnSelect = v }),
						},
						{
							ID: "middle-click", Title: m.MiddleClick,
							Keywords: []string{"middle", "click", "paste", "中键", "粘贴"},
							Control: choose("middle-click", m.MiddleClick,
								func() string { return a.configLive().MiddleClick },
								func(c *config.Config, v string) { c.MiddleClick = v },
								option("paste", m.MiddleClickPaste), option("ignore", m.MiddleClickIgnore)),
						},
						{
							ID: "wheel-speed", Title: m.WheelSpeed, Description: m.WheelSpeedNote,
							Keywords: []string{"wheel", "scroll", "speed", "滚轮", "速度"},
							Control: number("wheel-speed", m.WheelSpeed, config.WheelSpeedMin, config.WheelSpeedMax, 0.1,
								func() float64 { return a.configLive().WheelSpeed },
								func(c *config.Config, v float64) { c.WheelSpeed = v }),
						},
						{
							ID: "wheel-direction", Title: m.WheelDirection,
							Keywords: []string{"wheel", "scroll", "direction", "invert", "滚轮", "方向"},
							Control: choose("wheel-direction", m.WheelDirection,
								func() string { return a.configLive().WheelDirection },
								func(c *config.Config, v string) { c.WheelDirection = v },
								option(config.WheelDirectionNormal, m.WheelNormal),
								option(config.WheelDirectionInverted, m.WheelInverted)),
						},
						{
							ID: "scrollbar", Title: m.HideScrollbar,
							Keywords: []string{"scroll", "bar", "滚动条"},
							Control: toggle("hide-scrollbar", m.HideScrollbar,
								func() bool { return a.configLive().HideScrollbar },
								func(c *config.Config, v bool) { c.HideScrollbar = v }),
						},
						{
							ID: "frame-rate", Title: m.FrameRate, Description: m.FrameRateNote + " " + m.RestartNote,
							Keywords: []string{"frame", "rate", "hz", "渲染", "帧率"},
							Control: number("frame-rate", m.FrameRate, 30, 120, 30,
								func() float64 { return float64(a.configLive().FrameRate) },
								func(c *config.Config, v float64) { c.FrameRate = int(v) }),
						},
						{
							ID: "redraw-rate", Title: m.RedrawRate, Description: m.RedrawRateNote,
							Keywords: []string{"redraw", "refresh", "rate", "hz", "终端", "刷新率"},
							Control: number("redraw-rate", m.RedrawRate, config.RedrawRateMin, config.RedrawRateMax, 1,
								func() float64 { return float64(a.configLive().RedrawRate) },
								func(c *config.Config, v float64) { c.RedrawRate = int(v) }),
						},
						{
							ID: "scrollback", Title: m.Scrollback, Description: m.ScrollbackNote + " " + m.NewSessionsNote,
							Keywords: []string{"scrollback", "回滚"},
							Control: number("scrollback", m.Scrollback, 1, 200, 1,
								func() float64 { return float64(a.configLive().Scrollback) / 1000 },
								func(c *config.Config, v float64) { c.Scrollback = int(v) * 1000 }),
						},
						{
							ID: "contrast", Title: m.MinContrast, Description: m.MinContrastNote,
							Keywords: []string{"contrast", "对比度"},
							Control: number("contrast", m.MinContrast, 0, 21, 0.5,
								func() float64 { return a.configLive().MinimumContrast },
								func(c *config.Config, v float64) { c.MinimumContrast = v }),
						},
						{
							ID: "pad-x", Title: m.PaddingX,
							Keywords: []string{"padding", "边距"},
							Control: number("pad-x", m.PaddingX, 0, 64, 1,
								func() float64 { return a.configLive().Padding.X },
								func(c *config.Config, v float64) { c.Padding.X = v }),
						},
						{
							ID: "pad-y", Title: m.PaddingY,
							Keywords: []string{"padding", "边距"},
							Control: number("pad-y", m.PaddingY, 0, 64, 1,
								func() float64 { return a.configLive().Padding.Y },
								func(c *config.Config, v float64) { c.Padding.Y = v }),
						},
					},
				},
			},
		},
		{
			ID: "shell", Title: m.CatShell, Description: m.NewSessionsNote,
			Groups: []ui.SettingsGroup{{
				ID: "shell",
				Items: []ui.SettingsItem{
					{
						ID: "path", Title: m.ShellPath, Description: m.ShellPathNote,
						Keywords: []string{"shell", "path", "bash", "powershell"},
						Control: text("shell-path", m.ShellPath, `C:\Program Files\Git\bin\bash.exe`,
							func() string { return a.configLive().Shell },
							func(c *config.Config, v string) { c.Shell = v }),
					},
					{
						ID: "args", Title: m.ShellArgs, Description: m.ShellArgsNote,
						Keywords: []string{"shell", "args", "参数"},
						Control: text("shell-args", m.ShellArgs, "--login -i",
							func() string { return strings.Join(a.configLive().Args, " ") },
							func(c *config.Config, v string) { c.Args = strings.Fields(v) }),
					},
					{
						ID: "dir", Title: m.ShellDir, Description: m.ShellDirNote,
						Keywords: []string{"shell", "dir", "directory", "目录"},
						Control: text("shell-dir", m.ShellDir, "",
							func() string { return a.configLive().Dir },
							func(c *config.Config, v string) { c.Dir = v }),
					},
				},
			}},
		},
		{
			ID: "mcp", Title: m.CatMCP, Description: m.McpNote + " " + m.RestartNote,
			Groups: []ui.SettingsGroup{
				{
					ID: "mcp",
					Items: []ui.SettingsItem{
						{
							ID: "mcp-enabled", Title: m.McpEnabled, Description: m.RestartNote,
							Keywords: []string{"mcp", "external", "control", "外部", "控制"},
							Control: toggle("mcp-enabled", m.McpEnabled,
								func() bool { return a.configLive().MCPEnabled },
								func(c *config.Config, v bool) { c.MCPEnabled = v }),
						},
						{
							ID: "mcp-address", Title: m.McpAddress, Description: m.McpAddressNote + " " + m.RestartNote,
							Keywords: []string{"mcp", "address", "port", "地址", "端口"},
							Control: text("mcp-address", m.McpAddress, config.MCPAddressDefault,
								func() string { return a.configLive().MCPAddress },
								func(c *config.Config, v string) { c.MCPAddress = v }),
						},
						{
							ID: "mcp-token", Title: m.McpToken, Description: m.McpTokenNote + " " + m.RestartNote,
							Keywords: []string{"mcp", "token", "令牌"},
							Control: text("mcp-token", m.McpToken, "",
								func() string { return a.configLive().MCPToken },
								func(c *config.Config, v string) { c.MCPToken = v }),
						},
						{
							ID: "mcp-regenerate", Title: m.McpRegenerate, Description: m.RestartNote,
							Keywords: []string{"mcp", "token", "regenerate", "令牌", "重新生成"},
							Control: ui.Button{Text: m.McpRegenerate, TestID: "mcp-regenerate", OnPress: func() {
								token, err := config.NewMCPToken()
								if err != nil {
									return
								}
								a.updateConfig(func(c *config.Config) { c.MCPToken = token })
							}},
						},
					},
				},
			},
		},
		{
			ID: "about", Title: m.CatAbout, Description: m.AboutNote,
			Groups: []ui.SettingsGroup{
				{
					ID: "build",
					Items: []ui.SettingsItem{
						{
							ID: "version", Title: m.AboutVersion,
							Keywords: []string{"version", "about", "版本", "关于"},
							Control:  core.Text{Content: a.version(), TestID: "about-version"},
						},
						{
							ID: "go-runtime", Title: m.AboutGo,
							Keywords: []string{"go", "runtime", "version", "运行时"},
							Control:  core.Text{Content: runtime.Version() + " · " + runtime.GOOS + "/" + runtime.GOARCH, TestID: "about-go"},
						},
						{
							ID: "homepage", Title: m.AboutHomepage,
							Keywords: []string{"homepage", "website", "官网", "主页"},
							Control:  ui.Link{Text: a.opts.Homepage, Href: a.opts.Homepage, TestID: "about-homepage"},
						},
					},
				},
				{
					ID: "licenses", Title: m.AboutLicenses,
					Items: aboutComponentItems(),
				},
				{
					ID: "license-texts", Title: m.AboutLicenseTexts,
					Items: a.licenseTextItems(),
				},
			},
		},
	}
	viewItems := categories[3].Groups[1].Items
	items := append([]ui.SettingsItem(nil), viewItems[:1]...)
	items = append(items, a.menuSettingsItems(m)...)
	categories[3].Groups[1].Items = append(items, viewItems[1:]...)
	return categories
}
