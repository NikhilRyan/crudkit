package registry

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
)

// ModelRegistry manages the mapping between string names and Go structs.
type ModelRegistry struct {
	mu           sync.RWMutex
	constructors map[string]func() any
}

// NewRegistry creates a new ModelRegistry.
func NewRegistry() *ModelRegistry {
	return &ModelRegistry{
		constructors: make(map[string]func() any),
	}
}

// Register adds a model to the registry.
// The constructor should return a pointer to a struct.
func (r *ModelRegistry) Register(name string, constructor func() any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.constructors[name] = constructor
}

// Unregister removes a model from the registry.
func (r *ModelRegistry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.constructors, name)
}

// IsRegistered checks if a model is registered.
func (r *ModelRegistry) IsRegistered(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.constructors[name]
	return ok
}

// NewInstance creates a new instance of the model by name.
func (r *ModelRegistry) NewInstance(name string) (any, error) {
	r.mu.RLock()
	ctor, ok := r.constructors[name]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown model name: %s", name)
	}
	return ctor(), nil
}

// GetModelList returns all registered model names.
func (r *ModelRegistry) GetModelList() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := make([]string, 0, len(r.constructors))
	for name := range r.constructors {
		list = append(list, name)
	}
	return list
}

// DecodeModelData decodes a map into a specific model instance.
func (r *ModelRegistry) DecodeModelData(modelName string, data map[string]any) (any, error) {
	instance, err := r.NewInstance(modelName)
	if err != nil {
		return nil, err
	}

	bytes, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("marshal error: %w", err)
	}

	if err := json.Unmarshal(bytes, instance); err != nil {
		return nil, fmt.Errorf("unmarshal error: %w", err)
	}

	return instance, nil
}

// DecodeModelSlice decodes a slice of maps into a slice of model instances.
// Returns a pointer to a slice e.g., *[]User
func (r *ModelRegistry) DecodeModelSlice(modelName string, data []map[string]any) (any, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty data slice")
	}

	// Get a sample instance to determine the type
	sample, err := r.NewInstance(modelName)
	if err != nil {
		return nil, err
	}

	// Create a slice of the element type
	slicePtr, err := NewModelSlicePointer(sample)
	if err != nil {
		return nil, err
	}

	// Marshal and unmarshal the entire slice
	bytes, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("marshal error: %w", err)
	}

	if err := json.Unmarshal(bytes, slicePtr); err != nil {
		return nil, fmt.Errorf("unmarshal error: %w", err)
	}

	return slicePtr, nil
}

// NewModelSlicePointer returns a pointer to a slice of the model type.
// E.g., input &User{} -> returns *[]User{}
func NewModelSlicePointer(model any) (any, error) {
	if model == nil {
		return nil, fmt.Errorf("model cannot be nil")
	}

	modelType := reflect.TypeOf(model)
	if modelType.Kind() != reflect.Ptr {
		return nil, fmt.Errorf("model must be a pointer")
	}

	elemType := modelType.Elem()           // User struct
	sliceType := reflect.SliceOf(elemType) // []User

	// result is pointer to slice: *[]User
	slicePtr := reflect.New(sliceType).Interface()
	return slicePtr, nil
}

// GetModelType returns the reflect.Type of a registered model.
func (r *ModelRegistry) GetModelType(name string) (reflect.Type, error) {
	instance, err := r.NewInstance(name)
	if err != nil {
		return nil, err
	}

	t := reflect.TypeOf(instance)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t, nil
}

// GetModelFields returns the JSON field names of a registered model.
func (r *ModelRegistry) GetModelFields(name string) ([]string, error) {
	t, err := r.GetModelType(name)
	if err != nil {
		return nil, err
	}

	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("model is not a struct")
	}

	var fields []string
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}

		// Get JSON tag
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}

		name := tag
		if idx := len(tag); idx > 0 {
			// Split on comma to get just the name
			for j, c := range tag {
				if c == ',' {
					name = tag[:j]
					break
				}
			}
		}
		if name == "" {
			name = field.Name
		}

		fields = append(fields, name)
	}

	return fields, nil
}
