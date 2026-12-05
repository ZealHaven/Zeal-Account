package handler

import "testing"

func TestSanitizeNext(t *testing.T) {
	cases := map[string]string{
		"":                "/",
		"/personas":       "/personas",
		"/authorize?x=y":  "/authorize?x=y",
		"//evil.example":  "/",
		"https://evil.co": "/",
		"personas":        "/",
	}
	for in, want := range cases {
		if got := sanitizeNext(in); got != want {
			t.Errorf("sanitizeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
