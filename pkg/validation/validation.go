// Package validation provides enhanced validation utilities for CRUDKit.
// It wraps go-playground/validator with custom validators and structured error handling.
package validation

import (
	"context"
	stderrors "errors"
	"reflect"
	"regexp"
	"strings"
	"sync"

	crudErrors "github.com/finbox-in/crudkit/pkg/errors"
	"github.com/go-playground/validator/v10"
)

// fieldNameRegex validates that field names only contain safe characters.
var fieldNameRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// Validator wraps the go-playground validator with CRUDKit-specific features.
type Validator struct {
	v  *validator.Validate
	mu sync.RWMutex
}

// Validatable is an interface for models that want custom validation logic.
type Validatable interface {
	Validate(ctx context.Context) error
}

// NewValidator creates a new Validator with pre-registered custom validators.
func NewValidator() *Validator {
	v := validator.New()

	// Use JSON tag names for field names in errors
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return fld.Name
		}
		if name == "" {
			return fld.Name
		}
		return name
	})

	// Register custom validators
	registerCustomValidators(v)

	return &Validator{v: v}
}

// registerCustomValidators adds CRUDKit-specific validation rules.
func registerCustomValidators(v *validator.Validate) {
	// nonempty: validates that a string/slice/map is not empty
	_ = v.RegisterValidation("nonempty", func(fl validator.FieldLevel) bool {
		switch fl.Field().Kind() {
		case reflect.String:
			return strings.TrimSpace(fl.Field().String()) != ""
		case reflect.Slice, reflect.Map, reflect.Array:
			return fl.Field().Len() > 0
		default:
			return true
		}
	})

	// safefield: validates that a field name is safe (alphanumeric + underscore)
	_ = v.RegisterValidation("safefield", func(fl validator.FieldLevel) bool {
		return IsValidFieldName(fl.Field().String())
	})

	// notblank: validates that a string is not just whitespace
	_ = v.RegisterValidation("notblank", func(fl validator.FieldLevel) bool {
		if fl.Field().Kind() != reflect.String {
			return true
		}
		return strings.TrimSpace(fl.Field().String()) != ""
	})
}

// RegisterCustomValidation allows users to add their own validators.
func (va *Validator) RegisterCustomValidation(tag string, fn validator.Func) error {
	va.mu.Lock()
	defer va.mu.Unlock()
	return va.v.RegisterValidation(tag, fn)
}

// Struct validates a struct and returns structured field errors.
func (va *Validator) Struct(s any) error {
	va.mu.RLock()
	defer va.mu.RUnlock()

	err := va.v.Struct(s)
	if err == nil {
		return nil
	}

	// Convert validator errors to structured field errors
	var validationErrors validator.ValidationErrors
	if ok := stderrors.As(err, &validationErrors); !ok {
		return crudErrors.NewValidationError(err.Error())
	}

	fieldErrors := make([]crudErrors.FieldError, 0, len(validationErrors))
	for _, e := range validationErrors {
		fieldErrors = append(fieldErrors, crudErrors.FieldError{
			Field:   e.Field(),
			Message: formatValidationMessage(e),
			Tag:     e.Tag(),
			Value:   e.Value(),
		})
	}

	return crudErrors.NewValidationError("Validation failed").WithFields(fieldErrors)
}

// StructCtx validates a struct with context and also calls Validatable.Validate if implemented.
func (va *Validator) StructCtx(ctx context.Context, s any) error {
	// First, run struct tag validation
	if err := va.Struct(s); err != nil {
		return err
	}

	// Then, run custom Validatable interface if implemented
	if v, ok := s.(Validatable); ok {
		if err := v.Validate(ctx); err != nil {
			// Wrap in APIError if not already
			var apiErr *crudErrors.APIError
			if !stderrors.As(err, &apiErr) {
				return crudErrors.NewValidationError(err.Error())
			}
			return err
		}
	}

	return nil
}

// Var validates a single variable.
func (va *Validator) Var(field any, tag string) error {
	va.mu.RLock()
	defer va.mu.RUnlock()
	return va.v.Var(field, tag)
}

// formatValidationMessage creates a human-readable message from a validation error.
func formatValidationMessage(e validator.FieldError) string {
	switch e.Tag() {
	case "required":
		return "This field is required"
	case "email":
		return "Must be a valid email address"
	case "min":
		return "Value is too short or too small (minimum: " + e.Param() + ")"
	case "max":
		return "Value is too long or too large (maximum: " + e.Param() + ")"
	case "len":
		return "Must be exactly " + e.Param() + " characters"
	case "oneof":
		return "Must be one of: " + e.Param()
	case "url":
		return "Must be a valid URL"
	case "uuid":
		return "Must be a valid UUID"
	case "numeric":
		return "Must be a numeric value"
	case "alpha":
		return "Must contain only letters"
	case "alphanum":
		return "Must contain only letters and numbers"
	case "nonempty":
		return "Cannot be empty"
	case "notblank":
		return "Cannot be blank or whitespace"
	case "safefield":
		return "Contains invalid characters"
	case "gte":
		return "Must be greater than or equal to " + e.Param()
	case "lte":
		return "Must be less than or equal to " + e.Param()
	case "gt":
		return "Must be greater than " + e.Param()
	case "lt":
		return "Must be less than " + e.Param()
	default:
		return "Failed validation: " + e.Tag()
	}
}

// --- Field Name Validation ---

// IsValidFieldName checks if a field name is safe for use in SQL queries.
// Only allows alphanumeric characters and underscores, starting with a letter or underscore.
func IsValidFieldName(name string) bool {
	if name == "" {
		return false
	}
	return fieldNameRegex.MatchString(name)
}

// ValidateFieldNames checks all field names in a slice and returns an error for invalid ones.
func ValidateFieldNames(fields []string) error {
	for _, field := range fields {
		if !IsValidFieldName(field) {
			return crudErrors.NewInvalidFieldError(field)
		}
	}
	return nil
}

// ValidateConditionFields checks all field names in a conditions map.
func ValidateConditionFields(conditions map[string]any) error {
	for field := range conditions {
		if !IsValidFieldName(field) {
			return crudErrors.NewInvalidFieldError(field)
		}
	}
	return nil
}
