// Package issuer resolves the OIDC issuer URL for a given request host,
// allowing accountd to serve multiple canonical origins (local + public)
// from a single instance.
package issuer

import (
	"context"
	"net/http"
	"strings"
)

type ctxKey struct{}

// hostToIssuer maps a request host (without port) to its canonical issuer.
var hostToIssuer = map[string]string{
	"account.local":         "http://account.local",
	"account.zealhaven.net": "https://account.zealhaven.net",
	"localhost":             "http://localhost:8082",
	"127.0.0.1":             "http://127.0.0.1:8082",
}

// ForHost returns the canonical issuer for a host (port stripped), or "".
func ForHost(host string) string {
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	return hostToIssuer[host]
}

// ForRequest returns the canonical issuer for r, or "" if unknown.
func ForRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	return ForHost(r.Host)
}

// WithIssuer stores iss in ctx.
func WithIssuer(ctx context.Context, iss string) context.Context {
	return context.WithValue(ctx, ctxKey{}, iss)
}

// FromContext returns the issuer stored in ctx, or "".
func FromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKey{}).(string); ok {
		return v
	}
	return ""
}
