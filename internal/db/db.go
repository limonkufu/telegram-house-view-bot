package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	statusDraft     = "draft"
	statusBooked    = "booked"
	statusCancelled = "cancelled"
	statusAbandoned = "abandoned"
)

type Store struct {
	db *sql.DB
}

type Viewing struct {
	ID           int64
	UserID       int64
	ChatID       int64
	RightmoveURL string
	PropertyID   string
	Address      string
	Agency       string
	Price        string
	StartsAtUTC  *time.Time
	EndsAtUTC    *time.Time
	Timezone     string
	Status       string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func Open(databasePath string) (*sql.DB, error) {
	dsn := databasePath
	if !strings.HasPrefix(dsn, "file:") {
		dsn = "file:" + dsn
	}
	if !strings.Contains(dsn, "?") {
		dsn += "?_busy_timeout=5000&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func Migrate(ctx context.Context, db *sql.DB) error {
	schema := `
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS viewings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  chat_id INTEGER NOT NULL,
  rightmove_url TEXT NOT NULL,
  property_id TEXT,
  address TEXT,
  agency TEXT,
  price TEXT,
  starts_at_utc TEXT,
  ends_at_utc TEXT,
  timezone TEXT NOT NULL DEFAULT 'Europe/London',
  status TEXT NOT NULL DEFAULT 'draft',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_viewings_user_starts
ON viewings (user_id, starts_at_utc);

CREATE INDEX IF NOT EXISTS idx_viewings_property
ON viewings (property_id);

CREATE INDEX IF NOT EXISTS idx_viewings_status
ON viewings (status);
`
	_, err := db.ExecContext(ctx, schema)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE viewings ADD COLUMN price TEXT`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	return nil
}

func (s *Store) AbandonDrafts(ctx context.Context, userID int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
UPDATE viewings
SET status = ?, updated_at = ?
WHERE user_id = ? AND status = ?`,
		statusAbandoned, now, userID, statusDraft,
	)
	return err
}

func (s *Store) CancelDrafts(ctx context.Context, userID int64) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(ctx, `
UPDATE viewings
SET status = ?, updated_at = ?
WHERE user_id = ? AND status = ?`,
		statusCancelled, now, userID, statusDraft,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) DeleteViewing(ctx context.Context, userID, viewingID int64) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
DELETE FROM viewings
WHERE id = ? AND user_id = ?`,
		viewingID, userID,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) DeletePropertyViewings(ctx context.Context, userID int64, propertyID, rightmoveURL string) (int64, error) {
	query, args := propertyDeleteQuery(userID, propertyID, rightmoveURL)
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) CountPropertyViewings(ctx context.Context, userID int64, propertyID, rightmoveURL string) (int64, error) {
	query, args := propertyCountQuery(userID, propertyID, rightmoveURL)
	var count int64
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CreateDraftViewing(ctx context.Context, input Viewing) (Viewing, error) {
	if strings.TrimSpace(input.RightmoveURL) == "" {
		return Viewing{}, fmt.Errorf("rightmove_url is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(ctx, `
INSERT INTO viewings (
  user_id, chat_id, rightmove_url, property_id, address, agency, price,
  timezone, status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.UserID,
		input.ChatID,
		input.RightmoveURL,
		nullIfEmpty(input.PropertyID),
		nullIfEmpty(input.Address),
		nullIfEmpty(input.Agency),
		nullIfEmpty(input.Price),
		input.Timezone,
		statusDraft,
		now,
		now,
	)
	if err != nil {
		return Viewing{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Viewing{}, err
	}
	input.ID = id
	input.Status = statusDraft
	input.CreatedAt = time.Now().UTC()
	input.UpdatedAt = input.CreatedAt
	return input, nil
}

func (s *Store) FinalizeViewing(ctx context.Context, viewingID int64, startsAtUTC, endsAtUTC time.Time) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE viewings
SET starts_at_utc = ?, ends_at_utc = ?, status = ?, updated_at = ?
WHERE id = ?`,
		startsAtUTC.UTC().Format(time.RFC3339),
		endsAtUTC.UTC().Format(time.RFC3339),
		statusBooked,
		time.Now().UTC().Format(time.RFC3339),
		viewingID,
	)
	return err
}

func (s *Store) GetViewing(ctx context.Context, viewingID int64) (Viewing, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE id = ?`, viewingID)
	return scanViewing(row)
}

func (s *Store) ListUpcoming(ctx context.Context, userID int64, limit int) ([]Viewing, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE user_id = ? AND status = ? AND starts_at_utc >= ?
ORDER BY starts_at_utc ASC
LIMIT ?`,
		userID,
		statusBooked,
		time.Now().UTC().Format(time.RFC3339),
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanViewings(rows)
}

func (s *Store) ListUpcomingPage(ctx context.Context, userID int64, limit, offset int) ([]Viewing, error) {
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE user_id = ? AND status = ? AND starts_at_utc >= ?
ORDER BY starts_at_utc ASC
LIMIT ? OFFSET ?`,
		userID,
		statusBooked,
		time.Now().UTC().Format(time.RFC3339),
		limit,
		offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanViewings(rows)
}

