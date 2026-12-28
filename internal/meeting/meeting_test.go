package meeting

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/config"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestCreate(t *testing.T) {
	for _, service := range []string{"teams", "zoom"} {
		p := config.Organizer{Service: service, Account: "account", Host: "host", ClientID: "client", Secret: "secret"}
		calls := 0
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			b, _ := io.ReadAll(r.Body)
			body := `{"access_token":"token"}`
			if calls == 1 {
				if service == "zoom" {
					if _, secret, ok := r.BasicAuth(); !ok || secret != "secret" || !strings.Contains(string(b), "account_credentials") {
						t.Fatal("wrong Zoom credentials")
					}
				} else if !strings.Contains(string(b), "client_credentials") {
					t.Fatal("wrong Teams credentials")
				}
			} else {
				if r.Header.Get("Authorization") != "Bearer token" || !strings.Contains(string(b), "Training") {
					t.Fatal("invalid meeting request")
				}
				if service == "zoom" {
					body = `{"start_url":"https://private.example","join_url":"https://example.org/join"}`
				} else {
					body = `{"joinWebUrl":"https://example.org/join"}`
				}
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		link, err := create(t.Context(), client, p, "Training", time.Now(), 45)
		if err != nil || calls != 2 || link != "https://example.org/join" {
			t.Fatal(link, err)
		}
	}
}
