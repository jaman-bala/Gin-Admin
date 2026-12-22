// Package validator provides custom validation logic for the application.
package validator

import (
	"log/slog"
	"reflect"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// Compiled once: ValidateStrongPassword runs on every create/update request.
var (
	hasUpper  = regexp.MustCompile(`[A-Z]`)
	hasLower  = regexp.MustCompile(`[a-z]`)
	hasNumber = regexp.MustCompile(`[0-9]`)
)

// InitCustomValidators registers custom validation functions with Gin's default validator.
func InitCustomValidators() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		slog.Info("Registering custom validators")
		v.SetTagName("validate")
		// Report fields by their JSON name: validation errors go back to API
		// clients, who know "first_name", not the Go field "FirstName".
		v.RegisterTagNameFunc(jsonFieldName)
		// Register a custom password strength validator you can use via `validate:"strong_password"`
		if err := v.RegisterValidation("strong_password", ValidateStrongPassword); err != nil {
			slog.Error("Failed to register strong_password validator", "error", err)
		}
	} else {
		slog.Warn("Could not access Gin's default validator engine")
	}
}

// jsonFieldName returns the JSON name of a struct field without its options.
// An empty result makes the validator fall back to the Go field name, which
// is what we want for fields without a json tag or tagged "-".
func jsonFieldName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "-" {
		return ""
	}
	return name
}

// ValidateStrongPassword checks if a password meets complexity requirements
func ValidateStrongPassword(fl validator.FieldLevel) bool {
	password := fl.Field().String()
	// Minimum 8 chars, at least one uppercase, lowercase, and number
	if len(password) < 8 {
		return false
	}
	return hasUpper.MatchString(password) && hasLower.MatchString(password) && hasNumber.MatchString(password)
}
