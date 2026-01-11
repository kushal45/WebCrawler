package main

import (
	"log"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"webCrawler/internal/activities"
	"webCrawler/internal/adapters/db"
	"webCrawler/internal/adapters/storage"
	"webCrawler/internal/workflows"
)

// StdLogAdapter adapts *log.Logger to valid go.temporal.io/sdk/log.Logger
type StdLogAdapter struct {
	logger *log.Logger
}

func (l *StdLogAdapter) Debug(msg string, keyvals ...interface{}) {
	l.logger.Println("DEBUG", msg, keyvals)
}
func (l *StdLogAdapter) Info(msg string, keyvals ...interface{}) {
	l.logger.Println("INFO", msg, keyvals)
}
func (l *StdLogAdapter) Warn(msg string, keyvals ...interface{}) {
	l.logger.Println("WARN", msg, keyvals)
}
func (l *StdLogAdapter) Error(msg string, keyvals ...interface{}) {
	l.logger.Println("ERROR", msg, keyvals)
}

func main() {
	// 1. Setup Adapters (Infrastructure)
	dsn := "postgres://crawler_user:crawler_password@localhost:5432/crawler_db?sslmode=disable"
	pgAdapter, err := db.NewPostgresAdapter(dsn)
	if err != nil {
		log.Fatalln("Failed to init Postgres:", err)
	}

	// Ensure schema exists (In production, use separate migration tool)
	if err := pgAdapter.EnsureSchema("migrations/001_initial_schema.sql"); err != nil {
		log.Println("Warning: Failed to ensure schema (might be running from wrong dir):", err)
		// We don't fatal here to allow flexibility, but usually validation is good.
	}

	fsAdapter, err := storage.NewFileSystemAdapter("./data/crawled_content")
	if err != nil {
		log.Fatalln("Failed to init FileSystem:", err)
	}

	// 2. Setup Activities (Dependency Injection)
	// We inject the Specific Adapters into the General Activities Container.
	activityImpl := activities.NewActivities(fsAdapter, pgAdapter)

	// 3. Connect to Temporal with Custom Logger
	// We want to see workflow logs!
	c, err := client.Dial(client.Options{
		HostPort: client.DefaultHostPort,
		Logger:   &StdLogAdapter{logger: log.Default()},
	})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()

	w := worker.New(c, "crawler-task-queue", worker.Options{})

	// 4. Register
	w.RegisterWorkflow(workflows.CrawlWorkflow)
	// Registers all methods of the *Activities struct
	w.RegisterActivity(activityImpl)

	// 5. Start
	log.Println("Starting Crawler Worker...")
	err = w.Run(worker.InterruptCh())
	if err != nil {
		log.Fatalln("Unable to start worker", err)
	}
}
