package gpostgresql

import (
	"strings"
	"testing"
	"time"
)

func validTestConfig() *Config {
	return DefaultConfig().WithHost("localhost").WithUser("tester").WithPassword("secret").WithDatabase("app")
}

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()
	if config.Port != 5432 || config.SSLMode != "prefer" {
		t.Fatalf("unexpected defaults: port=%d sslmode=%s", config.Port, config.SSLMode)
	}
	if config.HealthCheckTimeout <= 0 || config.MaxOpenConns <= 0 {
		t.Fatal("timeouts and connection pool defaults must be positive")
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "empty host", mutate: func(c *Config) { c.Host = "" }},
		{name: "invalid port", mutate: func(c *Config) { c.Port = 70000 }},
		{name: "empty user", mutate: func(c *Config) { c.User = "" }},
		{name: "empty database", mutate: func(c *Config) { c.Database = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := validTestConfig()
			test.mutate(config)
			if err := config.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestConfigDSN(t *testing.T) {
	config := validTestConfig().
		WithPassword(`p a\ss'word`).
		WithSearchPath("tenant", "public").
		WithApplicationName("worker app").
		WithConnectTimeout(1500 * time.Millisecond)

	dsn, err := config.DSN()
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"search_path=tenant,public",
		"application_name='worker app'",
		"connect_timeout=1",
		`password='p a\\ss\'word'`,
	} {
		if !strings.Contains(dsn, expected) {
			t.Fatalf("DSN %q does not contain %q", dsn, expected)
		}
	}
}

func TestConfigDSNEscapesWhitespaceSeparators(t *testing.T) {
	for _, password := range []string{"tab\there", "newline\nhere", "cr\rhere", "vtab\vhere", "ff\fhere"} {
		config := validTestConfig().WithPassword(password)
		dsn, err := config.DSN()
		if err != nil {
			t.Fatal(err)
		}
		// 含分隔空白的值必须被引号包裹，否则 pgx 会把它当作多个 key-value 段。
		if !strings.Contains(dsn, "password='"+password+"'") {
			t.Fatalf("DSN %q did not quote whitespace password %q", dsn, password)
		}
	}
}

func TestConfigClone(t *testing.T) {
	original := validTestConfig().WithSearchPath("public")
	clone := original.Clone().WithSearchPath("tenant")
	if original.SearchPath[0] != "public" || clone.SearchPath[0] != "tenant" {
		t.Fatal("clone must have independent search path")
	}
}
