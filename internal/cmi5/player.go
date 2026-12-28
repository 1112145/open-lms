// Package cmi5 connects a lesson to a pre-imported CATAPULT course.
package cmi5

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/1112145/open-lms/internal/config"
)

var ErrPlayer = errors.New("CATAPULT request failed")

type Player struct {
	Config config.Catapult
	token  string
}

func (p *Player) call(ctx context.Context, path string, body any, out any) error {
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, p.Config.URL+path, &buf)
	if err != nil {
		return ErrPlayer
	}
	if path == "/auth" {
		req.SetBasicAuth(p.Config.User, p.Config.Password)
	} else {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return ErrPlayer
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(out) != nil {
		return ErrPlayer
	}
	return nil
}

func Connect(ctx context.Context, c config.Catapult) (*Player, error) {
	p := &Player{Config: c}
	var out struct{ Token string }
	if err := p.call(ctx, "/auth", map[string]any{"tenantId": c.Tenant, "audience": "open-lms"}, &out); err != nil || out.Token == "" {
		return nil, ErrPlayer
	}
	p.token = out.Token
	return p, nil
}

func (p *Player) Launch(ctx context.Context, course string, unit int, reg, origin, user string) (string, error) {
	var out struct{ URL string }
	actor := map[string]any{"objectType": "Agent", "account": map[string]string{"homePage": origin, "name": user}}
	if err := p.call(ctx, "/course/"+course+"/launch-url/"+strconv.Itoa(unit), map[string]any{"actor": actor, "reg": reg}, &out); err != nil {
		return "", err
	}
	u, err := url.Parse(out.URL)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" || u.User != nil {
		return "", ErrPlayer
	}
	return out.URL, nil
}

// CATAPULT can serialize a database boolean as a number.
func (p *Player) Satisfied(ctx context.Context, reg string) (bool, error) {
	var out struct {
		Code string
		AUs  []struct{ IsSatisfied json.RawMessage }
	}
	if err := p.call(ctx, "/registration/"+reg, nil, &out); err != nil || out.Code != reg || len(out.AUs) == 0 {
		return false, ErrPlayer
	}
	for _, au := range out.AUs {
		if v := string(au.IsSatisfied); v != "true" && v != "1" {
			return false, nil
		}
	}
	return true, nil
}

// Titles returns the launchable units in CATAPULT order. A course may have
// several translated labels. Expose only the selected title to the learner.
func (p *Player) Titles(ctx context.Context, course, locale string) ([]string, error) {
	var out struct {
		Metadata struct {
			AUs []struct {
				Index *int `json:"auIndex"`
				Title []struct{ Lang, Text string }
			}
		}
	}
	if err := p.call(ctx, "/course/"+course, nil, &out); err != nil {
		return nil, err
	}
	if n := len(out.Metadata.AUs); n == 0 || n > 10000 {
		return nil, ErrPlayer
	}
	titles := make([]string, len(out.Metadata.AUs))
	seen := make([]bool, len(titles))
	for _, au := range out.Metadata.AUs {
		if au.Index == nil || *au.Index < 0 || *au.Index >= len(titles) || seen[*au.Index] {
			return nil, ErrPlayer
		}
		i := *au.Index
		seen[i] = true
		for _, label := range au.Title {
			if strings.TrimSpace(label.Text) == "" {
				continue
			}
			if titles[i] == "" {
				titles[i] = label.Text
			}
			lang, _, _ := strings.Cut(label.Lang, "-")
			if strings.EqualFold(lang, locale) {
				titles[i] = label.Text
				break
			}
		}
	}
	return titles, nil
}
