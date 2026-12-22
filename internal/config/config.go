// Package config reads and writes Germ's settings as a versioned gob file
// beside the user's other application data.
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Version is the gob format of the config file, so a later Germ can migrate
// an older one. Version 1 was the legacy JSON format.
const Version = 2

const configMagic = "germ.config.gob"

const (
	MenuStyleList   = "list"
	MenuStyleRadial = "radial"

	RadialSizeMin     = 1.0
	RadialSizeDefault = 230.0
	RadialSizeMax     = 560.0

	RadialPaddingMin     = 0.0
	RadialPaddingDefault = 8.0

	// MCPAddressDefault listens on loopback and lets the system pick the port.
	MCPAddressDefault = "127.0.0.1:0"

	// FrameRateDefault is the frames a second the window draws by default.
	FrameRateDefault = 60
	// FrameRateMin and FrameRateMax bound the setting.
	FrameRateMin = 15
	FrameRateMax = 240

	// RedrawRateDefault is the most terminal redraws a second a session asks
	// for; RedrawRateMin and RedrawRateMax bound the setting.
	RedrawRateDefault = 60
	RedrawRateMin     = 2
	RedrawRateMax     = 240

	// WheelSpeedDefault is the multiplier for wheel and touchpad scrolling;
	// WheelSpeedMin and WheelSpeedMax bound it.
	WheelSpeedDefault = 1.0
	WheelSpeedMin     = 0.1
	WheelSpeedMax     = 10.0

	WheelDirectionNormal   = "normal"
	WheelDirectionInverted = "inverted"

	// ScrollbackLinesDefault is how many lines above the screen a session
	// keeps by default.
	ScrollbackLinesDefault = 10000
	// ScrollbackLinesMax caps the setting.
	ScrollbackLinesMax = 200000
	// scrollbackLegacyBytes is above any line count a settings file holds, so
	// a larger value is a byte budget from before the setting counted lines.
	scrollbackLegacyBytes = 1 << 20
	// scrollbackLegacyDefault is that old byte default.
	scrollbackLegacyDefault = 16 << 20
	RadialPaddingMax        = 64.0
)

var menuItemIDs = []string{
	"new-tab", "close-tab", "copy", "paste", "select-all", "clear",
	"zoom-in", "zoom-out", "zoom-reset", "settings",
}

// defaultMenuItemIDs is the menu a new installation shows. The other
// built-in actions stay available in the menu editor.
var defaultMenuItemIDs = []string{"copy", "paste", "select-all", "clear"}

// AllMenuItems returns every built-in action in its canonical order.
// The copy keeps a caller from changing the shared list.
func AllMenuItems() []string {
	return append([]string(nil), menuItemIDs...)
}

// DefaultMenuItems returns the actions a new installation shows, in order.
// The copy keeps a caller from changing later defaults.
func DefaultMenuItems() []string {
	return append([]string(nil), defaultMenuItemIDs...)
}

// ValidMenuItem reports whether id names a built-in menu action.
func ValidMenuItem(id string) bool {
	for _, candidate := range menuItemIDs {
		if id == candidate {
			return true
		}
	}
	return false
}

