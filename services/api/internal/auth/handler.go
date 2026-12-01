package auth

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

type ctxKey struct{}

type sessionCtx struct {
	sess  *sessionRecord
	token string
}

// Handler exposes the auth endpoints and middleware.
type Handler struct {
	svc            *Service
	production     bool
	allowedOrigins map[string]bool
}

// NewHandler creates the auth handler. allowedOrigins are the origins accepted on
// state-changing admin requests (CSRF defence in depth).
func NewHandler(svc *Service, production bool, allowedOrigins []string) *Handler {
	m := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		m[strings.TrimRight(o, "/")] = true
	}
	return &Handler{svc: svc, production: production, allowedOrigins: m}
}

// CookieName returns the session cookie name for this environment.
func (h *Handler) CookieName() string {
	if h.production {
		return CookieNameProd
	}
	return CookieNameDev
}

func (h *Handler) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.CookieName(),
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.production,
		SameSite: http.SameSiteLaxMode,
	})
}

// Login handles POST /admin/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.originAllowed(r) {
		httpx.WriteError(w, r, httpx.Forbidden(httpx.CodeCSRFFailed, "Request origin is not allowed."))
		return
	}
	var req LoginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if fields := validate.Struct(req); fields != nil {
		httpx.WriteError(w, r, httpx.Validation(fields))
		return
	}
	token, resp, err := h.svc.Login(r.Context(), req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.setCookie(w, token, int(SessionAbsoluteTTL.Seconds()))
	httpx.OK(w, resp)
}

// Logout handles POST /admin/auth/logout (requires auth + CSRF).
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sc := fromContext(r.Context())
	if sc == nil {
		httpx.WriteError(w, r, httpx.Unauthorized())
		return
	}
	if err := h.svc.Logout(r.Context(), sc.sess); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.setCookie(w, "", -1)
	httpx.NoContent(w)
}

// Me handles GET /admin/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	sc := fromContext(r.Context())
	if sc == nil {
		httpx.WriteError(w, r, httpx.Unauthorized())
		return
	}
	httpx.OK(w, SessionResponse{Admin: sc.sess.Admin, CSRFToken: h.svc.CSRFToken(sc.token)})
}

// RequireAdmin rejects requests without a valid session (401) and puts the admin in the context.
func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(h.CookieName())
		if err != nil || c.Value == "" {
			httpx.WriteError(w, r, httpx.Unauthorized())
			return
		}
		sess, err := h.svc.Authenticate(r.Context(), c.Value)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if sess == nil {
			h.setCookie(w, "", -1)
			httpx.WriteError(w, r, httpx.Unauthorized())
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, &sessionCtx{sess: sess, token: c.Value})
		ctx = httpx.WithAdminID(ctx, sess.Admin.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireCSRF must run after RequireAdmin. For POST/PUT/PATCH/DELETE it requires
// an allowed Origin and a valid X-CSRF-Token bound to the session (403 otherwise).
func (h *Handler) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		sc := fromContext(r.Context())
		if sc == nil {
			httpx.WriteError(w, r, httpx.Unauthorized())
			return
		}
		if !h.originAllowed(r) {
			httpx.WriteError(w, r, httpx.Forbidden(httpx.CodeCSRFFailed, "Request origin is not allowed."))
			return
		}
		if !security.ValidCSRFToken(h.svc.csrfSecret, sc.token, r.Header.Get("X-CSRF-Token")) {
			httpx.WriteError(w, r, httpx.Forbidden(httpx.CodeCSRFFailed, "Missing or invalid CSRF token."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// originAllowed checks Origin (or, if absent, the Referer's origin) against the allowlist.
func (h *Handler) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		ref := r.Header.Get("Referer")
		if ref == "" {
			return false
		}
		u, err := url.Parse(ref)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return false
		}
		origin = u.Scheme + "://" + u.Host
	}
	return h.allowedOrigins[strings.TrimRight(origin, "/")]
}

func fromContext(ctx context.Context) *sessionCtx {
	sc, _ := ctx.Value(ctxKey{}).(*sessionCtx)
	return sc
}

// CurrentAdmin returns the authenticated admin from ctx (nil if none).
func CurrentAdmin(ctx context.Context) *Admin {
	if sc := fromContext(ctx); sc != nil {
		return &sc.sess.Admin
	}
	return nil
}
