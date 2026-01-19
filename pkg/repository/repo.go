package repository

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/finbox-in/crudkit/interfaces"
	"github.com/finbox-in/crudkit/pkg/config"
	crudErrors "github.com/finbox-in/crudkit/pkg/errors"
	"github.com/finbox-in/crudkit/pkg/models"
	"github.com/finbox-in/crudkit/pkg/validation"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines a generic repository for any struct type.
type Repository struct {
	db          *gorm.DB
	logger      interfaces.Logger
	metrics     interfaces.Metrics
	tracer      interfaces.Tracer
	auditLogger interfaces.AuditLogger
	config      *config.Config
}

// RepositoryOption is a functional option for configuring the Repository.
type RepositoryOption func(*Repository)

// NewRepository creates a new repository with the given options.
func NewRepository(db *gorm.DB, opts ...RepositoryOption) *Repository {
	r := &Repository{
		db:          db,
		logger:      &interfaces.NoOpLogger{},
		metrics:     &interfaces.NoOpMetrics{},
		tracer:      &interfaces.NoOpTracer{},
		auditLogger: &interfaces.NoOpAuditLogger{},
		config:      config.DefaultConfig(),
	}

	for _, opt := range opts {
		opt(r)
	}

	return r
}

// WithLogger sets the logger for the repository.
func WithLogger(logger interfaces.Logger) RepositoryOption {
	return func(r *Repository) {
		if logger != nil {
			r.logger = logger
		}
	}
}

// WithMetrics sets the metrics collector for the repository.
func WithMetrics(metrics interfaces.Metrics) RepositoryOption {
	return func(r *Repository) {
		if metrics != nil {
			r.metrics = metrics
		}
	}
}

// WithTracer sets the tracer for the repository.
func WithTracer(tracer interfaces.Tracer) RepositoryOption {
	return func(r *Repository) {
		if tracer != nil {
			r.tracer = tracer
		}
	}
}

// WithAuditLogger sets the audit logger for the repository.
func WithAuditLogger(auditLogger interfaces.AuditLogger) RepositoryOption {
	return func(r *Repository) {
		if auditLogger != nil {
			r.auditLogger = auditLogger
		}
	}
}

// WithConfig sets the configuration for the repository.
func WithConfig(cfg *config.Config) RepositoryOption {
	return func(r *Repository) {
		if cfg != nil {
			r.config = cfg
		}
	}
}

// WithTransaction runs a function within a database transaction.
func (r *Repository) WithTransaction(fn func(txRepo *Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		txRepo := &Repository{
			db:          tx,
			logger:      r.logger,
			metrics:     r.metrics,
			tracer:      r.tracer,
			auditLogger: r.auditLogger,
			config:      r.config,
		}
		return fn(txRepo)
	})
}

// DB returns the underlying gorm DB.
func (r *Repository) DB() *gorm.DB {
	return r.db
}

// --- Create Operations ---

// Create inserts a new record into the database.
func (r *Repository) Create(ctx context.Context, model any) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.Create")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "create",
		})
	}()

	// Execute BeforeCreateHook
	if hook, ok := model.(interfaces.BeforeCreateHook); ok {
		if err := hook.BeforeCreate(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "BeforeCreate hook failed", 500)
		}
	}

	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		r.logger.Errorf("Error creating record: %v", err)
		span.RecordError(err)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "create"})
		return crudErrors.NewDatabaseError("create", err)
	}

	// Execute AfterCreateHook
	if hook, ok := model.(interfaces.AfterCreateHook); ok {
		if err := hook.AfterCreate(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "AfterCreate hook failed", 500)
		}
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "create"})
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// CreateBatch inserts multiple records in a single transaction.
func (r *Repository) CreateBatch(ctx context.Context, models any) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.CreateBatch")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "create_batch",
		})
	}()

	// Validate batch size
	rv := reflect.ValueOf(models)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Slice {
		return crudErrors.NewBadRequestError("CreateBatch requires a slice")
	}

	batchSize := rv.Len()
	if batchSize > r.config.MaxBatchSize {
		return crudErrors.NewBatchTooLargeError(batchSize, r.config.MaxBatchSize)
	}

	// Execute in transaction with batching
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Execute hooks for each item
		for i := 0; i < rv.Len(); i++ {
			item := rv.Index(i).Addr().Interface()
			if hook, ok := item.(interfaces.BeforeCreateHook); ok {
				if err := hook.BeforeCreate(ctx, tx); err != nil {
					return err
				}
			}
		}

		// Batch insert
		if err := tx.CreateInBatches(models, 100).Error; err != nil {
			return err
		}

		// Execute after hooks
		for i := 0; i < rv.Len(); i++ {
			item := rv.Index(i).Addr().Interface()
			if hook, ok := item.(interfaces.AfterCreateHook); ok {
				if err := hook.AfterCreate(ctx, tx); err != nil {
					return err
				}
			}
		}

		return nil
	})

	if err != nil {
		r.logger.Errorf("Error in batch create: %v", err)
		span.RecordError(err)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "create_batch"})
		return crudErrors.NewDatabaseError("batch create", err)
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "create_batch"})
	span.SetAttribute("batch_size", batchSize)
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// --- Read Operations ---

