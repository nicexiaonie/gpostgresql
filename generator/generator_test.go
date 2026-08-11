package generator

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

func TestTypeMappingBuiltinsOverridesArraysAndFallback(t *testing.T) {
	mapper := NewTypeMapper(map[string]string{"numeric": "decimal.Decimal", "app.status": "Status"}, "any")
	tests := []struct {
		column   metadata.Column
		want     string
		fallback bool
	}{
		{metadata.Column{TypeName: "uuid"}, "string", false},
		{metadata.Column{TypeName: "jsonb"}, "json.RawMessage", false},
		{metadata.Column{TypeName: "numeric"}, "decimal.Decimal", false},
		{metadata.Column{TypeName: "timestamptz"}, "time.Time", false},
		{metadata.Column{TypeName: "_int4", ElementType: "int4"}, "[]int32", false},
		{metadata.Column{TypeSchema: "app", TypeName: "status", TypeKind: "e"}, "Status", false},
		{metadata.Column{TypeSchema: "app", TypeName: "unknown"}, "any", true},
	}
	for _, test := range tests {
		got := mapper.Map(test.column)
		if got.GoType != test.want || got.Fallback != test.fallback {
			t.Errorf("Map(%#v) = %#v, want type %q fallback %v", test.column, got, test.want, test.fallback)
		}
	}
}

func TestRenderTagsStylesStableAndCompilable(t *testing.T) {
	defaultValue := "nextval('user_id_seq'::regclass)"
	tables := []metadata.Table{
		{Schema: "public", Name: "app_users", Columns: []metadata.Column{
			{Name: "display_name", Ordinal: 2, FormattedType: "text", TypeName: "text", Nullable: true},
			{Name: "user_id", Ordinal: 1, FormattedType: "bigint", TypeName: "int8", PrimaryKey: true, AutoIncrement: true, Default: &defaultValue},
		}},
	}
	config := DefaultConfig()
	config.TablePrefix = "app_"
	config.JSONTagStyle = JSONTagCamelCase
	first, unknown, err := Render(config, tables)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := Render(config, tables)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("rendering the same metadata was not stable")
	}
	if len(unknown) != 0 {
		t.Fatalf("unexpected unknown types: %v", unknown)
	}
	source := string(first)
	checks := []string{
		"type Users struct", `json:"userId"`, `json:"displayName"`,
		"primaryKey;autoIncrement", `return "public.app_users"`,
	}
	for _, check := range checks {
		if !strings.Contains(source, check) {
			t.Errorf("rendered source does not contain %q:\n%s", check, source)
		}
	}
	compileGeneratedSource(t, first)
}

func TestRenderTagSwitchesAndStyles(t *testing.T) {
	table := metadata.Table{Schema: "public", Name: "users", Columns: []metadata.Column{{Name: "DisplayName", Ordinal: 1, FormattedType: "text", TypeName: "text"}}}
	for _, test := range []struct {
		style JSONTagStyle
		want  string
	}{
		{JSONTagSnakeCase, `json:"display_name"`},
		{JSONTagCamelCase, `json:"displayName"`},
		{JSONTagOriginal, `json:"DisplayName"`},
	} {
		config := DefaultConfig()
		config.EnableGORMTag = false
		config.JSONTagStyle = test.style
		content, _, err := Render(config, []metadata.Table{table})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), test.want) || strings.Contains(string(content), "gorm:") {
			t.Errorf("unexpected tags for %s:\n%s", test.style, content)
		}
	}
}

func TestGenerateTablesFiltersAndWritesSingleAndSeparateFiles(t *testing.T) {
	tables := []metadata.Table{
		{Schema: "public", Name: "users", Columns: []metadata.Column{{Name: "id", Ordinal: 1, FormattedType: "bigint", TypeName: "int8"}}},
		{Schema: "audit", Name: "events", Columns: []metadata.Column{{Name: "id", Ordinal: 1, FormattedType: "uuid", TypeName: "uuid"}}},
	}
	dir := t.TempDir()
	config := DefaultConfig()
	config.OutputDir = dir
	config.Tables = []string{"audit.events"}
	if _, err := GenerateTables(config, tables); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "models.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "Users") || !strings.Contains(string(content), "Events") {
		t.Fatalf("table filter failed:\n%s", content)
	}

	config.Tables = nil
	config.SeparateFiles = true
	if _, err := GenerateTables(config, tables); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"audit_events_model.go", "public_users_model.go"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Errorf("expected separate file %s: %v", file, err)
		}
	}
}

func TestRenderSameNamedTablesAcrossSchemasCompiles(t *testing.T) {
	config := DefaultConfig()
	tables := []metadata.Table{
		{Schema: "audit", Name: "events", Columns: []metadata.Column{{Name: "id", Ordinal: 1, FormattedType: "bigint", TypeName: "int8"}}},
		{Schema: "public", Name: "events", Columns: []metadata.Column{{Name: "id", Ordinal: 1, FormattedType: "bigint", TypeName: "int8"}}},
	}
	content, _, err := Render(config, tables)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "type AuditEvents struct") || !strings.Contains(string(content), "type PublicEvents struct") {
		t.Fatalf("same-named tables were not disambiguated:\n%s", content)
	}
	compileGeneratedSource(t, content)
}

func TestGenerateSeparateFilesStagesAllContentBeforeReplacing(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "audit_events_model.go")
	original := []byte("existing content")
	if err := os.WriteFile(firstPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.OutputDir = dir
	config.SeparateFiles = true
	tables := []metadata.Table{
		{Schema: "audit", Name: "events", Columns: []metadata.Column{{Name: "id", Ordinal: 1, FormattedType: "bigint", TypeName: "int8"}}},
		{Schema: "public", Name: "broken", Columns: []metadata.Column{{Name: "value", Ordinal: 1, FormattedType: "custom", TypeName: "custom"}}},
	}
	config.FallbackType = "invalid-type"
	if _, err := GenerateTables(config, tables); err == nil {
		t.Fatal("expected rendering failure")
	}
	content, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, original) {
		t.Fatalf("first separate output changed before later rendering failed: %q", content)
	}
}

func compileGeneratedSource(t *testing.T, source []byte) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module generatedmodels\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models.go"), source, 0o644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "test", "./...")
	command.Dir = dir
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("generated package does not compile: %v\n%s\n%s", err, output, source)
	}
}

func TestGenerationFailureDoesNotReplaceExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.go")
	original := []byte("existing content")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.OutputDir = dir
	config.PackageName = "invalid-package"
	_, err := GenerateTables(config, []metadata.Table{{Schema: "public", Name: "users"}})
	if err == nil {
		t.Fatal("expected rendering failure")
	}
	content, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(content, original) {
		t.Fatalf("existing output changed after failure: %q", content)
	}
}
