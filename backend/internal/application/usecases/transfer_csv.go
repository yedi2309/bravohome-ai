package usecases

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// pathKeySep separa internamente los segmentos de una ruta jerárquica: un
// "/" dentro de un nombre ("Cajón 1/2") no se confunde con el separador.
const pathKeySep = "\x1f"

func pathKey(segs []string) string { return strings.Join(segs, pathKeySep) }

// collectionIndex es una vista en memoria de la colección para el CSV.
type collectionIndex struct {
	entities  map[vo.ID]*entity.Entity
	isLoc     map[vo.ID]bool // por tipo
	byRef     map[string]vo.ID
	locByPath map[string]vo.ID
	tags      map[vo.ID]taxonomy.Tag
	tagByPath map[string]vo.ID
	tagParent map[vo.ID]vo.ID
	itemType  vo.ID
	locType   vo.ID
}

// loadAllEntities lee todas las entidades de la colección por páginas.
func (d *CollectionDeps) loadAllEntities(ctx context.Context, tenant vo.TenantID) ([]entity.Entity, error) {
	var all []entity.Entity
	for page := 1; ; page++ {
		q := dto.EntityQuery{Page: shared.NewPage(page, shared.MaxPageSize), IncludeArchived: true}
		res, _, err := d.Entities.List(ctx, tenant, q, nil)
		if err != nil {
			return nil, err
		}
		all = append(all, res.Items...)
		if len(res.Items) < shared.MaxPageSize || len(all) >= res.Total {
			return all, nil
		}
	}
}

func (d *CollectionDeps) loadIndex(ctx context.Context, tenant vo.TenantID) (*collectionIndex, error) {
	types, err := d.EntityTypes.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	idx := &collectionIndex{
		entities: map[vo.ID]*entity.Entity{}, isLoc: map[vo.ID]bool{}, byRef: map[string]vo.ID{},
		locByPath: map[string]vo.ID{}, tags: map[vo.ID]taxonomy.Tag{}, tagByPath: map[string]vo.ID{},
		tagParent: map[vo.ID]vo.ID{},
	}
	// Tipo por defecto: el llamado Item/Location, o el primero de su clase.
	for _, t := range types {
		idx.isLoc[t.ID] = t.IsLocation
		switch {
		case t.IsLocation && (idx.locType.IsZero() || strings.EqualFold(t.Name, "Location")):
			idx.locType = t.ID
		case !t.IsLocation && (idx.itemType.IsZero() || strings.EqualFold(t.Name, "Item")):
			idx.itemType = t.ID
		}
	}
	all, err := d.loadAllEntities(ctx, tenant)
	if err != nil {
		return nil, err
	}
	for i := range all {
		e := &all[i]
		idx.entities[e.ID] = e
		if e.ImportRef != "" {
			if _, dup := idx.byRef[e.ImportRef]; !dup {
				idx.byRef[e.ImportRef] = e.ID
			}
		}
	}
	for id, e := range idx.entities {
		if idx.isLoc[e.TypeID] {
			idx.locByPath[pathKey(idx.locationPath(id))] = id
		}
	}
	tags, err := d.Tags.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		idx.tags[t.ID] = t
		if t.ParentID != nil {
			idx.tagParent[t.ID] = *t.ParentID
		}
	}
	for id := range idx.tags {
		idx.tagByPath[pathKey(idx.tagPath(id))] = id
	}
	return idx, nil
}

func (idx *collectionIndex) node(id vo.ID) (entity.Node, bool) {
	e, ok := idx.entities[id]
	if !ok {
		return entity.Node{}, false
	}
	return entity.Node{ID: e.ID, ParentID: e.ParentID, LocationID: e.LocationID, IsLocation: idx.isLoc[e.TypeID]}, true
}

// locationPath devuelve los nombres desde la raíz hasta la ubicación id
// (incluida), subiendo por padres que sean ubicaciones.
func (idx *collectionIndex) locationPath(id vo.ID) []string {
	var rev []string
	seen := map[vo.ID]bool{}
	for cur, ok := idx.entities[id]; ok && !seen[cur.ID] && idx.isLoc[cur.TypeID]; {
		seen[cur.ID] = true
		rev = append(rev, cur.Name)
		if cur.ParentID == nil {
			break
		}
		cur, ok = idx.entities[*cur.ParentID]
	}
	slices.Reverse(rev)
	return rev
}

