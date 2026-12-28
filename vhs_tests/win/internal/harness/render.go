package harness

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// RenderOptions configures the CVT screen -> PNG renderer.
type RenderOptions struct {
	FontSize   float64
	Fonts      FontPaths
	HideCursor bool
}

func (o RenderOptions) normalized() RenderOptions {
	if o.FontSize <= 0 {
		o.FontSize = 18
	}
	if o.Fonts == (FontPaths{}) {
		o.Fonts = DefaultFontPaths()
	}
	return o
}

// Renderer rasterises a Frame (cells + styles + cursor + images) to RGBA.
type Renderer struct {
	opts     RenderOptions
	cellW    int
	cellH    int
	faces    [styleCount]font.Face
	baseline int
	underY   int
}

// NewRenderer loads the fonts and computes the cell metrics.
func NewRenderer(cellW, cellH int, opts RenderOptions) (*Renderer, error) {
	opts = opts.normalized()
	faces, err := loadFontSet(opts.Fonts, opts.FontSize)
	if err != nil {
		return nil, err
	}
	vm := faces[styleRegular].Metrics()
	ascent := vm.Ascent.Ceil()
	descent := vm.Descent.Ceil()
	height := ascent + descent
	top := (cellH - height) / 2
	if top < 0 {
		top = 0
	}
	r := &Renderer{
		opts:     opts,
		cellW:    cellW,
		cellH:    cellH,
		faces:    faces,
		baseline: top + ascent,
		underY:   cellH - 4,
	}
	return r, nil
}

var (
	colBlack = color.RGBA{0, 0, 0, 255}
	colWhite = color.RGBA{255, 255, 255, 255}
)

func toRGBA(c color.Color, fallback color.RGBA) color.RGBA {
	if c == nil {
		return fallback
	}
	r, g, b, a := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func mixRGBA(a, b color.RGBA, t float64) color.RGBA {
	lerp := func(x, y uint8) uint8 {
		return uint8(float64(x)*(1-t) + float64(y)*t + 0.5)
	}
	return color.RGBA{lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), lerp(a.A, b.A)}
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
}

// cellColors resolves fg/bg for a cell, applying reverse video.
func cellColors(cell *uv.Cell, defFg, defBg color.RGBA) (fg, bg color.RGBA) {
	fg = toRGBA(cell.Style.Fg, defFg)
	bg = toRGBA(cell.Style.Bg, defBg)
	if cell.Style.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	return fg, bg
}

// Render draws the frame to a new RGBA image.
func (r *Renderer) Render(f *Frame) *image.RGBA {
	w, h := f.Cols*r.cellW, f.Rows*r.cellH
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	defFg := toRGBA(f.DefaultFg, colWhite)
	defBg := toRGBA(f.DefaultBg, colBlack)
	draw.Draw(img, img.Bounds(), image.NewUniform(defBg), image.Point{}, draw.Src)

	// Kitty semantics (and CVT's contract): placements with a negative
	// z-index go below the text, the rest above it. Sixel placements have
	// z=0 and are drawn over the cells: bookokrat relies on that (e.g. the
	// "[ LOADING ]" badge cells are covered by the page image, not cleared).
	for _, p := range f.Images {
		if p.Z < 0 {
			r.drawImage(img, p)
		}
	}

	for y := 0; y < f.Rows; y++ {
		for x := 0; x < f.Cols; x++ {
			cell := &f.Cells[y*f.Cols+x]
			px, py := x*r.cellW, y*r.cellH
			fg, bg := cellColors(cell, defFg, defBg)
			if bg != defBg {
				fillRect(img, px, py, px+r.cellW, py+r.cellH, bg)
			}

			content := cell.Content
			if content != "" && content != " " && cell.Width != 0 && cell.Style.Attrs&uv.AttrConceal == 0 {
				runes := []rune(content)
				done := false
				if len(runes) == 1 {
					// Box-drawing and block elements are drawn geometrically
					// so borders stay continuous across cells.
					if drawBlockRune(img, runes[0], px, py, r.cellW, r.cellH, fg, bg) {
						done = true
					} else if drawBoxRune(img, runes[0], px, py, r.cellW, r.cellH, fg) {
						done = true
					}
				}
				if !done {
					col := fg
					if cell.Style.Attrs&uv.AttrFaint != 0 {
						col = mixRGBA(fg, bg, 0.45)
					}
					st := styleRegular
					if cell.Style.Attrs&uv.AttrBold != 0 {
						st |= styleBold
					}
					if cell.Style.Attrs&uv.AttrItalic != 0 {
						st |= styleItalic
					}
					r.drawText(img, r.faces[st], content, px, py+r.baseline, col)
				}
			}

			if cell.Style.Attrs&uv.AttrStrikethrough != 0 {
				fillRect(img, px, py+r.cellH/2, px+r.cellW, py+r.cellH/2+1, fg)
			}
			if cell.Style.Underline != uv.UnderlineNone {
				uc := fg
				if cell.Style.UnderlineColor != nil {
					uc = toRGBA(cell.Style.UnderlineColor, fg)
				}
				y0 := py + r.underY
				if cell.Style.Underline == uv.UnderlineDouble {
					fillRect(img, px, y0-2, px+r.cellW, y0-1, uc)
					fillRect(img, px, y0, px+r.cellW, y0+1, uc)
				} else {
					fillRect(img, px, y0, px+r.cellW, y0+1, uc)
				}
			}
		}
	}

	if !r.opts.HideCursor && f.CursorVisible && !f.CursorHidden &&
		f.CursorX >= 0 && f.CursorX < f.Cols && f.CursorY >= 0 && f.CursorY < f.Rows {
		r.drawCursor(img, f, f.CursorX, f.CursorY, defFg, defBg)
	}

	for _, p := range f.Images {
		if p.Z >= 0 {
			r.drawImage(img, p)
		}
	}
	return img
}

