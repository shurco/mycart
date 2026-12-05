package queries

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrRefreshTokenConsumed is returned by RotateRefreshToken when the old token
// does not exist or has already been rotated by a concurrent request.
var ErrRefreshTokenConsumed = errors.New("refresh token not found or already consumed")

// AddRefreshToken stores a new refresh token.
func (q *SettingQueries) AddRefreshToken(ctx context.Context, id, userID, role string, expiresAt int64) error {
	now := time.Now().Unix()
	// Sweep expired rows opportunistically so the table does not grow without
	// bound (mirrors AddSession). The error is intentionally ignored — a failed
	// sweep must not block token issuance.
	_, _ = q.DB.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE expires_at < ?`, now)

	_, err := q.DB.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, role, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, userID, role, expiresAt, now)
	return err
}

// GetRefreshToken returns the user_id and role for a valid, non-expired refresh token.
// Returns an error if the token doesn't exist or is expired.
func (q *SettingQueries) GetRefreshToken(ctx context.Context, id string) (userID, role string, err error) {
	now := time.Now().Unix()

	err = q.DB.QueryRowContext(ctx,
		`SELECT user_id, role FROM refresh_tokens WHERE id = ? AND expires_at > ?`,
		id, now).Scan(&userID, &role)
	if err != nil {
		return "", "", fmt.Errorf("refresh token not found or expired: %w", err)
	}

	return userID, role, nil
}

// RotateRefreshToken atomically revokes oldRefreshID and stores a new refresh
// token + session row. The session upsert ensures the row is present even when
// the previous one expired and was swept by an AddSession call.
//
// Returns ErrRefreshTokenConsumed if oldRefreshID was not found (already rotated
// or expired), so the caller can return 400 without logging a stack trace.
func (q *SettingQueries) RotateRefreshToken(
	ctx context.Context,
	oldRefreshID, newRefreshID, sessionID, sessionValue, role string,
	sessionExp, refreshExp int64,
) error {
	tx, err := q.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().Unix()

	res, err := tx.ExecContext(ctx,
		`DELETE FROM refresh_tokens WHERE id = ? AND expires_at > ?`, oldRefreshID, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrRefreshTokenConsumed
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO session (key, value, expires) VALUES (?, ?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value, expires = excluded.expires`,
		sessionID, sessionValue, sessionExp)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, role, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		newRefreshID, sessionID, role, refreshExp, now)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// DeleteRefreshToken removes a refresh token by id. Idempotent.
func (q *SettingQueries) DeleteRefreshToken(ctx context.Context, id string) error {
	_, err := q.DB.ExecContext(ctx,
		`DELETE FROM refresh_tokens WHERE id = ?`, id)
	return err
}

// DeleteRefreshTokensByUser removes all refresh tokens for a given user_id and role.
// Called on sign-out to revoke all refresh tokens.
func (q *SettingQueries) DeleteRefreshTokensByUser(ctx context.Context, userID, role string) error {
	_, err := q.DB.ExecContext(ctx,
		`DELETE FROM refresh_tokens WHERE user_id = ? AND role = ?`,
		userID, role)
	return err
}
