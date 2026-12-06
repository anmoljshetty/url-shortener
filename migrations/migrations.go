package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
)

//all .sql files in this directory is embedded in sqlFiles

//go:embed *.sql
var sqlFiles embed.FS

// The main purpose of migrations.go is to automatically set up and update 
// your database schema (tables, columns, indexes) every time your application starts,
// without requiring manual SQL commands or external migration tools.

// Run executes all embedded .sql migration files in filename order.
// Because our migrations use IF NOT EXISTS, running them on startup is idempotent.
func Run(ctx context.Context, db *sql.DB) error {
	entries, err := fs.ReadDir(sqlFiles, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		content, err := sqlFiles.ReadFile(entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		if _, err := db.ExecContext(ctx, string(content)); err != nil {
			return fmt.Errorf("execute migration %s: %w", entry.Name(), err)
		}
	}

	return nil
}
