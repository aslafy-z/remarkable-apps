package brush

// Record is one stroke as input, independent of rendering: replaying its
// points through NewGroup with the same settings paints it again. Points
// are in document pixels, before symmetry.
type Record struct {
	Brush    string   `json:"brush"`
	Size     float64  `json:"size"`
	Opacity  float64  `json:"opacity"`
	Value    uint8    `json:"value"` // paint lightness, 0 black
	Layer    int      `json:"layer"` // layer id
	Symmetry string   `json:"symmetry"`
	Finger   bool     `json:"finger,omitempty"`
	Points   []Sample `json:"points"`
}

// KindByName returns the brush with that name.
func KindByName(name string) (Kind, bool) {
	for _, s := range All {
		if s.Name == name {
			return s.Kind, true
		}
	}
	return 0, false
}
