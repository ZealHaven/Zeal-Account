package service

import "testing"

func TestUsernameBase(t *testing.T) {
	cases := []struct {
		name    string
		profile GoogleProfile
		want    string
	}{
		{"email local part", GoogleProfile{Email: "Alice.Smith@Example.com"}, "alice.smith"},
		{"invalid chars", GoogleProfile{Email: "a b+c@example.com"}, "a-b-c"},
		{"fallback to name", GoogleProfile{Name: "Bob Jones"}, "bob-jones"},
		{"fallback to subject", GoogleProfile{Subject: "12345"}, "12345"},
		{"short local part", GoogleProfile{Email: "x@example.com"}, "userx"},
		{"long local part", GoogleProfile{Email: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa@example.com"}, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := usernameBase(tc.profile)
			if got != tc.want {
				t.Fatalf("usernameBase = %q, want %q", got, tc.want)
			}
		})
	}
}
