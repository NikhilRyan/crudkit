package interfaces

import "context"

// Logger abstracts the logging requirements for the library.
type Logger interface {
	Debugf(format string, args ...any)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

// AccessType defines the type of operation being performed.
type AccessType string

const (
	AccessCreate AccessType = "create"
	AccessRead   AccessType = "read"
	AccessUpdate AccessType = "update"
	AccessDelete AccessType = "delete"
	AccessList   AccessType = "list"
)

// AccessControl abstracts permission checks.
type AccessControl interface {
	// CheckAccess returns nil if access is granted, or an error if denied.
	CheckAccess(ctx context.Context, modelName string, accessType AccessType) error
}

// NoOpLogger is a default logger that does nothing.
type NoOpLogger struct{}

func (l *NoOpLogger) Debugf(format string, args ...any) {}
func (l *NoOpLogger) Infof(format string, args ...any)  {}
func (l *NoOpLogger) Warnf(format string, args ...any)  {}
func (l *NoOpLogger) Errorf(format string, args ...any) {}

// AllowAllAccess is a default access control that allows everything.
type AllowAllAccess struct{}

func (a *AllowAllAccess) CheckAccess(ctx context.Context, modelName string, accessType AccessType) error {
	return nil
}

// --- Lifecycle Hooks ---

// BeforeCreateHook is called before creating a record.
type BeforeCreateHook interface {
	BeforeCreate(ctx context.Context, tx any) error
}

// AfterCreateHook is called after creating a record.
type AfterCreateHook interface {
	AfterCreate(ctx context.Context, tx any) error
}

// BeforeUpdateHook is called before updating a record.
type BeforeUpdateHook interface {
	BeforeUpdate(ctx context.Context, tx any) error
}

// AfterUpdateHook is called after updating a record.
type AfterUpdateHook interface {
	AfterUpdate(ctx context.Context, tx any) error
}

// BeforeDeleteHook is called before deleting a record.
type BeforeDeleteHook interface {
	BeforeDelete(ctx context.Context, tx any) error
}

// AfterDeleteHook is called after deleting a record.
type AfterDeleteHook interface {
	AfterDelete(ctx context.Context, tx any) error
}

// --- Observability Interfaces ---

// Metrics abstracts metrics collection for monitoring.
// Implementations can integrate with Prometheus, StatsD, etc.
type Metrics interface {
	// IncCounter increments a counter metric.
	IncCounter(name string, labels map[string]string)

	// ObserveHistogram records a value in a histogram (e.g., latency).
	ObserveHistogram(name string, value float64, labels map[string]string)

	// SetGauge sets a gauge metric value.
	SetGauge(name string, value float64, labels map[string]string)
}

// Tracer abstracts distributed tracing.
// Implementations can integrate with OpenTelemetry, Jaeger, etc.
type Tracer interface {
	// StartSpan starts a new span with the given name.
	StartSpan(ctx context.Context, name string) (context.Context, Span)
}

// Span represents a single unit of work in a trace.
type Span interface {
	// End marks the span as complete.
	End()

	// SetAttribute adds a key-value attribute to the span.
	SetAttribute(key string, value any)

	// RecordError records an error on the span.
	RecordError(err error)

	// SetStatus sets the span status.
	SetStatus(code SpanStatus, description string)
}

// SpanStatus represents the status of a span.
type SpanStatus int

const (
	SpanStatusUnset SpanStatus = iota
	SpanStatusOK
	SpanStatusError
)

// --- No-Op Implementations ---

// NoOpMetrics is a default metrics implementation that does nothing.
type NoOpMetrics struct{}

func (m *NoOpMetrics) IncCounter(name string, labels map[string]string)                      {}
func (m *NoOpMetrics) ObserveHistogram(name string, value float64, labels map[string]string) {}
func (m *NoOpMetrics) SetGauge(name string, value float64, labels map[string]string)         {}

// NoOpTracer is a default tracer implementation that does nothing.
type NoOpTracer struct{}

func (t *NoOpTracer) StartSpan(ctx context.Context, name string) (context.Context, Span) {
	return ctx, &NoOpSpan{}
}

// NoOpSpan is a default span implementation that does nothing.
type NoOpSpan struct{}

func (s *NoOpSpan) End()                                          {}
func (s *NoOpSpan) SetAttribute(key string, value any)            {}
func (s *NoOpSpan) RecordError(err error)                         {}
func (s *NoOpSpan) SetStatus(code SpanStatus, description string) {}

// --- Field-Level Access Control ---

// FieldAccessControl provides field-level access control.
// Implementations can filter which fields are readable/writable per user.
type FieldAccessControl interface {
	// FilterReadableFields returns only the fields the user can read.
	FilterReadableFields(ctx context.Context, modelName string, fields []string) []string

	// FilterWritableFields returns only the fields the user can write.
	FilterWritableFields(ctx context.Context, modelName string, fields []string) []string

	// CanReadField checks if a specific field is readable.
	CanReadField(ctx context.Context, modelName string, field string) bool

	// CanWriteField checks if a specific field is writable.
	CanWriteField(ctx context.Context, modelName string, field string) bool
}

// AllowAllFieldAccess is a default field access control that allows everything.
type AllowAllFieldAccess struct{}

func (a *AllowAllFieldAccess) FilterReadableFields(ctx context.Context, modelName string, fields []string) []string {
	return fields
}

func (a *AllowAllFieldAccess) FilterWritableFields(ctx context.Context, modelName string, fields []string) []string {
	return fields
}

func (a *AllowAllFieldAccess) CanReadField(ctx context.Context, modelName string, field string) bool {
	return true
}

func (a *AllowAllFieldAccess) CanWriteField(ctx context.Context, modelName string, field string) bool {
	return true
}

// --- Audit Logger ---

// AuditLogger provides audit logging capabilities.
type AuditLogger interface {
	// LogCreate logs a create operation.
	LogCreate(ctx context.Context, modelName string, recordID any, data any) error

	// LogRead logs a read operation.
	LogRead(ctx context.Context, modelName string, recordID any) error

	// LogUpdate logs an update operation.
	LogUpdate(ctx context.Context, modelName string, recordID any, before, after any) error

	// LogDelete logs a delete operation.
	LogDelete(ctx context.Context, modelName string, recordID any) error
}

// NoOpAuditLogger is a default audit logger that does nothing.
type NoOpAuditLogger struct{}

func (l *NoOpAuditLogger) LogCreate(ctx context.Context, modelName string, recordID any, data any) error {
	return nil
}

func (l *NoOpAuditLogger) LogRead(ctx context.Context, modelName string, recordID any) error {
	return nil
}

func (l *NoOpAuditLogger) LogUpdate(ctx context.Context, modelName string, recordID any, before, after any) error {
	return nil
}

func (l *NoOpAuditLogger) LogDelete(ctx context.Context, modelName string, recordID any) error {
	return nil
}
