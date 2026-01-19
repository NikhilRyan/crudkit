// Package controller provides HTTP handlers for CRUDKit operations.
// This file contains the standardized API response envelope and helper functions.
package controller

import (
	"encoding/json"
	stderrors "errors"
	"net/http"
	"time"

	"github.com/finbox-in/crudkit/pkg/errors"
)

// APIResponse is the standard envelope for all API responses.
type APIResponse struct {
	Success bool          `json:"success"`
	Data    any           `json:"data,omitempty"`
	Error   *ErrorPayload `json:"error,omitempty"`
	Meta    *ResponseMeta `json:"meta,omitempty"`
}

// ErrorPayload contains structured error information.
type ErrorPayload struct {
	Code    errors.ErrorCode    `json:"code"`
	Message string              `json:"message"`
	Details string              `json:"details,omitempty"`
	Fields  []errors.FieldError `json:"fields,omitempty"`
}

// ResponseMeta contains metadata about the response.
type ResponseMeta struct {
	RequestID  string          `json:"request_id,omitempty"`
	Timestamp  string          `json:"timestamp"`
	Pagination *PaginationMeta `json:"pagination,omitempty"`
}

// PaginationMeta contains pagination information.
type PaginationMeta struct {
	Total   int64 `json:"total"`
	Limit   int   `json:"limit"`
	Offset  int   `json:"offset"`
	HasMore bool  `json:"has_more"`
}

// ResponseWriter handles JSON response writing with the standard envelope.
type ResponseWriter struct {
	w         http.ResponseWriter
	requestID string
}

// NewResponseWriter creates a new ResponseWriter.
func NewResponseWriter(w http.ResponseWriter, requestID string) *ResponseWriter {
	return &ResponseWriter{w: w, requestID: requestID}
}

// write sends the JSON response with proper headers.
func (rw *ResponseWriter) write(statusCode int, resp *APIResponse) {
	rw.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.w.Header().Set("X-Content-Type-Options", "nosniff")
	if rw.requestID != "" {
		rw.w.Header().Set("X-Request-ID", rw.requestID)
	}
	rw.w.WriteHeader(statusCode)
	_ = json.NewEncoder(rw.w).Encode(resp)
}

// Success sends a successful response with data.
func (rw *ResponseWriter) Success(statusCode int, data any) {
	resp := &APIResponse{
		Success: true,
		Data:    data,
		Meta: &ResponseMeta{
			RequestID: rw.requestID,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		},
	}
	rw.write(statusCode, resp)
}

// SuccessWithPagination sends a successful response with pagination metadata.
func (rw *ResponseWriter) SuccessWithPagination(statusCode int, data any, total int64, limit, offset int) {
	hasMore := int64(offset+limit) < total
	resp := &APIResponse{
		Success: true,
		Data:    data,
		Meta: &ResponseMeta{
			RequestID: rw.requestID,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Pagination: &PaginationMeta{
				Total:   total,
				Limit:   limit,
				Offset:  offset,
				HasMore: hasMore,
			},
		},
	}
	rw.write(statusCode, resp)
}

// Error sends an error response.
func (rw *ResponseWriter) Error(err error) {
	var apiErr *errors.APIError
	if !stderrors.As(err, &apiErr) {
		// Wrap unknown errors
		apiErr = errors.NewInternalError("An unexpected error occurred").WithCause(err)
	}

	resp := &APIResponse{
		Success: false,
		Error: &ErrorPayload{
			Code:    apiErr.Code,
			Message: apiErr.Message,
			Details: apiErr.Details,
			Fields:  apiErr.Fields,
		},
		Meta: &ResponseMeta{
			RequestID: rw.requestID,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		},
	}
	rw.write(apiErr.HTTPStatus, resp)
}

// ErrorWithStatus sends an error response with a custom status code.
func (rw *ResponseWriter) ErrorWithStatus(statusCode int, code errors.ErrorCode, message string) {
	resp := &APIResponse{
		Success: false,
		Error: &ErrorPayload{
			Code:    code,
			Message: message,
		},
		Meta: &ResponseMeta{
			RequestID: rw.requestID,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		},
	}
	rw.write(statusCode, resp)
}

// --- Standalone helper functions for backwards compatibility ---

// WriteSuccess is a standalone helper for simple success responses.
func WriteSuccess(w http.ResponseWriter, requestID string, statusCode int, data any) {
	rw := NewResponseWriter(w, requestID)
	rw.Success(statusCode, data)
}

// WriteError is a standalone helper for error responses.
func WriteError(w http.ResponseWriter, requestID string, err error) {
	rw := NewResponseWriter(w, requestID)
	rw.Error(err)
}

// WriteErrorMessage is a standalone helper for simple error messages.
func WriteErrorMessage(w http.ResponseWriter, requestID string, statusCode int, code errors.ErrorCode, message string) {
	rw := NewResponseWriter(w, requestID)
	rw.ErrorWithStatus(statusCode, code, message)
}
