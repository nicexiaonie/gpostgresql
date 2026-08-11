package generator

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

// TypeMapper maps PostgreSQL types to Go types. Overrides take precedence.
type TypeMapper struct {
	overrides map[string]string
	fallback  string
}

// TypeMapping reports the chosen Go type and whether it was a fallback.
type TypeMapping struct {
	GoType   string
	Fallback bool
}

func NewTypeMapper(overrides map[string]string, fallback string) *TypeMapper {
	if fallback == "" {
		fallback = "interface{}"
	}
	copyOverrides := make(map[string]string, len(overrides))
	for key, value := range overrides {
		copyOverrides[normalizeType(key)] = value
	}
	return &TypeMapper{overrides: copyOverrides, fallback: fallback}
}

func (m *TypeMapper) Map(column metadata.Column) TypeMapping {
	keys := []string{column.TypeSchema + "." + column.TypeName, column.TypeName, column.FormattedType}
	for _, key := range keys {
		if goType, ok := m.overrides[normalizeType(key)]; ok {
			return TypeMapping{GoType: goType}
		}
	}

	if column.ElementType != "" || strings.HasSuffix(column.TypeName, "[]") || strings.HasSuffix(column.FormattedType, "[]") {
		element := column.ElementType
		if element == "" {
			element = strings.TrimSuffix(column.TypeName, "[]")
			if element == column.TypeName {
				element = strings.TrimSuffix(column.FormattedType, "[]")
			}
		}
		mapped := m.mapBase(element)
		if mapped.Fallback {
			return TypeMapping{GoType: "[]" + m.fallback, Fallback: true}
		}
		return TypeMapping{GoType: "[]" + mapped.GoType}
	}
	if column.TypeKind == "e" {
		return TypeMapping{GoType: "string"}
	}
	return m.mapBase(column.TypeName)
}

func (m *TypeMapper) mapBase(name string) TypeMapping {
	name = normalizeType(name)
	if goType, ok := m.overrides[name]; ok {
		return TypeMapping{GoType: goType}
	}
	goType, ok := builtinTypes[name]
	if !ok {
		return TypeMapping{GoType: m.fallback, Fallback: true}
	}
	return TypeMapping{GoType: goType}
}

func normalizeType(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

var builtinTypes = map[string]string{
	"bool": "bool", "boolean": "bool",
	"int2": "int16", "smallint": "int16", "smallserial": "int16", "serial2": "int16",
	"int4": "int32", "integer": "int32", "int": "int32", "serial": "int32", "serial4": "int32",
	"int8": "int64", "bigint": "int64", "bigserial": "int64", "serial8": "int64",
	"float4": "float32", "real": "float32", "float8": "float64", "double precision": "float64",
	"numeric": "string", "decimal": "string", "money": "string",
	"char": "string", "bpchar": "string", "character": "string", "varchar": "string", "character varying": "string", "text": "string", "citext": "string", "name": "string",
	"bytea": "[]byte", "bit": "string", "varbit": "string", "bit varying": "string",
	"uuid": "string", "json": "json.RawMessage", "jsonb": "json.RawMessage", "xml": "string",
	"date": "time.Time", "timestamp": "time.Time", "timestamp without time zone": "time.Time", "timestamptz": "time.Time", "timestamp with time zone": "time.Time",
	"time": "time.Time", "time without time zone": "time.Time", "timetz": "time.Time", "time with time zone": "time.Time", "interval": "time.Duration",
	"inet": "net.IP", "cidr": "net.IPNet", "macaddr": "string", "macaddr8": "string",
}

func sortedUnknownTypes(unknown map[string]struct{}) []string {
	result := make([]string, 0, len(unknown))
	for value := range unknown {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func unknownTypeName(column metadata.Column) string {
	if column.TypeSchema != "" && column.TypeSchema != "pg_catalog" {
		return fmt.Sprintf("%s.%s", column.TypeSchema, column.TypeName)
	}
	return column.TypeName
}
