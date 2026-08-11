package metadata

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDiscoverDefaultsToPublicAndParsesMetadata(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	columns := []string{
		"schema", "table", "table_comment", "column", "ordinal", "formatted_type",
		"type_schema", "type_name", "type_kind", "element_type", "nullable", "default",
		"column_comment", "pk_order", "identity", "sequence_schema", "sequence_name",
	}
	rows := sqlmock.NewRows(columns).
		AddRow("public", "orders", "orders table", "tenant_id", 1, "uuid", "pg_catalog", "uuid", "b", "", false, nil, "tenant", 1, "", "", "").
		AddRow("public", "orders", "orders table", "id", 2, "bigint", "pg_catalog", "int8", "b", "", false, "nextval('orders_id_seq'::regclass)", "identifier", 2, "", "public", "orders_id_seq").
		AddRow("public", "orders", "orders table", "payload", 3, "jsonb", "pg_catalog", "jsonb", "b", "", true, nil, "", 0, "", "", "")
	mock.ExpectQuery(regexp.QuoteMeta("AND n.nspname IN ($1)")).WithArgs("public").WillReturnRows(rows)

	tables, err := NewDiscoverer(db).Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 || tables[0].QualifiedName() != "public.orders" {
		t.Fatalf("unexpected tables: %#v", tables)
	}
	if len(tables[0].Columns) != 3 {
		t.Fatalf("unexpected columns: %#v", tables[0].Columns)
	}
	first, second := tables[0].Columns[0], tables[0].Columns[1]
	if !first.PrimaryKey || first.PrimaryKeyOrder != 1 || first.AutoIncrement {
		t.Fatalf("unexpected first primary key: %#v", first)
	}
	if !second.PrimaryKey || second.PrimaryKeyOrder != 2 || !second.AutoIncrement || second.SequenceName != "orders_id_seq" {
		t.Fatalf("unexpected sequence primary key: %#v", second)
	}
	if tables[0].Columns[2].Default != nil || !tables[0].Columns[2].Nullable {
		t.Fatalf("unexpected nullable column: %#v", tables[0].Columns[2])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverDistinguishesSameTableAcrossSchemas(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	columns := []string{
		"schema", "table", "table_comment", "column", "ordinal", "formatted_type",
		"type_schema", "type_name", "type_kind", "element_type", "nullable", "default",
		"column_comment", "pk_order", "identity", "sequence_schema", "sequence_name",
	}
	rows := sqlmock.NewRows(columns).
		AddRow("audit", "events", "", "id", 1, "bigint", "pg_catalog", "int8", "b", "", false, nil, "", 1, "a", "", "").
		AddRow("public", "events", "", "id", 1, "bigint", "pg_catalog", "int8", "b", "", false, nil, "", 1, "d", "", "")
	mock.ExpectQuery(regexp.QuoteMeta("AND n.nspname IN ($1, $2)")).WithArgs("audit", "public").WillReturnRows(rows)

	tables, err := NewDiscoverer(db).Discover(context.Background(), "public", "audit")
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 || tables[0].QualifiedName() != "audit.events" || tables[1].QualifiedName() != "public.events" {
		t.Fatalf("same-name tables were not distinguished: %#v", tables)
	}
	if !tables[0].Columns[0].AutoIncrement || !tables[1].Columns[0].AutoIncrement {
		t.Fatalf("identity columns not detected: %#v", tables)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
