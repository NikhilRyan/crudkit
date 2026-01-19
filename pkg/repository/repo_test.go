package repository_test

import (
	"context"
	"testing"

	"github.com/finbox-in/crudkit/pkg/config"
	"github.com/finbox-in/crudkit/pkg/models"
	"github.com/finbox-in/crudkit/pkg/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestModel for repository tests
type TestModel struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Age   int    `json:"age"`
}

func setupDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open DB: %v", err)
	}
	db.AutoMigrate(&TestModel{})
	return db
}

// --- Create Tests ---

func TestCreate_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	model := &TestModel{Name: "Test User", Email: "test@example.com"}
	err := repo.Create(ctx, model)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if model.ID == 0 {
		t.Error("Expected model ID to be set after create")
	}
}

func TestCreateBatch_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	models := []TestModel{
		{Name: "User 1", Email: "user1@example.com"},
		{Name: "User 2", Email: "user2@example.com"},
		{Name: "User 3", Email: "user3@example.com"},
	}

	err := repo.CreateBatch(ctx, &models)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify all were created
	var count int64
	db.Model(&TestModel{}).Count(&count)
	if count != 3 {
		t.Errorf("Expected 3 records, got %d", count)
	}
}

func TestCreateBatch_TooLarge(t *testing.T) {
	db := setupDB(t)
	cfg := config.NewConfig(config.WithMaxBatchSize(2))
	repo := repository.NewRepository(db, repository.WithConfig(cfg))
	ctx := context.Background()

	models := []TestModel{
		{Name: "User 1"},
		{Name: "User 2"},
		{Name: "User 3"},
	}

	err := repo.CreateBatch(ctx, &models)
	if err == nil {
		t.Error("Expected batch too large error")
	}
}

// --- Get Tests ---

func TestGet_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create first
	created := &TestModel{Name: "GetTest", Email: "get@example.com"}
	repo.Create(ctx, created)

	// Get by ID
	result := &TestModel{}
	err := repo.Get(ctx, result, map[string]any{"id": created.ID})

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if result.Name != "GetTest" {
		t.Errorf("Expected name 'GetTest', got '%s'", result.Name)
	}
}

func TestGet_NotFound(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	result := &TestModel{}
	err := repo.Get(ctx, result, map[string]any{"id": 99999})

	if err == nil {
		t.Error("Expected not found error")
	}
}

// --- GetAll Tests ---

func TestGetAll_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create some records
	for i := 0; i < 5; i++ {
		repo.Create(ctx, &TestModel{Name: "User", Email: "user@example.com", Age: 20 + i})
	}

	var results []TestModel
	total, err := repo.GetAll(ctx, &results, nil, nil, 10, 0, "")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if total != 5 {
		t.Errorf("Expected total=5, got %d", total)
	}

	if len(results) != 5 {
		t.Errorf("Expected 5 results, got %d", len(results))
	}
}

func TestGetAll_WithFilters(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create records with different ages
	ages := []int{18, 25, 30, 35, 40}
	for _, age := range ages {
		repo.Create(ctx, &TestModel{Name: "User", Email: "test@example.com", Age: age})
	}

	filters := []models.Filter{
		{Field: "age", Op: ">=", Value: 30},
	}

	var results []TestModel
	total, err := repo.GetAll(ctx, &results, nil, filters, 10, 0, "")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if total != 3 {
		t.Errorf("Expected total=3 (ages 30, 35, 40), got %d", total)
	}
}

func TestGetAll_WithPagination(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create 10 records
	for i := 0; i < 10; i++ {
		repo.Create(ctx, &TestModel{Name: "User", Email: "test@example.com"})
	}

	var results []TestModel
	total, err := repo.GetAll(ctx, &results, nil, nil, 3, 0, "")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if total != 10 {
		t.Errorf("Expected total=10, got %d", total)
	}

	if len(results) != 3 {
		t.Errorf("Expected 3 results (limit), got %d", len(results))
	}
}

