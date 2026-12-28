// Package meeting creates a meeting using an operator-configured organizer.
// The LMS never gives learners a host's start URL or an OAuth credential.
package meeting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/1112145/open-lms/internal/config"
)

var ErrProvider = errors.New("meeting provider failed")

func ValidLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 4096 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func Create(ctx context.Context, p config.Organizer, title string, start time.Time, minutes int32) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return create(ctx, client, p, title, start, minutes)
}

func create(ctx context.Context, client *http.Client, p config.Organizer, title string, start time.Time, minutes int32) (string, error) {
	var endpoint, meetings string
	form := url.Values{}
	var body map[string]any
	switch p.Service {
	case "zoom":
		endpoint = "https://zoom.us/oauth/token"
		form.Set("grant_type", "account_credentials")
		form.Set("account_id", p.Account)
		meetings = "https://api.zoom.us/v2/users/" + url.PathEscape(p.Host) + "/meetings"
		body = map[string]any{"topic": title, "start_time": start.UTC().Format(time.RFC3339), "duration": minutes, "type": 2}
	case "teams":
		endpoint = "https://login.microsoftonline.com/" + url.PathEscape(p.Account) + "/oauth2/v2.0/token"
		form.Set("grant_type", "client_credentials")
		form.Set("client_id", p.ClientID)
		form.Set("client_secret", p.Secret)
		form.Set("scope", "https://graph.microsoft.com/.default")
		meetings = "https://graph.microsoft.com/v1.0/users/" + url.PathEscape(p.Host) + "/onlineMeetings"
		body = map[string]any{"subject": title, "startDateTime": start.UTC(), "endDateTime": start.Add(time.Duration(minutes) * time.Minute).UTC()}
	default:
		return "", ErrProvider
	}
	do := func(req *http.Request, out any) error {
		resp, err := client.Do(req)
		if err != nil {
			return ErrProvider
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return ErrProvider
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
	}
	tokenReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if p.Service == "zoom" {
		tokenReq.SetBasicAuth(p.ClientID, p.Secret)
	}
	var token struct {
		Access string `json:"access_token"`
	}
	if do(tokenReq, &token) != nil || token.Access == "" {
		return "", ErrProvider
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", meetings, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.Access)
	req.Header.Set("Content-Type", "application/json")
	var result struct {
		Zoom  string `json:"join_url"`
		Teams string `json:"joinWebUrl"`
	}
	if do(req, &result) != nil {
		return "", ErrProvider
	}
	join := result.Zoom
	if p.Service == "teams" {
		join = result.Teams
	}
	if !ValidLink(join) {
		return "", ErrProvider
	}
	return join, nil
}
