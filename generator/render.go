package generator

import (
	"bytes"
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

type JSONTagStyle string

const (
	JSONTagSnakeCase JSONTagStyle = "snake_case"
	JSONTagCamelCase JSONTagStyle = "camelCase"
	JSONTagOriginal  JSONTagStyle = "original"
)

// Config controls deterministic model rendering and output.
type Config struct {
	PackageName   string
	OutputDir     string
	OutputFile    string
	Schemas       []string
	Tables        []string
	TablePrefix   string
	SeparateFiles bool
	EnableGORMTag bool
	EnableJSONTag bool
	JSONTagStyle  JSONTagStyle
	TypeMapping   map[string]string
	FallbackType  string
}

func DefaultConfig() Config {
	return Config{
		PackageName: "models", OutputDir: "./models", OutputFile: "models.go",
		Schemas: []string{"public"}, EnableGORMTag: true, EnableJSONTag: true,
		JSONTagStyle: JSONTagSnakeCase, FallbackType: "interface{}",
	}
}

// Render returns formatted, compilable Go source and sorted unknown type names.
func Render(config Config, tables []metadata.Table) ([]byte, []string, error) {
	if config.PackageName == "" {
		return nil, nil, fmt.Errorf("generator: package name must not be empty")
	}
	if !validIdentifier(config.PackageName) {
		return nil, nil, fmt.Errorf("generator: invalid package name %q", config.PackageName)
	}
	selected := filterAndSortTables(tables, config.Tables)
	modelNames := modelNames(selected, config.TablePrefix)
	mapper := NewTypeMapper(config.TypeMapping, config.FallbackType)
	unknown := make(map[string]struct{})

	var models bytes.Buffer
	for tableIndex, table := range selected {
		columns := append([]metadata.Column(nil), table.Columns...)
		sort.SliceStable(columns, func(i, j int) bool {
			if columns[i].Ordinal != columns[j].Ordinal {
				return columns[i].Ordinal < columns[j].Ordinal
			}
			return columns[i].Name < columns[j].Name
		})
		structName := modelNames[tableIndex]
		if structName == "" {
			return nil, nil, fmt.Errorf("generator: table %s has no model name after removing prefix", table.QualifiedName())
		}
		fmt.Fprintf(&models, "// %s maps to PostgreSQL table %s.\n", structName, table.QualifiedName())
		fmt.Fprintf(&models, "type %s struct {\n", structName)
		usedNames := make(map[string]int)
		for _, column := range columns {
			fieldName := uniqueFieldName(exportedName(column.Name), usedNames)
			mapping := mapper.Map(column)
			if mapping.Fallback {
				unknown[unknownTypeName(column)] = struct{}{}
			}
			fmt.Fprintf(&models, "\t%s %s", fieldName, mapping.GoType)
			if tags := buildTags(config, column); tags != "" {
				fmt.Fprintf(&models, " %s", tags)
			}
			if column.Comment != "" {
				fmt.Fprintf(&models, " // %s", strings.ReplaceAll(column.Comment, "\n", " "))
			}
			models.WriteByte('\n')
		}
		models.WriteString("}\n\n")
		fmt.Fprintf(&models, "func (%s) TableName() string { return %s }\n\n", structName, strconv.Quote(table.QualifiedName()))
	}

	var source bytes.Buffer
	fmt.Fprintf(&source, "package %s\n\n", config.PackageName)
	imports := requiredImports(models.String())
	if len(imports) > 0 {
		source.WriteString("import (\n")
		for _, path := range imports {
			fmt.Fprintf(&source, "\t%q\n", path)
		}
		source.WriteString(")\n\n")
	}
	source.Write(models.Bytes())
	formatted, err := format.Source(source.Bytes())
	if err != nil {
		return nil, nil, fmt.Errorf("generator: format source: %w", err)
	}
	return formatted, sortedUnknownTypes(unknown), nil
}

func buildTags(config Config, column metadata.Column) string {
	tags := make([]string, 0, 2)
	if config.EnableGORMTag {
		gorm := []string{"column:" + column.Name, "type:" + column.FormattedType}
		if column.PrimaryKey {
			gorm = append(gorm, "primaryKey")
		}
		if column.AutoIncrement {
			gorm = append(gorm, "autoIncrement")
		}
		if !column.Nullable {
			gorm = append(gorm, "not null")
		}
		if column.Default != nil {
			gorm = append(gorm, "default:"+escapeTagValue(*column.Default))
		}
		if column.Comment != "" {
			gorm = append(gorm, "comment:"+escapeTagValue(column.Comment))
		}
		tags = append(tags, `gorm:"`+strings.Join(gorm, ";")+`"`)
	}
	if config.EnableJSONTag {
		tags = append(tags, `json:"`+jsonName(column.Name, config.JSONTagStyle)+`"`)
	}
	if len(tags) == 0 {
		return ""
	}
	return "`" + strings.Join(tags, " ") + "`"
}

func escapeTagValue(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "`", "'")
	value = strings.ReplaceAll(value, ";", "\\;")
	return strings.ReplaceAll(value, `"`, `\"`)
}