func TestGetAll_WithOrdering(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create records with different ages
	ages := []int{30, 10, 50, 20, 40}
	for _, age := range ages {
		repo.Create(ctx, &TestModel{Name: "User", Email: "test@example.com", Age: age})
	}

	var results []TestModel
	_, err := repo.GetAll(ctx, &results, nil, nil, 10, 0, "age DESC")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if results[0].Age != 50 {
		t.Errorf("Expected first result age=50 (DESC order), got %d", results[0].Age)
	}
}

// --- Update Tests ---

func TestUpdate_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create first
	model := &TestModel{Name: "Original", Email: "original@example.com"}
	repo.Create(ctx, model)

	// Update
	err := repo.Update(ctx, &TestModel{}, map[string]any{"name": "Updated"}, map[string]any{"id": model.ID}, false)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify
	var result TestModel
	db.First(&result, model.ID)
	if result.Name != "Updated" {
		t.Errorf("Expected name 'Updated', got '%s'", result.Name)
	}
}

func TestUpdate_EmptyConditions(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	err := repo.Update(ctx, &TestModel{}, map[string]any{"name": "Test"}, nil, false)

	if err == nil {
		t.Error("Expected error for empty conditions")
	}
}

// --- Delete Tests ---

func TestDelete_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create first
	model := &TestModel{Name: "ToDelete", Email: "delete@example.com"}
	repo.Create(ctx, model)

	// Delete
	err := repo.Delete(ctx, &TestModel{}, map[string]any{"id": model.ID})

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify deleted
	var count int64
	db.Model(&TestModel{}).Where("id = ?", model.ID).Count(&count)
	if count != 0 {
		t.Error("Expected record to be deleted")
	}
}

func TestDelete_EmptyConditions(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	err := repo.Delete(ctx, &TestModel{}, nil)

	if err == nil {
		t.Error("Expected error for empty conditions")
	}
}

func TestDeleteBatch_Success(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	// Create records
	ids := []uint{}
	for i := 0; i < 3; i++ {
		model := &TestModel{Name: "BatchDelete", Email: "batch@example.com"}
		repo.Create(ctx, model)
		ids = append(ids, model.ID)
	}

	// Delete in batch
	conditions := make([]map[string]any, len(ids))
	for i, id := range ids {
		conditions[i] = map[string]any{"id": id}
	}

	err := repo.DeleteBatch(ctx, &TestModel{}, conditions)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify deleted
	var count int64
	db.Model(&TestModel{}).Where("name = ?", "BatchDelete").Count(&count)
	if count != 0 {
		t.Error("Expected all records to be deleted")
	}
}

// --- Upsert Tests ---

func TestUpsert_Insert(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	model := &TestModel{Name: "Upsert New", Email: "upsert@example.com"}
	err := repo.Upsert(ctx, model, []string{"email"})

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify inserted
	var count int64
	db.Model(&TestModel{}).Where("email = ?", "upsert@example.com").Count(&count)
	if count != 1 {
		t.Errorf("Expected 1 record, got %d", count)
	}
}

// --- Transaction Tests ---

func TestWithTransaction_Commit(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	err := repo.WithTransaction(func(txRepo *repository.Repository) error {
		return txRepo.Create(ctx, &TestModel{Name: "TxTest", Email: "tx@example.com"})
	})

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify committed
	var count int64
	db.Model(&TestModel{}).Where("name = ?", "TxTest").Count(&count)
	if count != 1 {
		t.Error("Expected transaction to be committed")
	}
}

func TestWithTransaction_Rollback(t *testing.T) {
	db := setupDB(t)
	repo := repository.NewRepository(db)
	ctx := context.Background()

	err := repo.WithTransaction(func(txRepo *repository.Repository) error {
		txRepo.Create(ctx, &TestModel{Name: "TxRollback", Email: "rollback@example.com"})
		return gorm.ErrInvalidTransaction // Force rollback
	})

	if err == nil {
		t.Error("Expected error from transaction")
	}

	// Verify rolled back
	var count int64
	db.Model(&TestModel{}).Where("name = ?", "TxRollback").Count(&count)
	if count != 0 {
		t.Error("Expected transaction to be rolled back")
	}
}
