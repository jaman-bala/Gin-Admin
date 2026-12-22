package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// BindJSON decodes and validates the JSON body into dst. On failure it writes
// the error envelope, aborts and returns false; the handler just returns.
// Library error texts are never echoed: they expose Go type names and parser
// internals and are not a stable contract. Unknown fields are accepted.
func BindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		RespondError(c, bindError(err))
		return false
	}
	return true
}

// bindError translates a binding/validation failure into an apperr error.
func bindError(err error) error {
	var (
		tooLarge *http.MaxBytesError
		invalid  validator.ValidationErrors
		wrongTyp *json.UnmarshalTypeError
	)
	switch {
	case errors.As(err, &tooLarge):
		return apperr.ErrRequestTooLarge
	case errors.As(err, &invalid):
		details := make([]apperr.FieldError, 0, len(invalid))
		for _, fe := range invalid {
			details = append(details, apperr.FieldError{
				Field:   fe.Field(), // JSON name, see validator.InitCustomValidators
				Code:    fe.Tag(),
				Message: validationMessage(fe),
			})
		}
		return apperr.Validation(details...)
	case errors.As(err, &wrongTyp):
		return apperr.Validation(apperr.FieldError{
			Field:   wrongTyp.Field,
			Code:    "type",
			Message: "wrong type, expected " + jsonTypeName(wrongTyp.Type),
		})
	default:
		// Syntax errors, io.EOF / io.ErrUnexpectedEOF (empty or truncated
		// body) and anything else the decoder rejects.
		return apperr.ErrInvalidJSON
	}
}

// validationMessage is the short human text for one failed rule.
func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "required_without":
		// The param is a Go field name, not the JSON one, so it is not
		// echoed; the detail for the other field says the same.
		return "is required when the alternative field is empty"
	case "e164":
		return "must be a phone number in E.164 format, e.g. +996500500500"
	case "oneof":
		return "must be one of: " + strings.Join(strings.Fields(fe.Param()), ", ")
	case "strong_password":
		return "at least 8 characters with upper-case, lower-case and a digit"
	case "min":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("must be at least %s characters long", fe.Param())
		}
		return "must be at least " + fe.Param()
	case "max":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("must be at most %s characters long", fe.Param())
		}
		return "must be at most " + fe.Param()
	case "email":
		return "must be a valid email address"
	case "uuid":
		return "must be a valid UUID"
	default:
		return "failed validation: " + fe.Tag()
	}
}

// jsonTypeName names a Go type the way a JSON client thinks about it.
func jsonTypeName(t reflect.Type) string {
	if t == nil {
		return "a different type"
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice:
		return "array"
	case reflect.Array:
		// Fixed-size byte arrays such as uuid.UUID decode from a string.
		return "string"
	case reflect.Map, reflect.Struct:
		return "object"
	default:
		return t.Kind().String()
	}
}