// Get retrieves a single record based on conditions.
func (r *Repository) Get(ctx context.Context, model any, conditions map[string]any, opts ...QueryOption) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.Get")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "get",
		})
	}()

	// Validate field names
	if r.config.ValidateFields {
		if err := validation.ValidateConditionFields(conditions); err != nil {
			span.RecordError(err)
			return err
		}
	}

	query := r.db.WithContext(ctx).Model(model)
	query = applyQueryOptions(query, opts)
	query = query.Where(conditions)

	if err := query.First(model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return crudErrors.NewNotFoundError("Record")
		}
		r.logger.Errorf("Error retrieving record: %v", err)
		span.RecordError(err)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "get"})
		return crudErrors.NewDatabaseError("get", err)
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "get"})
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// GetAll retrieves multiple records with filtering, pagination, and ordering.
func (r *Repository) GetAll(ctx context.Context, model any, conditions map[string]any, filters []models.Filter, limit, offset int, orderBy string, opts ...QueryOption) (int64, error) {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.GetAll")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "get_all",
		})
	}()

	// Normalize limit
	limit = r.config.NormalizeLimit(limit)

	// Validate field names
	if r.config.ValidateFields {
		if err := validation.ValidateConditionFields(conditions); err != nil {
			span.RecordError(err)
			return 0, err
		}
	}

	query := r.db.WithContext(ctx).Model(model)

	// Apply conditions
	if len(conditions) > 0 {
		query = query.Where(conditions)
	}

	// Apply filters with operator validation
	for _, f := range filters {
		// Validate field name
		if r.config.ValidateFields && !validation.IsValidFieldName(f.Field) {
			return 0, crudErrors.NewInvalidFieldError(f.Field)
		}

		// Validate operator
		if !r.config.IsOperatorAllowed(f.Op) {
			return 0, crudErrors.NewInvalidOperatorError(f.Op)
		}

		// Handle special operators
		normalizedOp := strings.ToUpper(strings.TrimSpace(f.Op))
		switch normalizedOp {
		case "IN", "NOT IN":
			if normalizedOp == "IN" {
				query = query.Where(fmt.Sprintf("%s IN ?", f.Field), f.Value)
			} else {
				query = query.Where(fmt.Sprintf("%s NOT IN ?", f.Field), f.Value)
			}
		case "IS NULL":
			query = query.Where(fmt.Sprintf("%s IS NULL", f.Field))
		case "IS NOT NULL":
			query = query.Where(fmt.Sprintf("%s IS NOT NULL", f.Field))
		case "BETWEEN":
			// Expect value to be a slice/array of 2 elements
			rv := reflect.ValueOf(f.Value)
			if rv.Kind() == reflect.Slice && rv.Len() == 2 {
				query = query.Where(fmt.Sprintf("%s BETWEEN ? AND ?", f.Field), rv.Index(0).Interface(), rv.Index(1).Interface())
			} else {
				return 0, crudErrors.NewBadRequestError("BETWEEN operator requires exactly 2 values")
			}
		default:
			query = query.Where(fmt.Sprintf("%s %s ?", f.Field, f.Op), f.Value)
		}
	}

	// Apply query options (preloads, selects)
	query = applyQueryOptions(query, opts)

	// Count total (before pagination)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		r.logger.Errorf("Error counting records: %v", err)
		span.RecordError(err)
		return 0, crudErrors.NewDatabaseError("count", err)
	}

	// Apply pagination
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset >= 0 {
		query = query.Offset(offset)
	}

	// Apply ordering
	if orderBy != "" {
		query = query.Order(orderBy)
	}

	// Fetch results
	if err := query.Find(model).Error; err != nil {
		r.logger.Errorf("Error retrieving records: %v", err)
		span.RecordError(err)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "get_all"})
		return 0, crudErrors.NewDatabaseError("get all", err)
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "get_all"})
	span.SetAttribute("total", total)
	span.SetAttribute("limit", limit)
	span.SetAttribute("offset", offset)
	span.SetStatus(interfaces.SpanStatusOK, "")
	return total, nil
}

