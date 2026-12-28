package harness

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// ComparePNG compares an actual screenshot against a golden using normalised
// RMSE over the four channels (the same metric family as the macOS harness's
// ImageMagick RMSE comparison). When diffPath is non-empty and the images
// differ, a visual diff image is written (differing pixels in red, matching
// pixels dimmed).
func ComparePNG(goldenPath, actualPath, diffPath string, threshold float64) (status string, diffNorm float64, pixelDiff int, msg string) {
	if _, err := os.Stat(goldenPath); err != nil {
		return "missing", 0, 0, "golden snapshot not found"
	}
	g, err := loadPNG(goldenPath)
	if err != nil {
		return "fail", 0, 0, fmt.Sprintf("decode golden: %v", err)
	}
	a, err := loadPNG(actualPath)
	if err != nil {
		return "fail", 0, 0, fmt.Sprintf("decode actual: %v", err)
	}
	gb, ab := g.Bounds(), a.Bounds()
	w, h := gb.Dx(), gb.Dy()
	if w != ab.Dx() || h != ab.Dy() {
		return "fail", 0, 0, fmt.Sprintf("dimension mismatch: golden %dx%d vs actual %dx%d", w, h, ab.Dx(), ab.Dy())
	}

	var diffImg *image.RGBA
	if diffPath != "" {
		diffImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	const norm = 65535.0
	var sumSq float64
	total := w * h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			gr, gg, gb2, ga := g.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			ar, ag, ab2, aa := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
			dr := float64(int64(gr)-int64(ar)) / norm
			dg := float64(int64(gg)-int64(ag)) / norm
			db := float64(int64(gb2)-int64(ab2)) / norm
			da := float64(int64(ga)-int64(aa)) / norm
			sumSq += dr*dr + dg*dg + db*db + da*da
			changed := gr != ar || gg != ag || gb2 != ab2 || ga != aa
			if changed {
				pixelDiff++
			}
			if diffImg != nil {
				if changed {
					diffImg.SetRGBA(x, y, color.RGBA{255, 60, 60, 255})
				} else {
					// Dimmed copy of the actual pixel for context.
					diffImg.SetRGBA(x, y, color.RGBA{uint8(ar >> 10), uint8(ag >> 10), uint8(ab2 >> 10), 255})
				}
			}
		}
	}
	diffNorm = math.Sqrt(sumSq / float64(total*4))
	if diffImg != nil && pixelDiff > 0 {
		if f, err := os.Create(diffPath); err == nil {
			_ = png.Encode(f, diffImg)
			_ = f.Close()
		}
	}
	msg = fmt.Sprintf("RMSE %.4f%% (changed pixels %d/%d)", diffNorm*100, pixelDiff, total)
	if diffNorm <= threshold {
		status = "pass"
	} else {
		status = "fail"
	}
	return status, diffNorm, pixelDiff, msg
}
