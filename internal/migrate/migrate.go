package migrate

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed 0001_init.sql
var schema0001 string

//go:embed 0002_delivery_batches.sql
var schema0002 string

// migrations are applied in order. Each file is split into individual
// statements on a semicolon followed by a newline so the DSN need not use
// multiStatements.
var migrations = []string{schema0001, schema0002}

// Run executes every embedded migration SQL file against the database in order.
func Run(ctx context.Context, db *sql.DB) error {
	for _, m := range migrations {
		for _, stmt := range splitStatements(m) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migration failed: %w", err)
			}
		}
	}
	return nil
}

func splitStatements(sqlText string) []string {
	var out []string
	for _, stmt := range strings.Split(sqlText, ";\n") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if !strings.HasSuffix(stmt, ";") {
			stmt += ";"
		}
		out = append(out, stmt)
	}
	return out
}
