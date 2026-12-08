// Package reporting implementa los formatos de intercambio de BravoHome: el
// CSV de inventario BH.* (formula-safe), la lista de materiales valorada y
// los backups ZIP de una colección (anti Zip Slip y Zip Bomb).
package reporting

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Columnas del CSV de inventario.
const (
	colImportRef       = "BH.import_ref"
	colParentImportRef = "BH.parent_import_ref"
	colURL             = "BH.url"
	colLocation        = "BH.location"
	colTags            = "BH.tags"
	colAssetID         = "BH.asset_id"
	colName            = "BH.name"
	colDescription     = "BH.description"
	colNotes           = "BH.notes"
	colQuantity        = "BH.quantity"
	colInsured         = "BH.insured"
	colArchived        = "BH.archived"
	colManufacturer    = "BH.manufacturer"
	colModelNumber     = "BH.model_number"
	colSerialNumber    = "BH.serial_number"
	colLifetime        = "BH.lifetime_warranty"
	colWarrantyExpires = "BH.warranty_expires"
	colWarrantyDetails = "BH.warranty_details"
	colPurchaseDate    = "BH.purchase_date"
	colPurchaseFrom    = "BH.purchase_from"
	colPurchasePrice   = "BH.purchase_price"
	colSoldDate        = "BH.sold_date"
	colSoldTo          = "BH.sold_to"
	colSoldPrice       = "BH.sold_price"
	colSoldNotes       = "BH.sold_notes"
	// FieldPrefix precede al nombre de un campo personalizado.
	FieldPrefix = "BH.field."
)

// fixedColumns es el orden de las columnas fijas al exportar.
var fixedColumns = []string{
	colImportRef, colParentImportRef, colURL, colLocation, colTags, colAssetID, colName, colDescription,
	colNotes, colQuantity, colInsured, colArchived, colManufacturer, colModelNumber, colSerialNumber,
	colLifetime, colWarrantyExpires, colWarrantyDetails, colPurchaseDate, colPurchaseFrom, colPurchasePrice,
	colSoldDate, colSoldTo, colSoldPrice, colSoldNotes,
}

// Separadores de las rutas jerárquicas. Un separador literal dentro de un
// nombre se escapa con barra invertida ("A\/B").
const (
	pathSep = '/'
	listSep = ';'
	escape  = '\\'
)

// utf8BOM ayuda a Excel a reconocer la codificación.
var utf8BOM = string([]byte{0xEF, 0xBB, 0xBF})

// maxCellBytes acota cada celda leída.
const maxCellBytes = 64 << 10

// CSVCodec implementa out.InventoryCSV.
type CSVCodec struct{}

var _ out.InventoryCSV = CSVCodec{}

// --- Neutralización de fórmulas ------------------------------------------------