func normalizeMenuItems(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, id := range items {
		if !ValidMenuItem(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return DefaultMenuItems()
	}
	return out
}

// Config is everything Germ remembers between runs.
type Config struct {
	Version int `json:"version"`
	// Shell is the program a new session runs, by absolute path. Empty
	// means "the best one discovered", which is usually Git Bash.
	Shell string `json:"shell,omitempty"`
	// Args overrides the arguments Germ starts Shell with.
	Args []string `json:"args,omitempty"`
	// Dir is the directory a new session starts in; empty means the
	// user's home directory, or the directory Germ was launched from.
	Dir string `json:"dir,omitempty"`
	// Env adds variables to every session, as "KEY=value".
	Env []string `json:"env,omitempty"`

	// Lang is the language of the window's own words: "auto" follows the
	// system locale; "en" and "zh" pin it.
	Lang string `json:"lang,omitempty"`
	// Appearance is "auto" (the system's), "light" or "dark".
	Appearance string `json:"appearance,omitempty"`
	// Theme names the colors of the terminal grid.
	Theme Theme `json:"theme"`
	// Font is the terminal's typeface.
	Font Font `json:"font"`
	// Cursor is "block", "bar" or "underline".
	Cursor string `json:"cursor,omitempty"`
	// CursorBlink makes the cursor blink until a program says otherwise.
	CursorBlink bool `json:"cursorBlink,omitempty"`
	// CursorImage is a PNG or JPEG drawn as the block cursor, scaled to its
	// cell; empty keeps the shape.
	CursorImage string `json:"cursorImage,omitempty"`
	// RightClick is what a secondary click does: "menu", "paste", "copy",
	// "copy-or-paste" (copy when text is selected) or "ignore".
	RightClick string `json:"rightClick,omitempty"`
	// CopyOnSelect copies a completed nonempty selection to the clipboard.
	CopyOnSelect bool `json:"copyOnSelect"`
	// ClipboardWrite lets terminal programs set the clipboard with OSC 52, so
	// a copy in tmux, vim or a remote session reaches the system clipboard.
	ClipboardWrite bool `json:"clipboardWrite"`
	// MiddleClick is what an uncaptured middle click does: "paste" or "ignore".
	MiddleClick string `json:"middleClick,omitempty"`
	// MenuStyle is "list" or "radial" when RightClick is "menu".
	MenuStyle string `json:"menuStyle,omitempty"`
	// MenuItems holds visible built-in action IDs in display order.
	MenuItems []string `json:"menuItems,omitempty"`
	// RadialSize is the radial menu's outer diameter in points.
	RadialSize float64 `json:"radialSize,omitempty"`
	// RadialPadding is the minimum room between radial-sector content and its edges.
	// It is not omitempty: an explicit zero must survive a save/load round trip.
	RadialPadding float64 `json:"radialPadding"`
	// Padding is the room around the grid, in points.
	Padding Padding `json:"padding"`
	// HideScrollbar hides the scroll bar; the scrollback still scrolls.
	HideScrollbar bool `json:"hideScrollbar,omitempty"`
	// Scrollback is how many lines of output to keep above the screen.
	Scrollback int `json:"scrollback,omitempty"`
	// FrameRate caps the frames drawn a second; the display caps it too.
	FrameRate int `json:"frameRate,omitempty"`
	// RedrawRate caps terminal redraw requests a second; zero restores the default.
	RedrawRate int `json:"redrawRate,omitempty"`
	// WheelSpeed scales wheel and touchpad scrolling; 1 is the normal rate.
	WheelSpeed float64 `json:"wheelSpeed,omitempty"`
	// WheelDirection is "normal" or "inverted".
	WheelDirection string `json:"wheelDirection,omitempty"`
	// MCPEnabled serves external control to MCP clients.
	MCPEnabled bool `json:"mcpEnabled"`
	// MCPAddress is the address external control listens on; a port of 0
	// takes a free one.
	MCPAddress string `json:"mcpAddress,omitempty"`
	// MCPToken is the token a client presents; empty makes one at start.
	MCPToken string `json:"mcpToken,omitempty"`
	// MinimumContrast raises text contrast against its background, as a
	// WCAG ratio from 1 to 21; zero keeps the program's colors.
	MinimumContrast float64 `json:"minimumContrast,omitempty"`
	// Glow lights the text: a blurred copy of each run behind it, in the
	// run's own colour, from 0 (none) to 100 (strongest).
	Glow int `json:"glow,omitempty"`
	// Window is the size of the main window's content, in points.
	Window Window `json:"window"`
}

// Theme names the terminal's colors. Ghostty's theme names are the ones it
// takes ("Catppuccin Mocha", "Nord", "Dracula", ...); a light and a dark
// theme follow the appearance, and Name sets both.
type Theme struct {
	Name  string `json:"name,omitempty"`
	Light string `json:"light,omitempty"`
	Dark  string `json:"dark,omitempty"`
	// Palette optionally overrides the standard 16 ANSI colors in #RRGGBB form.
	// Empty follows the named theme; an incomplete or invalid override is discarded whole.
	Palette []string `json:"palette,omitempty"`
}

// NameFor returns the theme to use in the given appearance: the pair's,
// else the single name, else empty for the terminal's defaults.
func (t Theme) NameFor(dark bool) string {
	if dark {
		if t.Dark != "" {
			return t.Dark
		}
	} else if t.Light != "" {
		return t.Light
	}
	return t.Name
}

// Font is the terminal's typeface.
type Font struct {
	// Family is a font name; empty uses the platform's monospace font.
	Family string `json:"family,omitempty"`
	// Size is in points.
	Size float64 `json:"size,omitempty"`
	// Italic asks for the italic variant.
	Italic bool `json:"italic,omitempty"`
	// LetterSpacing adds points between glyphs, widening every cell.
	LetterSpacing float64 `json:"letterSpacing,omitempty"`
	// LineSpacing adds points to each line's height.
	LineSpacing float64 `json:"lineSpacing,omitempty"`
}

// Padding is the room around the terminal's grid, in points.
type Padding struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Window is the size of the main window.
type Window struct {
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

// The values Appearance, Cursor, RightClick, MiddleClick, Lang and
// WheelDirection take.
var (
	Appearances  = []string{"auto", "light", "dark"}
	Cursors      = []string{"block", "bar", "underline"}
	RightClicks  = []string{"menu", "paste", "copy", "copy-or-paste", "ignore"}
	MiddleClicks = []string{"paste", "ignore"}
	LangAuto     = "auto"
	Langs        = []string{LangAuto, "en", "zh"}

	WheelDirections = []string{WheelDirectionNormal, WheelDirectionInverted}
)

// Default is what Germ runs with before the user changes anything.
func Default() Config {
	return Config{
		Version:         Version,
		Lang:            LangAuto,
		Appearance:      "auto",
		Cursor:          "block",
		RightClick:      "menu",
		CopyOnSelect:    true,
		ClipboardWrite:  true,
		MiddleClick:     "paste",
		MenuStyle:       MenuStyleRadial,
		MenuItems:       DefaultMenuItems(),
		RadialSize:      RadialSizeDefault,
		RadialPadding:   RadialPaddingDefault,
		Padding:         Padding{X: 6, Y: 4},
		Scrollback:      ScrollbackLinesDefault,
		FrameRate:       FrameRateDefault,
		RedrawRate:      RedrawRateDefault,
		WheelSpeed:      WheelSpeedDefault,
		WheelDirection:  WheelDirectionNormal,
		MCPEnabled:      true,
		MCPAddress:      MCPAddressDefault,
		MinimumContrast: 4.5,
		Font:            Font{Size: 13},
		Window:          Window{Width: 1180, Height: 760},
	}
}

// Path returns the file Germ reads its settings from:
// %AppData%/germ/config.gob on Windows, $XDG_CONFIG_HOME/germ/config.gob
// elsewhere. GERM_CONFIG names the file instead.
func Path() (string, error) {
	if custom := os.Getenv("GERM_CONFIG"); custom != "" {
		return custom, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: no configuration directory: %w", err)
	}
	return filepath.Join(base, "germ", "config.gob"), nil
}

// gobFile is the on-disk envelope. Version and Config.Version are both written
// so old readers can inspect the header, while future readers can dispatch on
// Version before decoding Config.
type gobFile struct {
	Magic   string
	Version int
	Config  Config
}

// Load reads the settings, returning the defaults when there is no file.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Default(), err
	}
	return LoadOrMigrate(path)
}

