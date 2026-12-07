package entity

import (
	"slices"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Node es la vista mínima de una entidad necesaria para razonar sobre la
// jerarquía sin cargar la entidad completa.
type Node struct {
	ID         vo.ID
	ParentID   *vo.ID
	LocationID *vo.ID
	IsLocation bool
}

// CheckPlacement aplica la regla de override de ubicación:
//
//   - location_id solo puede fijarse cuando el padre es un artículo
//     (IsLocation == false);
//   - si el padre es una ubicación o no hay padre, la ubicación se deriva
//     del padre y location debe ser nil;
//   - el override debe apuntar a una ubicación.
//
// parent y location son nil cuando la entidad no los tiene.
func CheckPlacement(self vo.ID, parent, location *Node) error {
	var v domain.Validator
	if parent != nil {
		v.Check(parent.ID != self, "parentId", "an entity cannot be its own parent")
	}
	if location != nil {
		v.Check(location.ID != self, "locationId", "an entity cannot be its own location")
		v.Check(location.IsLocation, "locationId", "must reference a location")
		switch {
		case parent == nil:
			v.Add("locationId", "requires a parent item")
		case parent.IsLocation:
			v.Add("locationId", "is derived from the parent location and cannot be overridden")
		}
	}
	return v.Err()
}

// CheckNoCycle verifica que asignar como padre la entidad cuya cadena de
// ancestros es ancestry (empezando por el propio padre propuesto y subiendo
// hasta la raíz) no crea un ciclo para self.
func CheckNoCycle(self vo.ID, ancestry []vo.ID) error {
	if slices.Contains(ancestry, self) {
		return domain.NewValidation("parentId", "would create a cycle in the hierarchy")
	}
	return nil
}

// Lookup obtiene un nodo por ID; ok es false si no existe.
type Lookup func(id vo.ID) (Node, bool)

// ResolveLocation devuelve la ubicación efectiva de la entidad id:
//
//  1. si tiene override (LocationID), esa ubicación;
//  2. si su padre es una ubicación, el padre;
//  3. si su padre es un artículo, la ubicación efectiva del padre;
//  4. sin padre: nil (una ubicación raíz o un artículo sin ubicar).
//
// Es tolerante a datos corruptos: si detecta un ciclo devuelve nil.
func ResolveLocation(id vo.ID, lookup Lookup) *vo.ID {
	visited := make(map[vo.ID]struct{})
	current, ok := lookup(id)
	for ok {
		if _, seen := visited[current.ID]; seen {
			return nil
		}
		visited[current.ID] = struct{}{}
		if current.LocationID != nil {
			loc := *current.LocationID
			return &loc
		}
		if current.ParentID == nil {
			return nil
		}
		parent, found := lookup(*current.ParentID)
		if !found {
			return nil
		}
		if parent.IsLocation {
			p := parent.ID
			return &p
		}
		current, ok = parent, true
	}
	return nil
}

// Path devuelve la ruta desde la raíz hasta id (incluido), siguiendo ParentID.
// Se usa para las migas de pan (GET /entities/{id}/path).
func Path(id vo.ID, lookup Lookup) ([]vo.ID, error) {
	var path []vo.ID
	visited := make(map[vo.ID]struct{})
	current, ok := lookup(id)
	if !ok {
		return nil, domain.ErrNotFound
	}
	for {
		if _, seen := visited[current.ID]; seen {
			return nil, domain.NewValidation("parentId", "cycle detected in the hierarchy")
		}
		visited[current.ID] = struct{}{}
		path = append(path, current.ID)
		if current.ParentID == nil {
			break
		}
		next, found := lookup(*current.ParentID)
		if !found {
			break
		}
		current = next
	}
	slices.Reverse(path)
	return path, nil
}

// ChildrenToClear aplica sync_child_entity_locations: si el padre lo tiene
// activo, devuelve los hijos directos con override para que hereden la nueva
// ubicación del padre.
func ChildrenToClear(parent *Entity, children []Node) []vo.ID {
	if !parent.SyncChildEntityLocations {
		return nil
	}
	var ids []vo.ID
	for _, c := range children {
		if c.ParentID != nil && *c.ParentID == parent.ID && c.LocationID != nil {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// CheckTypeChange valida convertir una entidad entre artículo y ubicación.
// Una entidad que es override de ubicación de otras no puede dejar de ser
// ubicación; un artículo con override no puede pasar a ser ubicación sin
// quitarlo antes.
func CheckTypeChange(e *Entity, toLocation bool, referencedAsLocation int) error {
	if !toLocation && referencedAsLocation > 0 {
		return domain.NewValidation("entityTypeId", "entity is used as location by other entities")
	}
	if toLocation && e.LocationID != nil {
		return domain.NewValidation("entityTypeId", "remove the location override before converting to a location")
	}
	return nil
}
