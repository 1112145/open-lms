package config

import (
	"slices"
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

func TestSSO(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://x", "GOOGLE_CLIENT_ID": "g", "GOOGLE_CLIENT_SECRET": "gs",
		"MICROSOFT_TENANT_ID": "9188040D-6C67-4C5B-B112-36A304B66DAD", "MICROSOFT_CLIENT_ID": "m", "MICROSOFT_CLIENT_SECRET": "ms"}
	getenv := func(k string) string { return env[k] }
	c, err := load(getenv)
	want := []SSO{{Google, "https://accounts.google.com", "g", "gs", false},
		{Microsoft, "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0", "m", "ms", false}}
	if err != nil || !slices.Equal(c.SSO, want) {
		t.Errorf("got %+v, %v", c.SSO, err)
	}
	// Any organization could make up an address, so only one of them is accepted.
	for _, tenant := range []string{"", "common", "organizations", "example.com"} {
		env["MICROSOFT_TENANT_ID"] = tenant
		if _, err := load(getenv); err == nil || !strings.Contains(err.Error(), "MICROSOFT_TENANT_ID") {
			t.Errorf("tenant %q: %v", tenant, err)
		}
	}
	delete(env, "GOOGLE_CLIENT_SECRET")
	if _, err := load(getenv); err == nil || !strings.Contains(err.Error(), "GOOGLE_CLIENT_SECRET") {
		t.Errorf("half of the settings: %v", err)
	}
}

func TestEnterpriseOpen(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://x", "ENTERPRISE_ISSUER": "https://id.example.com", "ENTERPRISE_CLIENT_ID": "e", "ENTERPRISE_CLIENT_SECRET": "es"}
	getenv := func(k string) string { return env[k] }
	for value, open := range map[string]bool{"": false, "false": false, "true": true} {
		env["ENTERPRISE_OPEN"] = value
		if c, err := load(getenv); err != nil || len(c.SSO) != 1 || c.SSO[0].Open != open {
			t.Errorf("%q: got %+v, %v", value, c.SSO, err)
		}
	}
	env["ENTERPRISE_OPEN"] = "yes"
	if _, err := load(getenv); err == nil || !strings.Contains(err.Error(), "ENTERPRISE_OPEN") {
		t.Errorf("a wrong value: %v", err)
	}
}

func TestOpenVOD(t *testing.T) {
	secret := strings.Repeat("s", 43)
	env := map[string]string{"DATABASE_URL": "postgres://x", "OPEN_VOD_URL": "https://Player.example.com/", "OPEN_VOD_KEY_ID": "k_1", "OPEN_VOD_SECRET": secret}
	getenv := func(k string) string { return env[k] }
	c, err := load(getenv)
	if want := (OpenVOD{"https://player.example.com", "k_1", secret, "main"}); err != nil || c.OpenVOD != want {
		t.Errorf("got %+v, %v", c.OpenVOD, err)
	}
	for key, bad := range map[string][]string{
		"OPEN_VOD_URL":    {"", "player.example.com", "http://player.example.com", "https://player.example.com/embed/default"},
		"OPEN_VOD_KEY_ID": {""},
		"OPEN_VOD_SECRET": {"", "short"},
	} {
		good := env[key]
		for _, env[key] = range bad {
			if _, err := load(getenv); err == nil || !strings.Contains(err.Error(), "OPEN_VOD_URL") {
				t.Errorf("%s=%q: %v", key, env[key], err)
			}
		}
		env[key] = good
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	env := map[string]string{"BASE_URL": "lms.example.com", "TRUST_PROXY": "maybe", "TIME_ZONE": "Mars", "MAX_UPLOAD_MB": "0", "S3_ENDPOINT": "s3", "OFFICE_URL": "office:3000", "VIDEO_URL": "video"}
	_, err := load(func(k string) string { return env[k] })
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"DATABASE_URL", "BASE_URL", "TRUST_PROXY", "TIME_ZONE", "MAX_UPLOAD_MB", "S3_ENDPOINT", "S3_BUCKET", "OFFICE_URL", "VIDEO_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

func TestLocalIsNotATimeZone(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://x", "BASE_URL": "https://lms.example.com", "TIME_ZONE": "Local"}
	if _, err := load(func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "TIME_ZONE") {
		t.Errorf("the database does not know this name: %v", err)
	}
}

func TestSeparateSCORMHost(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://x", "BASE_URL": "https://lms.example.com"}
	for _, url := range []string{"https://LMS.example.com.:8080", "https://lms.example.com", "https://other.com/path", "http://other.com", "https://user@other.com"} {
		env["SCORM_URL"] = url
		if _, err := load(func(k string) string { return env[k] }); err == nil {
			t.Errorf("accepted %s", url)
		}
	}
	env["SCORM_URL"] = "https://courses.example.net/"
	c, err := load(func(k string) string { return env[k] })
	if err != nil || !c.SCORMHost("COURSES.example.net:443") || c.SCORMHost("lms.example.com") {
		t.Fatal(err)
	}
}
