// Package controller provides HTTP handlers for CRUDKit operations.
// This file contains middleware implementations for common cross-cutting concerns.
package controller

import (
	"context"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/finbox-in/crudkit/interfaces"
	"github.com/finbox-in/crudkit/pkg/errors"
)

// Middleware is a function that wraps an http.Handler.
type Middleware func(http.Handler) http.Handler

// MiddlewareChain chains multiple middleware together.
func MiddlewareChain(middlewares ...Middleware) Middleware {
	return func(final http.Handler) http.Handler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			final = middlewares[i](final)
		}
		return final
	}
}

// --- Context Keys ---

type contextKey string

const (
	// RequestIDKey is the context key for request ID
	RequestIDKey contextKey = "request_id"
	// RequestStartKey is the context key for request start time
	RequestStartKey contextKey = "request_start"
)

// GetRequestID retrieves the request ID from context.
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(RequestIDKey).(string); ok {
		return id
	}
	return ""
}

// GetRequestStart retrieves the request start time from context.
func GetRequestStart(ctx context.Context) time.Time {
	if t, ok := ctx.Value(RequestStartKey).(time.Time); ok {
		return t
	}
	return time.Time{}
}

// --- Request ID Middleware ---

// IDGenerator is a function that generates unique IDs.
type IDGenerator func() string

// RequestIDMiddleware adds a unique request ID to each request.
func RequestIDMiddleware(generator IDGenerator) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Check if request ID already exists in header
			requestID := r.Header.Get("X-Request-ID")
			if requestID == "" {
				requestID = generator()
			}

			// Add to response header
			w.Header().Set("X-Request-ID", requestID)

			// Add to context
			ctx := context.WithValue(r.Context(), RequestIDKey, requestID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SimpleIDGenerator generates a simple timestamp-based ID.
// For production, use UUID or similar.
func SimpleIDGenerator() string {
	return time.Now().Format("20060102150405.000000000")
}

// --- Recovery Middleware ---

// RecoveryMiddleware recovers from panics and returns a proper error response.
func RecoveryMiddleware(logger interfaces.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					// Log the panic with stack trace
					stack := string(debug.Stack())
					if logger != nil {
						logger.Errorf("Panic recovered: %v\nStack: %s", rec, stack)
					}

					// Return error response
					requestID := GetRequestID(r.Context())
					err := errors.NewInternalError("An internal error occurred")
					WriteError(w, requestID, err)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// --- Logging Middleware ---

// LoggingMiddleware logs request information.
func LoggingMiddleware(logger interfaces.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Add start time to context
			ctx := context.WithValue(r.Context(), RequestStartKey, start)

			// Create response wrapper to capture status code
			rw := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}

			// Process request
			next.ServeHTTP(rw, r.WithContext(ctx))

			// Log after completion
			duration := time.Since(start)
			requestID := GetRequestID(r.Context())

			if logger != nil {
				logger.Infof("[%s] %s %s %d %v",
					requestID,
					r.Method,
					r.URL.Path,
					rw.statusCode,
					duration,
				)
			}
		})
	}
}

// responseRecorder wraps http.ResponseWriter to capture the status code.
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseRecorder) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// --- Timeout Middleware ---

// TimeoutMiddleware adds a timeout to request processing.
func TimeoutMiddleware(timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()

			// Create a channel to signal completion
			done := make(chan struct{})

			go func() {
				next.ServeHTTP(w, r.WithContext(ctx))
				close(done)
			}()

			select {
			case <-done:
				// Request completed normally
			case <-ctx.Done():
				// Timeout occurred
				if ctx.Err() == context.DeadlineExceeded {
					requestID := GetRequestID(r.Context())
					err := errors.NewTimeoutError("request processing")
					WriteError(w, requestID, err)
				}
			}
		})
	}
}

// --- CORS Middleware ---

// CORSConfig contains CORS configuration.
type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	AllowCredentials bool
	MaxAge           int
}

// DefaultCORSConfig returns permissive CORS config for development.
func DefaultCORSConfig() CORSConfig {
	return CORSConfig{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Request-ID"},
		AllowCredentials: false,
		MaxAge:           86400,
	}
}

// CORSMiddleware adds CORS headers to responses.
func CORSMiddleware(config CORSConfig) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Check if origin is allowed
			allowed := false
			for _, o := range config.AllowedOrigins {
				if o == "*" || o == origin {
					allowed = true
					break
				}
			}

			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				if config.AllowCredentials {
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}

			// Handle preflight
			if r.Method == "OPTIONS" {
				w.Header().Set("Access-Control-Allow-Methods", joinStrings(config.AllowedMethods))
				w.Header().Set("Access-Control-Allow-Headers", joinStrings(config.AllowedHeaders))
				if config.MaxAge > 0 {
					w.Header().Set("Access-Control-Max-Age", itoa(config.MaxAge))
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// --- Helper Functions ---

func joinStrings(strs []string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += ", "
		}
		result += s
	}
	return result
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}

// --- Content-Type Middleware ---

// JSONContentTypeMiddleware ensures Content-Type is application/json.
func JSONContentTypeMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only check for methods that typically have a body
			if r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" {
				contentType := r.Header.Get("Content-Type")
				if contentType != "" && contentType != "application/json" {
					requestID := GetRequestID(r.Context())
					err := errors.NewBadRequestError("Content-Type must be application/json")
					WriteError(w, requestID, err)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// --- Method Validation Middleware ---

// MethodMiddleware ensures only specified HTTP methods are allowed.
func MethodMiddleware(allowedMethods ...string) Middleware {
	methodSet := make(map[string]bool)
	for _, m := range allowedMethods {
		methodSet[m] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !methodSet[r.Method] {
				requestID := GetRequestID(r.Context())
				w.Header().Set("Allow", joinStrings(allowedMethods))
				err := errors.NewBadRequestError("Method not allowed")
				WriteError(w, requestID, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
