// Package ui draws the app's own interface into the RGB565 screen: text,
// rounded buttons, swatches.
package ui

import (
	"image"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"atelier/internal/paint"
)

// The tablet's own fonts; the Go fonts stand in on other machines.
const (
	notoRegular = "/usr/share/fonts/ttf/noto/NotoSans-Regular.ttf"
	notoBold    = "/usr/share/fonts/ttf/noto/NotoSans-Bold.ttf"
)

type faceKey struct {
	bold bool
	size int
}

type maskKey struct {
	s    string
	face faceKey
}

// Text renders strings with Noto Sans or the Go fonts.
type Text struct {
	regular, bold *opentype.Font
	faces         map[faceKey]font.Face
	masks         map[maskKey]*image.Alpha // rendered strings, reused
}

func load(path string, fallback []byte) *opentype.Font {
	if b, err := os.ReadFile(path); err == nil {
		if f, err := opentype.Parse(b); err == nil {
			return f
		}
	}
	f, _ := opentype.Parse(fallback)
	return f
}

// NewText loads the fonts.
func NewText() *Text {
	return &Text{regular: load(notoRegular, goregular.TTF), bold: load(notoBold, gobold.TTF),
		faces: map[faceKey]font.Face{}, masks: map[maskKey]*image.Alpha{}}
}

func (t *Text) face(size int, bold bool) font.Face {
	k := faceKey{bold, size}
	if f, ok := t.faces[k]; ok {
		return f
	}
	src := t.regular
	if bold {
		src = t.bold
	}
	f, _ := opentype.NewFace(src, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	t.faces[k] = f
	return f
}

// Width returns the advance of s in pixels.
func (t *Text) Width(s string, size int, bold bool) int {
	return font.MeasureString(t.face(size, bold), s).Ceil()
}

// Fit shortens s with an ellipsis until it fits in w pixels.
func (t *Text) Fit(s string, size int, bold bool, w int) string {
	if t.Width(s, size, bold) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if c := string(r) + "…"; t.Width(c, size, bold) <= w {
			return c
		}
	}
	return ""
}

// Draw writes s with its baseline at (x, y), grey fg over whatever the
// screen holds, rounded to the 16 panel greys.
func (t *Text) Draw(s *paint.Screen, str string, x, y, size int, bold bool, fg uint8) {
	f := t.face(size, bold)
	m := f.Metrics()
	k := maskKey{str, faceKey{bold, size}}
	mask := t.masks[k]
	if mask == nil {
		w := font.MeasureString(f, str).Ceil() + 2
		h := (m.Ascent + m.Descent).Ceil() + 2
		if w <= 2 {
			return
		}
		mask = image.NewAlpha(image.Rect(0, 0, w, h))
		d := font.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.P(1, m.Ascent.Ceil()+1)}
		d.DrawString(str)
		if len(t.masks) > 2000 {
			t.masks = map[maskKey]*image.Alpha{}
		}
		t.masks[k] = mask
	}
	w, h := mask.Rect.Dx(), mask.Rect.Dy()
	top := y - m.Ascent.Ceil() - 1
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			a := uint32(mask.Pix[j*mask.Stride+i])
			if a == 0 {
				continue
			}
			px, py := x-1+i, top+j
			if px < 0 || py < 0 || px >= s.W || py >= s.H {
				continue
			}
			bg := uint32(s.Get(px, py))
			v := (bg*(255-a) + uint32(fg)*a) / 255
			s.Set(px, py, uint8((v+8)/17*17))
		}
	}
}

// Center draws s centred horizontally in [x0, x1).
func (t *Text) Center(s *paint.Screen, str string, x0, x1, y, size int, bold bool, fg uint8) {
	t.Draw(s, str, x0+(x1-x0-t.Width(str, size, bold))/2, y, size, bold, fg)
}

// Wrap splits str into lines of at most w pixels.
func (t *Text) Wrap(str string, size int, bold bool, w int) []string {
	var lines []string
	line := ""
	word := ""
	flush := func() {
		if line == "" {
			line = word
		} else if t.Width(line+" "+word, size, bold) <= w {
			line += " " + word
		} else {
			lines = append(lines, line)
			line = word
		}
		word = ""
	}
	for _, r := range str + " " {
		if r == ' ' {
			if word != "" {
				flush()
			}
			continue
		}
		word += string(r)
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
