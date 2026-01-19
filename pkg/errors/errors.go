// Package errors provides structured error handling for CRUDKit.
// It defines error codes, error types, and helper functions for creating
// consistent, informative error responses across the library.
package errors

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// ErrorCode represents a machine-readable error identifier.
type ErrorCode string

// Standard error codes for CRUDKit operations.
const (
	// Client errors (4xx)
	ErrCodeValidation     ErrorCode = "VALIDATION_ERROR"
	ErrCodeNotFound       ErrorCode = "NOT_FOUND"
	ErrCodeBadRequest     ErrorCode = "BAD_REQUEST"
	ErrCodeForbidden      ErrorCode = "FORBIDDEN"
	ErrCodeUnauthorized   ErrorCode = "UNAUTHORIZED"
	ErrCodeConflict       ErrorCode = "CONFLICT"
	ErrCodeTooManyRequests ErrorCode = "TOO_MANY_REQUESTS"

	// Server errors (5xx)
	ErrCodeInternal       ErrorCode = "INTERNAL_ERROR"
	ErrCodeDatabase       ErrorCode = "DATABASE_ERROR"
	ErrCodeTimeout        ErrorCode = "TIMEOUT"
	ErrCodeServiceUnavailable ErrorCode = "SERVICE_UNAVAILABLE"

	// Domain-specific errors
	ErrCodeUnknownModel   ErrorCode = "UNKNOWN_MODEL"
	ErrCodeInvalidOperator ErrorCode = "INVALID_OPERATOR"
	ErrCodeInvalidField   ErrorCode = "INVALID_FIELD"
	ErrCodeEmptyConditions ErrorCode = "EMPTY_CONDITIONS"
	ErrCodeBatchTooLarge  ErrorCode = "BATCH_TOO_LARGE"
)

// FieldError represents a validation error for a specific field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Tag     string `json:"tag,omitempty"`
	Value   any    `json:"value,omitempty"`
}

