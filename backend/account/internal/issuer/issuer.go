// Package issuer resolves the OIDC issuer URL for a given request host,
// allowing accountd to serve multiple canonical origins (local + public)
// from a single instance.
package issuer

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

type ctxKey struct{}

// Hosts maps a request host (without port) to its canonical issuer URL.
// Deployments serving several public origins from one instance configure
// this via ISSUER_HOSTS; see ParseHosts.
type Hosts map[string]string

// DefaultHosts are the built-in loopback/local-development mappings used
// when ISSUER_HOSTS is unset. Public deployments should set ISSUER_HOSTS
// explicitly instead of relying on compiled-in hostnames.
var DefaultHosts = Hosts{
	"account.local": "http://account.local",
	"localhost":     "http://localhost:8082",
	"127.0.0.1":     "http://127.0.0.1:8082",
}

// ParseHosts parses an ISSUER_HOSTS value: comma-separated
// "host=issuerURL" pairs, e.g.
// "account.example.com=https://account.example.com,account.local=http://account.local".
// An empty value yields nil (callers fall back to DefaultHosts).
func ParseHosts(s string) (Hosts, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	hosts := Hosts{}
	for _, pair := range strings.Split(s, ",") {
		host, iss, ok := strings.Cut(strings.TrimSpace(pair), "=")
		host, iss = strings.TrimSpace(host), strings.TrimSpace(iss)
		if !ok || host == "" || iss == "" {
			return nil, fmt.Errorf("issuer: invalid ISSUER_HOSTS entry %q (want host=issuerURL)", pair)
		}
		hosts[host] = strings.TrimRight(iss, "/")
	}
	return hosts, nil
}

// ForHost returns the canonical issuer for a host (port stripped) under
// hosts, or "" when unmapped. A nil hosts uses DefaultHosts.
func ForHost(host string, hosts Hosts) string {
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	if hosts == nil {
		hosts = DefaultHosts
	}
	return hosts[host]
}

// ForRequest returns the canonical issuer for r under hosts, or "" if
// unknown. A nil hosts uses DefaultHosts.
func ForRequest(r *http.Request, hosts Hosts) string {
	if r == nil {
		return ""
	}
	return ForHost(r.Host, hosts)
}

// Resolve returns the issuer for a request under the default host map.
func Resolve(r *http.Request, configured string) string {
	return ResolveWithHosts(r, configured, nil)
}

// ResolveWithHosts returns the issuer for a request: the canonical mapping
// when the request arrives on the origin it describes, otherwise the
// configured issuer. A request carrying an explicit port that differs from
// the mapped issuer's port is an ephemeral origin (httptest servers,
// proxied dev ports), so the configured issuer is authoritative — otherwise
// a test server on a random port would advertise the hardcoded :8082 URL.
func ResolveWithHosts(r *http.Request, configured string, hosts Hosts) string {
	mapped := ForRequest(r, hosts)
	if mapped == "" || configured == "" {
		if mapped != "" {
			return mapped
		}
		return configured
	}
	_, reqPort, err := net.SplitHostPort(r.Host)
	if err != nil || reqPort == "" {
		return mapped
	}
	mappedURL, err := url.Parse(mapped)
	if err != nil || mappedURL.Port() == reqPort {
		return mapped
	}
	return configured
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