func jsonName(name string, style JSONTagStyle) string {
	switch style {
	case JSONTagCamelCase:
		value := exportedName(name)
		if value == "" {
			return name
		}
		runes := []rune(value)
		runes[0] = unicode.ToLower(runes[0])
		return string(runes)
	case JSONTagOriginal:
		return name
	default:
		return snakeCase(name)
	}
}

func filterAndSortTables(tables []metadata.Table, filters []string) []metadata.Table {
	allowed := make(map[string]struct{}, len(filters))
	for _, filter := range filters {
		allowed[filter] = struct{}{}
	}
	selected := make([]metadata.Table, 0, len(tables))
	for _, table := range tables {
		if len(allowed) > 0 {
			_, qualified := allowed[table.QualifiedName()]
			_, unqualified := allowed[table.Name]
			if !qualified && !unqualified {
				continue
			}
		}
		clone := table
		clone.Columns = append([]metadata.Column(nil), table.Columns...)
		selected = append(selected, clone)
	}
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].Schema != selected[j].Schema {
			return selected[i].Schema < selected[j].Schema
		}
		return selected[i].Name < selected[j].Name
	})
	return selected
}

func modelNames(tables []metadata.Table, prefix string) []string {
	result := make([]string, len(tables))
	counts := make(map[string]int, len(tables))
	for i, table := range tables {
		name := exportedName(strings.TrimPrefix(table.Name, prefix))
		result[i] = name
		counts[name]++
	}
	for i, table := range tables {
		if counts[result[i]] > 1 {
			result[i] = exportedName(table.Schema) + result[i]
		}
	}
	return result
}

func requiredImports(source string) []string {
	candidates := map[string]string{"json.": "encoding/json", "net.": "net", "time.": "time"}
	imports := make([]string, 0, len(candidates))
	for marker, path := range candidates {
		if strings.Contains(source, marker) {
			imports = append(imports, path)
		}
	}
	sort.Strings(imports)
	return imports
}

func exportedName(value string) string {
	parts := splitName(value)
	var result strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(strings.ToLower(part))
		runes[0] = unicode.ToUpper(runes[0])
		result.WriteString(string(runes))
	}
	name := result.String()
	if name != "" && unicode.IsDigit([]rune(name)[0]) {
		return "Field" + name
	}
	return name
}

func snakeCase(value string) string {
	return strings.ToLower(strings.Join(splitName(value), "_"))
}

func splitName(value string) []string {
	var parts []string
	var current []rune
	runes := []rune(value)
	flush := func() {
		if len(current) > 0 {
			parts = append(parts, string(current))
			current = nil
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && len(current) > 0 {
			flush()
		}
		current = append(current, r)
	}
	flush()
	return parts
}

func uniqueFieldName(name string, used map[string]int) string {
	if name == "" {
		name = "Field"
	}
	used[name]++
	if used[name] == 1 {
		return name
	}
	return fmt.Sprintf("%s%d", name, used[name])
}

func validIdentifier(value string) bool {
	for i, r := range value {
		if !(unicode.IsLetter(r) || r == '_' || (i > 0 && unicode.IsDigit(r))) {
			return false
		}
	}
	return value != ""
}