// LoadFile reads the settings at path, returning the defaults when it does
// not exist. Gob is the current format; a legacy JSON file (including
// config.json beside a missing config.gob) is read and normalized too.
func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if legacy := legacyJSONPath(path); legacy != "" {
			data, err = os.ReadFile(legacy)
			if err == nil {
				return decodeConfig(legacy, data)
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return Default(), fmt.Errorf("config: %w", err)
			}
		}
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("config: %w", err)
	}
	return decodeConfig(path, data)
}

// LoadOrMigrate loads path, and when only the legacy sibling config.json
// exists it writes the migrated settings to path in gob format.
func LoadOrMigrate(path string) (Config, error) {
	cfg, err := LoadFile(path)
	if err != nil {
		return cfg, err
	}
	if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
		if legacy := legacyJSONPath(path); legacy != "" {
			if _, legacyErr := os.Stat(legacy); legacyErr == nil {
				if err := Save(path, cfg); err != nil {
					return cfg, err
				}
			}
		}
	}
	return cfg, nil
}

func legacyJSONPath(path string) string {
	if !strings.EqualFold(filepath.Ext(path), ".gob") {
		return ""
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
}

func decodeConfig(path string, data []byte) (Config, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		// Legacy config.json. JSON tags remain for the MCP JSON patch surface.
		cfg := Default()
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Default(), fmt.Errorf("config: %s: %w", path, err)
		}
		cfg.Version = Version
		cfg.Normalize()
		return cfg, nil
	}
	// Decode into the zero value: gob omits zero fields, so a false bool or an
	// explicit zero must stay zero rather than inherit a non-zero default.
	// Normalize then repairs only the fields whose zero means "use default".
	var file gobFile
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&file); err != nil {
		return Default(), fmt.Errorf("config: %s: %w", path, err)
	}
	if file.Magic != configMagic {
		return Default(), fmt.Errorf("config: %s: not a Germ gob config (bad magic)", path)
	}
	if file.Version != Version {
		return Default(), fmt.Errorf("config: %s: unsupported format version %d (this Germ reads %d)", path, file.Version, Version)
	}
	cfg := file.Config
	cfg.Version = Version
	cfg.Normalize()
	return cfg, nil
}

