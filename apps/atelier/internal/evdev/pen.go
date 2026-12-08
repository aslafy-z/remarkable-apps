package evdev

// Digitizer geometry of the reMarkable 2. The Wacom axes are rotated
// against the portrait screen: raw X grows from the bottom of the screen to
// the top, raw Y from left to right. Checked on the device by injecting raw
// positions and reading back where the app drew them.
const (
	ScreenW = 1404
	ScreenH = 1872
)

// PenMap converts between raw digitizer units and screen pixels.
type PenMap struct {
	MaxX, MaxY int32 // raw maxima of ABS_X and ABS_Y
}

// DefaultPenMap holds the ranges the tablet reported (EVIOCGABS).
var DefaultPenMap = PenMap{MaxX: 20966, MaxY: 15725}

// ToScreen maps raw (x, y) to screen pixels.
func (m PenMap) ToScreen(rx, ry int32) (float64, float64) {
	sx := float64(ry) * ScreenW / float64(m.MaxY)
	sy := float64(m.MaxX-rx) * ScreenH / float64(m.MaxX)
	return sx, sy
}

// ToRaw maps screen pixels to raw digitizer units.
func (m PenMap) ToRaw(sx, sy float64) (int32, int32) {
	ry := int32(sx * float64(m.MaxY) / ScreenW)
	rx := m.MaxX - int32(sy*float64(m.MaxX)/ScreenH)
	return rx, ry
}
