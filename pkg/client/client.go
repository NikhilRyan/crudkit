package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/finbox-in/crudkit/pkg/models"
)

// Client is the Go client for interacting with CRUDKit APIs.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new CRUDKit client.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// WithTimeout sets a custom timeout for the client.
func (c *Client) WithTimeout(d time.Duration) *Client {
	c.httpClient.Timeout = d
	return c
}

// sendRequest sends an HTTP request and decodes the response.
func (c *Client) sendRequest(ctx context.Context, method, path string, payload any, result any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("failed to marshal payload: %w", err)
		}
		body = bytes.NewBuffer(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "crudkit-go-client/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if result == nil {
		return nil
	}

	// Decode into intermediate map to check success
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	// Read body for debug (optional, can be optimized)
	// bodyBytes, _ := io.ReadAll(resp.Body)
	// resp.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	if !envelope.Success {
		msg := "unknown error"
		if envelope.Error != nil {
			msg = envelope.Error.Message
		}
		return fmt.Errorf("api error: %s", msg)
	}

	if err := json.Unmarshal(envelope.Data, result); err != nil {
		return fmt.Errorf("failed to unmarshal data: %w", err)
	}

	return nil
}

// Create creates a new record.
func (c *Client) Create(ctx context.Context, modelName string, data map[string]any) (map[string]any, error) {
	req := models.CreateRequest{
		BaseRequest: models.BaseRequest{ModelName: modelName},
		Data:        data,
	}
	var result map[string]any
	err := c.sendRequest(ctx, "POST", "/api/create", req, &result)
	return result, err
}

// Get fetches a single record.
func (c *Client) Get(ctx context.Context, modelName string, conditions map[string]any) (map[string]any, error) {
	req := models.GetRequest{
		BaseRequest: models.BaseRequest{ModelName: modelName},
		Conditions:  conditions,
	}
	var result map[string]any
	err := c.sendRequest(ctx, "POST", "/api/get", req, &result)
	return result, err
}

// List fetches specific fields from multiple records.
func (c *Client) List(ctx context.Context, req models.ListRequest) ([]map[string]any, *models.PaginationMeta, error) {
	type listResult struct {
		Result     []map[string]any       `json:"result"` // Update to match actual response structure
		Pagination *models.PaginationMeta `json:"pagination"`
	}
	var result listResult
	// In the actual response, Data is the listResult (if using new envelope) using 'result' key internally?
	// Based on controller, HandleList returns `listResponse` which has Result and Pagination.
	err := c.sendRequest(ctx, "POST", "/api/list", req, &result)
	if err != nil {
		return nil, nil, err
	}
	return result.Result, result.Pagination, nil
}

// Update updates a record.
func (c *Client) Update(ctx context.Context, modelName string, conditions, updates map[string]any) error {
	req := models.UpdateRequest{
		BaseRequest: models.BaseRequest{ModelName: modelName},
		Conditions:  conditions,
		Updates:     updates,
	}
	return c.sendRequest(ctx, "POST", "/api/update", req, nil)
}

// Delete deletes a record.
func (c *Client) Delete(ctx context.Context, modelName string, conditions map[string]any) error {
	req := models.DeleteRequest{
		BaseRequest: models.BaseRequest{ModelName: modelName},
		Conditions:  conditions,
	}
	return c.sendRequest(ctx, "POST", "/api/delete", req, nil)
}

// Batch executes a mixed batch operation.
func (c *Client) Batch(ctx context.Context, req models.MixedBatchRequest) (*models.MixedBatchResponse, error) {
	var result models.MixedBatchResponse
	err := c.sendRequest(ctx, "POST", "/api/batch", req, &result)
	return &result, err
}
