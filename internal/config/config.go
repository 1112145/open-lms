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

	"github.com/google/uuid"
)

type Organizer struct{ Service, Account, ClientID, Secret, Host string }

type Config struct {
	XAPIURL, XAPIUser, XAPIPassword          string
	LTI                                      LTI
	Catapult                                 Catapult
	OpenVOD                                  OpenVOD
	AIURL, AIKey, AIModel, AIBranch          string
	MeetingBranch                            string
	Organizers                               []Organizer
	WebhookURL, WebhookSecret, WebhookBranch string
	DatabaseURL                              string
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
	// OfficeURL and VideoURL are the addresses of the converters for documents and videos. Both
	// can be empty.
	OfficeURL, VideoURL string
	SCORMURL            string
	// SSO has the services with which people can sign in.
	SSO []SSO
}

const (
	Enterprise = "enterprise"
	Google     = "google"
	Microsoft  = "microsoft"
)

type SSO struct {
	// ID is Google, Microsoft or Enterprise.
	ID                             string
	Issuer, ClientID, ClientSecret string
	// Open gives everyone at the provider an account as a learner, whatever the settings for
	// sign-up say.
	Open bool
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
	if err := c.standards(getenv); err != nil {
		errs = append(errs, err)
	}
	c.AIURL = getenv("AI_URL")
	c.AIKey = getenv("AI_KEY")
	c.AIModel = getenv("AI_MODEL")
	c.AIBranch = or("AI_BRANCH", "main")
	if c.AIURL+c.AIModel+c.AIKey != "" {
		if u, err := url.Parse(c.AIURL); err != nil || u.Hostname() == "" || u.User != nil || c.AIModel == "" || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
			errs = append(errs, errors.New("set AI_MODEL and a full HTTPS AI_URL (HTTP is allowed on loopback)"))
		}
	}
	c.MeetingBranch = or("MEETING_BRANCH", "main")
	for _, service := range []string{"zoom", "teams"} {
		key := strings.ToUpper(service) + "_"
		p := Organizer{service, getenv(key + "ACCOUNT_ID"), getenv(key + "CLIENT_ID"), getenv(key + "CLIENT_SECRET"), getenv(key + "HOST_ID")}
		if p.Account+p.ClientID+p.Secret+p.Host == "" {
			continue
		}
		if p.Account == "" || p.ClientID == "" || p.Secret == "" || p.Host == "" {
			errs = append(errs, errors.New(key+"ACCOUNT_ID, CLIENT_ID, CLIENT_SECRET and HOST_ID are required together"))
		} else {
			c.Organizers = append(c.Organizers, p)
		}
	}
	c.WebhookURL = getenv("WEBHOOK_URL")
	c.WebhookBranch = or("WEBHOOK_BRANCH", "main")
	c.WebhookSecret = getenv("WEBHOOK_SECRET")
	if c.WebhookURL != "" || c.WebhookSecret != "" {
		if u, err := url.Parse(c.WebhookURL); err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(c.WebhookSecret) < 32 {
			errs = append(errs, errors.New("WEBHOOK_URL must use HTTPS and WEBHOOK_SECRET must contain at least 32 bytes"))
		}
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
	for key, value := range map[string]*string{"OFFICE_URL": &c.OfficeURL, "VIDEO_URL": &c.VideoURL} {
		*value = strings.TrimRight(getenv(key), "/")
		if u, err := url.Parse(*value); *value != "" && (err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https")) {
			errs = append(errs, errors.New(key+" must be an http or https address"))
		}
	}
	if issuer, id, key := getenv("ENTERPRISE_ISSUER"), getenv("ENTERPRISE_CLIENT_ID"), getenv("ENTERPRISE_CLIENT_SECRET"); issuer+id+key != "" {
		u, err := url.Parse(issuer)
		if err != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || id == "" || key == "" || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
			errs = append(errs, errors.New("ENTERPRISE_ISSUER, ENTERPRISE_CLIENT_ID and ENTERPRISE_CLIENT_SECRET require a trusted HTTPS issuer or a loopback test server"))
		} else {
			open, err := strconv.ParseBool(or("ENTERPRISE_OPEN", "false"))
			if err != nil {
				errs = append(errs, errors.New("ENTERPRISE_OPEN must be true or false"))
			}
			c.SSO = append(c.SSO, SSO{Enterprise, issuer, id, key, open})
		}
	}
	if id, secret := getenv("GOOGLE_CLIENT_ID"), getenv("GOOGLE_CLIENT_SECRET"); id != "" && secret != "" {
		c.SSO = append(c.SSO, SSO{Google, "https://accounts.google.com", id, secret, false})
	} else if id+secret != "" {
		errs = append(errs, errors.New("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are required together"))
	}
	if tenant, id, secret := getenv("MICROSOFT_TENANT_ID"), getenv("MICROSOFT_CLIENT_ID"), getenv("MICROSOFT_CLIENT_SECRET"); tenant+id+secret != "" {
		// Accounts of other organizations are not accepted, because those can have any address.
		if t, err := uuid.Parse(tenant); err != nil || id == "" || secret == "" {
			errs = append(errs, errors.New("MICROSOFT_TENANT_ID (such as 00000000-0000-0000-0000-000000000000), MICROSOFT_CLIENT_ID and MICROSOFT_CLIENT_SECRET are required together"))
		} else {
			c.SSO = append(c.SSO, SSO{Microsoft, "https://login.microsoftonline.com/" + t.String() + "/v2.0", id, secret, false})
		}
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, fmt.Errorf("BASE_URL must be an http or https address, got %q", c.BaseURL))
	}
	c.SCORMURL = strings.TrimRight(getenv("SCORM_URL"), "/")
	if c.SCORMURL != "" {
		u, err := url.Parse(c.SCORMURL)
		base, _ := url.Parse(c.BaseURL)
		if err != nil || base == nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Scheme != base.Scheme || c.SCORMHost(base.Host) {
			errs = append(errs, errors.New("SCORM_URL must use the same scheme as BASE_URL on a separate hostname, without a path"))
		}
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

// SCORMHost reserves the entire hostname, including other ports, for untrusted packages.
func (c Config) SCORMHost(host string) bool {
	if c.SCORMURL == "" {
		return false
	}
	u, _ := url.Parse(c.SCORMURL)
	h := (&url.URL{Host: host}).Hostname()
	return strings.EqualFold(strings.TrimSuffix(h, "."), strings.TrimSuffix(u.Hostname(), "."))
}
