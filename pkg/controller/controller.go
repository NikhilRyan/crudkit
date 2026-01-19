package controller

import (
	"encoding/json"
	stderrors "errors"
	"net/http"
	"time"

	"github.com/finbox-in/crudkit/interfaces"
	"github.com/finbox-in/crudkit/pkg/config"
	crudErrors "github.com/finbox-in/crudkit/pkg/errors"
	"github.com/finbox-in/crudkit/pkg/models"
	"github.com/finbox-in/crudkit/pkg/registry"
	"github.com/finbox-in/crudkit/pkg/repository"
	"github.com/finbox-in/crudkit/pkg/validation"
)

// Handler manages the HTTP endpoints for CRUD operations.
type Handler struct {
	repo          *repository.Repository
	registry      *registry.ModelRegistry
	logger        interfaces.Logger
	accessControl interfaces.AccessControl
	validator     *validation.Validator
	config        *config.Config
	idGenerator   IDGenerator
	middlewares   []Middleware
}

// HandlerOption is a functional option for configuring the Handler.
type HandlerOption func(*Handler)

// NewHandler creates a new CRUD handler with the given options.
func NewHandler(repo *repository.Repository, reg *registry.ModelRegistry, opts ...HandlerOption) *Handler {
	h := &Handler{
		repo:          repo,
		registry:      reg,
		logger:        &interfaces.NoOpLogger{},
		accessControl: &interfaces.AllowAllAccess{},
		validator:     validation.NewValidator(),
		config:        config.DefaultConfig(),
		idGenerator:   SimpleIDGenerator,
		middlewares:   []Middleware{},
	}

	for _, opt := range opts {
		opt(h)
	}

	return h
}

// WithHandlerLogger sets the logger for the handler.
func WithHandlerLogger(logger interfaces.Logger) HandlerOption {
	return func(h *Handler) {
		if logger != nil {
			h.logger = logger
		}
	}
}

// WithAccessControl sets the access control for the handler.
func WithAccessControl(ac interfaces.AccessControl) HandlerOption {
	return func(h *Handler) {
		if ac != nil {
			h.accessControl = ac
		}
	}
}

// WithHandlerConfig sets the configuration for the handler.
func WithHandlerConfig(cfg *config.Config) HandlerOption {
	return func(h *Handler) {
		if cfg != nil {
			h.config = cfg
		}
	}
}

// WithIDGenerator sets a custom ID generator.
func WithIDGenerator(gen IDGenerator) HandlerOption {
	return func(h *Handler) {
		if gen != nil {
			h.idGenerator = gen
		}
	}
}

// Use adds middleware to the handler.
func (h *Handler) Use(middlewares ...Middleware) {
	h.middlewares = append(h.middlewares, middlewares...)
}

// --- Helper Methods ---

func (h *Handler) getRequestID(r *http.Request) string {
	if id := GetRequestID(r.Context()); id != "" {
		return id
	}
	if h.config.EnableRequestID {
		return h.idGenerator()
	}
	return ""
}

func (h *Handler) decodeJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return crudErrors.NewBadRequestError("Invalid JSON body: " + err.Error())
	}
	return nil
}

func (h *Handler) validateStruct(r *http.Request, v any) error {
	return h.validator.StructCtx(r.Context(), v)
}

// --- CRUD Handlers ---

// HandleGet handles fetching a single record.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.GetRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessRead); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	model, err := h.registry.NewInstance(req.ModelName)
	if err != nil {
		rw.Error(crudErrors.NewUnknownModelError(req.ModelName))
		return
	}

	// Build query options
	var opts []repository.QueryOption
	if len(req.Fields) > 0 {
		opts = append(opts, repository.WithSelect(req.Fields))
	}
	for _, rel := range req.Preload {
		opts = append(opts, repository.WithPreload(rel))
	}

	if err := h.repo.Get(r.Context(), model, req.Conditions, opts...); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusOK, model)
}

// HandleList handles fetching multiple records.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.ListRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessList); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	model, err := h.registry.NewInstance(req.ModelName)
	if err != nil {
		rw.Error(crudErrors.NewUnknownModelError(req.ModelName))
		return
	}

	resultSlicePtr, err := registry.NewModelSlicePointer(model)
	if err != nil {
		rw.Error(crudErrors.NewInternalError(err.Error()))
		return
	}

	// Build query options
	var opts []repository.QueryOption
	if len(req.Fields) > 0 {
		opts = append(opts, repository.WithSelect(req.Fields))
	}
	for _, rel := range req.Preload {
		opts = append(opts, repository.WithPreload(rel))
	}

	// Normalize limit
	limit := h.config.NormalizeLimit(req.Limit)

	total, err := h.repo.GetAll(r.Context(), resultSlicePtr, req.Conditions, req.Filters, limit, req.Offset, req.OrderBy, opts...)
	if err != nil {
		rw.Error(err)
		return
	}

	rw.SuccessWithPagination(http.StatusOK, resultSlicePtr, total, limit, req.Offset)
}

