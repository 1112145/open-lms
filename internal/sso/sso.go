// Package sso signs people in with their account at Google or Microsoft, using OpenID Connect.
package sso

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
)

// ErrCancelled means that someone went back without signing in.
var ErrCancelled = errors.New("cancelled at the provider")

// Provider is a service that can say who someone is.
type Provider struct {
	config.SSO
	found atomic.Pointer[oidc.Provider]
}

// Person is someone who has signed in at a provider.
type Person struct {
	// Issuer and Subject never change, unlike the name and the address.
	Issuer, Subject string
	Name            string
	// Email is empty unless the provider is sure that the address belongs to this person.
	Email string
}

var client = &http.Client{Timeout: 10 * time.Second}

// connect looks up the provider's addresses when they are first needed, so that the site also
// starts while the provider cannot be reached.
func (p *Provider) connect(ctx context.Context, returnURL string) (*oidc.Provider, oauth2.Config, error) {
	found := p.found.Load()
	if found == nil {
		var err error
		if found, err = oidc.NewProvider(ctx, p.Issuer); err != nil {
			// The slash at the end is part of the name at some providers, such as authentik, and wrong
			// at others, but easy to get wrong in the settings.
			other, slash := strings.CutSuffix(p.Issuer, "/")
			if !slash {
				other += "/"
			}
			var otherErr error
			if found, otherErr = oidc.NewProvider(ctx, other); otherErr != nil {
				return nil, oauth2.Config{}, err
			}
		}
		p.found.Store(found)
	}
	return found, oauth2.Config{ClientID: p.ClientID, ClientSecret: p.ClientSecret, Endpoint: found.Endpoint(),
		RedirectURL: returnURL, Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}, nil
}

// Start returns the address at which someone signs in, and a secret that their browser keeps
// until the provider sends them back to returnURL. With other, they can sign in with another
// account than the one that the provider knows them by.
func (p *Provider) Start(ctx context.Context, returnURL string, other bool) (address, secret string, err error) {
	_, cfg, err := p.connect(oidc.ClientContext(ctx, client), returnURL)
	if err != nil {
		return "", "", err
	}
	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	// On a shared computer, the last person may still be signed in at the provider.
	prompt := "select_account"
	if other {
		// Some providers, such as authentik, have no list to choose from. They can only ask again.
		prompt = "login"
	}
	return cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", prompt)),
		state + "." + nonce + "." + verifier, nil
}

// Finish says who has signed in. The answer is what the provider added to returnURL.
func (p *Provider) Finish(ctx context.Context, returnURL, secret string, answer url.Values) (Person, error) {
	kept := strings.Split(secret, ".")
	if len(kept) != 3 || answer.Get("state") != kept[0] {
		return Person{}, errors.New("this browser did not ask for the answer")
	}
	switch code := answer.Get("error"); code {
	case "":
	case "access_denied":
		return Person{}, ErrCancelled
	default:
		return Person{}, fmt.Errorf("%s: %s", code, answer.Get("error_description"))
	}
	ctx = oidc.ClientContext(ctx, client)
	found, cfg, err := p.connect(ctx, returnURL)
	if err != nil {
		return Person{}, err
	}
	tokens, err := cfg.Exchange(ctx, answer.Get("code"), oauth2.VerifierOption(kept[2]))
	if err != nil {
		return Person{}, err
	}
	raw, _ := tokens.Extra("id_token").(string)
	id, err := found.Verifier(&oidc.Config{ClientID: p.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Person{}, err
	}
	if id.Nonce != kept[1] {
		return Person{}, errors.New("the answer is for another attempt")
	}
	var claims claims
	if err := id.Claims(&claims); err != nil {
		return Person{}, err
	}
	return Person{Issuer: id.Issuer, Subject: id.Subject, Name: claims.Name, Email: p.email(claims)}, nil
}

type claims struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Verified bool   `json:"email_verified"`
	// HostedDomain is set for accounts that an organization manages at Google.
	HostedDomain string `json:"hd"`
	Username     string `json:"preferred_username"`
}

func (p *Provider) email(c claims) string {
	if c.Email == "" && p.ID == config.Microsoft {
		// People without a mailbox sign in with a name on a domain of the organization.
		c.Email = c.Username
	}
	email, ok := auth.NormalizeEmail(c.Email)
	// Google also has accounts with addresses of others. It checked those only once, and they may
	// belong to someone else by now. At Microsoft the organization itself manages every account.
	if p.ID == config.Enterprise && !c.Verified {
		return ""
	}
	if p.ID == config.Google && !(c.Verified && (c.HostedDomain != "" || strings.HasSuffix(email, "@gmail.com"))) {
		ok = false
	}
	if !ok {
		return ""
	}
	return email
}