// Normalize repairs values a hand-edited file leaves zero, unknown or out
// of range, so the app never has to. It reports nothing: a setting it
// cannot use becomes the default, which is never worse than refusing to
// start.
func (c *Config) Normalize() {
	def := Default()
	if c.Version == 0 {
		c.Version = def.Version
	}
	c.Lang = oneOf(c.Lang, Langs, def.Lang)
	c.Appearance = oneOf(c.Appearance, Appearances, def.Appearance)
	c.Cursor = oneOf(c.Cursor, Cursors, def.Cursor)
	c.RightClick = oneOf(c.RightClick, RightClicks, def.RightClick)
	c.MiddleClick = oneOf(c.MiddleClick, MiddleClicks, def.MiddleClick)
	c.Theme.Palette = normalizePalette(c.Theme.Palette)
	c.MenuStyle = oneOf(c.MenuStyle, []string{MenuStyleList, MenuStyleRadial}, def.MenuStyle)
	c.MenuItems = normalizeMenuItems(c.MenuItems)
	if c.RadialSize == 0 || math.IsNaN(c.RadialSize) {
		c.RadialSize = def.RadialSize
	}
	c.RadialSize = min(max(c.RadialSize, RadialSizeMin), RadialSizeMax)
	if math.IsNaN(c.RadialPadding) || math.IsInf(c.RadialPadding, 0) {
		c.RadialPadding = def.RadialPadding
	}
	c.RadialPadding = min(max(c.RadialPadding, RadialPaddingMin), RadialPaddingMax)
	if c.Font.Size <= 0 || c.Font.Size > 255 {
		c.Font.Size = def.Font.Size
	}
	if c.Window.Width < 320 {
		c.Window.Width = def.Window.Width
	}
	if c.Window.Height < 240 {
		c.Window.Height = def.Window.Height
	}
	if c.Padding.X == 0 && c.Padding.Y == 0 {
		c.Padding = def.Padding
	}
	switch {
	case c.Scrollback == scrollbackLegacyDefault:
		// The byte default becomes the line default: an old file that only
		// kept the default follows the new one.
		c.Scrollback = def.Scrollback
	case c.Scrollback > scrollbackLegacyBytes:
		// Before lines, the setting was a byte budget. Convert one at 120
		// columns, so a custom file keeps about the history it asked for
		// instead of a million rows.
		c.Scrollback = c.Scrollback / (120 * 56)
	}
	if c.Scrollback <= 0 {
		c.Scrollback = def.Scrollback
	}
	c.Scrollback = min(max(c.Scrollback, 100), ScrollbackLinesMax)
	if c.FrameRate <= 0 {
		c.FrameRate = def.FrameRate
	}
	c.FrameRate = min(max(c.FrameRate, FrameRateMin), FrameRateMax)
	if c.RedrawRate <= 0 {
		c.RedrawRate = def.RedrawRate
	}
	c.RedrawRate = min(max(c.RedrawRate, RedrawRateMin), RedrawRateMax)
	if c.WheelSpeed <= 0 || math.IsNaN(c.WheelSpeed) || math.IsInf(c.WheelSpeed, 0) {
		c.WheelSpeed = def.WheelSpeed
	}
	c.WheelSpeed = min(max(c.WheelSpeed, WheelSpeedMin), WheelSpeedMax)
	c.WheelDirection = oneOf(c.WheelDirection, WheelDirections, def.WheelDirection)
	c.CursorImage = strings.TrimSpace(c.CursorImage)
	c.MCPAddress = strings.TrimSpace(c.MCPAddress)
	c.MCPToken = strings.TrimSpace(c.MCPToken)
	c.Font.LetterSpacing = min(max(c.Font.LetterSpacing, 0), 20)
	c.Font.LineSpacing = min(max(c.Font.LineSpacing, 0), 20)
	if c.Glow < 0 {
		c.Glow = 0
	}
	if c.Glow > 100 {
		c.Glow = 100
	}
	if c.MinimumContrast < 0 || c.MinimumContrast > 21 {
		c.MinimumContrast = def.MinimumContrast
	}
}

// normalizePalette accepts a complete ANSI override or none, never a partial one.
func normalizePalette(palette []string) []string {
	if len(palette) == 0 {
		return nil
	}
	if len(palette) != 16 {
		return nil
	}
	out := make([]string, 16)
	for i, value := range palette {
		if len(value) != 7 || value[0] != '#' {
			return nil
		}
		if _, err := strconv.ParseUint(value[1:], 16, 32); err != nil {
			return nil
		}
		out[i] = value
	}
	return out
}

// oneOf returns v when it is one of allowed, else fallback. An empty v is
// the fallback, so a file that predates a setting keeps the default.
func oneOf(v string, allowed []string, fallback string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return fallback
}

// NewMCPToken makes a token for external control: 16 random bytes, hex.
func NewMCPToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Save writes the settings to path as versioned gob, creating its directory.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	cfg.Version = Version
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(gobFile{Magic: configMagic, Version: Version, Config: cfg}); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return nil
}
