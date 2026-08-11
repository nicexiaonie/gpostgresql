package generator

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

// GenerateFromSQLDB discovers PostgreSQL metadata and writes generated models.
func GenerateFromSQLDB(ctx context.Context, db *sql.DB, config Config) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("generator: sql database must not be nil")
	}
	return Generate(ctx, metadata.NewDiscoverer(db), config)
}
