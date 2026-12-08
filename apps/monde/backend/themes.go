package main

// Theme is a ready-made seed for a new world. The seeds are original
// settings written for this app.
type Theme struct {
	ID   string `json:"id"`
	Name string `json:"nom"`
	Seed string `json:"graine"`
}

var themes = []Theme{
	{"estuaire", "L'estuaire des cloches", "Un estuaire brumeux où des cloches de bronze flottent sur l'eau et sonnent seules à marée haute. Pêcheurs taiseux, pontons, roseaux, phares éteints."},
	{"foret", "La forêt d'encre", "Une forêt aux arbres très hauts dont l'écorce porte des mots effacés. Des cabanes perchées, des escaliers de racines, un silence de bibliothèque."},
	{"desert", "Le désert des horloges", "Un désert de sable fin où sont enterrées des horloges géantes. Caravanes lentes, tentes rayées, dunes qui avancent d'une minute par jour."},
	{"ville", "La ville sur pilotis", "Une petite ville bâtie sur des pilotis au-dessus d'un marais calme. Passerelles, lanternes, ateliers de cartographes, barques plates."},
	{"montagne", "Le col des neuf vents", "Un col de haute montagne où neuf vents différents ont chacun leur refuge. Cairns, ponts de cordes, moulins à prières de bois, chèvres curieuses."},
	{"jardin", "Le jardin sous verre", "Une serre immense et abandonnée, grande comme une région. Allées de fer forgé, plantes géantes, bassins, un jardinier qu'on ne voit jamais."},
}

func themeByID(id string) (Theme, bool) {
	for _, t := range themes {
		if t.ID == id {
			return t, true
		}
	}
	return Theme{}, false
}
