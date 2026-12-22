// Package messages holds the window's own words, in the languages Germ
// speaks. A missing translation falls back to English.
package messages

import (
	"embed"
	"slices"

	"github.com/mengzhuo/germ/internal/i18n"
	"github.com/mengzhuo/germ/internal/locale"
)

// Messages are the strings Germ itself shows: the tab bar, the empty
// window, the terminal's context menu and the settings panel.
type Messages struct {
	NewTab      string
	CloseTab    string
	Copy        string
	Paste       string
	SelectAll   string
	ClearScreen string
	ZoomIn      string
	ZoomOut     string
	ResetZoom   string
	NoSessions  string
	NewSession  string
	CloseMenu   string
	Settings    SettingsText
}

// SettingsText are the words of the settings panel: its own chrome, the
// categories and every row's title and note.
type SettingsText struct {
	Title             string
	Close             string
	SearchLabel       string
	SearchPlaceholder string
	ResultsTitle      string
	Empty             string

	CatGeneral     string
	CatAppearance  string
	CatFont        string
	CatTerminal    string
	CatShell       string
	CatMCP         string
	McpEnabled     string
	McpAddress     string
	McpAddressNote string
	McpToken       string
	McpTokenNote   string
	McpRegenerate  string
	McpNote        string
	CatAbout       string

	Language              string
	LanguageAuto          string
	Appearance            string
	AppearanceAuto        string
	AppearanceLight       string
	AppearanceDark        string
	ThemeLight            string
	ThemeDark             string
	ThemeDefault          string
	AppearanceNote        string
	TerminalColors        string
	PaletteTitle          string
	PaletteNote           string
	PaletteStandard       string
	PaletteFollow         string
	Apply                 string
	Cancel                string
	InvalidColor          string
	FontFamily            string
	FontFamilyNote        string
	FontSystemDefault     string
	FontSearchPlaceholder string
	FontMonospaceGroup    string
	FontOtherGroup        string
	FontCurrentGroup      string
	FontSize              string
	FontItalic            string
	LetterSpacing         string
	LineSpacing           string
	CursorStyle           string
	CursorBlock           string
	CursorBar             string
	CursorUnderline       string
	CursorBlink           string
	CursorImage           string
	CursorImageNote       string
	Choose                string
	Clear                 string
	RightClick            string
	RightClickMenu        string
	RightClickPaste       string
	RightClickCopy        string
	RightClickEither      string
	RightClickIgnore      string
	CopyOnSelect          string
	ClipboardWrite        string
	ClipboardWriteNote    string
	MiddleClick           string
	MiddleClickPaste      string
	MiddleClickIgnore     string
	MenuStyle             string
	MenuStyleList         string
	MenuStyleRadial       string
	RadialSize            string
	RadialSizeNote        string
	RadialPadding         string
	RadialPaddingNote     string
	MenuContent           string
	MenuContentNote       string
	MenuRestoreDefaults   string
	MoveUp                string
	MoveDown              string
	Scrollback            string
	FrameRate             string
	FrameRateNote         string
	RedrawRate            string
	RedrawRateNote        string
	WheelSpeed            string
	WheelSpeedNote        string
	WheelDirection        string
	WheelNormal           string
	WheelInverted         string
	RestartNote           string
	ScrollbackNote        string
	HideScrollbar         string
	MinContrast           string
	MinContrastNote       string
	Glow                  string
	GlowNote              string
	PaddingX              string
	PaddingY              string
	ShellPath             string
	ShellPathNote         string
	ShellArgs             string
	ShellArgsNote         string
	ShellDir              string
	ShellDirNote          string

	AboutVersion      string
	AboutHomepage     string
	AboutLicenseTexts string
	AboutGo           string
	AboutLicenses     string
	AboutNote         string

	// NewSessionsNote marks a setting a running session cannot take.
	NewSessionsNote string
}

