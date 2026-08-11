package metadata

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

const catalogQuery = `
SELECT
    n.nspname,
    c.relname,
    COALESCE(obj_description(c.oid, 'pg_class'), ''),
    a.attname,
    a.attnum,
    format_type(a.atttypid, a.atttypmod),
    tn.nspname,
    t.typname,
    t.typtype,
    COALESCE(bt.typname, ''),
    NOT a.attnotnull,
    pg_get_expr(ad.adbin, ad.adrelid),
    COALESCE(col_description(c.oid, a.attnum), ''),
    COALESCE(pk.ordinality, 0),
    a.attidentity,
    COALESCE(seq_ns.nspname, ''),
    COALESCE(seq.relname, '')
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid
JOIN pg_catalog.pg_type t ON t.oid = a.atttypid
JOIN pg_catalog.pg_namespace tn ON tn.oid = t.typnamespace
LEFT JOIN pg_catalog.pg_type bt ON bt.oid = t.typelem
LEFT JOIN pg_catalog.pg_attrdef ad ON ad.adrelid = c.oid AND ad.adnum = a.attnum
LEFT JOIN LATERAL (
    SELECT key.ordinality
    FROM pg_catalog.pg_index i
    CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS key(attnum, ordinality)
    WHERE i.indrelid = c.oid AND i.indisprimary AND key.attnum = a.attnum
) pk ON true
LEFT JOIN pg_catalog.pg_depend dep ON dep.refobjid = c.oid AND dep.refobjsubid = a.attnum AND dep.deptype IN ('a', 'i')
LEFT JOIN pg_catalog.pg_class seq ON seq.oid = dep.objid AND seq.relkind = 'S'
LEFT JOIN pg_catalog.pg_namespace seq_ns ON seq_ns.oid = seq.relnamespace
WHERE c.relkind IN ('r', 'p')
  AND a.attnum > 0
  AND NOT a.attisdropped
  AND n.nspname IN (%s)
ORDER BY n.nspname, c.relname, a.attnum`

// Table identifies a PostgreSQL table by both schema and name.
type Table struct {
	Schema  string
	Name    string
	Comment string
	Columns []Column
}

// QualifiedName returns the unquoted schema-qualified table name.
func (t Table) QualifiedName() string { return t.Schema + "." + t.Name }

// Column contains the PostgreSQL metadata needed by model generation.
type Column struct {
	Name            string
	Ordinal         int
	FormattedType   string
	TypeSchema      string
	TypeName        string
	TypeKind        string
	ElementType     string
	Nullable        bool
	Default         *string
	Comment         string
	PrimaryKey      bool
	PrimaryKeyOrder int
	Identity        string
	SequenceSchema  string
	SequenceName    string
	AutoIncrement   bool
}

// Discoverer reads table metadata from PostgreSQL system catalogs.
type Discoverer struct{ db *sql.DB }

func NewDiscoverer(db *sql.DB) *Discoverer { return &Discoverer{db: db} }

// Discover returns metadata for the requested schemas. An empty list means public.
func (d *Discoverer) Discover(ctx context.Context, schemas ...string) ([]Table, error) {
	if len(schemas) == 0 {
		schemas = []string{"public"}
	}
	unique := make(map[string]struct{}, len(schemas))
	cleaned := make([]string, 0, len(schemas))
	for _, schema := range schemas {
		if schema == "" {
			return nil, fmt.Errorf("metadata: schema must not be empty")
		}
		if _, exists := unique[schema]; !exists {
			unique[schema] = struct{}{}
			cleaned = append(cleaned, schema)
		}
	}
	sort.Strings(cleaned)
	placeholders := make([]string, len(cleaned))
	args := make([]any, len(cleaned))
	for i, schema := range cleaned {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = schema
	}
	rows, err := d.db.QueryContext(ctx, fmt.Sprintf(catalogQuery, strings.Join(placeholders, ", ")), args...)
	if err != nil {
		return nil, fmt.Errorf("metadata: query catalogs: %w", err)
	}
	defer rows.Close()

	tables := make([]Table, 0)
	indexes := make(map[string]int)
	for rows.Next() {
		var table Table
		var column Column
		var defaultValue sql.NullString
		var pkOrder int
		if err := rows.Scan(
			&table.Schema, &table.Name, &table.Comment,
			&column.Name, &column.Ordinal, &column.FormattedType,
			&column.TypeSchema, &column.TypeName, &column.TypeKind, &column.ElementType,
			&column.Nullable, &defaultValue, &column.Comment, &pkOrder,
			&column.Identity, &column.SequenceSchema, &column.SequenceName,
		); err != nil {
			return nil, fmt.Errorf("metadata: scan catalog row: %w", err)
		}
		if defaultValue.Valid {
			column.Default = &defaultValue.String
		}
		column.PrimaryKeyOrder = pkOrder
		column.PrimaryKey = pkOrder > 0
		column.AutoIncrement = column.Identity != "" || column.SequenceName != "" || isNextvalDefault(column.Default)

		key := table.QualifiedName()
		index, exists := indexes[key]
		if !exists {
			indexes[key] = len(tables)
			tables = append(tables, table)
			index = len(tables) - 1
		}
		tables[index].Columns = append(tables[index].Columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metadata: iterate catalog rows: %w", err)
	}
	sortTables(tables)
	return tables, nil
}

func isNextvalDefault(value *string) bool {
	return value != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(*value)), "nextval(")
}

func sortTables(tables []Table) {
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].Schema != tables[j].Schema {
			return tables[i].Schema < tables[j].Schema
		}
		return tables[i].Name < tables[j].Name
	})
	for i := range tables {
		sort.SliceStable(tables[i].Columns, func(a, b int) bool {
			if tables[i].Columns[a].Ordinal != tables[i].Columns[b].Ordinal {
				return tables[i].Columns[a].Ordinal < tables[i].Columns[b].Ordinal
			}
			return tables[i].Columns[a].Name < tables[i].Columns[b].Name
		})
	}
}
