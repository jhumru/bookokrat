package harness

import (
	"image"
	"image/color"
)

// Block elements (U+2580..U+259F) are drawn as exact pixel rectangles so the
// full-block/quadrant art (help screen CP437 art, halfblock EPUB image fallback)
// renders cleanly at any cell size.
func drawBlockRune(img *image.RGBA, r rune, px, py, cw, ch int, fg, bg color.RGBA) bool {
	xm := cw / 2
	ym := ch / 2
	switch r {
	case '█':
		fillRect(img, px, py, px+cw, py+ch, fg)
	case '▀':
		fillRect(img, px, py, px+cw, py+ym, fg)
	case '▄':
		fillRect(img, px, py+ym, px+cw, py+ch, fg)
	case '▌':
		fillRect(img, px, py, px+xm, py+ch, fg)
	case '▐':
		fillRect(img, px+xm, py, px+cw, py+ch, fg)
	case '▘':
		fillRect(img, px, py, px+xm, py+ym, fg)
	case '▝':
		fillRect(img, px+xm, py, px+cw, py+ym, fg)
	case '▖':
		fillRect(img, px, py+ym, px+xm, py+ch, fg)
	case '▗':
		fillRect(img, px+xm, py+ym, px+cw, py+ch, fg)
	case '▚':
		fillRect(img, px, py, px+xm, py+ym, fg)
		fillRect(img, px+xm, py+ym, px+cw, py+ch, fg)
	case '▞':
		fillRect(img, px+xm, py, px+cw, py+ym, fg)
		fillRect(img, px, py+ym, px+xm, py+ch, fg)
	case '▙':
		fillRect(img, px, py, px+xm, py+ch, fg)
		fillRect(img, px+xm, py+ym, px+cw, py+ch, fg)
	case '▛':
		fillRect(img, px, py, px+cw, py+ym, fg)
		fillRect(img, px, py+ym, px+xm, py+ch, fg)
	case '▜':
		fillRect(img, px, py, px+cw, py+ym, fg)
		fillRect(img, px+xm, py+ym, px+cw, py+ch, fg)
	case '▟':
		fillRect(img, px+xm, py, px+cw, py+ch, fg)
		fillRect(img, px, py+ym, px+xm, py+ch, fg)
	case '▁', '▂', '▃', '▅', '▆', '▇':
		n := int(r - 0x2580) // 1..7 eighths from the bottom
		h := (n*ch + 4) / 8
		fillRect(img, px, py+ch-h, px+cw, py+ch, fg)
	case '▉', '▊', '▋', '▍', '▎', '▏':
		n := int(0x2590 - r) // 7..1 eighths from the left
		w := (n*cw + 4) / 8
		fillRect(img, px, py, px+w, py+ch, fg)
	case '▕':
		w := (cw + 4) / 8
		fillRect(img, px+cw-w, py, px+cw, py+ch, fg)
	case '░', '▒', '▓':
		density := 1
		if r == '▒' {
			density = 2
		} else if r == '▓' {
			density = 3
		}
		for yy := 0; yy < ch; yy++ {
			for xx := 0; xx < cw; xx++ {
				idx := (yy&1)*2 + (xx & 1)
				on := (density == 1 && idx == 0) ||
					(density == 2 && idx%2 == 0) ||
					(density == 3 && idx != 3)
				if on {
					img.SetRGBA(px+xx, py+yy, fg)
				}
			}
		}
	default:
		return false
	}
	return true
}

type boxStyle uint8

const (
	bsLight boxStyle = iota
	bsHeavy
	bsDouble
)

const (
	armUp uint8 = 1 << iota
	armDown
	armLeft
	armRight
)

type boxSpec struct {
	arms  uint8
	style boxStyle
}

