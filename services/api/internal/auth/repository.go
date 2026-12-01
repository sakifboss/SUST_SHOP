package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
)

type repository struct{}

func (repository) findAdminByLogin(ctx context.Context, db database.DBTX, login string) (*adminRecord, error) {
	var a adminRecord
	err := db.QueryRow(ctx, `
		SELECT id, email, username, full_name, role, password_hash, is_active, failed_login_attempts, locked_until
		FROM admin_users WHERE email = $1 OR username = $1`, login).
		Scan(&a.ID, &a.Email, &a.Username, &a.FullName, &a.Role, &a.PasswordHash, &a.IsActive, &a.FailedAttempts, &a.LockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find admin: %w", err)
	}
	return &a, nil
}

// recordFailure increments the failure counter atomically; on the 5th failure it
// locks the account for 15 minutes and resets the counter. Returns true when locked.
func (repository) recordFailure(ctx context.Context, db database.DBTX, id int64) (bool, error) {
	var locked bool
	err := db.QueryRow(ctx, `
		UPDATE admin_users SET
			locked_until = CASE WHEN failed_login_attempts + 1 >= $2 THEN now() + $3::interval ELSE locked_until END,
			failed_login_attempts = CASE WHEN failed_login_attempts + 1 >= $2 THEN 0 ELSE failed_login_attempts + 1 END
		WHERE id = $1
		RETURNING locked_until IS NOT NULL AND locked_until > now()`,
		id, MaxFailedLogins, fmt.Sprintf("%d seconds", int(LockoutDuration.Seconds()))).Scan(&locked)
	if err != nil {
		return false, fmt.Errorf("record login failure: %w", err)
	}
	return locked, nil
}

func (repository) recordSuccess(ctx context.Context, db database.DBTX, id int64, newHash string) error {
	_, err := db.Exec(ctx, `
		UPDATE admin_users SET failed_login_attempts = 0, locked_until = NULL, last_login_at = now(),
			password_hash = COALESCE(NULLIF($2, ''), password_hash)
		WHERE id = $1`, id, newHash)
	if err != nil {
		return fmt.Errorf("record login success: %w", err)
	}
	return nil
}

func (repository) createSession(ctx context.Context, db database.DBTX, adminID int64, tokenHash []byte, ip, ua *string, expires time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO admin_sessions (admin_user_id, token_hash, ip_address, user_agent, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, adminID, tokenHash, ip, ua, expires)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// findSession returns a live session: not revoked, not past its absolute expiry,
// used within the idle window, and belonging to an active admin.
func (repository) findSession(ctx context.Context, db database.DBTX, tokenHash []byte) (*sessionRecord, error) {
	var s sessionRecord
	err := db.QueryRow(ctx, `
		SELECT s.id, s.last_seen_at, a.id, a.email, a.username, a.full_name, a.role
		FROM admin_sessions s JOIN admin_users a ON a.id = s.admin_user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now()
		  AND s.last_seen_at > now() - $2::interval AND a.is_active`,
		tokenHash, fmt.Sprintf("%d seconds", int(SessionIdleTTL.Seconds()))).
		Scan(&s.ID, &s.LastSeenAt, &s.Admin.ID, &s.Admin.Email, &s.Admin.Username, &s.Admin.FullName, &s.Admin.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	return &s, nil
}

func (repository) touchSession(ctx context.Context, db database.DBTX, id int64) error {
	_, err := db.Exec(ctx, `UPDATE admin_sessions SET last_seen_at = now()
		WHERE id = $1 AND last_seen_at < now() - $2::interval`, id, fmt.Sprintf("%d seconds", int(TouchInterval.Seconds())))
	if err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

func (repository) revokeSession(ctx context.Context, db database.DBTX, id int64) error {
	_, err := db.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}
