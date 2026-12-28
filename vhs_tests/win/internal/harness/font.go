package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
)

// fontStyle indexes the four font faces.
type fontStyle int

const (
	styleRegular    fontStyle = 0
	styleBold       fontStyle = 1
	styleItalic     fontStyle = 2
	styleBoldItalic fontStyle = styleBold | styleItalic
	styleCount                = 4
)

// FontPaths holds the TTF/TTC files for the four faces. Missing bold/italic
// faces fall back to the regular face.
type FontPaths struct {
	Regular, Bold, Italic, BoldItalic string
}

// DefaultFontPaths returns the platform's default monospace faces: Consolas on
// Windows (present on desktop Windows and windows-latest runners).
func DefaultFontPaths() FontPaths {
	if runtime.GOOS == "windows" {
		dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
		if dir == "Fonts" || dir == "" {
			dir = `C:\Windows\Fonts`
		}
		return FontPaths{
			Regular:    filepath.Join(dir, "consola.ttf"),
			Bold:       filepath.Join(dir, "consolab.ttf"),
			Italic:     filepath.Join(dir, "consolai.ttf"),
			BoldItalic: filepath.Join(dir, "consolaz.ttf"),
		}
	}
	// Development on Unix: use $VHS_FONT if given, else try a few common
	// monospace fonts; otherwise the embedded Go Mono face is used.
	if p := os.Getenv("VHS_FONT"); p != "" {
		return FontPaths{Regular: p}
	}
	for _, p := range []string{
		"/System/Library/Fonts/Menlo.ttc",
		"/System/Library/Fonts/Supplemental/Menlo.ttc",
		"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
		"/usr/share/fonts/dejavu/DejaVuSansMono.ttf",
	} {
		if _, err := os.Stat(p); err == nil {
			return FontPaths{Regular: p}
		}
	}
	return FontPaths{}
}

func parseFontFile(path string) (*opentype.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if filepath.Ext(path) == ".ttc" || filepath.Ext(path) == ".TTC" {
		coll, err := opentype.ParseCollection(data)
		if err != nil {
			return nil, err
		}
		return coll.Font(0)
	}
	return opentype.Parse(data)
}

func parseEmbeddedFont() (*opentype.Font, error) {
	return opentype.Parse(gomono.TTF)
}

// newFontFace loads one face at the given size (in pixels, DPI 72).
func newFontFace(path string, size float64) (font.Face, font.Metrics, error) {
	var f *opentype.Font
	var err error
	if path == "" {
		f, err = parseEmbeddedFont()
	} else {
		f, err = parseFontFile(path)
	}
	if err != nil {
		return nil, font.Metrics{}, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, font.Metrics{}, err
	}
	return face, face.Metrics(), nil
}

// loadFontSet builds the four faces; requires opts.Regular to exist if set.
func loadFontSet(paths FontPaths, size float64) ([styleCount]font.Face, error) {
	var faces [styleCount]font.Face
	reg, _, err := newFontFace(paths.Regular, size)
	if err != nil {
		return faces, fmt.Errorf("load regular font %q: %w", paths.Regular, err)
	}
	faces[styleRegular] = reg
	for _, item := range []struct {
		st   fontStyle
		path string
	}{
		{styleBold, paths.Bold},
		{styleItalic, paths.Italic},
		{styleBoldItalic, paths.BoldItalic},
	} {
		face := reg
		if item.path != "" {
			if f, _, err := newFontFace(item.path, size); err == nil {
				face = f
			}
		}
		faces[item.st] = face
	}
	return faces, nil
}