var english = Messages{
	NewTab:      "New tab",
	CloseTab:    "Close tab",
	Copy:        "Copy",
	Paste:       "Paste",
	SelectAll:   "Select all",
	ClearScreen: "Clear screen",
	ZoomIn:      "Larger text",
	ZoomOut:     "Smaller text",
	ResetZoom:   "Reset text size",
	NoSessions:  "No sessions",
	NewSession:  "New session",
	CloseMenu:   "Close menu",
	Settings: SettingsText{
		Title:                 "Settings",
		Close:                 "Close",
		SearchLabel:           "Search settings",
		SearchPlaceholder:     "Search settings",
		ResultsTitle:          "Results",
		Empty:                 "No settings match",
		CatGeneral:            "General",
		CatAppearance:         "Appearance",
		CatFont:               "Font",
		CatTerminal:           "Terminal",
		CatShell:              "Shell",
		CatMCP:                "MCP",
		McpEnabled:            "External control",
		McpAddress:            "Listen address",
		McpAddressNote:        "host:port; port 0 picks a free one.",
		McpToken:              "Token",
		McpTokenNote:          "Clients must present it; the endpoint file carries it.",
		McpRegenerate:         "Regenerate token",
		McpNote:               "Let MCP clients list sessions, type, read the screen and change settings.",
		CatAbout:              "About",
		Language:              "Language",
		LanguageAuto:          "Follow system",
		Appearance:            "Appearance",
		AppearanceAuto:        "System",
		AppearanceLight:       "Light",
		AppearanceDark:        "Dark",
		ThemeLight:            "Light theme",
		ThemeDark:             "Dark theme",
		ThemeDefault:          "Terminal default",
		AppearanceNote:        "Ghostty themes; changes apply at once.",
		TerminalColors:        "Colors",
		PaletteTitle:          "ANSI colors",
		PaletteNote:           "Override the terminal theme's 16 standard colors. Choosing a theme clears the override.",
		PaletteStandard:       "Restore standard 16 colors",
		PaletteFollow:         "Follow theme",
		Apply:                 "Apply",
		Cancel:                "Cancel",
		InvalidColor:          "Enter a color such as #2472C8.",
		FontFamily:            "Font family",
		FontFamilyNote:        "A font name, such as Cascadia Mono; empty uses the platform's monospace font.",
		FontSystemDefault:     "System monospace",
		FontSearchPlaceholder: "Search fonts",
		FontMonospaceGroup:    "Monospace",
		FontOtherGroup:        "Other fonts",
		FontCurrentGroup:      "Current font",
		FontSize:              "Font size",
		FontItalic:            "Italic",
		LetterSpacing:         "Letter spacing",
		LineSpacing:           "Line spacing",
		CursorStyle:           "Cursor",
		CursorBlock:           "Block",
		CursorBar:             "Bar",
		CursorUnderline:       "Underline",
		CursorBlink:           "Cursor blink",
		CursorImage:           "Cursor image",
		CursorImageNote:       "A PNG or JPEG drawn in place of the cursor while focused; pick one here.",
		Choose:                "Choose…",
		Clear:                 "Clear",
		RightClick:            "Right click",
		RightClickMenu:        "Menu",
		RightClickPaste:       "Paste",
		RightClickCopy:        "Copy",
		RightClickEither:      "Copy or paste",
		RightClickIgnore:      "Nothing",
		CopyOnSelect:          "Copy selected text automatically",
		ClipboardWrite:        "Programs may set the clipboard",
		ClipboardWriteNote:    "Lets OSC 52 copies from tmux, vim and remote sessions reach the system clipboard, so a paste afterwards has something.",
		MiddleClick:           "Middle click",
		MiddleClickPaste:      "Paste",
		MiddleClickIgnore:     "Nothing",
		MenuStyle:             "Menu style",
		MenuStyleList:         "List",
		MenuStyleRadial:       "Radial",
		RadialSize:            "Radial diameter",
		RadialSizeNote:        "Minimum outer diameter in points, 1–560; the current terminal font and content expand it automatically. Typed values are not snapped.",
		RadialPadding:         "Radial padding",
		RadialPaddingNote:     "Minimum room between sector content and its edges, 0–64 points; zero is allowed and larger disks may have more room.",
		MenuContent:           "Menu content",
		MenuContentNote:       "Hidden items keep their default positions; show an item to reorder it.",
		MenuRestoreDefaults:   "Restore default actions",
		MoveUp:                "Move up",
		MoveDown:              "Move down",
		FrameRate:             "Frame rate",
		FrameRateNote:         "Frames drawn a second: 30, 60 or 120. The display caps it.",
		RedrawRate:            "Terminal refresh rate",
		RedrawRateNote:        "Most terminal redraws a second (2–240 Hz). Dense output is coalesced into the next slot.",
		WheelSpeed:            "Wheel speed",
		WheelSpeedNote:        "Scrolling multiplier for the mouse wheel and touchpad; 1 is the normal speed.",
		WheelDirection:        "Wheel direction",
		WheelNormal:           "Normal",
		WheelInverted:         "Inverted",
		RestartNote:           "Takes effect on the next start.",
		Scrollback:            "Scrollback",
		ScrollbackNote:        "Output kept above the screen, in thousands of lines.",
		HideScrollbar:         "Hide scroll bar",
		MinContrast:           "Minimum contrast",
		MinContrastNote:       "WCAG ratio from 1 to 21; 0 keeps the program's colors.",
		Glow:                  "Text glow",
		GlowNote:              "Draws a blurred copy of the text behind it, in its own colour; 0 turns it off.",
		PaddingX:              "Horizontal padding",
		PaddingY:              "Vertical padding",
		ShellPath:             "Shell",
		ShellPathNote:         "The program a new session runs, by absolute path; empty uses the best one found.",
		ShellArgs:             "Arguments",
		ShellArgsNote:         "Arguments for the program, space separated.",
		ShellDir:              "Start directory",
		ShellDirNote:          "The directory a new session starts in; empty uses your home directory.",
		AboutVersion:          "Version",
		AboutHomepage:         "Homepage",
		AboutLicenseTexts:     "License texts",
		AboutGo:               "Go runtime",
		AboutLicenses:         "Open-source licenses",
		AboutNote:             "Germ is built with these projects; the full license texts ship as THIRD_PARTY_NOTICES.txt beside germ.exe.",
		NewSessionsNote:       "Takes effect in new sessions.",
	},
}

//go:embed locales/*.po
var localeFiles embed.FS

// catalogs holds every embedded PO locale, with English as its source text.
// A new language is just another locales/<lang>.po file; a new string is a
// struct field plus one PO entry per language.
var catalogs = func() map[string]Messages {
	c, err := i18n.Load(localeFiles, "locales", english)
	if err != nil {
		panic(err)
	}
	return c
}()

// Languages returns the locale codes found in the embedded PO files.
func Languages() []string {
	langs := make([]string, 0, len(catalogs))
	for lang := range catalogs {
		langs = append(langs, lang)
	}
	slices.Sort(langs)
	return langs
}

// For resolves "auto" from the operating system and returns the messages for
// lang. Unknown languages fall back to English. Missing PO entries keep the
// English source text already copied into every locale by i18n.Load.
func For(lang string) Messages {
	if lang == "auto" {
		lang = locale.System()
	}
	if m, ok := catalogs[lang]; ok {
		return m
	}
	return english
}
