// Package shared contiene tipos universales y utilidades puras usadas por la
// capa de aplicación y los adaptadores. Solo importa la librería estándar.
package shared

// Límites de paginación.
const (
	DefaultPageSize = 24
	MaxPageSize     = 1000
)

// Page es una petición de página (Number empieza en 1).
type Page struct {
	Number int
	Size   int
}

// NewPage normaliza número y tamaño: valores no positivos toman el defecto y
// el tamaño se acota a MaxPageSize.
func NewPage(number, size int) Page {
	if number < 1 {
		number = 1
	}
	if size < 1 {
		size = DefaultPageSize
	}
	return Page{Number: number, Size: min(size, MaxPageSize)}
}

// Offset devuelve el desplazamiento SQL de la página.
func (p Page) Offset() int { return (max(p.Number, 1) - 1) * p.Size }

// PageResult es una página de resultados.
type PageResult[T any] struct {
	Items    []T
	Page     int
	PageSize int
	Total    int
}

// NewPageResult construye un resultado garantizando Items no nil.
func NewPageResult[T any](items []T, p Page, total int) PageResult[T] {
	if items == nil {
		items = []T{}
	}
	return PageResult[T]{Items: items, Page: p.Number, PageSize: p.Size, Total: total}
}

// TotalPages devuelve el número de páginas.
func (r PageResult[T]) TotalPages() int {
	if r.PageSize <= 0 {
		return 0
	}
	return (r.Total + r.PageSize - 1) / r.PageSize
}
