package v1

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// pathID lee un UUID de la ruta. Un valor mal formado es un 400 del campo.
func pathID(r *http.Request, name string) (vo.ID, error) {
	id, err := vo.ParseID(chi.URLParam(r, name))
	if err != nil {
		return vo.NilID, domain.NewValidation(name, "must be a UUID")
	}
	return id, nil
}

// queryList devuelve los valores de name y de name[] (ambas formas se usan
// en clientes HTTP habituales).
func queryList(q url.Values, name string) []string {
	return append(append([]string{}, q[name]...), q[name+"[]"]...)
}

// queryIDs convierte una lista de parámetros en IDs.
func queryIDs(q url.Values, name string, v *domain.Validator) []vo.ID {
	raw := queryList(q, name)
	if len(raw) == 0 {
		return nil
	}
	ids := make([]vo.ID, 0, len(raw))
	for _, s := range raw {
		id, err := vo.ParseID(strings.TrimSpace(s))
		if err != nil {
			v.Add(name, "must contain UUIDs")
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// queryBool lee un booleano opcional (ausente = false).
func queryBool(q url.Values, name string, v *domain.Validator) bool {
	b := queryBoolPtr(q, name, v)
	return b != nil && *b
}

// queryBoolPtr lee un booleano opcional conservando la ausencia.
func queryBoolPtr(q url.Values, name string, v *domain.Validator) *bool {
	s := q.Get(name)
	if s == "" {
		return nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		v.Add(name, "must be true or false")
		return nil
	}
	return &b
}

// queryInt lee un entero opcional.
func queryInt(q url.Values, name string, v *domain.Validator) int {
	s := q.Get(name)
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		v.Add(name, "must be a positive integer")
		return 0
	}
	return n
}

// queryDate lee una fecha YYYY-MM-DD opcional.
func queryDate(q url.Values, name string, v *domain.Validator) vo.DateOnly {
	d, err := vo.ParseDateOnly(q.Get(name))
	if err != nil {
		v.Add(name, "must be YYYY-MM-DD")
	}
	return d
}

// orEmpty devuelve una lista vacía en lugar de nil para que el JSON sea [].
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