// tagPath devuelve los nombres desde la etiqueta raíz hasta id.
func (idx *collectionIndex) tagPath(id vo.ID) []string {
	anc := taxonomy.Ancestors(id, idx.tagParent)
	path := make([]string, 0, len(anc)+1)
	for i := len(anc) - 1; i >= 0; i-- {
		path = append(path, idx.tags[anc[i]].Name)
	}
	return append(path, idx.tags[id].Name)
}

// --- Exportación ----------------------------------------------------------------------

func fieldValue(f entity.Field) string {
	switch f.Type {
	case entity.FieldNumber:
		return strconv.Itoa(f.NumberValue)
	case entity.FieldBoolean:
		return strconv.FormatBool(f.BooleanValue)
	case entity.FieldTime:
		if f.TimeValue.IsZero() {
			return ""
		}
		return f.TimeValue.UTC().Format("2006-01-02")
	}
	return f.TextValue
}

// exportRows convierte la colección en filas CSV: primero las ubicaciones
// (por ruta) y después los artículos (por ubicación y nombre). Las entidades
// sin import_ref usan su ID, para que parent_import_ref funcione al
// reimportar.
func (d *CollectionDeps) exportRows(ctx context.Context, tenant vo.TenantID, idx *collectionIndex) ([]dto.InventoryRow, error) {
	tagIDs := map[vo.ID][]vo.ID{}
	ids := make([]vo.ID, 0, len(idx.entities))
	for id := range idx.entities {
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		for chunk := range slices.Chunk(ids, shared.MaxPageSize) {
			m, err := d.Entities.TagIDsByEntity(ctx, tenant, chunk)
			if err != nil {
				return nil, err
			}
			for k, v := range m {
				tagIDs[k] = v
			}
		}
	}
	ref := func(e *entity.Entity) string {
		if e.ImportRef != "" {
			return e.ImportRef
		}
		return e.ID.String()
	}
	rows := make([]dto.InventoryRow, 0, len(idx.entities))
	for _, e := range idx.entities {
		isLoc := idx.isLoc[e.TypeID]
		row := dto.InventoryRow{
			ImportRef: ref(e), AssetID: e.AssetID, Name: e.Name, Description: e.Description, Notes: e.Notes,
			Quantity: e.Quantity, Insured: e.Insured, Archived: e.Archived, Manufacturer: e.Manufacturer,
			ModelNumber: e.ModelNumber, SerialNumber: e.SerialNumber, LifetimeWarranty: e.Warranty.Lifetime,
			WarrantyExpires: e.Warranty.Expires, WarrantyDetails: e.Warranty.Details, PurchaseDate: e.Purchase.Date,
			PurchaseFrom: e.Purchase.From, PurchasePrice: e.Purchase.Price, SoldDate: e.Sale.Date, SoldTo: e.Sale.To,
			SoldPrice: e.Sale.Price, SoldNotes: e.Sale.Notes,
		}
		if isLoc {
			row.URL = "/location/" + e.ID.String()
			if e.ParentID != nil {
				row.Location = idx.locationPath(*e.ParentID)
			}
		} else {
			row.URL = "/item/" + e.ID.String()
			if loc := entity.ResolveLocation(e.ID, idx.node); loc != nil {
				row.Location = idx.locationPath(*loc)
			}
			if e.ParentID != nil {
				if p, ok := idx.entities[*e.ParentID]; ok && !idx.isLoc[p.TypeID] {
					row.ParentImportRef = ref(p)
				}
			}
		}
		for _, t := range tagIDs[e.ID] {
			if _, ok := idx.tags[t]; ok {
				row.Tags = append(row.Tags, idx.tagPath(t))
			}
		}
		slices.SortFunc(row.Tags, func(a, b []string) int { return cmp.Compare(pathKey(a), pathKey(b)) })
		for _, f := range e.Fields {
			row.Fields = append(row.Fields, dto.CSVField{Name: f.Name, Value: fieldValue(f)})
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b dto.InventoryRow) int {
		aLoc, bLoc := strings.HasPrefix(a.URL, "/location/"), strings.HasPrefix(b.URL, "/location/")
		if aLoc != bLoc {
			if aLoc {
				return -1
			}
			return 1
		}
		return cmp.Or(
			cmp.Compare(pathKey(a.Location), pathKey(b.Location)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.ImportRef, b.ImportRef),
		)
	})
	return rows, nil
}

