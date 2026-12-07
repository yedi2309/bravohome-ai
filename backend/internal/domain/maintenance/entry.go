// Package maintenance modela las tareas de mantenimiento de las entidades y
// los canales de notificación (notifiers) que las avisan.
package maintenance

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Límites de texto.
const (
	MaxNameLength        = 255
	MaxDescriptionLength = 1000
)

// NotificationHour es la hora local a la que se avisan los mantenimientos del día.
const NotificationHour = 8

// Status es el estado derivado de una entrada.
type Status string

const (
	StatusScheduled Status = "scheduled"
	StatusCompleted Status = "completed"
)

// StatusFilter filtra listados de mantenimiento.
type StatusFilter string

const (
	FilterScheduled StatusFilter = "scheduled"
	FilterCompleted StatusFilter = "completed"
	FilterBoth      StatusFilter = "both"
)

// ParseStatusFilter acepta scheduled, completed, both o vacío (both).
func ParseStatusFilter(s string) (StatusFilter, error) {
	switch StatusFilter(s) {
	case "", FilterBoth:
		return FilterBoth, nil
	case FilterScheduled, FilterCompleted:
		return StatusFilter(s), nil
	}
	return "", domain.NewValidation("status", "must be scheduled, completed or both")
}

// Entry es una tarea de mantenimiento.
//
// Ciclo de vida: se crea "scheduled" (ScheduledDate definida y Date vacía) o
// directamente "completed" (Date definida). El paso por "notified" lo marca el
// envío diario a las 08:00 y no se persiste.
type Entry struct {
	ID            vo.ID
	EntityID      vo.ID
	Date          vo.DateOnly
	ScheduledDate vo.DateOnly
	Name          string
	Description   string
	Cost          float64
}

// Validate comprueba la entrada.
func (e *Entry) Validate() error {
	var v domain.Validator
	v.Check(!e.EntityID.IsZero(), "entityId", "is required")
	v.Check(strings.TrimSpace(e.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(e.Name) <= MaxNameLength, "name", "is too long")
	v.Check(utf8.RuneCountInString(e.Description) <= MaxDescriptionLength, "description", "is too long")
	v.Check(e.Cost >= 0, "cost", "must be zero or positive")
	v.Check(!e.Date.IsZero() || !e.ScheduledDate.IsZero(), "date", "either date or scheduledDate is required")
	return v.Err()
}

// Status devuelve el estado derivado.
func (e *Entry) Status() Status {
	if !e.Date.IsZero() {
		return StatusCompleted
	}
	return StatusScheduled
}

// Matches indica si la entrada pasa el filtro.
func (e *Entry) Matches(f StatusFilter) bool {
	switch f {
	case FilterScheduled:
		return e.Status() == StatusScheduled
	case FilterCompleted:
		return e.Status() == StatusCompleted
	}
	return true
}

// Complete marca la entrada como realizada el día indicado.
func (e *Entry) Complete(on vo.DateOnly) error {
	if on.IsZero() {
		return domain.NewValidation("date", "is required")
	}
	if e.Status() == StatusCompleted {
		return domain.ErrConflict
	}
	e.Date = on
	return nil
}

// DueOn indica si la entrada debe notificarse el día indicado: programada para
// ese día y todavía sin completar.
func (e *Entry) DueOn(day vo.DateOnly) bool {
	return e.Status() == StatusScheduled && e.ScheduledDate.Equal(day)
}
