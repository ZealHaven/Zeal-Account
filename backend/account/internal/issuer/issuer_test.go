package issuer_test

import (
	"net/http/httptest"
	"testing"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/issuer"
)

func TestResolve(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		configured string
		hosts      issuer.Hosts // nil = defaults
		want       string
	}{
		{
			name:       "canonical host without port",
			target:     "https://account.example.com/.well-known/openid-configuration",
			configured: "https://account.example.com",
			want:       "https://account.example.com",
		},
		{
			name:       "second canonical host via ISSUER_HOSTS",
			target:     "https://account-staging.example.com/login",
			configured: "https://account.example.com",
			hosts: issuer.Hosts{
				"account.example.com":         "https://account.example.com",
				"account-staging.example.com": "https://account-staging.example.com",
			},
			want: "https://account-staging.example.com",
		},
		{
			name:       "dev port matches canonical mapping",
			target:     "http://127.0.0.1:8082/healthz",
			configured: "http://127.0.0.1:8082",
			want:       "http://127.0.0.1:8082",
		},
		{
			name:       "ephemeral port uses configured issuer",
			target:     "http://127.0.0.1:38899/.well-known/openid-configuration",
			configured: "http://127.0.0.1:38899",
			want:       "http://127.0.0.1:38899",
		},
		{
			name:       "unknown host uses configured issuer",
			target:     "http://example.test:5173/login",
			configured: "https://account.example.com",
			want:       "https://account.example.com",
		},
		{
			name:       "known host when configured is empty",
			target:     "http://account.local/",
			configured: "",
			want:       "http://account.local",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tt.target, nil)
			if got := issuer.ResolveWithHosts(r, tt.configured, tt.hosts); got != tt.want {
				t.Fatalf("ResolveWithHosts(%q, %q) = %q, want %q", tt.target, tt.configured, got, tt.want)
			}
		})
	}
}

func TestParseHosts(t *testing.T) {
	hosts, err := issuer.ParseHosts("account.example.com=https://account.example.com/, account.local = http://account.local")
	if err != nil {
		t.Fatalf("ParseHosts: %v", err)
	}
	if hosts["account.example.com"] != "https://account.example.com" {
		t.Fatalf("trailing slash not trimmed: %q", hosts["account.example.com"])
	}
	if hosts["account.local"] != "http://account.local" {
		t.Fatalf("spacing not handled: %q", hosts["account.local"])
	}
	if got, err := issuer.ParseHosts(""); err != nil || got != nil {
		t.Fatalf("ParseHosts(\"\") = %v, %v; want nil, nil", got, err)
	}
	if _, err := issuer.ParseHosts("no-equals-sign"); err == nil {
		t.Fatalf("ParseHosts(malformed): got nil error, want refusal")
	}
}
