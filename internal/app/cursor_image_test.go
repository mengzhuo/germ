package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/mengzhuo/germ/internal/config"
)

// TestCursorImage loads a PNG, keeps the decoded image for the same file,
// and leaves the shape cursor when the path is empty or missing.
func TestCursorImage(t *testing.T) {
	a := New(Options{Config: config.Default()})
	dir := t.TempDir()
	path := filepath.Join(dir, "cursor.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	src := a.cursorImage(path)
	if src == nil || src.Pixels == nil {
		t.Fatal("the PNG gave no image cursor")
	}
	if src.Size.Width != 4 || src.Size.Height != 2 {
		t.Errorf("image size = %vx%v, want 4x2", src.Size.Width, src.Size.Height)
	}
	if again := a.cursorImage(path); again != src {
		t.Error("the same file was decoded twice")
	}
	if a.cursorImage(filepath.Join(dir, "missing.png")) != nil {
		t.Error("a missing file gave an image cursor")
	}
	if a.cursorImage("") != nil {
		t.Error("an empty path gave an image cursor")
	}
}

// TestCursorImageRowShowsOnlyRealPaths keeps the row free of a placeholder:
// with no picture it is just the two buttons, with one the path leads them.
func TestCursorImageRowShowsOnlyRealPaths(t *testing.T) {
	a := New(Options{Config: config.Default()})
	row := func() core.View {
		for _, c := range a.settingsCategories(a.messages().Settings) {
			if c.ID != "terminal" {
				continue
			}
			for _, g := range c.Groups {
				for _, it := range g.Items {
					if it.ID == "cursor-image" {
						return it.Control.(core.View)
					}
				}
			}
		}
		t.Fatal("no cursor-image row")
		return core.View{}
	}
	if got := len(row().Children); got != 2 {
		t.Errorf("with no picture the row has %d children, want the 2 buttons", got)
	}
	a.updateConfig(func(c *config.Config) { c.CursorImage = "C:/cursor.png" })
	view := row()
	if len(view.Children) != 3 {
		t.Fatalf("with a picture the row has %d children, want the path and 2 buttons", len(view.Children))
	}
	if text, ok := view.Children[0].(core.Text); !ok || text.Content != "C:/cursor.png" {
		t.Errorf("the row leads with %#v, want the path", view.Children[0])
	}
}
