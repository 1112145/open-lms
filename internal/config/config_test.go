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
	if c.BaseURL != "https://lms.example.com" || !c.SecureCookies() || !c.TrustProxy || c.ListenAddr != ":8080" || c.ClientIPHeader != "X-Forwarded-For" {
		t.Errorf("unexpected config: %+v", c)
	}
	for domain, want := range map[string]string{"": "https://lms.example.com", "hoc.example.vn:8443": "https://hoc.example.vn:8443"} {
		if got := c.SiteURL(domain); got != want {
			t.Errorf("domain %q: got %s", domain, got)
		}
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	env := map[string]string{"BASE_URL": "lms.example.com", "TRUST_PROXY": "maybe", "TIME_ZONE": "Mars", "MAX_UPLOAD_MB": "0", "S3_ENDPOINT": "s3"}
	_, err := load(func(k string) string { return env[k] })
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"DATABASE_URL", "BASE_URL", "TRUST_PROXY", "TIME_ZONE", "MAX_UPLOAD_MB", "S3_ENDPOINT", "S3_BUCKET"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}
