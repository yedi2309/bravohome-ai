package domain_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

func TestValidationErrorIsErrValidation(t *testing.T) {
	// Arrange
	err := error(domain.NewValidation("name", "is required"))

	// Act
	wrapped := fmt.Errorf("context: %w", err)

	// Assert
	if !errors.Is(wrapped, domain.ErrValidation) {
		t.Fatal("expected errors.Is(..., ErrValidation)")
	}
	var ve *domain.ValidationError
	if !errors.As(wrapped, &ve) || ve.Fields["name"] != "is required" {
		t.Fatalf("unexpected fields: %+v", ve)
	}
}

func TestValidatorAccumulatesFirstErrorPerField(t *testing.T) {
	var v domain.Validator
	v.Check(true, "ok", "never")
	v.Check(false, "name", "first")
	v.Check(false, "name", "second")
	v.Add("email", "bad")

	err := v.Err()

	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	if len(ve.Fields) != 2 || ve.Fields["name"] != "first" || ve.Fields["email"] != "bad" {
		t.Fatalf("unexpected fields: %v", ve.Fields)
	}
	if got := ve.Error(); got != "validation failed: email: bad; name: first" {
		t.Fatalf("unexpected message %q", got)
	}
}

func TestValidatorEmptyReturnsNil(t *testing.T) {
	var v domain.Validator
	if err := v.Err(); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestValidatorMerge(t *testing.T) {
	var v domain.Validator

	okNil := v.Merge("x", nil)
	okVal := v.Merge("fields.0", domain.NewValidation("name", "is required"))
	okOther := v.Merge("y", errors.New("boom"))

	if !okNil || !okVal || okOther {
		t.Fatalf("merge results: nil=%v val=%v other=%v", okNil, okVal, okOther)
	}
	var ve *domain.ValidationError
	if !errors.As(v.Err(), &ve) || ve.Fields["fields.0.name"] != "is required" {
		t.Fatalf("unexpected fields: %+v", ve)
	}
}

func TestValidationErrorNilSafe(t *testing.T) {
	var ve *domain.ValidationError
	if ve.Error() != "validation failed" {
		t.Fatal("nil ValidationError should print the base message")
	}
}
