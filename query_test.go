package gpostgresql

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func dryRunQuery(t *testing.T) *QueryBuilder {
	t.Helper()
	sqlDB, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	return newQueryBuilder(db)
}

func TestQueryBuilderChainAndPage(t *testing.T) {
	query := dryRunQuery(t).Model(&queryTestModel{}).
		Where("name = ?", "alice").Order("id DESC").Page(2, 10)
	statement := query.Find(&[]queryTestModel{}).Statement
	if statement.SQL.String() == "" {
		t.Fatal("expected generated SQL")
	}
	if statement.Vars[0] != "alice" {
		t.Fatalf("expected bound value, got %#v", statement.Vars)
	}
	if statement.Clauses["LIMIT"].Expression == nil {
		t.Fatal("expected pagination clause")
	}
}

func TestQueryBuilderCloneIndependent(t *testing.T) {
	base := dryRunQuery(t).Model(&queryTestModel{}).Where("active = ?", true)
	clone := base.Clone().Where("name = ?", "alice")
	baseStatement := base.Find(&[]queryTestModel{}).Statement
	cloneStatement := clone.Find(&[]queryTestModel{}).Statement
	if len(baseStatement.Vars) != 1 {
		t.Fatalf("base query was changed: %#v", baseStatement.Vars)
	}
	if len(cloneStatement.Vars) != 2 {
		t.Fatalf("clone query did not retain independent condition: %#v", cloneStatement.Vars)
	}
}

type queryTestModel struct {
	ID     int
	Name   string
	Active bool
}

func TestQueryBuilderRejectsInvalidLockStrength(t *testing.T) {
	query := dryRunQuery(t).Lock("UPDATE; DROP TABLE users")
	if err := query.db.Error; err == nil {
		t.Fatal("expected error for invalid lock strength")
	}
}

func TestQueryBuilderAcceptsValidLockStrength(t *testing.T) {
	for _, strength := range []string{"UPDATE", "NO KEY UPDATE", "SHARE", "KEY SHARE"} {
		query := dryRunQuery(t).Lock(strength)
		if err := query.db.Error; err != nil {
			t.Fatalf("unexpected error for strength %q: %v", strength, err)
		}
	}
}

func TestQueryBuilderWhereInBindsValuesNotIdentifiers(t *testing.T) {
	query := dryRunQuery(t).Model(&queryTestModel{}).WhereIn("status", []string{"active", "pending"})
	statement := query.Find(&[]queryTestModel{}).Statement
	sql := statement.SQL.String()
	if !strings.Contains(sql, "status IN ($1,$2)") {
		t.Fatalf("expected parameterized IN placeholders, got %q", sql)
	}
	if strings.Contains(sql, "active") {
		t.Fatalf("value was inlined into SQL instead of being parameterized: %q", sql)
	}
}