// Neutralize evita la inyección de fórmulas (CSV injection, OWASP): una celda
// que empieza por =, +, -, @, tabulador o retorno de carro se prefija con un
// apóstrofo para que la hoja de cálculo la trate como texto.
func Neutralize(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// unneutralize deshace Neutralize al importar un CSV exportado.
func unneutralize(s string) string {
	if len(s) >= 2 && s[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(s[1])) {
		return s[1:]
	}
	return s
}

// --- Rutas jerárquicas ------------------------------------------------------------

func escapeSegment(s string, seps ...rune) string {
	var b strings.Builder
	for _, r := range s {
		if r == escape || slices.Contains(seps, r) {
			b.WriteRune(escape)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// JoinPath codifica segmentos como "Garage/Estante A" (escapando "/").
func JoinPath(segs []string, extraSeps ...rune) string {
	seps := append([]rune{pathSep}, extraSeps...)
	parts := make([]string, len(segs))
	for i, s := range segs {
		parts[i] = escapeSegment(s, seps...)
	}
	return strings.Join(parts, string(pathSep))
}

// SplitPath decodifica una ruta jerárquica.
func SplitPath(s string) []string {
	// Se separa primero por "/" conservando los escapes de ";" y "\".
	var segs []string
	for _, seg := range splitKeepEscapes(s, pathSep) {
		if t := strings.TrimSpace(unescape(seg)); t != "" {
			segs = append(segs, t)
		}
	}
	return segs
}

// SplitTags decodifica "Hogar/Cocina;Importante" en rutas de etiquetas.
func SplitTags(s string) [][]string {
	var out [][]string
	for _, item := range splitKeepEscapes(s, listSep) {
		if p := SplitPath(item); len(p) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// splitKeepEscapes divide por sep sin consumir los escapes de otros
// separadores (para decodificar por niveles).
func splitKeepEscapes(s string, sep rune) []string {
	var out []string
	var cur strings.Builder
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			if r == sep {
				if sep == pathSep {
					cur.WriteRune(escape) // el nivel de ruta lo deshace unescape
				}
				cur.WriteRune(r)
			} else {
				cur.WriteRune(escape)
				cur.WriteRune(r)
			}
			escaped = false
		case r == escape:
			escaped = true
		case r == sep:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if escaped {
		cur.WriteRune(escape)
	}
	return append(out, cur.String())
}

// unescape elimina las barras de escape ("\/" -> "/", "\\" -> "\").
func unescape(s string) string {
	var b strings.Builder
	escaped := false
	for _, r := range s {
		if !escaped && r == escape {
			escaped = true
			continue
		}
		b.WriteRune(r)
		escaped = false
	}
	if escaped {
		b.WriteRune(escape)
	}
	return b.String()
}

// --- Lectura ----------------------------------------------------------------------

// rowError construye un error de validación con línea y columna.
func rowError(line int, col, reason string) error {
	return domain.NewValidation(fmt.Sprintf("line %d: %s", line, col), reason)
}

// Read lee un CSV BH.*. Las columnas desconocidas se ignoran; BH.name es
// obligatoria. Admite BOM UTF-8 y celdas neutralizadas al exportar.
func (CSVCodec) Read(r io.Reader) ([]dto.InventoryRow, error) {
	br := bufio.NewReader(r)
	if b, err := br.Peek(3); err == nil && string(b) == utf8BOM {
		_, _ = br.Discard(3)
	}
	cr := csv.NewReader(br)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = false
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, domain.NewValidation("csv", "is empty")
	}
	if err != nil {
		return nil, domain.NewValidation("csv", "is not a valid CSV file")
	}
	cols := map[string]int{}
	var fieldCols []string
	for i, h := range header {
		h = strings.TrimSpace(h)
		if _, dup := cols[h]; dup && h != "" {
			return nil, domain.NewValidation("csv", fmt.Sprintf("duplicated column %q", h))
		}
		cols[h] = i
		if name, ok := strings.CutPrefix(h, FieldPrefix); ok && strings.TrimSpace(name) != "" {
			fieldCols = append(fieldCols, h)
		}
	}
	if _, ok := cols[colName]; !ok {
		return nil, domain.NewValidation("csv", "the BH.name column is required")
	}
	if len(fieldCols) > dto.MaxCSVFields {
		return nil, domain.NewValidation("csv", "too many custom field columns")
	}
	var rows []dto.InventoryRow
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			line := 0
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				line = pe.Line
			}
			return nil, domain.NewValidation(fmt.Sprintf("line %d", line), "is not valid CSV")
		}
		line, _ := cr.FieldPos(0)
		if len(rows) >= dto.MaxCSVRows {
			return nil, domain.NewValidation("csv", fmt.Sprintf("more than %d rows", dto.MaxCSVRows))
		}
		row, err := parseRow(rec, cols, fieldCols, line)
		if err != nil {
			return nil, err
		}
		if row != nil {
			rows = append(rows, *row)
		}
	}
}

// cell devuelve el valor de una columna ya des-neutralizado.
type cellReader struct {
	rec  []string
	cols map[string]int
	line int
	err  error
}

func (c *cellReader) get(col string) string {
	i, ok := c.cols[col]
	if !ok || i >= len(c.rec) {
		return ""
	}
	v := c.rec[i]
	if len(v) > maxCellBytes || !utf8.ValidString(v) {
		c.fail(col, "is too long or not valid UTF-8")
		return ""
	}
	return strings.TrimSpace(unneutralize(v))
}

func (c *cellReader) fail(col, reason string) {
	if c.err == nil {
		c.err = rowError(c.line, col, reason)
	}
}

func (c *cellReader) float(col string) float64 {
	s := c.get(col)
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || f != f {
		c.fail(col, "must be a non-negative number")
		return 0
	}
	return f
}

func (c *cellReader) bool(col string) bool {
	switch strings.ToLower(c.get(col)) {
	case "", "false", "no", "0", "n":
		return false
	case "true", "yes", "1", "y", "x", "si", "sí":
		return true
	}
	c.fail(col, "must be true or false")
	return false
}

func (c *cellReader) date(col string) vo.DateOnly {
	s := c.get(col)
	if s == "" {
		return vo.DateOnly{}
	}
	d, err := vo.ParseDateOnly(s)
	if err != nil {
		c.fail(col, "must be a date YYYY-MM-DD")
	}
	return d
}

func parseRow(rec []string, cols map[string]int, fieldCols []string, line int) (*dto.InventoryRow, error) {
	if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
		return nil, nil // línea en blanco
	}
	c := &cellReader{rec: rec, cols: cols, line: line}
	row := dto.InventoryRow{
		Line:            line,
		ImportRef:       c.get(colImportRef),
		ParentImportRef: c.get(colParentImportRef),
		URL:             c.get(colURL),
		Location:        SplitPath(c.get(colLocation)),
		Tags:            SplitTags(c.get(colTags)),
		Name:            c.get(colName),
		Description:     c.get(colDescription),
		Notes:           c.get(colNotes),
		Quantity:        c.float(colQuantity),
		Insured:         c.bool(colInsured),
		Archived:        c.bool(colArchived),
		Manufacturer:    c.get(colManufacturer),
		ModelNumber:     c.get(colModelNumber),
		SerialNumber:    c.get(colSerialNumber),

		LifetimeWarranty: c.bool(colLifetime),
		WarrantyExpires:  c.date(colWarrantyExpires),
		WarrantyDetails:  c.get(colWarrantyDetails),
		PurchaseDate:     c.date(colPurchaseDate),
		PurchaseFrom:     c.get(colPurchaseFrom),
		PurchasePrice:    c.float(colPurchasePrice),
		SoldDate:         c.date(colSoldDate),
		SoldTo:           c.get(colSoldTo),
		SoldPrice:        c.float(colSoldPrice),
		SoldNotes:        c.get(colSoldNotes),
	}
	if s := c.get(colAssetID); s != "" {
		a, err := vo.ParseAssetID(strings.TrimPrefix(s, "#"))
		if err != nil {
			c.fail(colAssetID, "must be an asset id like 000-001")
		}
		row.AssetID = a
	}
	for _, col := range fieldCols {
		if v := c.get(col); v != "" {
			row.Fields = append(row.Fields, dto.CSVField{Name: strings.TrimSpace(strings.TrimPrefix(col, FieldPrefix)), Value: v})
		}
	}
	if len(row.Location) > dto.MaxCSVPathDepth {
		c.fail(colLocation, "is nested too deeply")
	}
	if c.err != nil {
		return nil, c.err
	}
	if row.Name == "" {
		return nil, rowError(line, colName, "is required")
	}
	return &row, nil
}

// --- Escritura --------------------------------------------------------------------

func formatFloat(f float64) string {
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func formatDate(d vo.DateOnly) string {
	if d.IsZero() {
		return ""
	}
	return d.String()
}

func formatAsset(a vo.AssetID) string {
	if a.IsZero() {
		return ""
	}
	return a.String()
}

// writeAll escribe filas neutralizando cada celda.
func writeAll(w io.Writer, header []string, rows [][]string) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, r := range rows {
		for i := range r {
			r[i] = Neutralize(r[i])
		}
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// Write escribe el CSV de inventario. Las columnas de campos personalizados
// son la unión de los campos de todas las filas, en orden alfabético.
func (CSVCodec) Write(w io.Writer, rows []dto.InventoryRow) error {
	fieldSet := map[string]struct{}{}
	for _, r := range rows {
		for _, f := range r.Fields {
			fieldSet[f.Name] = struct{}{}
		}
	}
	fields := make([]string, 0, len(fieldSet))
	for f := range fieldSet {
		fields = append(fields, f)
	}
	slices.Sort(fields)
	header := slices.Clone(fixedColumns)
	for _, f := range fields {
		header = append(header, FieldPrefix+f)
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		tags := make([]string, len(r.Tags))
		for j, t := range r.Tags {
			tags[j] = JoinPath(t, listSep)
		}
		rec := []string{
			r.ImportRef, r.ParentImportRef, r.URL, JoinPath(r.Location, listSep), strings.Join(tags, string(listSep)),
			formatAsset(r.AssetID), r.Name, r.Description, r.Notes, formatFloat(r.Quantity),
			strconv.FormatBool(r.Insured), strconv.FormatBool(r.Archived), r.Manufacturer, r.ModelNumber,
			r.SerialNumber, strconv.FormatBool(r.LifetimeWarranty), formatDate(r.WarrantyExpires), r.WarrantyDetails,
			formatDate(r.PurchaseDate), r.PurchaseFrom, formatFloat(r.PurchasePrice), formatDate(r.SoldDate),
			r.SoldTo, formatFloat(r.SoldPrice), r.SoldNotes,
		}
		values := make(map[string]string, len(r.Fields))
		for _, f := range r.Fields {
			values[f.Name] = f.Value
		}
		for _, f := range fields {
			rec = append(rec, values[f])
		}
		out[i] = rec
	}
	return writeAll(w, header, out)
}

// WriteBillOfMaterials escribe la lista de materiales valorada con una fila
// final de total.
func (CSVCodec) WriteBillOfMaterials(w io.Writer, rows []dto.BOMRow) error {
	header := []string{"Asset ID", "Name", "Manufacturer", "Model Number", "Location", "Quantity", "Unit Price", "Total Price"}
	out := make([][]string, 0, len(rows)+1)
	var total float64
	for _, r := range rows {
		total += r.TotalPrice
		out = append(out, []string{
			formatAsset(r.AssetID), r.Name, r.Manufacturer, r.ModelNumber, JoinPath(r.Location),
			formatFloat(r.Quantity), formatFloat(r.UnitPrice), formatFloat(r.TotalPrice),
		})
	}
	out = append(out, []string{"", "TOTAL", "", "", "", "", "", formatFloat(total)})
	return writeAll(w, header, out)
}
