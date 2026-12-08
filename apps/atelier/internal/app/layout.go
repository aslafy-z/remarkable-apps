package app

import "atelier/internal/paint"

// Screen geometry.
const (
	ScreenW  = 1404
	ScreenH  = 1872
	CanvasW  = 1204 // canvas area, left of the rail
	railX    = CanvasW
	btnX     = 1220
	btnW     = 168
	btnH     = 84
	btnGap   = 8
	margin   = 16
	closeGap = 24 // extra space above Fermer against mis-taps

	panelW = 430
	panelX = CanvasW - 12 - panelW

	bottomEdge = 60 // finger swipe-up zone that closes the app
)

// ButtonID names a rail button.
type ButtonID int

// Rail buttons, from the bottom up.
const (
	BtnFermer ButtonID = iota
	BtnAnnuler
	BtnRetablir
	BtnOutil
	BtnGris
	BtnTaille
	BtnDoigt
	BtnEcran
	BtnCalque
	BtnVue
	BtnSymetrie
	BtnExporter
	BtnDessins
	btnCount
)

var captions = [btnCount]string{"Fermer", "Annuler", "Rétablir", "Outil", "Gris", "Taille", "Doigt", "Écran", "Calque", "Vue", "Symétrie", "Exporter", "Dessins"}

// ButtonRect returns the screen rectangle of a rail button.
func ButtonRect(id ButtonID) paint.Rect {
	y1 := ScreenH - margin
	for i := ButtonID(0); i < id; i++ {
		y1 -= btnH + btnGap
		if i == BtnFermer {
			y1 -= closeGap
		}
	}
	return paint.Rect{X0: btnX, Y0: y1 - btnH, X1: btnX + btnW, Y1: y1}
}

// infoRect is the status block at the top of the rail.
func infoRect() paint.Rect {
	return paint.Rect{X0: railX + 2, Y0: 0, X1: ScreenW, Y1: ButtonRect(btnCount-1).Y0 - 8}
}

func railRect() paint.Rect { return paint.Rect{X0: railX, Y0: 0, X1: ScreenW, Y1: ScreenH} }

func canvasRect() paint.Rect { return paint.Rect{X0: 0, Y0: 0, X1: CanvasW, Y1: ScreenH} }

func inRect(r paint.Rect, x, y float64) bool {
	return x >= float64(r.X0) && y >= float64(r.Y0) && x < float64(r.X1) && y < float64(r.Y1)
}
