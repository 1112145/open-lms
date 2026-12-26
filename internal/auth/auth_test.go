package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	ctx := t.Context()
	hash, err := HashPassword(ctx, "mật khẩu rất dài")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, password string
		hash           *string
		want           bool
	}{
		{"correct", "mật khẩu rất dài", &hash, true},
		{"wrong", "mat khau rat dai", &hash, false},
		{"no password set", "", nil, false},
		{"too long", strings.Repeat("x", 1000), &hash, false},
	} {
		got, err := CheckPassword(ctx, tc.hash, tc.password)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v", tc.name, got, err)
		}
	}
	bad := "plain"
	if _, err := CheckPassword(ctx, &bad, "plain"); err == nil {
		t.Error("an unknown hash format should be an error")
	}
}

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		" An@Example.COM ":         "an@example.com",
		"An <an@example.com>":      "",
		"an@example.com\r\nBcc: x": "",
		"an":                       "",
		"":                         "",
	} {
		got, ok := NormalizeEmail(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: got %q, %v", in, got, ok)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Now()
	l := NewLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	l.Add("a")
	if !l.Allow("a") {
		t.Error("blocked too early")
	}
	l.Add("a")
	if l.Allow("a") {
		t.Error("limit not applied")
	}
	if !l.Allow("b") {
		t.Error("keys should be independent")
	}
	now = now.Add(2 * time.Minute)
	if !l.Allow("a") {
		t.Error("limit should end with the window")
	}
	l.Add("b")
	if len(l.counts) != 1 {
		t.Errorf("old counts were not removed: %v", l.counts)
	}
}