// --- Update Operations ---

// Update modifies an existing record.
func (r *Repository) Update(ctx context.Context, model any, updates map[string]any, conditions map[string]any, lock bool) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.Update")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "update",
		})
	}()

	if len(conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("update")
	}

	// Validate field names
	if r.config.ValidateFields {
		if err := validation.ValidateConditionFields(conditions); err != nil {
			span.RecordError(err)
			return err
		}
		for field := range updates {
			if !validation.IsValidFieldName(field) {
				return crudErrors.NewInvalidFieldError(field)
			}
		}
	}

	// Execute BeforeUpdateHook
	if hook, ok := model.(interfaces.BeforeUpdateHook); ok {
		if err := hook.BeforeUpdate(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "BeforeUpdate hook failed", 500)
		}
	}

	db := r.db.WithContext(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	result := db.Model(model).Where(conditions).Updates(updates)
	if result.Error != nil {
		r.logger.Errorf("Error updating record: %v", result.Error)
		span.RecordError(result.Error)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "update"})
		return crudErrors.NewDatabaseError("update", result.Error)
	}

	if result.RowsAffected == 0 {
		return crudErrors.NewNotFoundError("Record")
	}

	// Execute AfterUpdateHook
	if hook, ok := model.(interfaces.AfterUpdateHook); ok {
		if err := hook.AfterUpdate(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "AfterUpdate hook failed", 500)
		}
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "update"})
	span.SetAttribute("rows_affected", result.RowsAffected)
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// Upsert inserts or updates a record based on conflict columns.
func (r *Repository) Upsert(ctx context.Context, model any, conflictColumns []string) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.Upsert")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "upsert",
		})
	}()

	// Build conflict clause
	columns := make([]clause.Column, len(conflictColumns))
	for i, col := range conflictColumns {
		columns[i] = clause.Column{Name: col}
	}

	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   columns,
		DoUpdates: clause.AssignmentColumns(getStructFields(model)),
	}).Create(model).Error

	if err != nil {
		r.logger.Errorf("Error in upsert: %v", err)
		span.RecordError(err)
		r.metrics.IncCounter("crudkit_repository_errors_total", map[string]string{"operation": "upsert"})
		return crudErrors.NewDatabaseError("upsert", err)
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "upsert"})
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// --- Delete Operations ---

