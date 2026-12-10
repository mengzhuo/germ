package app

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
)

// cursorImageCache remembers the last cursor image decoded and the file it
// came from, so a settings change does not decode it again and a touched
// file is picked up.
type cursorImageCache struct {
	mu   sync.Mutex
	path string
	mod  time.Time
	src  *core.ImageSource
}

// cursorImage reads the image cursor at path, or nil: a missing or
// undecodable file leaves the cursor's shape.
func (a *App) cursorImage(path string) *core.ImageSource {
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil
	}
	c := &a.cursorImg
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == path && c.mod.Equal(info.ModTime()) {
		return c.src
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil
	}
	pixels := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(pixels, pixels.Bounds(), img, b.Min, draw.Src)
	src := &core.ImageSource{Pixels: pixels, Version: 1,
		Size: core.Size{Width: core.Points(b.Dx()), Height: core.Points(b.Dy())}}
	c.path, c.mod, c.src = path, info.ModTime(), src
	return src
}

// pickCursorImage asks the system for a picture to draw as the cursor.
func (a *App) pickCursorImage() {
	a.mu.Lock()
	cx := a.cx
	a.mu.Unlock()
	if cx == nil {
		return
	}
	cx.PickFiles(core.PickFilesOptions{
		Types:     []string{"image/png", "image/jpeg"},
		TypesName: "Images",
		Title:     a.messages().Settings.CursorImage,
	}, func(files []core.File, err error) {
		if err != nil || len(files) == 0 || files[0].Path == "" {
			return
		}
		path := files[0].Path
		a.updateConfig(func(c *config.Config) { c.CursorImage = path })
	})
}

// cursorImageControls is the settings row's row: the picture's path when one
// is set, then the buttons that pick and clear it.
func (a *App) cursorImageControls(m messages.SettingsText, path string) []core.Node {
	children := make([]core.Node, 0, 3)
	if path != "" {
		children = append(children, core.Text{Content: path, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
			Style: core.Style{FlexShrink: core.Shrink(1)}})
	}
	return append(children,
		ui.Button{Text: m.Choose, TestID: "cursor-image-pick", OnPress: a.pickCursorImage},
		ui.Button{Text: m.Clear, TestID: "cursor-image-clear", OnPress: func() {
			a.updateConfig(func(c *config.Config) { c.CursorImage = "" })
		}},
	)
}
