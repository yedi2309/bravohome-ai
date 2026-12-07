// Package domain contiene las reglas de negocio puras de BravoHome.
//
// Regla invariante: este paquete y sus subpaquetes solo importan la librería
// estándar de Go. Lo verifica el test de arquitectura (internal/archtest).
package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// Errores de dominio tipados. Los adaptadores HTTP los traducen a códigos de
// estado (404, 403, 409, 400, 401) sin conocer los detalles de cada caso.
var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrConflict     = errors.New("conflict")
	ErrValidation   = errors.New("validation failed")
	ErrUnauthorized = errors.New("unauthorized")
)

// ValidationError agrupa errores de validación por campo.
// errors.Is(err, ErrValidation) es verdadero para cualquier ValidationError.
type ValidationError struct {
	Fields map[string]string
}

// NewValidation crea un ValidationError con un único campo.
func NewValidation(field, reason string) *ValidationError {
	return &ValidationError{Fields: map[string]string{field: reason}}
}

func (e *ValidationError) Error() string {
	if e == nil || len(e.Fields) == 0 {
		return ErrValidation.Error()
	}
	keys := slices.Sorted(maps.Keys(e.Fields))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Fields[k])
	}
	return ErrValidation.Error() + ": " + strings.Join(parts, "; ")
}

// Unwrap permite errors.Is(err, ErrValidation).
func (e *ValidationError) Unwrap() error { return ErrValidation }

// Validator acumula errores de validación campo a campo.
// El valor cero está listo para usarse.
type Validator struct {
	fields map[string]string
}

// Check registra reason en field si ok es falso. Conserva el primer error de
// cada campo.
func (v *Validator) Check(ok bool, field, reason string) {
	if ok {
		return
	}
	v.Add(field, reason)
}

// Add registra un error en field si todavía no tiene ninguno.
func (v *Validator) Add(field, reason string) {
	if v.fields == nil {
		v.fields = make(map[string]string)
	}
	if _, exists := v.fields[field]; !exists {
		v.fields[field] = reason
	}
}

// Merge incorpora los campos de err si es un ValidationError, con prefijo.
// Devuelve false si err no es nil ni ValidationError (error no de validación).
func (v *Validator) Merge(prefix string, err error) bool {
	if err == nil {
		return true
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		return false
	}
	for k, r := range ve.Fields {
		if prefix != "" {
			k = prefix + "." + k
		}
		v.Add(k, r)
	}
	return true
}

// Err devuelve nil si no hay errores o un *ValidationError en otro caso.
func (v *Validator) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: maps.Clone(v.fields)}
}
