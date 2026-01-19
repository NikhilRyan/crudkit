# CRUDKit 💠

![Go Version](https://img.shields.io/badge/go-1.21+-00ADD8.svg)
![License](https://img.shields.io/badge/license-MIT-green.svg)
![Status](https://img.shields.io/badge/status-production--ready-blue.svg)

**CRUDKit** is a production-grade, enterprise-ready Go library for building instant CRUD APIs. It transforms your GORM models into fully featured RESTful endpoints with advanced filtering, batch operations, audit logging, and a built-in dashboard.

---

## 🚀 Features

- **Instant CRUD**: Zero-boilerplate REST API for any GORM model.
- **Advanced Querying**: Filtering (`eq`, `gt`, `like`, `in`), pagination, sorting, and field selection.
- **Batch Operations**: Atomic `Create`, `Update`, `Delete`, and `Upsert` for bulk data processing.
- **Mixed Transactional Batch**: Execute complex sequences of different operations in a single transaction.
- **Admin Dashboard**: Built-in, zero-config web UI to manage your data.
- **Enterprise Security**: SQL injection prevention, field-level access control, and audit logging hooks.
- **Observability**: Prometheus metrics, OpenTelemetry tracing, and structured logging.
- **Type-Safe Client**: Included Go client SDK for easy integration.

---

## 📦 Installation

```bash
go get github.com/finbox-in/crudkit
```

---

## ⚡ Quick Start

### 1. Define Your Model
```go
type User struct {
    ID    uint   `gorm:"primaryKey" json:"id"`
    Name  string `json:"name" validate:"required"`
    Email string `json:"email" validate:"required,email"`
}
```

### 2. Setup Server
```go
package main

import (
    "github.com/finbox-in/crudkit/pkg/controller"
    "github.com/finbox-in/crudkit/pkg/dashboard"
    "github.com/finbox-in/crudkit/pkg/registry"
    "github.com/finbox-in/crudkit/pkg/repository"
    "net/http"
    "gorm.io/gorm"
)

func main() {
    db, _ := gorm.Open(sqlite.Open("test.db"), &gorm.Config{})
    
    // Register Model
    reg := registry.NewRegistry()
    reg.Register("User", func() any { return &User{} })

    // Create Handler
    repo := repository.NewRepository(db)
    handler := controller.NewHandler(repo, reg)

    mux := http.NewServeMux()
    handler.RegisterRoutes(mux)

    // Mount Dashboard
    mux.Handle("/", dashboard.NewHandler())

    http.ListenAndServe(":8080", mux)
}
```

Visit the database at `http://localhost:8080/`.

---

## 🛠 Docker Environment

Run the full example stack locally with PostgreSQL and pgAdmin:

```bash
docker-compose up -d
```

Access the dashboard at `http://localhost:8080`.

---

## 💻 Go Client SDK

Interact with your API using the type-safe client:

```go
import "github.com/finbox-in/crudkit/pkg/client"

c := client.NewClient("http://localhost:8080")

// Create
user, _ := c.Create(ctx, "User", map[string]any{
    "name": "Alice",
    "email": "alice@example.com",
})

// Batch Transaction
resp, _ := c.Batch(ctx, models.MixedBatchRequest{
    Atomic: true,
    Operations: []models.BatchOperation{
        {Operation: "create", Data: map[string]any{"name": "Bob"}},
        {Operation: "delete", Conditions: map[string]any{"id": 1}},
    },
})
```

---

## 📚 API Reference

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/create` | Create a single record |
| `POST` | `/api/get` | Get a single record by conditions |
| `POST` | `/api/list` | List records with filters/pagination |
| `POST` | `/api/update` | Update records matching conditions |
| `POST` | `/api/delete` | Delete records matching conditions |
| `POST` | `/api/upsert` | Insert or update (PostgreSQL/SQLite) |
| `POST` | `/api/batch` | Execute mixed batch operations |
| `GET` | `/health` | Service health check |

---

## 🔒 Security & Validation

CRUDKit puts security first:

- **Input Validation**: Uses `go-playground/validator` v10 tags.
- **SQL Safety**: All query operators are allowlisted; field names are validated against struct tags.
- **Access Control**: Implement `interfaces.AccessControl` for granular permissions.

---

## 🤝 Contributing

We welcome contributions! Please see `CONTRIBUTING.md` for details.

---

<p align="center">Made with ❤️ by CRUDKit Authors</p>