// --- Importación ----------------------------------------------------------------------

// csvImport es el estado de una importación en curso (dentro de una
// transacción).
type csvImport struct {
	d         *CollectionDeps
	tenant    vo.TenantID
	idx       *collectionIndex
	autoAsset bool
	result    dto.ImportResult
	pending   []pendingParent
	tagsMut   bool
}

type pendingParent struct {
	id       vo.ID
	ref      string
	line     int
	location *vo.ID
}

func lineErr(line int, err error) error {
	var v domain.Validator
	if !v.Merge(fmt.Sprintf("line %d: ", line), err) {
		return err
	}
	return v.Err()
}

// ensureLocation devuelve la ubicación con esa ruta, creando las que falten.
func (im *csvImport) ensureLocation(ctx context.Context, path []string) (*vo.ID, error) {
	if len(path) == 0 {
		return nil, nil
	}
	if im.idx.locType.IsZero() {
		return nil, domain.NewValidation("entityTypes", "the collection has no location type")
	}
	var parent *vo.ID
	for i := range path {
		key := pathKey(path[:i+1])
		if id, ok := im.idx.locByPath[key]; ok {
			parent = &id
			continue
		}
		e := entity.Entity{TypeID: im.idx.locType, ParentID: parent, Name: path[i], Quantity: 1}
		created, err := im.d.createEntity(ctx, im.tenant, e, nil, im.autoAsset)
		if err != nil {
			return nil, err
		}
		im.idx.entities[created.ID] = &created
		im.idx.locByPath[key] = created.ID
		id := created.ID
		parent = &id
	}
	return parent, nil
}

// ensureTag devuelve la etiqueta con esa ruta, creando las que falten.
func (im *csvImport) ensureTag(ctx context.Context, path []string) (vo.ID, error) {
	if len(path) > taxonomy.MaxTagDepth {
		return vo.NilID, domain.NewValidation("tags", "tag hierarchy cannot be deeper than 5 levels")
	}
	var parent *vo.ID
	var id vo.ID
	for i := range path {
		key := pathKey(path[:i+1])
		if existing, ok := im.idx.tagByPath[key]; ok {
			id = existing
			parent = &id
			continue
		}
		t := taxonomy.Tag{ID: vo.NewID(), GroupID: im.tenant, ParentID: parent, Name: path[i]}
		if err := t.Validate(); err != nil {
			return vo.NilID, err
		}
		created, err := im.d.Tags.Create(ctx, im.tenant, t)
		if err != nil {
			return vo.NilID, err
		}
		im.idx.tags[created.ID] = created
		if parent != nil {
			im.idx.tagParent[created.ID] = *parent
		}
		im.idx.tagByPath[key] = created.ID
		im.tagsMut = true
		id = created.ID
		parent = &id
	}
	return id, nil
}

// applyRow copia los valores de la fila sobre la entidad.
func applyRow(e *entity.Entity, r dto.InventoryRow) {
	e.Name, e.Description, e.Notes = r.Name, r.Description, r.Notes
	e.Quantity, e.Insured, e.Archived = r.Quantity, r.Insured, r.Archived
	e.Manufacturer, e.ModelNumber, e.SerialNumber = r.Manufacturer, r.ModelNumber, r.SerialNumber
	e.Warranty = entity.Warranty{Lifetime: r.LifetimeWarranty, Expires: r.WarrantyExpires, Details: r.WarrantyDetails}
	e.Purchase = entity.Purchase{Date: r.PurchaseDate, From: r.PurchaseFrom, Price: r.PurchasePrice}
	e.Sale = entity.Sale{Date: r.SoldDate, To: r.SoldTo, Price: r.SoldPrice, Notes: r.SoldNotes}
	if r.ImportRef != "" {
		e.ImportRef = r.ImportRef
	}
	// Campos personalizados: se actualizan por nombre y se conservan los demás.
	for _, f := range r.Fields {
		i := slices.IndexFunc(e.Fields, func(x entity.Field) bool { return strings.EqualFold(x.Name, f.Name) })
		nf := entity.Field{ID: vo.NewID(), Name: f.Name, Type: entity.FieldText, TextValue: f.Value}
		if i >= 0 {
			nf.ID, nf.Description = e.Fields[i].ID, e.Fields[i].Description
			e.Fields[i] = nf
		} else {
			e.Fields = append(e.Fields, nf)
		}
	}
}