// HandleCreate handles creating a new record.
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.CreateRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessCreate); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	modelInstance, err := h.registry.DecodeModelData(req.ModelName, req.Data)
	if err != nil {
		rw.Error(crudErrors.NewBadRequestError("Data decoding error: " + err.Error()))
		return
	}

	// Validate the model
	if err := h.validateStruct(r, modelInstance); err != nil {
		rw.Error(err)
		return
	}

	if err := h.repo.Create(r.Context(), modelInstance); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusCreated, models.RecordResponse{
		Message: "Record created successfully",
		Data:    modelInstance,
	})
}

// HandleCreateBatch handles batch creating records.
func (h *Handler) HandleCreateBatch(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.CreateBatchRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessCreate); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	// Decode all items
	slicePtr, err := h.registry.DecodeModelSlice(req.ModelName, req.Data)
	if err != nil {
		rw.Error(crudErrors.NewBadRequestError("Data decoding error: " + err.Error()))
		return
	}

	if err := h.repo.CreateBatch(r.Context(), slicePtr); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusCreated, models.BatchResponse{
		Message:      "Batch create completed successfully",
		SuccessCount: len(req.Data),
	})
}

// HandleUpdate handles updating a record.
func (h *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.UpdateRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessUpdate); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	model, err := h.registry.NewInstance(req.ModelName)
	if err != nil {
		rw.Error(crudErrors.NewUnknownModelError(req.ModelName))
		return
	}

	if err := h.repo.Update(r.Context(), model, req.Updates, req.Conditions, false); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusOK, models.RecordResponse{
		Message: "Record updated successfully",
	})
}

// HandleUpsert handles upsert operations.
func (h *Handler) HandleUpsert(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.UpsertRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessCreate); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	modelInstance, err := h.registry.DecodeModelData(req.ModelName, req.Data)
	if err != nil {
		rw.Error(crudErrors.NewBadRequestError("Data decoding error: " + err.Error()))
		return
	}

	if err := h.repo.Upsert(r.Context(), modelInstance, req.ConflictColumns); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusOK, models.RecordResponse{
		Message: "Upsert completed successfully",
		Data:    modelInstance,
	})
}

// HandleDelete handles deleting a record.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.DeleteRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessDelete); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	model, err := h.registry.NewInstance(req.ModelName)
	if err != nil {
		rw.Error(crudErrors.NewUnknownModelError(req.ModelName))
		return
	}

	if req.HardDelete {
		if err := h.repo.HardDelete(r.Context(), model, req.Conditions); err != nil {
			rw.Error(err)
			return
		}
	} else {
		if err := h.repo.Delete(r.Context(), model, req.Conditions); err != nil {
			rw.Error(err)
			return
		}
	}

	rw.Success(http.StatusOK, models.RecordResponse{
		Message: "Record deleted successfully",
	})
}

// HandleDeleteBatch handles batch delete operations.
func (h *Handler) HandleDeleteBatch(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.DeleteBatchRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	if err := h.accessControl.CheckAccess(r.Context(), req.ModelName, interfaces.AccessDelete); err != nil {
		rw.Error(crudErrors.NewForbiddenError("Access denied"))
		return
	}

	model, err := h.registry.NewInstance(req.ModelName)
	if err != nil {
		rw.Error(crudErrors.NewUnknownModelError(req.ModelName))
		return
	}

	if err := h.repo.DeleteBatch(r.Context(), model, req.Conditions); err != nil {
		rw.Error(err)
		return
	}

	rw.Success(http.StatusOK, models.BatchResponse{
		Message:      "Batch delete completed successfully",
		SuccessCount: len(req.Conditions),
	})
}

// HandleListModels returns a list of all registered models.
func (h *Handler) HandleListModels(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	modelList := h.registry.GetModelList()
	rw.Success(http.StatusOK, map[string]any{"models": modelList})
}

// --- Health Check Handlers ---

