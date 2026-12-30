package openvod

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/1112145/open-lms/internal/config"
)

var library = config.OpenVOD{URL: "https://player.example.com", KeyID: "k_1", Secret: strings.Repeat("s", 43)}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"https://player.example.com/embed/default/0190-abc":                          "https://player.example.com/embed/default/0190-abc",
		"https://player.example.com/embed/default/0190-abc?token={token}":            "https://player.example.com/embed/default/0190-abc",
		"https://PLAYER.example.com/embed/default/v1?start=90&token=a.b.c&lang=en#x": "https://player.example.com/embed/default/v1?start=90",
		"https://player.example.com/embed/default/v1?start=-1":                       "https://player.example.com/embed/default/v1",
		"https://player.example.com/":                                                "",
		"https://player.example.com/embed/default/v1/more":                           "",
		"https://player.example.com.evil.example/embed/default/v1":                   "",
		"http://player.example.com/embed/default/v1":                                 "",
		"https://other.example.com/embed/default/v1":                                 "",
	} {
		got, ok := Address(library, in)
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %v", in, got, ok)
		}
	}
	if _, ok := Address(config.OpenVOD{}, "/embed/default/v1"); ok {
		t.Error("a library that is not set up has a video")
	}
}

func TestNeedsToken(t *testing.T) {
	for in, want := range map[string]bool{
		"https://p.example/embed/default/v1?token={token}":     true,
		"https://p.example/embed/default/v1?token=%7Btoken%7D": true,
		"https://p.example/embed/default/v1?token=a.b.c":       false,
		"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ":   false,
	} {
		if got := NeedsToken(in); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestSign(t *testing.T) {
	now := time.Now()
	viewer := Viewer{ID: 7, Watermark: strings.Repeat("ộ", 100), Language: "vi"}
	signed, err := Sign(library, "https://player.example.com/embed/default/v1?start=90", viewer, now)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(signed)
	if q := u.Query(); u.Path != "/embed/default/v1" || q.Get("start") != "90" || q.Get("lang") != "vi" {
		t.Error(signed)
	}
	token, err := jose.ParseSigned(u.Query().Get("token"), []jose.SignatureAlgorithm{jose.HS256})
	if err != nil {
		t.Fatal(err)
	}
	if token.Signatures[0].Header.KeyID != "k_1" {
		t.Error(token.Signatures[0].Header)
	}
	payload, err := token.Verify([]byte(library.Secret))
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Vid, Sub, Wm string
		Exp          int64
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	// A character that does not fit completely is left out.
	if claims.Vid != "v1" || claims.Sub != "7" || claims.Exp != now.Add(Lifetime).Unix() || claims.Wm != strings.Repeat("ộ", 66) {
		t.Errorf("%+v", claims)
	}
	if signed, err := Sign(library, "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", viewer, now); signed != "" || err != nil {
		t.Error(signed, err)
	}
}
