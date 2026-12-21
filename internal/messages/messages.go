// Package messages holds the window's own words, in the languages Germ
// speaks. A missing translation falls back to English.
package messages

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

var chinese = Messages{
	NewTab:      "新建标签页",
	CloseTab:    "关闭标签页",
	Copy:        "复制",
	Paste:       "粘贴",
	SelectAll:   "全选",
	ClearScreen: "清屏",
	ZoomIn:      "放大字号",
	ZoomOut:     "缩小字号",
	ResetZoom:   "还原字号",
	NoSessions:  "没有会话",
	NewSession:  "新建会话",
	CloseMenu:   "关闭菜单",
	Settings: SettingsText{
		Title:                 "设置",
		Close:                 "关闭",
		SearchLabel:           "搜索设置",
		SearchPlaceholder:     "搜索设置",
		ResultsTitle:          "搜索结果",
		Empty:                 "没有匹配的设置",
		CatGeneral:            "通用",
		CatAppearance:         "外观",
		CatFont:               "字体",
		CatTerminal:           "终端",
		CatShell:              "Shell",
		CatMCP:                "MCP",
		McpEnabled:            "外部控制",
		McpAddress:            "监听地址",
		McpAddressNote:        "host:port，端口 0 表示自动挑一个。",
		McpToken:              "令牌",
		McpTokenNote:          "客户端必须带上；端点文件里也写着它。",
		McpRegenerate:         "重新生成令牌",
		McpNote:               "允许 MCP 客户端列出会话、打字、读屏和改设置。",
		CatAbout:              "关于",
		Language:              "语言",
		Appearance:            "外观",
		AppearanceAuto:        "跟随系统",
		AppearanceLight:       "浅色",
		AppearanceDark:        "深色",
		ThemeLight:            "浅色主题",
		ThemeDark:             "深色主题",
		ThemeDefault:          "终端默认",
		AppearanceNote:        "Ghostty 主题，改动立即生效。",
		TerminalColors:        "颜色",
		PaletteTitle:          "ANSI 16 色",
		PaletteNote:           "覆盖终端主题的标准 16 色。选主题会恢复跟随主题。",
		PaletteStandard:       "恢复标准 16 色",
		PaletteFollow:         "跟随主题",
		Apply:                 "应用",
		Cancel:                "取消",
		InvalidColor:          "请输入类似 #2472C8 的颜色。",
		FontFamily:            "字体",
		FontFamilyNote:        "字体名称，如 Cascadia Mono；留空使用系统的等宽字体。",
		FontSystemDefault:     "系统等宽字体",
		FontSearchPlaceholder: "搜索字体",
		FontMonospaceGroup:    "等宽字体",
		FontOtherGroup:        "其他字体",
		FontCurrentGroup:      "当前字体",
		FontSize:              "字号",
		FontItalic:            "斜体",
		LetterSpacing:         "字间距",
		LineSpacing:           "行间距",
		CursorStyle:           "光标",
		CursorBlock:           "方块",
		CursorBar:             "竖线",
		CursorUnderline:       "下划线",
		CursorBlink:           "光标闪烁",
		CursorImage:           "光标图片",
		CursorImageNote:       "聚焦时用 PNG/JPEG 图片代替光标；在这里选择图片。",
		Choose:                "选择…",
		Clear:                 "清除",
		RightClick:            "右键",
		RightClickMenu:        "菜单",
		RightClickPaste:       "粘贴",
		RightClickCopy:        "复制",
		RightClickEither:      "复制或粘贴",
		RightClickIgnore:      "无操作",
		CopyOnSelect:          "选中后自动复制",
		ClipboardWrite:        "程序可写剪贴板",
		ClipboardWriteNote:    "允许 tmux、vim、远程会话通过 OSC 52 写入系统剪贴板；关掉后这些复制不会到达系统，粘贴只能拿到终端自己选中的内容。",
		MiddleClick:           "鼠标中键",
		MiddleClickPaste:      "粘贴",
		MiddleClickIgnore:     "无操作",
		MenuStyle:             "菜单样式",
		MenuStyleList:         "列表",
		MenuStyleRadial:       "圆形",
		RadialSize:            "圆盘大小",
		RadialSizeNote:        "最小外径，1–560 点；当前终端字号和内容会自动扩展，手工输入不吸附步长。",
		RadialPadding:         "圆盘内边距",
		RadialPaddingNote:     "扇区内容到边界的最小留白，0–64 点；0 表示无额外留白，更大的圆盘实际留白可更大。",
		MenuContent:           "菜单内容",
		MenuContentNote:       "隐藏项保留默认位置；显示该项后可调整顺序。",
		MenuRestoreDefaults:   "恢复默认操作",
		MoveUp:                "上移",
		MoveDown:              "下移",
		FrameRate:             "渲染帧率",
		FrameRateNote:         "每秒绘制的帧数：30 / 60 / 120，超过显示器刷新率不会有额外效果。",
		RedrawRate:            "终端刷新率",
		RedrawRateNote:        "终端输出每秒最多重绘几次（2–240 Hz）；更密集的输出会合并到下一帧。",
		WheelSpeed:            "滚轮速度",
		WheelSpeedNote:        "鼠标滚轮与触控板滚动的倍率；1 为正常速度。",
		WheelDirection:        "滚轮方向",
		WheelNormal:           "正常",
		WheelInverted:         "反转",
		RestartNote:           "下次启动生效。",
		Scrollback:            "回滚缓冲",
		ScrollbackNote:        "屏幕上方保留的输出行数，单位千行。",
		HideScrollbar:         "隐藏滚动条",
		MinContrast:           "最低对比度",
		MinContrastNote:       "WCAG 对比度，1 到 21；0 保持程序自身的颜色。",
		Glow:                  "文字辉光",
		GlowNote:              "在文字后面画一层同色的模糊光晕；0 关闭。",
		PaddingX:              "水平边距",
		PaddingY:              "垂直边距",
		ShellPath:             "Shell",
		ShellPathNote:         "新会话运行的程序，填绝对路径；留空使用发现到的最佳 Shell。",
		ShellArgs:             "启动参数",
		ShellArgsNote:         "程序的参数，以空格分隔。",
		ShellDir:              "起始目录",
		ShellDirNote:          "新会话的起始目录；留空使用用户主目录。",
		AboutVersion:          "版本",
		AboutHomepage:         "官网",
		AboutLicenseTexts:     "许可全文",
		AboutGo:               "Go 运行时",
		AboutLicenses:         "开源软件协议",
		AboutNote:             "Germ 由这些开源项目构建；完整协议文本随 germ.exe 一同发布，见 THIRD_PARTY_NOTICES.txt。",
		NewSessionsNote:       "对新会话生效。",
	},
}

// For returns the messages of a language, English for one Germ does not
// know.
func For(lang string) Messages {
	switch lang {
	case "zh":
		return chinese
	}
	return english
}
