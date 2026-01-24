package main

import (
	"context"
	"log"
	"log/slog"
	"os"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"webCrawler/internal/activities"
	"webCrawler/internal/adapters/db"
	"webCrawler/internal/adapters/storage"
	"webCrawler/internal/workflows"
)

// SlogAdapter adapts *slog.Logger to temporal.Logger interface.
// Outputs structured JSON logs compatible with observability platforms (Datadog, ELK, CloudWatch).
type SlogAdapter struct {
	logger *slog.Logger
}

func (l *SlogAdapter) Debug(msg string, keyvals ...interface{}) {
	l.logger.Debug(msg, keyvals...)
}

func (l *SlogAdapter) Info(msg string, keyvals ...interface{}) {
	l.logger.Info(msg, keyvals...)
}

func (l *SlogAdapter) Warn(msg string, keyvals ...interface{}) {
	l.logger.Warn(msg, keyvals...)
}

func (l *SlogAdapter) Error(msg string, keyvals ...interface{}) {
	l.logger.Error(msg, keyvals...)
}

func main() {
	// 1. Setup Adapters (Infrastructure)
	dsn := "postgres://crawler_user:crawler_password@localhost:5432/crawler_db?sslmode=disable"
	pgAdapter, err := db.NewPostgresAdapter(dsn)
	if err != nil {
		log.Fatalf("Failed to connect to Postgres: %v", err)
	}
	defer pgAdapter.Close()

	// Warm up database connection pool
	ctx := context.Background()
	if err := pgAdapter.Ping(ctx); err != nil {
		log.Printf("Warning: Database warmup ping failed: %v", err)
	} else {
		log.Println("Database connection pool warmed up successfully")
	}

	// Ensure schema exists (In production, use separate migration tool)
	if err := pgAdapter.EnsureSchema("migrations/001_initial_schema.sql"); err != nil {
		log.Println("Warning: Failed to ensure schema (might be running from wrong dir):", err)
		// We don't fatal here to allow flexibility, but usually validation is good.
	}

	fsAdapter, err := storage.NewFileSystemAdapter("./data/crawled_content")
	if err != nil {
		log.Fatalf("Failed to create FileSystem adapter: %v", err)
	}

	// 2. Setup Activities (Dependency Injection)
	// We inject the Specific Adapters into the General Activities Container.
	activityImpl := activities.NewActivities(fsAdapter, pgAdapter)

	// 3. Configure Structured Logger (JSON output for observability)
	jsonHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		// Add source location for debugging (optional, adds overhead)
		AddSource: false,
	})
	structuredLogger := slog.New(jsonHandler)

	// 4. Connect to Temporal with Structured Logger
	c, err := client.Dial(client.Options{
		HostPort: client.DefaultHostPort,
		Logger:   &SlogAdapter{logger: structuredLogger},
	})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()

	w := worker.New(c, "crawler-task-queue", worker.Options{})

	// 5. Register Workflow and Activities
	w.RegisterWorkflow(workflows.CrawlWorkflow)
	// Registers all methods of the *Activities struct
	w.RegisterActivity(activityImpl)

	// 6. Start Worker
	log.Println("Starting Crawler Worker...")
	err = w.Run(worker.InterruptCh())
	if err != nil {
		log.Fatalln("Unable to start worker", err)
	}
}