func boxSpecFor(r rune) (boxSpec, bool) {
	specs := map[rune]boxSpec{
		// Light
		'─': {armLeft | armRight, bsLight},
		'│': {armUp | armDown, bsLight},
		'┌': {armDown | armRight, bsLight},
		'┐': {armDown | armLeft, bsLight},
		'└': {armUp | armRight, bsLight},
		'┘': {armUp | armLeft, bsLight},
		'├': {armUp | armDown | armRight, bsLight},
		'┤': {armUp | armDown | armLeft, bsLight},
		'┬': {armDown | armLeft | armRight, bsLight},
		'┴': {armUp | armLeft | armRight, bsLight},
		'┼': {armUp | armDown | armLeft | armRight, bsLight},
		'╴': {armLeft, bsLight},
		'╵': {armUp, bsLight},
		'╶': {armRight, bsLight},
		'╷': {armDown, bsLight},
		// Rounded (drawn as light corners)
		'╭': {armDown | armRight, bsLight},
		'╮': {armDown | armLeft, bsLight},
		'╯': {armUp | armLeft, bsLight},
		'╰': {armUp | armRight, bsLight},
		// Heavy
		'━': {armLeft | armRight, bsHeavy},
		'┃': {armUp | armDown, bsHeavy},
		'┏': {armDown | armRight, bsHeavy},
		'┓': {armDown | armLeft, bsHeavy},
		'┗': {armUp | armRight, bsHeavy},
		'┛': {armUp | armLeft, bsHeavy},
		'┣': {armUp | armDown | armRight, bsHeavy},
		'┫': {armUp | armDown | armLeft, bsHeavy},
		'┳': {armDown | armLeft | armRight, bsHeavy},
		'┻': {armUp | armLeft | armRight, bsHeavy},
		'╋': {armUp | armDown | armLeft | armRight, bsHeavy},
		// Double
		'═': {armLeft | armRight, bsDouble},
		'║': {armUp | armDown, bsDouble},
		'╔': {armDown | armRight, bsDouble},
		'╗': {armDown | armLeft, bsDouble},
		'╚': {armUp | armRight, bsDouble},
		'╝': {armUp | armLeft, bsDouble},
		'╠': {armUp | armDown | armRight, bsDouble},
		'╣': {armUp | armDown | armLeft, bsDouble},
		'╦': {armDown | armLeft | armRight, bsDouble},
		'╩': {armUp | armLeft | armRight, bsDouble},
		'╬': {armUp | armDown | armLeft | armRight, bsDouble},
	}
	s, ok := specs[r]
	return s, ok
}

// Box-drawing characters are drawn as pixel lines from the cell centre to the
// cell edges, which keeps borders continuous across adjacent cells.
func drawBoxRune(img *image.RGBA, r rune, px, py, cw, ch int, fg color.RGBA) bool {
	spec, ok := boxSpecFor(r)
	if !ok {
		return false
	}
	cx := px + cw/2
	cy := py + ch/2
	if spec.style == bsDouble {
		x1, x2 := cx-1, cx+1
		y1, y2 := cy-1, cy+1
		if spec.arms&armLeft != 0 {
			fillRect(img, px, y1, cx+1, y1+1, fg)
			fillRect(img, px, y2, cx+1, y2+1, fg)
		}
		if spec.arms&armRight != 0 {
			fillRect(img, cx-1, y1, px+cw, y1+1, fg)
			fillRect(img, cx-1, y2, px+cw, y2+1, fg)
		}
		if spec.arms&armUp != 0 {
			fillRect(img, x1, py, x1+1, cy+1, fg)
			fillRect(img, x2, py, x2+1, cy+1, fg)
		}
		if spec.arms&armDown != 0 {
			fillRect(img, x1, cy-1, x1+1, py+ch, fg)
			fillRect(img, x2, cy-1, x2+1, py+ch, fg)
		}
		return true
	}

	t := 1
	if spec.style == bsHeavy {
		t = 2
	}
	if spec.arms&armLeft != 0 {
		fillRect(img, px, cy, cx+t, cy+t, fg)
	}
	if spec.arms&armRight != 0 {
		fillRect(img, cx, cy, px+cw, cy+t, fg)
	}
	if spec.arms&armUp != 0 {
		fillRect(img, cx, py, cx+t, cy+t, fg)
	}
	if spec.arms&armDown != 0 {
		fillRect(img, cx, cy, cx+t, py+ch, fg)
	}
	return true
}
