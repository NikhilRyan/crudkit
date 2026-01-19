package controller_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/finbox-in/crudkit/pkg/controller"
	"github.com/finbox-in/crudkit/pkg/registry"
	"github.com/finbox-in/crudkit/pkg/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestUser model for testing
type TestUser struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Name  string `json:"name" validate:"required"`
	Email string `json:"email" validate:"required,email"`
	Age   int    `json:"age"`
}

// TestProduct model for batch testing
type TestProduct struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	SKU   string `json:"sku" validate:"required"`
	Name  string `json:"name" validate:"required"`
	Price int    `json:"price" validate:"min=0"`
}

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open DB: %v", err)
	}
	db.AutoMigrate(&TestUser{}, &TestProduct{})
	return db
}

func setupHandler(t *testing.T, db *gorm.DB) *controller.Handler {
	reg := registry.NewRegistry()
	reg.Register("TestUser", func() any { return &TestUser{} })
	reg.Register("TestProduct", func() any { return &TestProduct{} })

	repo := repository.NewRepository(db)
	return controller.NewHandler(repo, reg)
}

// --- Create Tests ---

func TestHandleCreate_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	payload := map[string]any{
		"modelName": "TestUser",
		"data": map[string]any{
			"name":  "Alice",
			"email": "alice@example.com",
		},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/create", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleCreate(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify response structure
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if success, ok := resp["success"].(bool); !ok || !success {
		t.Errorf("Expected success=true, got %v", resp["success"])
	}
}

func TestHandleCreate_ValidationError(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	// Missing email
	payload := map[string]any{
		"modelName": "TestUser",
		"data": map[string]any{
			"name": "Bob",
		},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/create", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleCreate(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for validation error, got %d", w.Code)
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["success"] != false {
		t.Errorf("Expected success=false for validation error")
	}
}

func TestHandleCreate_UnknownModel(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	payload := map[string]any{
		"modelName": "UnknownModel",
		"data":      map[string]any{"name": "Test"},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/create", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleCreate(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for unknown model, got %d", w.Code)
	}
}

// --- Get Tests ---

func TestHandleGet_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)
	repo := repository.NewRepository(db)

	// Create a user first
	user := &TestUser{Name: "Charlie", Email: "charlie@example.com"}
	repo.Create(context.Background(), user)

	payload := map[string]any{
		"modelName":  "TestUser",
		"conditions": map[string]any{"id": user.ID},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/get", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleGet(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
}

func TestHandleGet_NotFound(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	payload := map[string]any{
		"modelName":  "TestUser",
		"conditions": map[string]any{"id": 99999},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/get", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleGet(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

// --- List Tests ---

func TestHandleList_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)
	repo := repository.NewRepository(db)

	// Create some users
	for i := 0; i < 5; i++ {
		user := &TestUser{
			Name:  "User" + string(rune('A'+i)),
			Email: "user" + string(rune('a'+i)) + "@example.com",
		}
		repo.Create(context.Background(), user)
	}

	payload := map[string]any{
		"modelName": "TestUser",
		"limit":     10,
		"offset":    0,
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/list", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleList(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)

	meta, ok := resp["meta"].(map[string]any)
	if !ok {
		t.Fatalf("Expected meta in response")
	}

	pagination, ok := meta["pagination"].(map[string]any)
	if !ok {
		t.Fatalf("Expected pagination in meta")
	}

	if total, ok := pagination["total"].(float64); !ok || total < 5 {
		t.Errorf("Expected total >= 5, got %v", pagination["total"])
	}
}

func TestHandleList_WithFilters(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)
	repo := repository.NewRepository(db)

	// Create users with different ages
	users := []TestUser{
		{Name: "Young", Email: "young@example.com", Age: 20},
		{Name: "Middle", Email: "middle@example.com", Age: 35},
		{Name: "Senior", Email: "senior@example.com", Age: 50},
	}
	for _, u := range users {
		repo.Create(context.Background(), &u)
	}

	payload := map[string]any{
		"modelName": "TestUser",
		"filters": []map[string]any{
			{"field": "age", "op": ">=", "value": 30},
		},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/list", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleList(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

// --- Update Tests ---

func TestHandleUpdate_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)
	repo := repository.NewRepository(db)

	// Create a user first
	user := &TestUser{Name: "Dave", Email: "dave@example.com"}
	repo.Create(context.Background(), user)

	payload := map[string]any{
		"modelName":  "TestUser",
		"conditions": map[string]any{"id": user.ID},
		"updates":    map[string]any{"name": "David"},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/update", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleUpdate(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
}

// --- Delete Tests ---

func TestHandleDelete_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)
	repo := repository.NewRepository(db)

	// Create a user first
	user := &TestUser{Name: "Eve", Email: "eve@example.com"}
	repo.Create(context.Background(), user)

	payload := map[string]any{
		"modelName":  "TestUser",
		"conditions": map[string]any{"id": user.ID},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/delete", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleDelete(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
}

// --- Batch Create Tests ---

func TestHandleCreateBatch_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	payload := map[string]any{
		"modelName": "TestProduct",
		"data": []map[string]any{
			{"sku": "SKU001", "name": "Product 1", "price": 100},
			{"sku": "SKU002", "name": "Product 2", "price": 200},
			{"sku": "SKU003", "name": "Product 3", "price": 300},
		},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/batch/create", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleCreateBatch(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)

	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatalf("Expected data in response")
	}

	if count, ok := data["success_count"].(float64); !ok || count != 3 {
		t.Errorf("Expected success_count=3, got %v", data["success_count"])
	}
}

// --- Health Check Tests ---

func TestHandleHealth(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	handler.HandleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)

	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatalf("Expected data in response")
	}

	if status := data["status"]; status != "healthy" {
		t.Errorf("Expected status=healthy, got %v", status)
	}
}

func TestHandleReady(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	w := httptest.NewRecorder()

	handler.HandleReady(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

// --- Response Format Tests ---

func TestResponseEnvelope_Success(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	handler.HandleHealth(w, req)

	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Check required fields
	if _, ok := resp["success"]; !ok {
		t.Error("Response missing 'success' field")
	}
	if _, ok := resp["meta"]; !ok {
		t.Error("Response missing 'meta' field")
	}

	meta := resp["meta"].(map[string]any)
	if _, ok := meta["timestamp"]; !ok {
		t.Error("Meta missing 'timestamp' field")
	}
}

func TestResponseEnvelope_Error(t *testing.T) {
	db := setupTestDB(t)
	handler := setupHandler(t, db)

	// Request unknown model
	payload := map[string]any{
		"modelName":  "UnknownModel",
		"conditions": map[string]any{"id": 1},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/get", bytes.NewBuffer(body))
	w := httptest.NewRecorder()

	handler.HandleGet(w, req)

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["success"] != false {
		t.Error("Expected success=false for error response")
	}

	errPayload, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatal("Response missing 'error' field")
	}

	if _, ok := errPayload["code"]; !ok {
		t.Error("Error payload missing 'code' field")
	}
	if _, ok := errPayload["message"]; !ok {
		t.Error("Error payload missing 'message' field")
	}
}
