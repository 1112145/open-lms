package config

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type LTI struct {
	Login, Target, Redirect, Client, Deployment string
	Key                                         *rsa.PrivateKey
}

type Catapult struct {
	URL, User, Password string
	Tenant              int64
}

func trustedEndpoint(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Hostname() != "" && u.Scheme == "https" && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}

func (c *Config) standards(get func(string) string) error {
	c.XAPIURL = strings.TrimRight(get("XAPI_URL"), "/")
	c.XAPIUser = get("XAPI_USER")
	c.XAPIPassword = get("XAPI_PASSWORD")
	if c.XAPIURL+c.XAPIUser+c.XAPIPassword != "" && (!trustedEndpoint(c.XAPIURL) || c.XAPIUser == "" || c.XAPIPassword == "") {
		return errors.New("set XAPI_URL to an HTTPS LRS endpoint and provide XAPI_USER and XAPI_PASSWORD")
	}
	a := &c.Catapult
	a.URL = strings.TrimRight(get("CMI5_URL"), "/")
	a.User = get("CMI5_KEY")
	a.Password = get("CMI5_SECRET")
	a.Tenant, _ = strconv.ParseInt(get("CMI5_TENANT"), 10, 64)
	if a.URL+a.User+a.Password+get("CMI5_TENANT") != "" && (!trustedEndpoint(a.URL) || a.User == "" || a.Password == "" || a.Tenant <= 0) {
		return errors.New("set CMI5_URL to an HTTPS CATAPULT API endpoint and provide CMI5_KEY, CMI5_SECRET and CMI5_TENANT")
	}
	t := &c.LTI
	t.Login = get("LTI_LOGIN_URL")
	t.Redirect = get("LTI_REDIRECT_URL")
	t.Target = get("LTI_TARGET_URL")
	t.Client = get("LTI_CLIENT_ID")
	t.Deployment = get("LTI_DEPLOYMENT_ID")
	key := get("LTI_PRIVATE_KEY")
	if key+t.Login+t.Redirect+t.Target+t.Client+t.Deployment == "" {
		return nil
	}
	if !trustedEndpoint(t.Login) || !trustedEndpoint(t.Redirect) || !trustedEndpoint(t.Target) || !trustedEndpoint(c.BaseURL) || t.Client == "" || t.Deployment == "" {
		return errors.New("LTI requires HTTPS platform, login, redirect and target addresses and both client and deployment IDs")
	}
	block, _ := pem.Decode([]byte(strings.ReplaceAll(key, `\n`, "\n")))
	if block != nil {
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err == nil {
			t.Key, _ = parsed.(*rsa.PrivateKey)
		}
	}
	if t.Key == nil || t.Key.N.BitLen() < 2048 {
		return errors.New("LTI_PRIVATE_KEY must contain an RSA private key in PEM PKCS#8 format (at least 2048 bits)")
	}
	return nil
}
