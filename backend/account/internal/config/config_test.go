package config

import (
	"strings"
	"testing"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://account:account@localhost:5440/account?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6390/0")
}

func TestLoadRefusesDevDefaultsInProduction(t *testing.T) {
	cases := []struct {
		name      string
		keyEncHex string
		globalSec string
	}{
		{name: "both unset", keyEncHex: "", globalSec: ""},
		{name: "key is dev default", keyEncHex: devKeyEncHex, globalSec: strings.Repeat("s", 32)},
		{name: "secret is dev default", keyEncHex: strings.Repeat("ab", 32), globalSec: devGlobalSecret},
		{name: "both are dev defaults", keyEncHex: devKeyEncHex, globalSec: devGlobalSecret},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv("COOKIE_SECURE", "true")
			t.Setenv("KEY_ENC_HEX", tc.keyEncHex)
			t.Setenv("GLOBAL_SECRET", tc.globalSec)
			if _, err := Load(); err == nil {
				t.Fatalf("Load() with production dev defaults: got no error, want refusal")
			}
		})
	}
}

func TestLoadProductionWithRealSecrets(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("KEY_ENC_HEX", strings.Repeat("ab", 32))
	t.Setenv("GLOBAL_SECRET", strings.Repeat("s", 32))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with real secrets: %v", err)
	}
	if cfg.KeyEncHex != strings.Repeat("ab", 32) || cfg.GlobalSecret != strings.Repeat("s", 32) {
		t.Fatalf("Load() did not preserve secrets")
	}
}

func TestLoadDevDefaultsAllowedInDev(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("KEY_ENC_HEX", "")
	t.Setenv("GLOBAL_SECRET", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() in dev: %v", err)
	}
	if cfg.KeyEncHex != devKeyEncHex || cfg.GlobalSecret != devGlobalSecret {
		t.Fatalf("Load() in dev: got defaults %q/%q, want dev defaults", cfg.KeyEncHex, cfg.GlobalSecret)
	}
}
