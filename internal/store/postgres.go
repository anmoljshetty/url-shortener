package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// Compile-time assertion that *PostgresStore satisfies URLStore.
var _ URLStore = (*PostgresStore)(nil)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Save(ctx context.Context, originalURL string) (string, error) {
	// Claim the next sequence ID first so we can generate the code from it
	// and insert a complete row with a non-null code in one INSERT.
	var id int64
	if err := s.db.QueryRowContext(
		ctx,
		"SELECT nextval(pg_get_serial_sequence('urls', 'id'))",
	).Scan(&id); err != nil {
		return "", fmt.Errorf("next url id: %w", err)
	}

	code := strconv.FormatInt(id, 10)

	// Parameterized placeholders ($1, $2, $3) keep SQL structure separate from
	// user input, preventing SQL injection.
	if _, err := s.db.ExecContext(
		ctx,
		"INSERT INTO urls (id, code, original_url) VALUES ($1, $2, $3)",
		id, code, originalURL,
	); err != nil {
		return "", fmt.Errorf("insert url: %w", err)
	}

	return code, nil
}

func (s *PostgresStore) FindByCode(ctx context.Context, code string) (string, error) {
	var originalURL string
	err := s.db.QueryRowContext(
		ctx,
		"SELECT original_url FROM urls WHERE code = $1",
		code,
	).Scan(&originalURL)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("query url by code: %w", err)
	}

	return originalURL, nil
}
