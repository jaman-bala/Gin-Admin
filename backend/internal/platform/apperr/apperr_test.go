package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestSentinelsSurviveWrapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"bare", ErrInvalidID},
		{"wrapped once", fmt.Errorf("parse: %w", ErrInvalidID)},
		{"wrapped twice", fmt.Errorf("handler: %w", fmt.Errorf("parse: %w", ErrInvalidID))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(tc.err, ErrInvalidID) {
				t.Errorf("errors.Is(%v, ErrInvalidID) = false", tc.err)
			}
			if errors.Is(tc.err, ErrStaleWrite) {
				t.Error("a different sentinel must not match")
			}
			var ae *Error
			if !errors.As(tc.err, &ae) || ae != ErrInvalidID {
				t.Fatalf("errors.As did not extract the sentinel: %v", ae)
			}
			if ae.Kind != KindInvalid || ae.Code != "INVALID_ID" {
				t.Errorf("kind/code = %v/%q", ae.Kind, ae.Code)
			}
		})
	}
}

func TestSameCodeDifferentPointerIsNotTheSentinel(t *testing.T) {
	lookalike := New(KindInvalid, ErrInvalidID.Code, ErrInvalidID.Message)
	if errors.Is(lookalike, ErrInvalidID) {
		t.Error("sentinels compare by identity, not by content")
	}
}

func TestErrorMessageIsTheHumanText(t *testing.T) {
	if got := fmt.Errorf("x: %w", ErrInternal).Error(); got != "x: internal server error" {
		t.Errorf("Error() = %q", got)
	}
}

func TestValidationReturnsFreshValues(t *testing.T) {
	a := Validation(FieldError{Field: "phone", Code: "required", Message: "is required"})
	b := Validation()
	if a == b {
		t.Fatal("Validation must return a new value on every call")
	}
	if a.Code != CodeValidationFailed || a.Kind != KindInvalid || len(a.Details) != 1 {
		t.Errorf("unexpected error %+v", a)
	}
	if len(b.Details) != 0 {
		t.Errorf("details leaked between calls: %+v", b.Details)
	}
}

func TestZeroKindIsInternal(t *testing.T) {
	var e Error
	if e.Kind != KindInternal {
		t.Error("an Error without an explicit kind must be treated as internal")
	}
}