func (r *Renderer) drawCursor(img *image.RGBA, f *Frame, cx, cy int, defFg, defBg color.RGBA) {
	px, py := cx*r.cellW, cy*r.cellH
	cur := toRGBA(f.CursorColor, defFg)
	cell := &f.Cells[cy*f.Cols+cx]
	_, cellBg := cellColors(cell, defFg, defBg)

	switch f.CursorStyle {
	case cvt.CursorUnderline:
		fillRect(img, px, py+r.cellH-2, px+r.cellW, py+r.cellH, cur)
	case cvt.CursorBar:
		fillRect(img, px, py, px+2, py+r.cellH, cur)
	default: // block
		fillRect(img, px, py, px+r.cellW, py+r.cellH, cur)
		if cell.Content != "" && cell.Content != " " {
			r.drawText(img, r.faces[styleRegular], cell.Content, px, py+r.baseline, cellBg)
		}
	}
}

func (r *Renderer) drawText(img *image.RGBA, face font.Face, text string, x, baseline int, col color.RGBA) {
	d := font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, baseline),
	}
	d.DrawString(text)
}

func (r *Renderer) drawImage(img *image.RGBA, p cvt.ImagePlacement) {
	x0 := p.Bounds.Min.X*r.cellW + p.Offset.X
	y0 := p.Bounds.Min.Y*r.cellH + p.Offset.Y
	x1 := p.Bounds.Max.X * r.cellW
	y1 := p.Bounds.Max.Y * r.cellH
	dr := image.Rect(x0, y0, x1, y1)
	if dr.Empty() || p.Source.Empty() || p.Image == nil {
		return
	}
	clip := dr.Intersect(img.Bounds())
	if clip.Empty() {
		return
	}
	src := p.Source
	if clip != dr {
		// Adjust the source rectangle for parts clipped off-screen.
		sx0 := src.Min.X + (clip.Min.X-dr.Min.X)*src.Dx()/dr.Dx()
		sx1 := src.Min.X + (clip.Max.X-dr.Min.X)*src.Dx()/dr.Dx()
		sy0 := src.Min.Y + (clip.Min.Y-dr.Min.Y)*src.Dy()/dr.Dy()
		sy1 := src.Min.Y + (clip.Max.Y-dr.Min.Y)*src.Dy()/dr.Dy()
		src = image.Rect(sx0, sy0, sx1, sy1)
		dr = clip
	}
	if src.Dx() == dr.Dx() && src.Dy() == dr.Dy() {
		draw.Draw(img, dr, p.Image, src.Min, draw.Over)
		return
	}
	xdraw.CatmullRom.Scale(img, dr, p.Image, src, xdraw.Over, nil)
}

var _ = sfnt.GlyphIndex(0)
var _ = fmt.Sprintf
