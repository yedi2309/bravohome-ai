// Package search implementa el puerto out.SearchEngine con dos motores
// intercambiables (ADR-006): SQL nativo (DatabaseSearchAdapter) y
// Meilisearch (MeilisearchAdapter). Ambos devuelven solo IDs de la colección
// pedida; el filtrado, la ordenación y la paginación los aplica después el
// repositorio de entidades.
package search

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxTerms limita las palabras de una búsqueda (cada una añade un bloque
// de condiciones a la consulta).
const MaxTerms = 10

// searchColumns son los campos de texto de entities que se buscan.
var searchColumns = []string{
	"e.name", "e.description", "e.manufacturer", "e.model_number", "e.serial_number", "e.notes", "e.purchase_from",
}

// DatabaseSearchAdapter busca con LIKE sobre bh_fold (NFD sin diacríticos y
// en minúsculas) en SQLite y PostgreSQL. Cada palabra debe aparecer en algún
// campo de la entidad, en el texto de sus campos personalizados o en el
// nombre de alguna de sus etiquetas. Todos los
// valores van como parámetros: nunca se interpola texto del usuario.
type DatabaseSearchAdapter struct {
	db       *sql.DB
	postgres bool
}

var _ out.SearchEngine = (*DatabaseSearchAdapter)(nil)

// NewDatabaseSearch crea el adaptador. dialect es "sqlite3" o "postgres".
func NewDatabaseSearch(db *sql.DB, dialect string) *DatabaseSearchAdapter {
	return &DatabaseSearchAdapter{db: db, postgres: dialect == "postgres"}
}

// Terms divide el texto en palabras, sin vacías y como máximo MaxTerms.
func Terms(text string) []string {
	fields := strings.Fields(text)
	if len(fields) > MaxTerms {
		fields = fields[:MaxTerms]
	}
	return fields
}

// likePattern escapa los comodines de LIKE y envuelve el término en %.
func likePattern(term string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(term) + "%"
}

// query construye la consulta con marcadores del dialecto.
func (a *DatabaseSearchAdapter) query(terms int) string {
	// Marcadores numerados ($n en PostgreSQL, ?n en SQLite) para reutilizar
	// el mismo parámetro en todas las columnas de un término.
	n := 0
	ph := func() string {
		n++
		if a.postgres {
			return "$" + strconv.Itoa(n)
		}
		return "?" + strconv.Itoa(n)
	}
	var sb strings.Builder
	sb.WriteString("SELECT e.id FROM entities e WHERE e.group_id = " + ph())
	for range terms {
		p := ph()
		sb.WriteString(" AND (")
		for i, col := range searchColumns {
			if i > 0 {
				sb.WriteString(" OR ")
			}
			fmt.Fprintf(&sb, `bh_fold(COALESCE(%s, '')) LIKE bh_fold(%s) ESCAPE '\'`, col, p)
		}
		fmt.Fprintf(&sb, ` OR EXISTS (SELECT 1 FROM entity_fields f WHERE f.entity_id = e.id AND bh_fold(f.text_value) LIKE bh_fold(%s) ESCAPE '\')`, p)
		// Nombres de sus etiquetas, siempre de la misma colección que la entidad.
		fmt.Fprintf(&sb, ` OR EXISTS (SELECT 1 FROM tag_entities te JOIN tags t ON t.id = te.tag_id WHERE te.entity_id = e.id AND t.group_id = e.group_id AND bh_fold(t.name) LIKE bh_fold(%s) ESCAPE '\')`, p)
		sb.WriteString(")")
	}
	sb.WriteString(" ORDER BY e.name, e.id LIMIT " + ph())
	return sb.String()
}

// Search devuelve los IDs que coinciden con todas las palabras de text.
func (a *DatabaseSearchAdapter) Search(ctx context.Context, tenant vo.TenantID, text string, limit int) ([]vo.ID, error) {
	if tenant.IsZero() {
		return nil, domain.ErrForbidden
	}
	if utf8.RuneCountInString(text) > 500 {
		return nil, domain.NewValidation("q", "is too long")
	}
	terms := Terms(text)
	if len(terms) == 0 {
		return []vo.ID{}, nil
	}
	if limit <= 0 {
		limit = 1000
	}
	args := make([]any, 0, len(terms)+2)
	args = append(args, tenant.String())
	for _, t := range terms {
		args = append(args, likePattern(t))
	}
	args = append(args, limit)
	rows, err := a.db.QueryContext(ctx, a.query(len(terms)), args...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []vo.ID{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("search: scan: %w", err)
		}
		id, err := vo.ParseID(s)
		if err != nil {
			return nil, fmt.Errorf("search: invalid id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// IndexGroup no hace nada: la base de datos es su propio índice.
func (a *DatabaseSearchAdapter) IndexGroup(context.Context, vo.TenantID) error { return nil }
