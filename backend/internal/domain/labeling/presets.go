package labeling

// Preset es un formato comercial de etiqueta. Las dimensiones están en mm.
// Los presets de hoja (Avery) incluyen la maquetación; los de rollo
// (Brother, Dymo, Brady, Zebra) imprimen una etiqueta por página.
type Preset struct {
	ID     string
	Brand  string
	Name   string
	Width  float64
	Height float64
	// Sheet es nil en etiquetas de rollo.
	Sheet *SheetLayout
}

// Presets es el catálogo de GET /api/v1/label-templates/presets.
var Presets = []Preset{
	// Avery: hojas Letter (EE. UU.) y A4 (Europa).
	{ID: "avery-5160", Brand: "Avery", Name: "5160 Address (30 per sheet)", Width: 66.675, Height: 25.4,
		Sheet: &SheetLayout{PageSize: PageLetter, Columns: 3, Rows: 10, MarginTop: 12.7, MarginLeft: 4.7625, GutterX: 3.175}},
	{ID: "avery-5163", Brand: "Avery", Name: "5163 Shipping (10 per sheet)", Width: 101.6, Height: 50.8,
		Sheet: &SheetLayout{PageSize: PageLetter, Columns: 2, Rows: 5, MarginTop: 12.7, MarginLeft: 3.96875, GutterX: 4.7625}},
	{ID: "avery-5167", Brand: "Avery", Name: "5167 Return Address (80 per sheet)", Width: 44.45, Height: 12.7,
		Sheet: &SheetLayout{PageSize: PageLetter, Columns: 4, Rows: 20, MarginTop: 12.7, MarginLeft: 7.5, GutterX: 7.9}},
	{ID: "avery-l7160", Brand: "Avery", Name: "L7160 (21 per sheet)", Width: 63.5, Height: 38.1,
		Sheet: &SheetLayout{PageSize: PageA4, Columns: 3, Rows: 7, MarginTop: 15.15, MarginLeft: 7.2, GutterX: 2.5}},
	{ID: "avery-l7163", Brand: "Avery", Name: "L7163 (14 per sheet)", Width: 99.1, Height: 38.1,
		Sheet: &SheetLayout{PageSize: PageA4, Columns: 2, Rows: 7, MarginTop: 15.15, MarginLeft: 4.65, GutterX: 2.5}},
	{ID: "avery-l7651", Brand: "Avery", Name: "L7651 Mini (65 per sheet)", Width: 38.1, Height: 21.2,
		Sheet: &SheetLayout{PageSize: PageA4, Columns: 5, Rows: 13, MarginTop: 10.7, MarginLeft: 4.75, GutterX: 2.5}},

	// Rollos de impresoras térmicas.
	{ID: "brother-dk11201", Brand: "Brother", Name: "DK-11201 Standard Address", Width: 90, Height: 29},
	{ID: "brother-dk11204", Brand: "Brother", Name: "DK-11204 Multi Purpose", Width: 54, Height: 17},
	{ID: "brother-dk11209", Brand: "Brother", Name: "DK-11209 Small Address", Width: 62, Height: 29},
	{ID: "dymo-30252", Brand: "Dymo", Name: "30252 Address", Width: 89, Height: 28},
	{ID: "dymo-30334", Brand: "Dymo", Name: "30334 Multi Purpose", Width: 57, Height: 32},
	{ID: "dymo-11354", Brand: "Dymo", Name: "11354 Multi Purpose", Width: 57, Height: 32},
	{ID: "brady-m21-750", Brand: "Brady", Name: "M21-750-499 Vinyl", Width: 19.05, Height: 19.05},
	{ID: "brady-bm21-125", Brand: "Brady", Name: "BM21-125-461 Self-Laminating", Width: 38.1, Height: 25.4},
	{ID: "zebra-2x1", Brand: "Zebra", Name: "2\" x 1\" Direct Thermal", Width: 50.8, Height: 25.4},
	{ID: "zebra-4x6", Brand: "Zebra", Name: "4\" x 6\" Shipping", Width: 101.6, Height: 152.4},
}

// FindPreset busca un preset por ID.
func FindPreset(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