// Delete removes a record from the database.
func (r *Repository) Delete(ctx context.Context, model any, conditions map[string]any) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.Delete")
	defer span.End()

	start := time.Now()
	defer func() {
		r.metrics.ObserveHistogram("crudkit_repository_duration_seconds", time.Since(start).Seconds(), map[string]string{
			"operation": "delete",
		})
	}()

	if len(conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("delete")
	}

	// Validate field names
	if r.config.ValidateFields {
		if err := validation.ValidateConditionFields(conditions); err != nil {
			span.RecordError(err)
			return err
		}
	}

	// Execute BeforeDeleteHook
	if hook, ok := model.(interfaces.BeforeDeleteHook); ok {
		if err := hook.BeforeDelete(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "BeforeDelete hook failed", 500)
		}
	}

	// Check if model supports soft delete
	if r.config.EnableSoftDelete && hasSoftDelete(model) {
		// Soft delete
		result := r.db.WithContext(ctx).Model(model).Where(conditions).Update("deleted_at", time.Now())
		if result.Error != nil {
			r.logger.Errorf("Error soft deleting record: %v", result.Error)
			span.RecordError(result.Error)
			return crudErrors.NewDatabaseError("soft delete", result.Error)
		}
		if result.RowsAffected == 0 {
			return crudErrors.NewNotFoundError("Record")
		}
	} else {
		// Hard delete
		result := r.db.WithContext(ctx).Where(conditions).Delete(model)
		if result.Error != nil {
			r.logger.Errorf("Error deleting record: %v", result.Error)
			span.RecordError(result.Error)
			return crudErrors.NewDatabaseError("delete", result.Error)
		}
		if result.RowsAffected == 0 {
			return crudErrors.NewNotFoundError("Record")
		}
	}

	// Execute AfterDeleteHook
	if hook, ok := model.(interfaces.AfterDeleteHook); ok {
		if err := hook.AfterDelete(ctx, r.db); err != nil {
			span.RecordError(err)
			return crudErrors.WrapError(err, crudErrors.ErrCodeDatabase, "AfterDelete hook failed", 500)
		}
	}

	r.metrics.IncCounter("crudkit_repository_operations_total", map[string]string{"operation": "delete"})
	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// HardDelete permanently removes a record, bypassing soft delete.
func (r *Repository) HardDelete(ctx context.Context, model any, conditions map[string]any) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.HardDelete")
	defer span.End()

	if len(conditions) == 0 {
		return crudErrors.NewEmptyConditionsError("hard delete")
	}

	result := r.db.WithContext(ctx).Unscoped().Where(conditions).Delete(model)
	if result.Error != nil {
		r.logger.Errorf("Error hard deleting record: %v", result.Error)
		span.RecordError(result.Error)
		return crudErrors.NewDatabaseError("hard delete", result.Error)
	}

	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// DeleteBatch removes multiple records in a single transaction.
func (r *Repository) DeleteBatch(ctx context.Context, model any, conditionsList []map[string]any) error {
	ctx, span := r.tracer.StartSpan(ctx, "Repository.DeleteBatch")
	defer span.End()

	if len(conditionsList) > r.config.MaxBatchSize {
		return crudErrors.NewBatchTooLargeError(len(conditionsList), r.config.MaxBatchSize)
	}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, conditions := range conditionsList {
			if len(conditions) == 0 {
				continue
			}
			if err := tx.Where(conditions).Delete(model).Error; err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		r.logger.Errorf("Error in batch delete: %v", err)
		span.RecordError(err)
		return crudErrors.NewDatabaseError("batch delete", err)
	}

	span.SetStatus(interfaces.SpanStatusOK, "")
	return nil
}

// --- Query Options ---

// QueryOption is a functional option for customizing queries.
type QueryOption func(*gorm.DB) *gorm.DB

// WithPreload preloads a relationship.
func WithPreload(relation string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload(relation)
	}
}

// WithSelect selects specific fields.
func WithSelect(fields []string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		if len(fields) > 0 {
			return db.Select(fields)
		}
		return db
	}
}

// WithTrashed includes soft-deleted records.
func WithTrashed() QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Unscoped()
	}
}

// OnlyTrashed returns only soft-deleted records.
func OnlyTrashed() QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Unscoped().Where("deleted_at IS NOT NULL")
	}
}

func applyQueryOptions(db *gorm.DB, opts []QueryOption) *gorm.DB {
	for _, opt := range opts {
		db = opt(db)
	}
	return db
}

// --- Helper Functions ---

// hasSoftDelete checks if a model has a DeletedAt field.
func hasSoftDelete(model any) bool {
	t := reflect.TypeOf(model)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	_, found := t.FieldByName("DeletedAt")
	return found
}

// getStructFields returns the field names of a struct for upsert.
func getStructFields(model any) []string {
	t := reflect.TypeOf(model)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}

	var fields []string
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		// Skip unexported fields
		if !field.IsExported() {
			continue
		}
		// Get JSON tag or use field name
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" {
			name = field.Name
		}
		// Get GORM column name
		gormTag := field.Tag.Get("gorm")
		if strings.Contains(gormTag, "primaryKey") {
			continue // Skip primary key
		}
		fields = append(fields, name)
	}
	return fields
}
