// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL string
	// BaseURL is the public address, without a trailing slash. It is used in email links.
	BaseURL    string
	ListenAddr string
	// TrustProxy takes the client address from X-Forwarded-For. Turn it on only behind a
	// reverse proxy, because clients can otherwise choose the address themselves.
	TrustProxy bool
	SMTP       SMTP
}

type SMTP struct {
	Host, Port, Username, Password, From string
}

// SecureCookies reports whether the site is served over HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// Load returns every problem at once, so that a deployment can be fixed in one go.
func Load() (Config, error) { return load(os.Getenv) }

func load(getenv func(string) string) (Config, error) {
	or := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	var errs []error
	c := Config{
		DatabaseURL: getenv("DATABASE_URL"),
		BaseURL:     strings.TrimRight(or("BASE_URL", "http://localhost:8080"), "/"),
		ListenAddr:  or("LISTEN_ADDR", ":8080"),
		SMTP: SMTP{
			Host:     or("SMTP_HOST", "localhost"),
			Port:     or("SMTP_PORT", "1025"),
			Username: getenv("SMTP_USERNAME"),
			Password: getenv("SMTP_PASSWORD"),
			From:     or("SMTP_FROM", "lms@localhost"),
		},
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, fmt.Errorf("BASE_URL must be an http or https address, got %q", c.BaseURL))
	}
	var err error
	if c.TrustProxy, err = strconv.ParseBool(or("TRUST_PROXY", "false")); err != nil {
		errs = append(errs, errors.New("TRUST_PROXY must be true or false"))
	}
	return c, errors.Join(errs...)
}
