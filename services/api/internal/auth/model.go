// Package auth implements admin login, sessions, CSRF protection and the admin auth middleware.
package auth

import "time"

// Policy values (PLAN §5).
const (
	SessionAbsoluteTTL = 7 * 24 * time.Hour
	SessionIdleTTL     = 12 * time.Hour
	TouchInterval      = time.Minute
	MaxFailedLogins    = 5
	LockoutDuration    = 15 * time.Minute

	CookieNameProd = "__Host-admin_session"
	CookieNameDev  = "admin_session"
)

// Admin is the public view of an admin user.
type Admin struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

type adminRecord struct {
	Admin
	PasswordHash   string
	IsActive       bool
	FailedAttempts int
	LockedUntil    *time.Time
}

type sessionRecord struct {
	ID         int64
	Admin      Admin
	LastSeenAt time.Time
}

// LoginRequest is the login body. Login accepts an email or a username.
type LoginRequest struct {
	Login    string `json:"login" validate:"required,max=254"`
	Password string `json:"password" validate:"required,max=256"`
}

// SessionResponse is returned by login and /auth/me.
type SessionResponse struct {
	Admin     Admin  `json:"admin"`
	CSRFToken string `json:"csrf_token"`
}
