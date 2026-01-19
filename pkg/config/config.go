// Package config provides centralized configuration for CRUDKit.
// It defines sensible defaults and allows customization of library behavior.
package config

import (
	"strings"
	"time"
)

// Config holds all configuration options for CRUDKit.
type Config struct {
	// Pagination settings
	DefaultPageLimit int // Default number of records per page (default: 20)
	MaxPageLimit     int // Maximum allowed records per page (default: 1000)

	// Batch operation limits
	MaxBatchSize int // Maximum records in a batch operation (default: 1000)

	// Request handling
	RequestTimeout time.Duration // Timeout for request processing (default: 30s)

	// Security settings
	AllowedOperators []string // Allowed filter operators (default: standard SQL operators)
	ValidateFields   bool     // Whether to validate field names (default: true)

	// Feature flags
	EnableSoftDelete bool // Auto-detect and use soft delete (default: true)
	EnableRequestID  bool // Generate request IDs (default: true)
	EnableMetrics    bool // Enable metrics collection (default: false)
	EnableTracing    bool // Enable distributed tracing (default: false)

	// Response settings
	IncludeStackTrace bool // Include stack traces in error responses (default: false, should be false in production)
}

// DefaultConfig returns a Config with production-ready defaults.
func DefaultConfig() *Config {
	return &Config{
		DefaultPageLimit:  20,
		MaxPageLimit:      1000,
		MaxBatchSize:      1000,
		RequestTimeout:    30 * time.Second,
		AllowedOperators:  DefaultAllowedOperators(),
		ValidateFields:    true,
		EnableSoftDelete:  true,
		EnableRequestID:   true,
		EnableMetrics:     false,
		EnableTracing:     false,
		IncludeStackTrace: false,
	}
}

// DefaultAllowedOperators returns the standard set of safe SQL operators.
func DefaultAllowedOperators() []string {
	return []string{
		"=", "!=", "<>",
		">", "<", ">=", "<=",
		"LIKE", "NOT LIKE", "ILIKE",
		"IN", "NOT IN",
		"IS NULL", "IS NOT NULL",
		"BETWEEN",
	}
}

// IsOperatorAllowed checks if a filter operator is in the allowed list.
func (c *Config) IsOperatorAllowed(op string) bool {
	normalizedOp := strings.ToUpper(strings.TrimSpace(op))
	for _, allowed := range c.AllowedOperators {
		if strings.ToUpper(allowed) == normalizedOp {
			return true
		}
	}
	return false
}

// NormalizeLimit applies default and maximum limits to a pagination request.
func (c *Config) NormalizeLimit(limit int) int {
	if limit <= 0 {
		return c.DefaultPageLimit
	}
	if limit > c.MaxPageLimit {
		return c.MaxPageLimit
	}
	return limit
}

// Option is a function that modifies Config.
type Option func(*Config)

// WithDefaultPageLimit sets the default page limit.
func WithDefaultPageLimit(limit int) Option {
	return func(c *Config) {
		if limit > 0 {
			c.DefaultPageLimit = limit
		}
	}
}

// WithMaxPageLimit sets the maximum page limit.
func WithMaxPageLimit(limit int) Option {
	return func(c *Config) {
		if limit > 0 {
			c.MaxPageLimit = limit
		}
	}
}

// WithMaxBatchSize sets the maximum batch size.
func WithMaxBatchSize(size int) Option {
	return func(c *Config) {
		if size > 0 {
			c.MaxBatchSize = size
		}
	}
}

// WithRequestTimeout sets the request timeout.
func WithRequestTimeout(timeout time.Duration) Option {
	return func(c *Config) {
		if timeout > 0 {
			c.RequestTimeout = timeout
		}
	}
}

// WithAllowedOperators sets custom allowed operators.
func WithAllowedOperators(operators []string) Option {
	return func(c *Config) {
		if len(operators) > 0 {
			c.AllowedOperators = operators
		}
	}
}

// WithSoftDelete enables or disables soft delete.
func WithSoftDelete(enabled bool) Option {
	return func(c *Config) {
		c.EnableSoftDelete = enabled
	}
}

// WithRequestID enables or disables request ID generation.
func WithRequestID(enabled bool) Option {
	return func(c *Config) {
		c.EnableRequestID = enabled
	}
}

// WithMetrics enables or disables metrics collection.
func WithMetrics(enabled bool) Option {
	return func(c *Config) {
		c.EnableMetrics = enabled
	}
}

// WithTracing enables or disables distributed tracing.
func WithTracing(enabled bool) Option {
	return func(c *Config) {
		c.EnableTracing = enabled
	}
}

// WithStackTrace enables or disables stack traces in errors.
func WithStackTrace(enabled bool) Option {
	return func(c *Config) {
		c.IncludeStackTrace = enabled
	}
}

// NewConfig creates a new Config with the given options applied.
func NewConfig(opts ...Option) *Config {
	cfg := DefaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}
