package cli

import (
	"context"
	"errors"
	"testing"

	gpostgresql "github.com/nicexiaonie/gpostgresql"
)

func TestGeneratorRunnerConnectionFailure(t *testing.T) {
	config := DefaultConfig()
	config.Host = "127.0.0.1"
	config.Port = 1
	config.User = "postgres"
	config.Database = "postgres"
	config.SSLMode = "disable"
	err := (GeneratorRunner{}).Run(context.Background(), config)
	if err == nil {
		t.Fatal("expected connection failure")
	}
	if errors.Is(err, gpostgresql.ErrClientClosed) {
		t.Fatalf("unexpected client lifecycle error: %v", err)
	}
}

func TestValidateGeneratorSpecificValues(t *testing.T) {
	config := DefaultConfig()
	config.OutputMode = "invalid"
	if err := validateConfig(config); err == nil {
		t.Fatal("expected invalid output mode")
	}
	config = DefaultConfig()
	config.JSONTagStyle = "invalid"
	if err := validateConfig(config); err == nil {
		t.Fatal("expected invalid JSON tag style")
	}
}
