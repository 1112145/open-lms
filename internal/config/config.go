// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // The container image has no time zone files.
)

type Config struct {
	DatabaseURL string
	// BaseURL is the public address, without a trailing slash. See SiteURL.
	BaseURL    string
	ListenAddr string
	// TrustProxy takes the client address from ClientIPHeader. Turn it on only behind a
	// reverse proxy, because clients can otherwise choose the address themselves.
	TrustProxy     bool
	ClientIPHeader string
	SMTP           SMTP
	// Location is used to write dates in emails.
	Location *time.Location
	// StorageDir holds uploaded files, unless S3.Endpoint is set.
	StorageDir     string
	S3             S3
	MaxUploadBytes int64
}

type S3 struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
}

type SMTP struct {
	Host, Port, Username, Password, From string
}

// SecureCookies reports whether the site is served over HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// SiteURL returns the address for links to the site, without a trailing slash. The domain is
// the one from the settings, or empty.
func (c Config) SiteURL(domain string) string {
	if domain == "" {
		return c.BaseURL
	}
	scheme, _, _ := strings.Cut(c.BaseURL, "://")
	return scheme + "://" + domain
}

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
		// Cloudflare, for example, puts the address in CF-Connecting-IP.
		ClientIPHeader: or("CLIENT_IP_HEADER", "X-Forwarded-For"),
		SMTP: SMTP{
			Host:     or("SMTP_HOST", "localhost"),
			Port:     or("SMTP_PORT", "1025"),
			Username: getenv("SMTP_USERNAME"),
			Password: getenv("SMTP_PASSWORD"),
			From:     or("SMTP_FROM", "lms@localhost"),
		},
	}
	c.StorageDir = or("STORAGE_DIR", "data")
	c.S3 = S3{Endpoint: strings.TrimRight(getenv("S3_ENDPOINT"), "/"), Region: or("S3_REGION", "us-east-1"),
		Bucket: getenv("S3_BUCKET"), AccessKey: getenv("S3_ACCESS_KEY"), SecretKey: getenv("S3_SECRET_KEY")}
	if c.S3.Endpoint != "" {
		if u, err := url.Parse(c.S3.Endpoint); err != nil || u.Host == "" || u.Path != "" || (u.Scheme != "http" && u.Scheme != "https") {
			errs = append(errs, errors.New("S3_ENDPOINT must be an http or https address without a path"))
		}
		if c.S3.Bucket == "" || c.S3.AccessKey == "" || c.S3.SecretKey == "" {
			errs = append(errs, errors.New("S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY are required with S3_ENDPOINT"))
		}
	}
	if mb, err := strconv.ParseInt(or("MAX_UPLOAD_MB", "2048"), 10, 64); err != nil || mb < 1 || mb > 5120 {
		errs = append(errs, errors.New("MAX_UPLOAD_MB must be between 1 and 5120"))
	} else {
		c.MaxUploadBytes = mb << 20
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, fmt.Errorf("BASE_URL must be an http or https address, got %q", c.BaseURL))
	}
	var err error
	if c.Location, err = time.LoadLocation(or("TIME_ZONE", "UTC")); err != nil {
		errs = append(errs, fmt.Errorf("TIME_ZONE: %w", err))
	} else if c.Location == time.Local {
		// The database needs the name too, and does not know this one.
		errs = append(errs, errors.New("TIME_ZONE must be the name of a time zone, such as Europe/London"))
	}
	if c.TrustProxy, err = strconv.ParseBool(or("TRUST_PROXY", "false")); err != nil {
		errs = append(errs, errors.New("TRUST_PROXY must be true or false"))
	}
	return c, errors.Join(errs...)
}
