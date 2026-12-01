package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
)

// Error codes.
const (
	CodeInvalidCredentials = "INVALID_CREDENTIALS"
	CodeAccountLocked      = "ACCOUNT_LOCKED"
)

var (
	errInvalidCredentials = httpx.NewError(http.StatusUnauthorized, CodeInvalidCredentials, "Invalid login or password.")
	errAccountLocked      = httpx.NewError(http.StatusTooManyRequests, CodeAccountLocked, "Too many failed attempts. Try again in 15 minutes.")
)

// Service handles login, logout and session lookup.
type Service struct {
	pool       *pgxpool.Pool
	repo       repository
	csrfSecret []byte
	now        func() time.Time
}

// NewService creates the auth service.
func NewService(pool *pgxpool.Pool, csrfSecret []byte) *Service {
	return &Service{pool: pool, csrfSecret: csrfSecret, now: time.Now}
}

// Login verifies credentials and creates a session. It returns the raw session
// token (for the cookie) and the response body.
func (s *Service) Login(ctx context.Context, req LoginRequest) (string, *SessionResponse, error) {
	login := strings.ToLower(strings.TrimSpace(req.Login))
	a, err := s.repo.findAdminByLogin(ctx, s.pool, login)
	if err != nil {
		return "", nil, err
	}
	if a == nil {
		// Spend the same time as a real check so timing does not reveal valid logins.
		security.DummyVerify(req.Password)
		s.auditFailure(ctx, 0, login, "unknown_user")
		return "", nil, errInvalidCredentials
	}
	if a.LockedUntil != nil && a.LockedUntil.After(s.now()) {
		s.auditFailure(ctx, a.ID, login, "locked")
		return "", nil, errAccountLocked
	}
	ok, err := security.VerifyPassword(req.Password, a.PasswordHash)
	if err != nil {
		return "", nil, httpx.Internal(err)
	}
	if !ok || !a.IsActive {
		locked, err := s.repo.recordFailure(ctx, s.pool, a.ID)
		if err != nil {
			return "", nil, err
		}
		reason := "wrong_password"
		if !a.IsActive {
			reason = "inactive"
		}
		s.auditFailure(ctx, a.ID, login, reason)
		if locked {
			return "", nil, errAccountLocked
		}
		return "", nil, errInvalidCredentials
	}

	token, err := security.NewToken()
	if err != nil {
		return "", nil, err
	}
	newHash := ""
	if security.NeedsRehash(a.PasswordHash) {
		if h, err := security.HashPassword(req.Password); err == nil {
			newHash = h
		}
	}
	var ua *string
	if v := httpx.UserAgent(ctx); v != "" {
		ua = &v
	}
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.recordSuccess(ctx, tx, a.ID, newHash); err != nil {
			return err
		}
		if err := s.repo.createSession(ctx, tx, a.ID, security.HashToken(token), httpx.ClientIPPtr(ctx), ua, s.now().Add(SessionAbsoluteTTL)); err != nil {
			return err
		}
		return audit.WriteAs(ctx, tx, a.ID, audit.ActionLogin, audit.EntityAdminUser, a.ID, nil)
	})
	if err != nil {
		return "", nil, err
	}
	return token, &SessionResponse{Admin: a.Admin, CSRFToken: security.CSRFToken(s.csrfSecret, token)}, nil
}

func (s *Service) auditFailure(ctx context.Context, adminID int64, login, reason string) {
	if len(login) > 254 {
		login = login[:254]
	}
	if err := audit.WriteAs(ctx, s.pool, 0, audit.ActionLoginFailed, audit.EntityAdminUser, adminID,
		map[string]any{"login": login, "reason": reason}); err != nil {
		slog.ErrorContext(ctx, "audit login failure", "error", err.Error())
	}
}

// Authenticate resolves a session token to its admin (nil if invalid/expired)
// and refreshes last_seen_at at most once per minute.
func (s *Service) Authenticate(ctx context.Context, token string) (*sessionRecord, error) {
	if !security.ValidTokenFormat(token) {
		return nil, nil
	}
	sess, err := s.repo.findSession(ctx, s.pool, security.HashToken(token))
	if err != nil || sess == nil {
		return nil, err
	}
	if s.now().Sub(sess.LastSeenAt) >= TouchInterval {
		if err := s.repo.touchSession(ctx, s.pool, sess.ID); err != nil {
			return nil, err
		}
	}
	return sess, nil
}

// Logout revokes the session.
func (s *Service) Logout(ctx context.Context, sess *sessionRecord) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.revokeSession(ctx, tx, sess.ID); err != nil {
			return err
		}
		return audit.WriteAs(ctx, tx, sess.Admin.ID, audit.ActionLogout, audit.EntityAdminUser, sess.Admin.ID, nil)
	})
}

// CSRFToken returns the CSRF token bound to a session token.
func (s *Service) CSRFToken(sessionToken string) string {
	return security.CSRFToken(s.csrfSecret, sessionToken)
}