// APIError is the standard error type for all CRUDKit operations.
// It implements the error interface and provides structured error information.
type APIError struct {
	Code       ErrorCode    `json:"code"`
	Message    string       `json:"message"`
	Details    string       `json:"details,omitempty"`
	HTTPStatus int          `json:"-"`
	Fields     []FieldError `json:"fields,omitempty"`
	Cause      error        `json:"-"`
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e.Details != "" {
		return fmt.Sprintf("[%s] %s: %s", e.Code, e.Message, e.Details)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap returns the underlying cause of the error.
func (e *APIError) Unwrap() error {
	return e.Cause
}

// Is implements errors.Is for comparing error codes.
func (e *APIError) Is(target error) bool {
	var apiErr *APIError
	if errors.As(target, &apiErr) {
		return e.Code == apiErr.Code
	}
	return false
}

// WithDetails returns a copy of the error with additional details.
func (e *APIError) WithDetails(details string) *APIError {
	eCopy := *e
	eCopy.Details = details
	return &eCopy
}

// WithCause returns a copy of the error with an underlying cause.
func (e *APIError) WithCause(cause error) *APIError {
	eCopy := *e
	eCopy.Cause = cause
	if cause != nil && eCopy.Details == "" {
		eCopy.Details = cause.Error()
	}
	return &eCopy
}

// WithFields returns a copy of the error with field-level validation errors.
func (e *APIError) WithFields(fields []FieldError) *APIError {
	eCopy := *e
	eCopy.Fields = fields
	return &eCopy
}

// MarshalJSON implements custom JSON marshaling.
func (e *APIError) MarshalJSON() ([]byte, error) {
	type alias APIError
	return json.Marshal((*alias)(e))
}

// --- Error Constructors ---

// NewValidationError creates a validation error with field details.
func NewValidationError(message string, fields ...FieldError) *APIError {
	return &APIError{
		Code:       ErrCodeValidation,
		Message:    message,
		HTTPStatus: http.StatusBadRequest,
		Fields:     fields,
	}
}

// NewNotFoundError creates a not found error.
func NewNotFoundError(resource string) *APIError {
	return &APIError{
		Code:       ErrCodeNotFound,
		Message:    fmt.Sprintf("%s not found", resource),
		HTTPStatus: http.StatusNotFound,
	}
}

// NewBadRequestError creates a bad request error.
func NewBadRequestError(message string) *APIError {
	return &APIError{
		Code:       ErrCodeBadRequest,
		Message:    message,
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewForbiddenError creates a forbidden/access denied error.
func NewForbiddenError(message string) *APIError {
	return &APIError{
		Code:       ErrCodeForbidden,
		Message:    message,
		HTTPStatus: http.StatusForbidden,
	}
}

// NewUnauthorizedError creates an unauthorized error.
func NewUnauthorizedError(message string) *APIError {
	return &APIError{
		Code:       ErrCodeUnauthorized,
		Message:    message,
		HTTPStatus: http.StatusUnauthorized,
	}
}

// NewConflictError creates a conflict error (e.g., duplicate key).
func NewConflictError(message string) *APIError {
	return &APIError{
		Code:       ErrCodeConflict,
		Message:    message,
		HTTPStatus: http.StatusConflict,
	}
}

// NewInternalError creates an internal server error.
func NewInternalError(message string) *APIError {
	return &APIError{
		Code:       ErrCodeInternal,
		Message:    message,
		HTTPStatus: http.StatusInternalServerError,
	}
}

// NewDatabaseError creates a database-related error.
func NewDatabaseError(operation string, cause error) *APIError {
	return &APIError{
		Code:       ErrCodeDatabase,
		Message:    fmt.Sprintf("Database error during %s", operation),
		HTTPStatus: http.StatusInternalServerError,
		Cause:      cause,
	}
}

// NewTimeoutError creates a timeout error.
func NewTimeoutError(operation string) *APIError {
	return &APIError{
		Code:       ErrCodeTimeout,
		Message:    fmt.Sprintf("Operation timed out: %s", operation),
		HTTPStatus: http.StatusGatewayTimeout,
	}
}

// NewUnknownModelError creates an unknown model error.
func NewUnknownModelError(modelName string) *APIError {
	return &APIError{
		Code:       ErrCodeUnknownModel,
		Message:    fmt.Sprintf("Unknown model: %s", modelName),
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewInvalidOperatorError creates an invalid filter operator error.
func NewInvalidOperatorError(operator string) *APIError {
	return &APIError{
		Code:       ErrCodeInvalidOperator,
		Message:    fmt.Sprintf("Invalid filter operator: %s", operator),
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewInvalidFieldError creates an invalid field name error.
func NewInvalidFieldError(field string) *APIError {
	return &APIError{
		Code:       ErrCodeInvalidField,
		Message:    fmt.Sprintf("Invalid field name: %s", field),
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewEmptyConditionsError creates an error for empty conditions.
func NewEmptyConditionsError(operation string) *APIError {
	return &APIError{
		Code:       ErrCodeEmptyConditions,
		Message:    fmt.Sprintf("Conditions cannot be empty for %s operation", operation),
		HTTPStatus: http.StatusBadRequest,
	}
}

// NewBatchTooLargeError creates an error for oversized batch operations.
func NewBatchTooLargeError(size, max int) *APIError {
	return &APIError{
		Code:       ErrCodeBatchTooLarge,
		Message:    fmt.Sprintf("Batch size %d exceeds maximum of %d", size, max),
		HTTPStatus: http.StatusBadRequest,
	}
}

// --- Helper Functions ---

// IsNotFound checks if an error is a not found error.
func IsNotFound(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrCodeNotFound
	}
	return false
}

// IsValidationError checks if an error is a validation error.
func IsValidationError(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrCodeValidation
	}
	return false
}

// IsForbidden checks if an error is a forbidden error.
func IsForbidden(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrCodeForbidden
	}
	return false
}

// GetHTTPStatus returns the HTTP status code for an error.
// Returns 500 for unknown error types.
func GetHTTPStatus(err error) int {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatus
	}
	return http.StatusInternalServerError
}

// GetCode returns the error code for an error.
// Returns ErrCodeInternal for unknown error types.
func GetCode(err error) ErrorCode {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code
	}
	return ErrCodeInternal
}

// WrapError wraps a generic error into an APIError.
// If the error is already an APIError, it returns it unchanged.
func WrapError(err error, code ErrorCode, message string, httpStatus int) *APIError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return &APIError{
		Code:       code,
		Message:    message,
		HTTPStatus: httpStatus,
		Cause:      err,
		Details:    err.Error(),
	}
}