func (s *Store) SearchViewings(ctx context.Context, userID int64, query string, limit int) ([]Viewing, error) {
	if limit <= 0 {
		limit = 10
	}
	query = strings.TrimSpace(query)
	rows, err := s.db.QueryContext(ctx, `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE user_id = ?
  AND (
    property_id = ?
    OR rightmove_url LIKE ?
    OR address LIKE ?
  )
ORDER BY updated_at DESC
LIMIT ?`,
		userID,
		query,
		"%"+query+"%",
		"%"+query+"%",
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanViewings(rows)
}

func (s *Store) ListAllViewings(ctx context.Context, userID int64, limit int) ([]Viewing, error) {
	base := `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE user_id = ?
ORDER BY COALESCE(starts_at_utc, created_at) ASC`
	args := []any{userID}
	if limit > 0 {
		base += "\nLIMIT ?"
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, base, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanViewings(rows)
}

func (s *Store) ListAllViewingsPage(ctx context.Context, userID int64, limit, offset int) ([]Viewing, error) {
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, user_id, chat_id, rightmove_url, property_id, address, agency, price,
       starts_at_utc, ends_at_utc, timezone, status, created_at, updated_at
FROM viewings
WHERE user_id = ?
ORDER BY COALESCE(starts_at_utc, created_at) ASC
LIMIT ? OFFSET ?`,
		userID,
		limit,
		offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanViewings(rows)
}

func scanViewing(row *sql.Row) (Viewing, error) {
	var (
		propertyID sql.NullString
		address    sql.NullString
		agency     sql.NullString
		price      sql.NullString
		startsUTC  sql.NullString
		endsUTC    sql.NullString
		createdAt  string
		updatedAt  string
		viewing    Viewing
	)
	err := row.Scan(
		&viewing.ID,
		&viewing.UserID,
		&viewing.ChatID,
		&viewing.RightmoveURL,
		&propertyID,
		&address,
		&agency,
		&price,
		&startsUTC,
		&endsUTC,
		&viewing.Timezone,
		&viewing.Status,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return Viewing{}, err
	}
	viewing.PropertyID = propertyID.String
	viewing.Address = address.String
	viewing.Agency = agency.String
	viewing.Price = price.String
	viewing.StartsAtUTC = parseTimeNullable(startsUTC)
	viewing.EndsAtUTC = parseTimeNullable(endsUTC)
	viewing.CreatedAt = mustParseTime(createdAt)
	viewing.UpdatedAt = mustParseTime(updatedAt)
	return viewing, nil
}

func scanViewings(rows *sql.Rows) ([]Viewing, error) {
	var viewings []Viewing
	for rows.Next() {
		var (
			propertyID sql.NullString
			address    sql.NullString
			agency     sql.NullString
			price      sql.NullString
			startsUTC  sql.NullString
			endsUTC    sql.NullString
			createdAt  string
			updatedAt  string
			viewing    Viewing
		)
		if err := rows.Scan(
			&viewing.ID,
			&viewing.UserID,
			&viewing.ChatID,
			&viewing.RightmoveURL,
			&propertyID,
			&address,
			&agency,
			&price,
			&startsUTC,
			&endsUTC,
			&viewing.Timezone,
			&viewing.Status,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, err
		}
		viewing.PropertyID = propertyID.String
		viewing.Address = address.String
		viewing.Agency = agency.String
		viewing.Price = price.String
		viewing.StartsAtUTC = parseTimeNullable(startsUTC)
		viewing.EndsAtUTC = parseTimeNullable(endsUTC)
		viewing.CreatedAt = mustParseTime(createdAt)
		viewing.UpdatedAt = mustParseTime(updatedAt)
		viewings = append(viewings, viewing)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return viewings, nil
}

func parseTimeNullable(value sql.NullString) *time.Time {
	if !value.Valid || value.String == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value.String)
	if err != nil {
		return nil
	}
	return &parsed
}

func mustParseTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func nullIfEmpty(value string) interface{} {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func propertyDeleteQuery(userID int64, propertyID, rightmoveURL string) (string, []any) {
	if strings.TrimSpace(propertyID) != "" {
		pattern := "%properties/" + strings.TrimSpace(propertyID) + "%"
		return `
DELETE FROM viewings
WHERE user_id = ? AND (property_id = ? OR rightmove_url LIKE ?)`,
			[]any{userID, propertyID, pattern}
	}
	return `
DELETE FROM viewings
WHERE user_id = ? AND rightmove_url = ?`,
		[]any{userID, rightmoveURL}
}

func propertyCountQuery(userID int64, propertyID, rightmoveURL string) (string, []any) {
	if strings.TrimSpace(propertyID) != "" {
		pattern := "%properties/" + strings.TrimSpace(propertyID) + "%"
		return `
SELECT COUNT(*)
FROM viewings
WHERE user_id = ? AND (property_id = ? OR rightmove_url LIKE ?)`,
			[]any{userID, propertyID, pattern}
	}
	return `
SELECT COUNT(*)
FROM viewings
WHERE user_id = ? AND rightmove_url = ?`,
		[]any{userID, rightmoveURL}
}
