package models

// Filter defines a single filter condition for queries.
type Filter struct {
	Field string `json:"field" validate:"required,safefield"`
	Op    string `json:"op" validate:"required"`
	Value any    `json:"value"`
}

// --- Base Request ---

// BaseRequest contains common fields for all requests.
type BaseRequest struct {
	ModelName string `json:"modelName" validate:"required"`
}

// --- Get Request ---

// GetRequest is the body for fetching a single record.
type GetRequest struct {
	BaseRequest
	Conditions map[string]any `json:"conditions"`
	Fields     []string       `json:"fields,omitempty"`  // Partial response
	Preload    []string       `json:"preload,omitempty"` // Relationships to preload
}

// --- List Request ---

// ListRequest is the body for fetching multiple records.
type ListRequest struct {
	BaseRequest
	Conditions map[string]any `json:"conditions,omitempty"`
	Filters    []Filter       `json:"filters,omitempty"`
	Fields     []string       `json:"fields,omitempty"`  // Partial response
	Preload    []string       `json:"preload,omitempty"` // Relationships to preload
	Limit      int            `json:"limit,omitempty"`
	Offset     int            `json:"offset,omitempty"`
	OrderBy    string         `json:"orderBy,omitempty"`
}

// --- Create Requests ---

// CreateRequest is the body for creating a single record.
type CreateRequest struct {
	BaseRequest
	Data map[string]any `json:"data" validate:"required"`
}

// CreateBatchRequest is the body for batch creating records.
type CreateBatchRequest struct {
	BaseRequest
	Data []map[string]any `json:"data" validate:"required,min=1"`
}

// --- Update Requests ---

// UpdateRequest is the body for updating a record.
type UpdateRequest struct {
	BaseRequest
	Conditions map[string]any `json:"conditions" validate:"required"`
	Updates    map[string]any `json:"updates" validate:"required"`
}

// BatchUpdateItem represents a single update in a batch operation.
type BatchUpdateItem struct {
	Conditions map[string]any `json:"conditions" validate:"required"`
	Updates    map[string]any `json:"updates" validate:"required"`
}

// UpdateBatchRequest is the body for batch updating records.
type UpdateBatchRequest struct {
	BaseRequest
	Items []BatchUpdateItem `json:"items" validate:"required,min=1"`
}

// --- Upsert Request ---

// UpsertRequest is the body for upserting a record.
type UpsertRequest struct {
	BaseRequest
	Data            map[string]any `json:"data" validate:"required"`
	ConflictColumns []string       `json:"conflictColumns" validate:"required,min=1"`
}

// --- Delete Requests ---

// DeleteRequest is the body for deleting a record.
type DeleteRequest struct {
	BaseRequest
	Conditions map[string]any `json:"conditions" validate:"required"`
	HardDelete bool           `json:"hardDelete,omitempty"` // Bypass soft delete
}

// DeleteBatchRequest is the body for batch deleting records.
type DeleteBatchRequest struct {
	BaseRequest
	Conditions []map[string]any `json:"conditions" validate:"required,min=1"`
	HardDelete bool             `json:"hardDelete,omitempty"`
}

// --- Response Types ---

// ListResponse is the standard response for list operations.
// Note: This is kept for backward compatibility but the new APIResponse envelope is preferred.
type ListResponse struct {
	Result     any            `json:"result"`
	Pagination PaginationMeta `json:"pagination"`
}

// PaginationMeta contains pagination information.
type PaginationMeta struct {
	Total   int64 `json:"total"`
	Limit   int   `json:"limit"`
	Offset  int   `json:"offset"`
	HasMore bool  `json:"has_more"`
}

// RecordResponse wraps a single record response.
type RecordResponse struct {
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

// BatchResponse contains information about a batch operation.
type BatchResponse struct {
	Message      string `json:"message"`
	SuccessCount int    `json:"success_count"`
	FailureCount int    `json:"failure_count,omitempty"`
	Errors       []any  `json:"errors,omitempty"`
}

// --- Mixed Batch Operations ---

// OperationType defines the type of operation in a batch.
type OperationType string

const (
	OpCreate OperationType = "create"
	OpUpdate OperationType = "update"
	OpDelete OperationType = "delete"
	OpUpsert OperationType = "upsert"
	OpGet    OperationType = "get"
)

// BatchOperation represents a single operation in a mixed batch.
type BatchOperation struct {
	// Operation type: create, update, delete, upsert, get
	Operation OperationType `json:"operation" validate:"required,oneof=create update delete upsert get"`

	// ID is an optional client-provided identifier for tracking results
	ID string `json:"id,omitempty"`

	// Data is used for create/upsert operations
	Data map[string]any `json:"data,omitempty"`

	// Conditions is used for get/update/delete operations
	Conditions map[string]any `json:"conditions,omitempty"`

	// Updates is used for update operations
	Updates map[string]any `json:"updates,omitempty"`

	// ConflictColumns is used for upsert operations
	ConflictColumns []string `json:"conflictColumns,omitempty"`

	// HardDelete bypasses soft delete for delete operations
	HardDelete bool `json:"hardDelete,omitempty"`
}

// MixedBatchRequest is the body for executing mixed CRUD operations.
type MixedBatchRequest struct {
	BaseRequest

	// Operations is the list of operations to execute
	Operations []BatchOperation `json:"operations" validate:"required,min=1"`

	// Atomic runs all operations in a single transaction (all or nothing)
	Atomic bool `json:"atomic,omitempty"`

	// StopOnError stops processing if any operation fails (only applies when Atomic=false)
	StopOnError bool `json:"stopOnError,omitempty"`
}

// BatchOperationResult represents the result of a single operation.
type BatchOperationResult struct {
	// ID matches the client-provided ID from the request
	ID string `json:"id,omitempty"`

	// Index is the 0-based index of this operation in the request
	Index int `json:"index"`

	// Operation type that was executed
	Operation OperationType `json:"operation"`

	// Success indicates if this operation succeeded
	Success bool `json:"success"`

	// Data contains the result data (for create/get/upsert)
	Data any `json:"data,omitempty"`

	// Error contains error details if the operation failed
	Error *BatchOperationError `json:"error,omitempty"`
}

// BatchOperationError contains error details for a failed operation.
type BatchOperationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// MixedBatchResponse is the response for mixed batch operations.
type MixedBatchResponse struct {
	// TotalOperations is the total number of operations requested
	TotalOperations int `json:"total_operations"`

	// SuccessCount is the number of successful operations
	SuccessCount int `json:"success_count"`

	// FailureCount is the number of failed operations
	FailureCount int `json:"failure_count"`

	// Results contains the result of each operation in order
	Results []BatchOperationResult `json:"results"`

	// Atomic indicates if this was an atomic transaction
	Atomic bool `json:"atomic"`

	// RolledBack indicates if the transaction was rolled back (only for atomic)
	RolledBack bool `json:"rolled_back,omitempty"`
}
