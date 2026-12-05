package repository

import "testing"

func TestNormalizeIdentity(t *testing.T) {
	cases := map[string]string{
		"  Alice@Example.COM ": "alice@example.com",
		"BOB":                  "bob",
		"  +62 812-3456  ":     "+62 812-3456",
		"":                     "",
	}
	for in, want := range cases {
		if got := NormalizeIdentity(in); got != want {
			t.Errorf("NormalizeIdentity(%q) = %q, want %q", in, got, want)
		}
	}
}
