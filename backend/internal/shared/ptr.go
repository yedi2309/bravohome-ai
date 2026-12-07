package shared

// Ptr devuelve un puntero a una copia de v.
func Ptr[T any](v T) *T { return &v }

// Deref devuelve *p o el valor cero si p es nil.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
