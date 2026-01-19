package repository_test

import (
	"context"
	"testing"

	"github.com/finbox-in/crudkit/pkg/config"
	"github.com/finbox-in/crudkit/pkg/errors"
	"github.com/finbox-in/crudkit/pkg/models"
	"github.com/finbox-in/crudkit/pkg/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// SecurityTestModel for security tests
type SecurityTestModel struct {
	ID   uint   `gorm:"primaryKey" json:"id"`
	Name string `json:"name"`
}

func setupSecurityDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open DB: %v", err)
	}
	db.AutoMigrate(&SecurityTestModel{})
	return db
}

// --- SQL Injection Prevention Tests ---

func TestOperatorValidation_ValidOperators(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create a test record
	repo.Create(ctx, &SecurityTestModel{Name: "Test"})

	validOperators := []string{"=", "!=", ">", "<", ">=", "<=", "LIKE", "IN", "NOT IN"}

	for _, op := range validOperators {
		filters := []models.Filter{
			{Field: "id", Op: op, Value: 1},
		}

		var results []SecurityTestModel
		_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

		// For IN/NOT IN we need array value, but the important thing is operator validation passes
		// The query might fail for other reasons but not due to invalid operator
		if err != nil {
			if apiErr, ok := err.(*errors.APIError); ok && apiErr.Code == errors.ErrCodeInvalidOperator {
				t.Errorf("Operator %s should be valid but was rejected", op)
			}
		}
	}
}

func TestOperatorValidation_InvalidOperators(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	invalidOperators := []string{
		"DROP TABLE",
		"; DELETE FROM",
		"1=1; --",
		"OR 1=1",
		"UNION SELECT",
		"<script>",
	}

	for _, op := range invalidOperators {
		filters := []models.Filter{
			{Field: "id", Op: op, Value: 1},
		}

		var results []SecurityTestModel
		_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

		if err == nil {
			t.Errorf("Expected invalid operator error for '%s'", op)
		}

		if apiErr, ok := err.(*errors.APIError); ok {
			if apiErr.Code != errors.ErrCodeInvalidOperator {
				t.Errorf("Expected INVALID_OPERATOR error for '%s', got %s", op, apiErr.Code)
			}
		}
	}
}

func TestFieldNameValidation_ValidFields(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	repo.Create(ctx, &SecurityTestModel{Name: "Test"})

	validFields := []string{"id", "name", "user_id", "field123", "_private"}

	for _, field := range validFields {
		filters := []models.Filter{
			{Field: field, Op: "=", Value: 1},
		}

		var results []SecurityTestModel
		_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

		// The query might fail because field doesn't exist, but not due to invalid field name
		if err != nil {
			if apiErr, ok := err.(*errors.APIError); ok && apiErr.Code == errors.ErrCodeInvalidField {
				t.Errorf("Field name '%s' should be valid but was rejected", field)
			}
		}
	}
}

func TestFieldNameValidation_InvalidFields(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	invalidFields := []string{
		"id; DROP TABLE users;",
		"id--",
		"1=1",
		"name'",
		"id OR 1=1",
		"field.subfield", // No dots allowed
		"SELECT *",
	}

	for _, field := range invalidFields {
		filters := []models.Filter{
			{Field: field, Op: "=", Value: 1},
		}

		var results []SecurityTestModel
		_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

		if err == nil {
			t.Errorf("Expected invalid field error for '%s'", field)
			continue
		}

		if apiErr, ok := err.(*errors.APIError); ok {
			if apiErr.Code != errors.ErrCodeInvalidField {
				t.Errorf("Expected INVALID_FIELD error for '%s', got %s", field, apiErr.Code)
			}
		}
	}
}

func TestConditionFieldValidation(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Invalid field in conditions
	invalidConditions := map[string]any{
		"id; DROP TABLE": 1,
	}

	result := &SecurityTestModel{}
	err := repo.Get(ctx, result, invalidConditions)

	if err == nil {
		t.Error("Expected invalid field error for malicious condition key")
	}

	if apiErr, ok := err.(*errors.APIError); ok {
		if apiErr.Code != errors.ErrCodeInvalidField {
			t.Errorf("Expected INVALID_FIELD error, got %s", apiErr.Code)
		}
	}
}

func TestUpdateFieldValidation(t *testing.T) {
	db := setupSecurityDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create a record
	repo.Create(ctx, &SecurityTestModel{Name: "Original"})

	// Try to update with malicious field name
	err := repo.Update(ctx, &SecurityTestModel{},
		map[string]any{"name; DROP TABLE": "Hacked"},
		map[string]any{"id": 1},
		false,
	)

	if err == nil {
		t.Error("Expected invalid field error for malicious update key")
	}

	if apiErr, ok := err.(*errors.APIError); ok {
		if apiErr.Code != errors.ErrCodeInvalidField {
			t.Errorf("Expected INVALID_FIELD error, got %s", apiErr.Code)
		}
	}
}

// --- Custom Operator Allowlist Tests ---

func TestCustomOperatorAllowlist(t *testing.T) {
	db := setupSecurityDB(t)

	// Only allow = and LIKE
	cfg := config.NewConfig(config.WithAllowedOperators([]string{"=", "LIKE"}))
	repo := repository.NewRepository(db, repository.WithConfig(cfg))
	ctx := context.Background()

	repo.Create(ctx, &SecurityTestModel{Name: "Test"})

	// >= should be rejected with custom config
	filters := []models.Filter{
		{Field: "id", Op: ">=", Value: 1},
	}

	var results []SecurityTestModel
	_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

	if err == nil {
		t.Error("Expected invalid operator error for '>=' with restricted allowlist")
	}
}

// --- Field Validation Disabled Tests ---

func TestFieldValidationDisabled(t *testing.T) {
	db := setupSecurityDB(t)

	// Disable field validation (not recommended in production!)
	cfg := config.DefaultConfig()
	cfg.ValidateFields = false
	repo := repository.NewRepository(db, repository.WithConfig(cfg))
	ctx := context.Background()

	repo.Create(ctx, &SecurityTestModel{Name: "Test"})

	// This would normally be rejected, but validation is disabled
	// Note: The query will still fail at DB level, but not due to our validation
	filters := []models.Filter{
		{Field: "nonexistent_field", Op: "=", Value: 1},
	}

	var results []SecurityTestModel
	_, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

	// Should get a database error, not a validation error
	if err != nil {
		if apiErr, ok := err.(*errors.APIError); ok {
			if apiErr.Code == errors.ErrCodeInvalidField {
				t.Error("Field validation should be disabled")
			}
		}
	}
}
