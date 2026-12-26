package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://x", "BASE_URL": "https://lms.example.com/", "TRUST_PROXY": "true"}
	c, err := load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://lms.example.com" || !c.SecureCookies() || !c.TrustProxy || c.ListenAddr != ":8080" {
		t.Errorf("unexpected config: %+v", c)
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	env := map[string]string{"BASE_URL": "lms.example.com", "TRUST_PROXY": "maybe"}
	_, err := load(func(k string) string { return env[k] })
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"DATABASE_URL", "BASE_URL", "TRUST_PROXY"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}
