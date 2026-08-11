package gpostgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nicexiaonie/gpostgresql/generator"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func integrationClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("GPOSTGRESQL_INTEGRATION") != "1" {
		t.Skip("set GPOSTGRESQL_INTEGRATION=1 to run PostgreSQL integration tests")
	}
	port := 5432
	if value := os.Getenv("PGPORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			t.Fatalf("invalid PGPORT: %v", err)
		}
		port = parsed
	}
	config := DefaultConfig().
		WithHost(envOrDefault("PGHOST", "localhost")).
		WithPort(port).
		WithUser(envOrDefault("PGUSER", "postgres")).
		WithPassword(os.Getenv("PGPASSWORD")).
		WithDatabase(envOrDefault("PGDATABASE", "postgres")).
		WithSSLMode(envOrDefault("PGSSLMODE", "disable")).
		WithPool(2, 7)
	client, err := NewClient(config)
	if err != nil {
		t.Fatalf("create integration client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(context.Background()); err != nil {
		t.Fatalf("ping integration database: %v", err)
	}
	return client
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func TestPostgreSQLIntegration(t *testing.T) {
	client := integrationClient(t)
	if stats, err := client.Stats(); err != nil || stats.MaxOpenConnections != 7 {
		t.Fatalf("connection pool not applied: stats=%+v err=%v", stats, err)
	}

	db, err := client.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Migrator().DropTable(&integrationRecord{})
	t.Cleanup(func() { _ = db.Migrator().DropTable(&integrationRecord{}) })
	if err := client.AutoMigrate(&integrationRecord{}); err != nil {
		t.Fatal(err)
	}

	var createCallbacks atomic.Int32
	if err := client.RegisterAfterCreate("gpostgresql:test_after_create", func(*gorm.DB) {
		createCallbacks.Add(1)
	}); err != nil {
		t.Fatal(err)
	}
	plugin := &integrationPlugin{}
	if err := client.Use(plugin); err != nil {
		t.Fatal(err)
	}
	if !plugin.initialized.Load() {
		t.Fatal("plugin was not initialized")
	}

	records := []integrationRecord{{Name: "alpha"}, {Name: "beta"}}
	if result := client.CreateInBatches(&records, 2); result.Error != nil || result.RowsAffected != 2 {
		t.Fatalf("batch create: rows=%d err=%v", result.RowsAffected, result.Error)
	}
	if createCallbacks.Load() == 0 {
		t.Fatal("create callback was not triggered")
	}
	var found []integrationRecord
	activeScope := func(db *gorm.DB) *gorm.DB { return db.Where("name <> ?", "missing") }
	if result := client.Scopes(activeScope).Order("id").Find(&found); result.Error != nil || len(found) != 2 {
		t.Fatalf("scoped query: count=%d err=%v", len(found), result.Error)
	}

	cancelCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if result := client.WithContext(cancelCtx).Raw("SELECT pg_sleep(0.2)").Scan(&struct{}{}); result.Error == nil {
		t.Fatal("expected context timeout")
	}

	rollbackErr := errors.New("rollback")
	if err := client.Transaction(func(query *QueryBuilder) error {
		if result := query.Create(&integrationRecord{Name: "rolled-back"}); result.Error != nil {
			return result.Error
		}
		return rollbackErr
	}); !errors.Is(err, rollbackErr) {
		t.Fatalf("automatic rollback: %v", err)
	}
	var rollbackCount int64
	client.Model(&integrationRecord{}).Where("name = ?", "rolled-back").Count(&rollbackCount)
	if rollbackCount != 0 {
		t.Fatal("automatic transaction did not roll back")
	}

	tx, err := client.Begin(&sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	if result := tx.Query().Create(&integrationRecord{Name: "before-savepoint"}); result.Error != nil {
		t.Fatal(result.Error)
	}
	savepointErr := errors.New("savepoint rollback")
	if err := tx.WithSavePoint("nested_work", func(query *QueryBuilder) error {
		if result := query.Create(&integrationRecord{Name: "after-savepoint"}); result.Error != nil {
			return result.Error
		}
		return savepointErr
	}); !errors.Is(err, savepointErr) {
		t.Fatalf("savepoint error: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var names []string
	client.Model(&integrationRecord{}).Order("id").Select("name").Scan(&names)
	if !containsString(names, "before-savepoint") || containsString(names, "after-savepoint") {
		t.Fatalf("unexpected savepoint result: %v", names)
	}

	readOnly, err := client.Begin(&sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	writeErr := readOnly.Query().Create(&integrationRecord{Name: "forbidden"}).Error
	_ = readOnly.Rollback()
	if writeErr == nil {
		t.Fatal("read-only transaction accepted a write")
	}

	if err := client.HealthCheck(context.Background()); err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	cancelHealthCtx, cancelHealth := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancelHealth()
	if err := client.HealthCheck(cancelHealthCtx); err == nil {
		t.Fatal("expected health check timeout error")
	}

	healthStats, err := client.Stats()
	if err != nil || healthStats.MaxOpenConnections != 7 {
		t.Fatalf("stats after operations: %+v err=%v", healthStats, err)
	}

	generatorConfig := generator.DefaultConfig()
	generatorConfig.OutputDir = t.TempDir()
	generatorConfig.Tables = []string{"public." + integrationRecord{}.TableName()}
	unknown, err := generator.GenerateFromSQLDB(context.Background(), client.sqlDB, generatorConfig)
	if err != nil {
		t.Fatalf("generate models: %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unexpected unknown generated types: %v", unknown)
	}
	generated, err := os.ReadFile(filepath.Join(generatorConfig.OutputDir, generatorConfig.OutputFile))
	if err != nil {
		t.Fatalf("read generated models: %v", err)
	}
	if !strings.Contains(string(generated), "type GpostgresqlIntegrationRecords struct") {
		t.Fatalf("generated model missing integration table:\n%s", generated)
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

type integrationRecord struct {
	ID   int64 `gorm:"primaryKey"`
	Name string
}

func (integrationRecord) TableName() string { return "gpostgresql_integration_records" }

type integrationPlugin struct{ initialized atomic.Bool }

func (p *integrationPlugin) Name() string { return "gpostgresql_integration_plugin" }
func (p *integrationPlugin) Initialize(*gorm.DB) error {
	p.initialized.Store(true)
	return nil
}

func TestIntegrationEnvironmentDescription(t *testing.T) {
	if os.Getenv("GPOSTGRESQL_INTEGRATION") == "1" && os.Getenv("PGHOST") == "" {
		t.Log(fmt.Sprintf("PGHOST defaults to %s", "localhost"))
	}
}

type slowQueryCapturer struct {
	logger.Interface
	threshold time.Duration
	mu        sync.Mutex
	recorded  []string
}

func (l *slowQueryCapturer) LogMode(logger.LogLevel) logger.Interface { return l }
func (l *slowQueryCapturer) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	sql, _ := fc()
	if elapsed > l.threshold {
		l.mu.Lock()
		l.recorded = append(l.recorded, sql)
		l.mu.Unlock()
	}
}

func TestSlowQueryLogged(t *testing.T) {
	if os.Getenv("GPOSTGRESQL_INTEGRATION") != "1" {
		t.Skip("set GPOSTGRESQL_INTEGRATION=1 to run PostgreSQL integration tests")
	}
	capturer := &slowQueryCapturer{threshold: 50 * time.Millisecond}
	config := DefaultConfig().
		WithHost(envOrDefault("PGHOST", "localhost")).
		WithPort(func() int {
			if v := os.Getenv("PGPORT"); v != "" {
				p, _ := strconv.Atoi(v)
				return p
			}
			return 5432
		}()).
		WithUser(envOrDefault("PGUSER", "postgres")).
		WithPassword(os.Getenv("PGPASSWORD")).
		WithDatabase(envOrDefault("PGDATABASE", "postgres")).
		WithSSLMode(envOrDefault("PGSSLMODE", "disable")).
		WithSlowThreshold(50 * time.Millisecond).
		WithLogger(capturer)
	client, err := NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	db, err := client.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("SELECT pg_sleep(0.15)").Error; err != nil {
		t.Fatal(err)
	}
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if len(capturer.recorded) == 0 {
		t.Fatal("slow query was not recorded by logger")
	}
}

func TestCallbacksComplete(t *testing.T) {
	if os.Getenv("GPOSTGRESQL_INTEGRATION") != "1" {
		t.Skip("set GPOSTGRESQL_INTEGRATION=1 to run PostgreSQL integration tests")
	}
	config := DefaultConfig().
		WithHost(envOrDefault("PGHOST", "localhost")).
		WithPort(func() int {
			if v := os.Getenv("PGPORT"); v != "" {
				p, _ := strconv.Atoi(v)
				return p
			}
			return 5432
		}()).
		WithUser(envOrDefault("PGUSER", "postgres")).
		WithPassword(os.Getenv("PGPASSWORD")).
		WithDatabase(envOrDefault("PGDATABASE", "postgres")).
		WithSSLMode(envOrDefault("PGSSLMODE", "disable"))
	client, err := NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	db, err := client.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Migrator().DropTable(&integrationRecord{})
	t.Cleanup(func() { _ = db.Migrator().DropTable(&integrationRecord{}) })
	if err := client.AutoMigrate(&integrationRecord{}); err != nil {
		t.Fatal(err)
	}

	var triggered sync.Map
	callbacks := map[string]func(*gorm.DB){
		"gpostgresql:before_create": func(*gorm.DB) { triggered.Store("before_create", true) },
		"gpostgresql:after_create":  func(*gorm.DB) { triggered.Store("after_create", true) },
		"gpostgresql:before_update": func(*gorm.DB) { triggered.Store("before_update", true) },
		"gpostgresql:after_update":  func(*gorm.DB) { triggered.Store("after_update", true) },
		"gpostgresql:before_delete": func(*gorm.DB) { triggered.Store("before_delete", true) },
		"gpostgresql:after_delete":  func(*gorm.DB) { triggered.Store("after_delete", true) },
	}
	if err := client.RegisterBeforeCreate("gpostgresql:before_create", callbacks["gpostgresql:before_create"]); err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterAfterCreate("gpostgresql:after_create", callbacks["gpostgresql:after_create"]); err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterBeforeUpdate("gpostgresql:before_update", callbacks["gpostgresql:before_update"]); err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterAfterUpdate("gpostgresql:after_update", callbacks["gpostgresql:after_update"]); err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterBeforeDelete("gpostgresql:before_delete", callbacks["gpostgresql:before_delete"]); err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterAfterDelete("gpostgresql:after_delete", callbacks["gpostgresql:after_delete"]); err != nil {
		t.Fatal(err)
	}

	record := integrationRecord{Name: "callback-target"}
	if err := client.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	record.Name = "callback-updated"
	if err := client.Save(&record).Error; err != nil {
		t.Fatal(err)
	}
	if err := client.Delete(&record).Error; err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"before_create", "after_create", "before_update", "after_update", "before_delete", "after_delete"} {
		if _, ok := triggered.Load(name); !ok {
			t.Fatalf("callback %s was not triggered", name)
		}
	}
}
