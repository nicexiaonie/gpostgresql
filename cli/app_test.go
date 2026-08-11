package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadJSONAndCommandLineOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"host":"from-file","port":5433,"user":"file-user","database":"file-db","output":"file-models","package":"filemodels","schemas":["internal"],"type_mappings":{"citext":"string"}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	var received Config
	app := App{
		Runner: RunnerFunc(func(_ context.Context, config Config) error { received = config; return nil }),
		Stderr: &strings.Builder{},
	}
	exit := app.Run(context.Background(), []string{"--config", path, "--host", "cli-host", "--tables", "users,orders", "--type-map", "money=decimal.Decimal"})
	if exit != ExitOK {
		t.Fatalf("exit=%d", exit)
	}
	if received.Host != "cli-host" || received.Port != 5433 || !reflect.DeepEqual(received.Tables, []string{"users", "orders"}) {
		t.Fatalf("unexpected merged config: %+v", received)
	}
	if received.TypeMappings["citext"] != "string" || received.TypeMappings["money"] != "decimal.Decimal" {
		t.Fatalf("unexpected mappings: %#v", received.TypeMappings)
	}
}

func TestDefaultConfigLookupOrderUsesYAMLFirst(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gpostgresql.json"), []byte(`{"host":"json","user":"u","database":"d"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gpostgresql.yaml"), []byte("host: yaml\nuser: u\ndatabase: d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var received Config
	app := App{
		Runner: RunnerFunc(func(_ context.Context, config Config) error { received = config; return nil }),
		Stderr: &strings.Builder{},
		Getwd:  func() (string, error) { return dir, nil },
	}
	if exit := app.Run(context.Background(), nil); exit != ExitOK {
		t.Fatalf("exit=%d", exit)
	}
	if received.Host != "yaml" {
		t.Fatalf("expected YAML first, got %q", received.Host)
	}
}

func TestLoadYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.yml")
	content := "host: db\nport: 5544\nuser: app\ndatabase: appdb\nschemas: [public, audit]\ngorm_tags: false\ntype_mappings:\n  citext: string\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != "db" || config.Port != 5544 || config.GORMTags || !reflect.DeepEqual(config.Schemas, []string{"public", "audit"}) || config.TypeMappings["citext"] != "string" {
		t.Fatalf("unexpected config: %+v", config)
	}
}

func TestInitCreatesUsableConfigWithoutOverwrite(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	app := App{Stdout: &stdout, Stderr: &stderr, Getwd: func() (string, error) { return dir, nil }}
	if exit := app.Run(context.Background(), []string{"init"}); exit != ExitOK {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	path := filepath.Join(dir, "gpostgresql.yaml")
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Port != 5432 || config.Package != "models" {
		t.Fatalf("unexpected initialized config: %+v", config)
	}
	stderr.Reset()
	if exit := app.Run(context.Background(), []string{"init"}); exit == ExitOK {
		t.Fatal("expected existing config to fail")
	}
}

func TestPureCommandLineAndRunnerFailureExitCodes(t *testing.T) {
	var received Config
	stderr := &strings.Builder{}
	app := App{
		Runner: RunnerFunc(func(_ context.Context, config Config) error { received = config; return nil }),
		Stderr: stderr,
		Getwd:  func() (string, error) { return t.TempDir(), nil },
	}
	args := []string{"--host", "db", "--port", "5432", "--user", "app", "--password", "secret", "--database", "appdb", "--output", "generated", "--package", "model", "--schemas", "public,audit", "--output-mode", "single", "--json-tag-style", "camelCase"}
	if exit := app.Run(context.Background(), args); exit != ExitOK {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if received.Host != "db" || received.OutputMode != "single" || received.JSONTagStyle != "camelCase" {
		t.Fatalf("unexpected CLI config: %+v", received)
	}

	stderr.Reset()
	app.Runner = RunnerFunc(func(context.Context, Config) error { return errors.New("connection refused") })
	if exit := app.Run(context.Background(), args); exit == ExitOK {
		t.Fatal("expected runner failure to return non-zero exit")
	}
	if !strings.Contains(stderr.String(), "connection refused") {
		t.Fatalf("missing error detail: %s", stderr.String())
	}
}

func TestInvalidArgumentsUseUsageExitCode(t *testing.T) {
	stderr := &strings.Builder{}
	app := App{Runner: RunnerFunc(func(context.Context, Config) error { return nil }), Stderr: stderr, Getwd: func() (string, error) { return t.TempDir(), nil }}
	if exit := app.Run(context.Background(), []string{"--port", "bad"}); exit != ExitUsage {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
}
