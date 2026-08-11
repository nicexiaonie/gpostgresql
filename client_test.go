package gpostgresql

import (
	"sync"
	"testing"
	"time"

	"gorm.io/gorm/logger"
)

func TestDefaultClientUninitialized(t *testing.T) {
	defaultClient.Lock()
	previous := defaultClient.client
	defaultClient.client = nil
	defaultClient.Unlock()
	t.Cleanup(func() { SetDefault(previous) })

	if _, err := GetDefault(); err != ErrDefaultClientNotSet {
		t.Fatalf("expected ErrDefaultClientNotSet, got %v", err)
	}
}

func TestConcurrentSetDefault(t *testing.T) {
	defaultClient.RLock()
	previous := defaultClient.client
	defaultClient.RUnlock()
	t.Cleanup(func() { SetDefault(previous) })

	clients := []*Client{{config: DefaultConfig()}, {config: DefaultConfig()}}
	var wait sync.WaitGroup
	for i := 0; i < 100; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			SetDefault(clients[index%len(clients)])
		}(i)
	}
	wait.Wait()
	client, err := GetDefault()
	if err != nil {
		t.Fatal(err)
	}
	if client != clients[0] && client != clients[1] {
		t.Fatal("default client must be a complete assigned value")
	}
}

func TestCloseNilClientIsIdempotent(t *testing.T) {
	var client *Client
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestClosedClientReturnsErrClientClosed(t *testing.T) {
	client := &Client{closed: true}
	if _, err := client.DB(); err != ErrClientClosed {
		t.Fatalf("expected ErrClientClosed, got %v", err)
	}
	if _, err := client.SqlDB(); err != ErrClientClosed {
		t.Fatalf("expected ErrClientClosed, got %v", err)
	}
	if err := client.Ping(nil); err != ErrClientClosed {
		t.Fatalf("expected ErrClientClosed, got %v", err)
	}
}

func TestCustomLoggerTakesPrecedence(t *testing.T) {
	custom := logger.Default.LogMode(logger.Silent)
	config := DefaultConfig().
		WithHost("localhost").WithUser("u").WithPassword("p").WithDatabase("d").
		WithLogger(custom).WithSlowThreshold(1 * time.Millisecond)
	if buildLogger(config) != custom {
		t.Fatal("custom logger must take precedence over default logger")
	}
}

func TestHealthCheckTimeoutConfigUsed(t *testing.T) {
	config := DefaultConfig().WithHealthCheckTimeout(123 * time.Millisecond)
	if config.HealthCheckTimeout != 123*time.Millisecond {
		t.Fatalf("health check timeout not set: %v", config.HealthCheckTimeout)
	}
}
