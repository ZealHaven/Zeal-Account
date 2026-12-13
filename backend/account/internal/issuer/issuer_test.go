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
		want       string
	}{
		{
			name:       "canonical host without port",
			target:     "https://account.zealhaven.id/.well-known/openid-configuration",
			configured: "https://account.zealhaven.id",
			want:       "https://account.zealhaven.id",
		},
		{
			name:       "second canonical host",
			target:     "https://account.zealhaven.net/login",
			configured: "https://account.zealhaven.id",
			want:       "https://account.zealhaven.net",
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
			configured: "https://account.zealhaven.id",
			want:       "https://account.zealhaven.id",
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
			if got := issuer.Resolve(r, tt.configured); got != tt.want {
				t.Fatalf("Resolve(%q, %q) = %q, want %q", tt.target, tt.configured, got, tt.want)
			}
		})
	}
}