// importRow crea o actualiza la entidad de una fila. Una fila es una
// ubicación si su BH.url contiene "/location/".
func (im *csvImport) importRow(ctx context.Context, r dto.InventoryRow) error {
	isLoc := strings.Contains(r.URL, "/location/")
	var target *entity.Entity
	if r.ImportRef != "" {
		if id, ok := im.idx.byRef[r.ImportRef]; ok {
			target = im.idx.entities[id]
		}
	}
	if target == nil && isLoc {
		if id, ok := im.idx.locByPath[pathKey(append(slices.Clone(r.Location), r.Name))]; ok {
			target = im.idx.entities[id]
		}
	}
	loc, err := im.ensureLocation(ctx, r.Location)
	if err != nil {
		return err
	}
	var tagIDs []vo.ID
	for _, t := range r.Tags {
		id, err := im.ensureTag(ctx, t)
		if err != nil {
			return err
		}
		tagIDs = append(tagIDs, id)
	}
	var saved entity.Entity
	if target == nil {
		e := entity.Entity{TypeID: im.idx.itemType, ParentID: loc}
		if isLoc {
			e.TypeID = im.idx.locType
		}
		if e.TypeID.IsZero() {
			return domain.NewValidation("entityTypes", "the collection has no matching entity type")
		}
		applyRow(&e, r)
		if !r.AssetID.IsZero() {
			if same, err := im.d.Entities.FindByAssetID(ctx, im.tenant, r.AssetID); err == nil && len(same) == 0 {
				e.AssetID = r.AssetID
			}
		}
		if saved, err = im.d.createEntity(ctx, im.tenant, e, tagIDs, im.autoAsset); err != nil {
			return err
		}
		im.result.Created++
	} else {
		e := *target // el Asset ID existente no se modifica
		applyRow(&e, r)
		if loc != nil {
			e.ParentID, e.LocationID = loc, nil
		}
		if err := im.d.checkPlacement(ctx, im.tenant, e.ID, e.ParentID, e.LocationID, true); err != nil {
			return err
		}
		if err := e.Validate(); err != nil {
			return err
		}
		if saved, err = im.d.Entities.Update(ctx, im.tenant, e); err != nil {
			return err
		}
		if len(tagIDs) > 0 {
			if err := im.d.Entities.SetTags(ctx, im.tenant, saved.ID, tagIDs); err != nil {
				return err
			}
		}
		im.result.Updated++
	}
	im.idx.entities[saved.ID] = &saved
	if saved.ImportRef != "" {
		im.idx.byRef[saved.ImportRef] = saved.ID
	}
	if isLoc {
		im.idx.locByPath[pathKey(im.idx.locationPath(saved.ID))] = saved.ID
	}
	if r.ParentImportRef != "" {
		im.pending = append(im.pending, pendingParent{id: saved.ID, ref: r.ParentImportRef, line: r.Line, location: loc})
	}
	return nil
}

// linkParents es la segunda pasada: enlaza parent_import_ref una vez creadas
// todas las filas. Si el padre es un artículo, la ubicación de la fila queda
// como override.
func (im *csvImport) linkParents(ctx context.Context) error {
	for _, p := range im.pending {
		parentID, ok := im.idx.byRef[p.ref]
		if !ok {
			return lineErr(p.line, domain.NewValidation("BH.parent_import_ref", "references a row that does not exist"))
		}
		e := *im.idx.entities[p.id]
		parent := im.idx.entities[parentID]
		e.ParentID, e.LocationID = &parentID, nil
		if !im.idx.isLoc[parent.TypeID] && p.location != nil {
			e.LocationID = p.location
		}
		if err := im.d.checkPlacement(ctx, im.tenant, e.ID, e.ParentID, e.LocationID, true); err != nil {
			return lineErr(p.line, err)
		}
		saved, err := im.d.Entities.Update(ctx, im.tenant, e)
		if err != nil {
			return lineErr(p.line, err)
		}
		im.idx.entities[saved.ID] = &saved
	}
	return nil
}
