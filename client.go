package gpostgresql

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"sync"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	ErrClientClosed        = errors.New("postgresql client is closed")
	ErrDefaultClientNotSet = errors.New("default postgresql client is not initialized")
)

// Client 封装 PostgreSQL GORM 客户端及其生命周期。
type Client struct {
	mu     sync.RWMutex
	db     *gorm.DB
	sqlDB  *sql.DB
	config *Config
	closed bool
}

// NewClient 创建 PostgreSQL 客户端并应用连接池配置。
func NewClient(config *Config, options ...gorm.Option) (*Client, error) {
	cfg := config.Clone()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	dsn, err := cfg.DSN()
	if err != nil {
		return nil, err
	}

	gormConfig := &gorm.Config{Logger: buildLogger(cfg)}
	openOptions := make([]gorm.Option, 0, len(options)+1)
	openOptions = append(openOptions, gormConfig)
	openOptions = append(openOptions, options...)

	db, err := gorm.Open(postgres.Open(dsn), openOptions...)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	return &Client{db: db, sqlDB: sqlDB, config: cfg}, nil
}

func buildLogger(config *Config) logger.Interface {
	if config.Logger != nil {
		return config.Logger
	}
	return logger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), logger.Config{
		SlowThreshold:             config.SlowThreshold,
		LogLevel:                  config.LogLevel,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
		Colorful:                  false,
	})
}

func (c *Client) checkOpen() error {
	if c == nil {
		return ErrClientClosed
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.db == nil || c.sqlDB == nil {
		return ErrClientClosed
	}
	return nil
}

// DB 返回独立会话的底层 GORM DB。
func (c *Client) DB() (*gorm.DB, error) {
	if err := c.checkOpen(); err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.db.Session(&gorm.Session{}), nil
}

// SqlDB 返回底层 database/sql 连接池。
func (c *Client) SqlDB() (*sql.DB, error) {
	if err := c.checkOpen(); err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sqlDB, nil
}

// Config 返回客户端配置的副本。
func (c *Client) Config() *Config {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.config.Clone()
}

// Close 幂等关闭客户端。
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.sqlDB == nil {
		return nil
	}
	return c.sqlDB.Close()
}

func (c *Client) IsClosed() bool {
	if c == nil {
		return true
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.closed
}

func (c *Client) Ping(ctx context.Context) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	c.mu.RLock()
	db := c.sqlDB
	c.mu.RUnlock()
	return db.PingContext(ctx)
}

func (c *Client) HealthCheck(ctx context.Context) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	timeout := c.Config().HealthCheckTimeout
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.Ping(checkCtx)
}

func (c *Client) Stats() (sql.DBStats, error) {
	if err := c.checkOpen(); err != nil {
		return sql.DBStats{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sqlDB.Stats(), nil
}

func (c *Client) StatsMap() (map[string]any, error) {
	stats, err := c.Stats()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"max_open_connections": stats.MaxOpenConnections,
		"open_connections":     stats.OpenConnections,
		"in_use":               stats.InUse,
		"idle":                 stats.Idle,
		"wait_count":           stats.WaitCount,
		"wait_duration":        stats.WaitDuration,
		"max_idle_closed":      stats.MaxIdleClosed,
		"max_idle_time_closed": stats.MaxIdleTimeClosed,
		"max_lifetime_closed":  stats.MaxLifetimeClosed,
	}, nil
}

var defaultClient struct {
	sync.RWMutex
	client *Client
}

func SetDefault(client *Client) {
	defaultClient.Lock()
	defaultClient.client = client
	defaultClient.Unlock()
}

func GetDefault() (*Client, error) {
	defaultClient.RLock()
	client := defaultClient.client
	defaultClient.RUnlock()
	if client == nil {
		return nil, ErrDefaultClientNotSet
	}
	return client, nil
}

func MustDefault() *Client {
	client, err := GetDefault()
	if err != nil {
		panic(err)
	}
	return client
}

func InitDefault(config *Config, options ...gorm.Option) (*Client, error) {
	client, err := NewClient(config, options...)
	if err != nil {
		return nil, err
	}
	SetDefault(client)
	return client, nil
}

func CloseDefault() error {
	defaultClient.Lock()
	client := defaultClient.client
	defaultClient.client = nil
	defaultClient.Unlock()
	if client == nil {
		return nil
	}
	return client.Close()
}
