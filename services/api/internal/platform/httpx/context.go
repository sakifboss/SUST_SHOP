package httpx

import (
	"context"
	"net/netip"
)

type ctxKey int

const (
	requestIDKey ctxKey = iota
	clientIPKey
)

// WithRequestID stores the request id in ctx.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestID returns the request id from ctx ("" if none).
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// WithClientIP stores the resolved client IP in ctx.
func WithClientIP(ctx context.Context, ip netip.Addr) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

// ClientIP returns the resolved client IP (zero Addr if unknown).
func ClientIP(ctx context.Context) netip.Addr {
	ip, _ := ctx.Value(clientIPKey).(netip.Addr)
	return ip
}

// ClientIPPtr returns the client IP as a string pointer for nullable INET columns.
func ClientIPPtr(ctx context.Context) *string {
	ip := ClientIP(ctx)
	if !ip.IsValid() {
		return nil
	}
	s := ip.String()
	return &s
}

const (
	adminIDKey ctxKey = iota + 100
	userAgentKey
)

// WithAdminID stores the authenticated admin's id.
func WithAdminID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, adminIDKey, id)
}

// AdminID returns the authenticated admin's id (0 if none).
func AdminID(ctx context.Context) int64 {
	id, _ := ctx.Value(adminIDKey).(int64)
	return id
}

// WithUserAgent stores the (truncated) User-Agent header.
func WithUserAgent(ctx context.Context, ua string) context.Context {
	if len(ua) > 512 {
		ua = ua[:512]
	}
	return context.WithValue(ctx, userAgentKey, ua)
}

// UserAgent returns the stored User-Agent ("" if none).
func UserAgent(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentKey).(string)
	return ua
}
