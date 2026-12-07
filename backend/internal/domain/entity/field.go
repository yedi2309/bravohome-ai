package entity

import (
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// FieldType es el tipo de un campo personalizado.
type FieldType string

const (
	FieldText    FieldType = "text"
	FieldNumber  FieldType = "number"
	FieldBoolean FieldType = "boolean"
	FieldTime    FieldType = "time"
)

// Valid indica si el tipo es conocido.
func (t FieldType) Valid() bool {
	switch t {
	case FieldText, FieldNumber, FieldBoolean, FieldTime:
		return true
	}
	return false
}

// Field es un campo personalizado (de una entidad o de una plantilla).
// Solo el valor correspondiente a Type es significativo.
type Field struct {
	ID           vo.ID
	Name         string
	Description  string
	Type         FieldType
	TextValue    string
	NumberValue  int
	BooleanValue bool
	TimeValue    time.Time
}

// Validate comprueba el campo.
func (f Field) Validate() error {
	var v domain.Validator
	checkName(&v, "name", f.Name)
	checkLen(&v, "description", f.Description, MaxDescriptionLength)
	v.Check(f.Type.Valid(), "type", "must be text, number, boolean or time")
	checkLen(&v, "textValue", f.TextValue, MaxLongTextLength)
	return v.Err()
}

// Clone devuelve una copia con un ID nuevo (para duplicar o instanciar).
func (f Field) Clone() Field {
	f.ID = vo.NewID()
	return f
}
