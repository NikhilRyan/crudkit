package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/finbox-in/crudkit/pkg/config"
	"github.com/finbox-in/crudkit/pkg/controller"
	"github.com/finbox-in/crudkit/pkg/dashboard"
	"github.com/finbox-in/crudkit/pkg/registry"
	"github.com/finbox-in/crudkit/pkg/repository"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// User model with validation tags
type User struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	Name      string     `json:"name" validate:"required,min=2,max=100"`
	Email     string     `gorm:"unique" json:"email" validate:"required,email"`
	Age       int        `json:"age" validate:"gte=0,lte=150"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `gorm:"index" json:"deleted_at,omitempty"` // Soft delete support
}

// Product model for batch operations demo
type Product struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	SKU   string `json:"sku" validate:"required,len=10"`
	Name  string `json:"name" validate:"required"`
	Price int    `json:"price" validate:"gte=0"`
}

// SimpleLogger implements the Logger interface
type SimpleLogger struct{}

func (l *SimpleLogger) Debugf(format string, args ...any) { log.Printf("[DEBUG] "+format, args...) }
func (l *SimpleLogger) Infof(format string, args ...any)  { log.Printf("[INFO] "+format, args...) }
func (l *SimpleLogger) Warnf(format string, args ...any)  { log.Printf("[WARN] "+format, args...) }
func (l *SimpleLogger) Errorf(format string, args ...any) { log.Printf("[ERROR] "+format, args...) }

func main() {
	seedFlag := flag.Bool("seed", false, "Seed the database with test data")
	migrateFlag := flag.Bool("migrate", false, "Run database migrations")
	flag.Parse()

	// 1. Initialize Database
	var dialector gorm.Dialector
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		log.Println("Connecting to PostgreSQL...")
		dialector = postgres.Open(dsn)
	} else {
		log.Println("Connecting to SQLite (local file)...")
		dialector = sqlite.Open("example.db")
	}

	db, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	// Auto-migrate models if requested or by default on start
	if *migrateFlag || true { // Always migrate for this simple example, but logic allows explicit control
		if err := db.AutoMigrate(&User{}, &Product{}); err != nil {
			log.Fatal("Failed to migrate:", err)
		}
		if *migrateFlag {
			log.Println("Migration complete")
			if !*seedFlag {
				return
			}
		}
	}

	// 2. Create Configuration
	cfg := config.NewConfig(
		config.WithDefaultPageLimit(20),
		config.WithMaxPageLimit(100),
		config.WithMaxBatchSize(500),
		config.WithSoftDelete(true),
		config.WithRequestID(true),
	)

	// 3. Setup Registry - Register all models
	reg := registry.NewRegistry()
	reg.Register("User", func() any { return &User{} })
	reg.Register("Product", func() any { return &Product{} })

	// Handle Seeding
	if *seedFlag {
		seedData(db)
		return
	}

	// 4. Create Repository with options
	logger := &SimpleLogger{}
	repo := repository.NewRepository(db,
		repository.WithLogger(logger),
		repository.WithConfig(cfg),
	)

	// 5. Create Handler with options
	handler := controller.NewHandler(repo, reg,
		controller.WithHandlerLogger(logger),
		controller.WithHandlerConfig(cfg),
	)

	// 6. Add Middleware
	handler.Use(
		controller.RecoveryMiddleware(logger),
		controller.RequestIDMiddleware(controller.SimpleIDGenerator),
		controller.LoggingMiddleware(logger),
		controller.TimeoutMiddleware(30*time.Second),
		controller.CORSMiddleware(controller.DefaultCORSConfig()),
	)

	// 7. Setup Routes
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Mount Dashboard
	dashHandler := dashboard.NewHandler()
	mux.Handle("/", dashHandler)

	// 8. Start Server
	log.Println("╔═══════════════════════════════════════════════════════════╗")
	log.Println("║              CRUDKit Example Server                       ║")
	log.Println("╠═══════════════════════════════════════════════════════════╣")
	log.Println("║  Dashboard:  GET  http://localhost:8080/                  ║")
	log.Println("║  Health:     GET  http://localhost:8080/health            ║")
	log.Println("║  Ready:      GET  http://localhost:8080/ready             ║")
	log.Println("║  Models:     POST http://localhost:8080/api/models        ║")
	log.Println("║  Get:        POST http://localhost:8080/api/get           ║")
	log.Println("║  List:       POST http://localhost:8080/api/list          ║")
	log.Println("║  Create:     POST http://localhost:8080/api/create        ║")
	log.Println("║  Update:     POST http://localhost:8080/api/update        ║")
	log.Println("║  Delete:     POST http://localhost:8080/api/delete        ║")
	log.Println("║  Upsert:     POST http://localhost:8080/api/upsert        ║")
	log.Println("║  BatchOps:   POST http://localhost:8080/api/batch         ║")
	log.Println("║  Seed DB:    go run example/main.go -seed                 ║")
	log.Println("╚═══════════════════════════════════════════════════════════╝")
	log.Println("Server starting on :8080")

	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal("Server failed:", err)
	}
}

func seedData(db *gorm.DB) {
	log.Println("Seeding database...")
	users := []User{
		{Name: "Alice Admin", Email: "alice@crudkit.io", Age: 30},
		{Name: "Bob Builder", Email: "bob@crudkit.io", Age: 25},
		{Name: "Charlie Checker", Email: "charlie@crudkit.io", Age: 35},
	}
	db.Create(&users)

	products := []Product{
		{SKU: "SKU001", Name: "Premium Widget", Price: 9999},
		{SKU: "SKU002", Name: "Standard Widget", Price: 4999},
	}
	db.Create(&products)
	log.Println("Seeding complete.")
}
