package homebase

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
)

// hapStore keeps the HomeKit bridge's pairing state in the app database
// instead of the container's filesystem, which is lost on every redeploy.
type hapStore struct {
	db *sql.DB
}

// openHAPStore is the store over db, its values stored as text first made
// bytes again. localitas-go once sent a []byte argument as its base64 text,
// so those rows hold the base64 of what the bridge stored. A row
// decoded is a blob, so opening the store again, or two instances opening it,
// decodes each row once.
func openHAPStore(ctx context.Context, db *sql.DB) (*hapStore, error) {
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM hap_store WHERE typeof(value) = 'text'`)
	if err != nil {
		return nil, fmt.Errorf("hap store: find values stored as text: %w", err)
	}
	type textRow struct{ key, value string }
	var stored []textRow
	for rows.Next() {
		var r textRow
		if err := rows.Scan(&r.key, &r.value); err != nil {
			rows.Close()
			return nil, fmt.Errorf("hap store: read a value stored as text: %w", err)
		}
		stored = append(stored, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, r := range stored {
		value, err := base64.StdEncoding.DecodeString(r.value)
		if err != nil {
			logger.Warn("hap store: a value stored as text is not base64; left as it is", "key", r.key, "error", err)
			continue
		}
		if _, err := db.ExecContext(ctx, `UPDATE hap_store SET value = ? WHERE key = ? AND typeof(value) = 'text'`, value, r.key); err != nil {
			return nil, fmt.Errorf("hap store: store %s as bytes: %w", r.key, err)
		}
	}
	return &hapStore{db: db}, nil
}

func (s *hapStore) Set(key string, value []byte) error {
	_, err := s.db.ExecContext(context.Background(),
		`INSERT INTO hap_store (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *hapStore) Get(key string) ([]byte, error) {
	var value []byte
	err := s.db.QueryRowContext(context.Background(), `SELECT value FROM hap_store WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("hap store: no value for %s", key)
	}
	return value, err
}

func (s *hapStore) Delete(key string) error {
	_, err := s.db.ExecContext(context.Background(), `DELETE FROM hap_store WHERE key = ?`, key)
	return err
}

func (s *hapStore) KeysWithSuffix(suffix string) ([]string, error) {
	rows, err := s.db.QueryContext(context.Background(),
		`SELECT key FROM hap_store WHERE length(key) >= length(?) AND substr(key, length(key) - length(?) + 1) = ? ORDER BY key`, suffix, suffix, suffix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}
