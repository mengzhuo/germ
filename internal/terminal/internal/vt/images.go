package vt

// SetImageMediums enables the Kitty graphics file and temp-file mediums in
// the native backend. The pure-Go backend accepts direct transmissions only,
// so this is a no-op.
func (t *Terminal) SetImageMediums(tempDir string) {}

// ImageFormat is retained for source compatibility with the terminal API.
type ImageFormat int32

const (
	ImageRGB ImageFormat = iota
	ImageRGBA
	ImageGrayAlpha ImageFormat = 3
	ImageGray      ImageFormat = 4
)

// SetImageLimit is a no-op because govt v0.3.0 has no Kitty graphics storage.
func (t *Terminal) SetImageLimit(bytes uint64) {}

type Image struct {
	ID            uint32
	Width, Height int
	Format        ImageFormat
	Pixels        []byte
	Generation    uint64
}

type Placement struct {
	ImageID, ID      uint32
	Virtual          bool
	Col, Row         int
	Visible          bool
	XOffset, YOffset int
	Width, Height    int
	Cols, Rows       int
	SrcX, SrcY       int
	SrcW, SrcH       int
	Z                int32
	ParamCols        int
	ParamRows        int
	ParamSrcX        int
	ParamSrcY        int
	ParamSrcW        int
	ParamSrcH        int
}

// Placements reports no Kitty graphics placements.
func (t *Terminal) Placements(fn func(Placement))    {}
func (t *Terminal) ImageGeneration(id uint32) uint64 { return 0 }
func (t *Terminal) Image(id uint32) (Image, bool)    { return Image{}, false }

// AnimationTick reports no playing Kitty graphics animation: the govt port
// keeps no image frames.
func (t *Terminal) AnimationTick(nowMS uint64) (uint64, bool) { return 0, false }