// HandleHealth returns basic health status.
func (h *Handler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	rw.Success(http.StatusOK, map[string]any{
		"status":    "healthy",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

// HandleReady checks if the service is ready (including DB).
func (h *Handler) HandleReady(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	// Check database connectivity
	sqlDB, err := h.repo.DB().DB()
	if err != nil {
		rw.Error(crudErrors.NewInternalError("Database connection unavailable"))
		return
	}

	if err := sqlDB.Ping(); err != nil {
		rw.Error(crudErrors.NewInternalError("Database ping failed"))
		return
	}

	rw.Success(http.StatusOK, map[string]any{
		"status":   "ready",
		"database": "connected",
	})
}

// HandleMixedBatch handles mixed CRUD operations in a single request.
func (h *Handler) HandleMixedBatch(w http.ResponseWriter, r *http.Request) {
	requestID := h.getRequestID(r)
	rw := NewResponseWriter(w, requestID)

	var req models.MixedBatchRequest
	if err := h.decodeJSON(r, &req); err != nil {
		rw.Error(err)
		return
	}

	// Validate batch size
	if len(req.Operations) > h.config.MaxBatchSize {
		rw.Error(crudErrors.NewBatchTooLargeError(len(req.Operations), h.config.MaxBatchSize))
		return
	}

	results := make([]models.BatchOperationResult, 0, len(req.Operations))
	successCount := 0
	failureCount := 0
	rolledBack := false

	// Execute operations
	executeOps := func(repo *repository.Repository) error {
		for i, op := range req.Operations {
			result := models.BatchOperationResult{
				ID:        op.ID,
				Index:     i,
				Operation: op.Operation,
			}

			var opErr error

			switch op.Operation {
			case models.OpCreate:
				opErr = h.executeBatchCreate(r, repo, req.ModelName, op, &result)
			case models.OpUpdate:
				opErr = h.executeBatchUpdate(r, repo, req.ModelName, op, &result)
			case models.OpDelete:
				opErr = h.executeBatchDelete(r, repo, req.ModelName, op, &result)
			case models.OpUpsert:
				opErr = h.executeBatchUpsert(r, repo, req.ModelName, op, &result)
			case models.OpGet:
				opErr = h.executeBatchGet(r, repo, req.ModelName, op, &result)
			default:
				opErr = crudErrors.NewBadRequestError("Unknown operation: " + string(op.Operation))
			}

			if opErr != nil {
				result.Success = false
				result.Error = h.convertToOperationError(opErr)
				failureCount++

				if req.Atomic {
					results = append(results, result)
					return opErr // Rollback transaction
				}

				if req.StopOnError {
					results = append(results, result)
					break
				}
			} else {
				result.Success = true
				successCount++
			}

			results = append(results, result)
		}
		return nil
	}

	if req.Atomic {
		err := h.repo.WithTransaction(func(txRepo *repository.Repository) error {
			return executeOps(txRepo)
		})
		if err != nil {
			rolledBack = true
		}
	} else {
		executeOps(h.repo)
	}

	response := models.MixedBatchResponse{
		TotalOperations: len(req.Operations),
		SuccessCount:    successCount,
		FailureCount:    failureCount,
		Results:         results,
		Atomic:          req.Atomic,
		RolledBack:      rolledBack,
	}

	rw.Success(http.StatusOK, response)
}

// executeBatchCreate handles a create operation within a batch.
func (h *Handler) executeBatchCreate(r *http.Request, repo *repository.Repository, modelName string, op models.BatchOperation, result *models.BatchOperationResult) error {
	if err := h.accessControl.CheckAccess(r.Context(), modelName, interfaces.AccessCreate); err != nil {
		return crudErrors.NewForbiddenError("Access denied for create")
	}

	modelInstance, err := h.registry.DecodeModelData(modelName, op.Data)
	if err != nil {
		return crudErrors.NewBadRequestError("Data decoding error: " + err.Error())
	}

	if err := h.validateStruct(r, modelInstance); err != nil {
		return err
	}

	if err := repo.Create(r.Context(), modelInstance); err != nil {
		return err
	}

	result.Data = modelInstance
	return nil
}

// executeBatchUpdate handles an update operation within a batch.
func (h *Handler) executeBatchUpdate(r *http.Request, repo *repository.Repository, modelName string, op models.BatchOperation, result *models.BatchOperationResult) error {
	if err := h.accessControl.CheckAccess(r.Context(), modelName, interfaces.AccessUpdate); err != nil {
		return crudErrors.NewForbiddenError("Access denied for update")
	}

	if len(op.Conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("update")
	}

	model, err := h.registry.NewInstance(modelName)
	if err != nil {
		return crudErrors.NewUnknownModelError(modelName)
	}

	return repo.Update(r.Context(), model, op.Updates, op.Conditions, false)
}

// executeBatchDelete handles a delete operation within a batch.
func (h *Handler) executeBatchDelete(r *http.Request, repo *repository.Repository, modelName string, op models.BatchOperation, result *models.BatchOperationResult) error {
	if err := h.accessControl.CheckAccess(r.Context(), modelName, interfaces.AccessDelete); err != nil {
		return crudErrors.NewForbiddenError("Access denied for delete")
	}

	if len(op.Conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("delete")
	}

	model, err := h.registry.NewInstance(modelName)
	if err != nil {
		return crudErrors.NewUnknownModelError(modelName)
	}

	if op.HardDelete {
		return repo.HardDelete(r.Context(), model, op.Conditions)
	}
	return repo.Delete(r.Context(), model, op.Conditions)
}

// executeBatchUpsert handles an upsert operation within a batch.
func (h *Handler) executeBatchUpsert(r *http.Request, repo *repository.Repository, modelName string, op models.BatchOperation, result *models.BatchOperationResult) error {
	if err := h.accessControl.CheckAccess(r.Context(), modelName, interfaces.AccessCreate); err != nil {
		return crudErrors.NewForbiddenError("Access denied for upsert")
	}

	if len(op.ConflictColumns) == 0 {
		return crudErrors.NewBadRequestError("conflictColumns required for upsert")
	}

	modelInstance, err := h.registry.DecodeModelData(modelName, op.Data)
	if err != nil {
		return crudErrors.NewBadRequestError("Data decoding error: " + err.Error())
	}

	if err := repo.Upsert(r.Context(), modelInstance, op.ConflictColumns); err != nil {
		return err
	}

	result.Data = modelInstance
	return nil
}

// executeBatchGet handles a get operation within a batch.
func (h *Handler) executeBatchGet(r *http.Request, repo *repository.Repository, modelName string, op models.BatchOperation, result *models.BatchOperationResult) error {
	if err := h.accessControl.CheckAccess(r.Context(), modelName, interfaces.AccessRead); err != nil {
		return crudErrors.NewForbiddenError("Access denied for get")
	}

	if len(op.Conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("get")
	}

	model, err := h.registry.NewInstance(modelName)
	if err != nil {
		return crudErrors.NewUnknownModelError(modelName)
	}

	if err := repo.Get(r.Context(), model, op.Conditions); err != nil {
		return err
	}

	result.Data = model
	return nil
}

// convertToOperationError converts an error to BatchOperationError.
func (h *Handler) convertToOperationError(err error) *models.BatchOperationError {
	var apiErr *crudErrors.APIError
	if stderrors.As(err, &apiErr) {
		return &models.BatchOperationError{
			Code:    string(apiErr.Code),
			Message: apiErr.Message,
			Details: apiErr.Details,
		}
	}
	return &models.BatchOperationError{
		Code:    "INTERNAL_ERROR",
		Message: err.Error(),
	}
}

// --- Route Registration ---

// wrapHandler applies middleware to a handler function.
func (h *Handler) wrapHandler(handlerFunc http.HandlerFunc) http.Handler {
	var handler http.Handler = handlerFunc

	// Apply handler-specific middleware
	for i := len(h.middlewares) - 1; i >= 0; i-- {
		handler = h.middlewares[i](handler)
	}

	return handler
}

// RegisterRoutes registers the standard CRUD routes onto a ServeMux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// Health endpoints
	mux.Handle("/health", h.wrapHandler(h.HandleHealth))
	mux.Handle("/ready", h.wrapHandler(h.HandleReady))

	// CRUD endpoints
	mux.Handle("/api/get", h.wrapHandler(h.HandleGet))
	mux.Handle("/api/list", h.wrapHandler(h.HandleList))
	mux.Handle("/api/create", h.wrapHandler(h.HandleCreate))
	mux.Handle("/api/update", h.wrapHandler(h.HandleUpdate))
	mux.Handle("/api/delete", h.wrapHandler(h.HandleDelete))
	mux.Handle("/api/upsert", h.wrapHandler(h.HandleUpsert))
	mux.Handle("/api/models", h.wrapHandler(h.HandleListModels))

	// Batch endpoints
	mux.Handle("/api/batch", h.wrapHandler(h.HandleMixedBatch))
	mux.Handle("/api/batch/create", h.wrapHandler(h.HandleCreateBatch))
	mux.Handle("/api/batch/delete", h.wrapHandler(h.HandleDeleteBatch))
}

// RegisterRoutesWithMiddleware registers routes with additional middleware.
func (h *Handler) RegisterRoutesWithMiddleware(mux *http.ServeMux, middlewares ...Middleware) {
	// Add the new middleware
	originalMiddlewares := h.middlewares
	h.middlewares = append(middlewares, h.middlewares...)

	h.RegisterRoutes(mux)

	// Restore original middlewares
	h.middlewares = originalMiddlewares
}
