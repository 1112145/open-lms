package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-jose/go-jose/v4"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
)

func externalCourse(t *testing.T, a *app, kind string) (*client, string) {
	a.start(nil)
	c := a.signIn(a.addUser("admin@example.org", auth.Admin).Email)
	user := a.addUser("learner@example.org", auth.Learner)
	student := a.signIn(user.Email)
	course, id, _ := c.newCourse(0)
	outline := parse[courseView](t, c.want(200, "", "GET", course, ""))
	lesson := c.addLesson(course, outline.Chapters[0].ID, "External", kind)
	if kind == "cmi5" {
		c.want(200, "", "PUT", course+"/lessons/"+str(lesson), `{"title":"External","url":"42"}`)
	}
	c.want(200, "", "POST", course+"/publish", "")
	c.assign(course, str(user.ID), "")
	return student, "/api/my/courses/" + str(id) + "/lessons/" + str(lesson)
}

func TestLTI(t *testing.T) {
	a := newApp(t, nil)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tool := config.LTI{Key: key, Client: "training", Deployment: "1", Login: "https://tool.example/login", Target: "https://tool.example/resource", Redirect: "https://tool.example/launch"}
	a.cfg.LTI = tool
	c, path := externalCourse(t, a, "lti")
	keys := parse[jose.JSONWebKeySet](t, c.want(200, "", "GET", "/api/lti/jwks", ""))
	initiation, err := c.want(303, "", "GET", path+"/lti", "").Result().Location()
	if err != nil || initiation.Host != "tool.example" {
		t.Fatal(err)
	}
	hint := initiation.Query().Get("login_hint")
	q := url.Values{"client_id": {tool.Client}, "login_hint": {hint}, "lti_message_hint": {hint}, "response_type": {"id_token"}, "response_mode": {"form_post"}, "scope": {"openid"}, "prompt": {"none"}, "nonce": {"verify"}, "state": {"test-state"}}
	const endpoint = "/api/lti/authorize?"
	q.Set("redirect_uri", "https://elsewhere.example")
	c.want(400, "", "GET", endpoint+q.Encode(), "")
	q.Set("redirect_uri", tool.Redirect)
	html := c.want(200, "", "GET", endpoint+q.Encode(), "").Body.String()
	m := regexp.MustCompile(`name="id_token" value="([^"]+)"`).FindStringSubmatch(html)
	if len(m) != 2 || !strings.Contains(html, "test-state") {
		t.Fatal("missing form POST")
	}
	signed, err := jose.ParseSigned(m[1], []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := signed.Verify(keys.Keys[0].Key)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if json.Unmarshal(payload, &fields) != nil || fields["iss"] != a.cfg.BaseURL || fields["nonce"] != "verify" || fields[claim+"message_type"] != "LtiResourceLinkRequest" || fields[claim+"target_link_uri"] != tool.Target {
		t.Fatal(fields)
	}
	c.want(404, "", "GET", endpoint+q.Encode(), "")
}

func TestCMI5(t *testing.T) {
	a := newApp(t, nil)
	var done atomic.Bool
	var reg atomic.Value
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth" {
			fmt.Fprint(w, `{"token":"player"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer player" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/course/42" {
			fmt.Fprint(w, `{"metadata":{"aus":[{"auIndex":0,"title":[{"lang":"vi","text":"Bắt đầu"},{"lang":"en-US","text":"Getting started"}]},{"auIndex":1,"title":[{"lang":"vi","text":"Thực hành"}]}]}}`)
			return
		}
		if r.URL.Path == "/course/42/launch-url/0" {
			var b struct{ Reg string }
			if json.NewDecoder(r.Body).Decode(&b) != nil || b.Reg == "" {
				w.WriteHeader(400)
				return
			}
			reg.Store(b.Reg)
			fmt.Fprint(w, `{"url":"https://example.org/au"}`)
			return
		}
		if r.URL.Path != "/registration/"+reg.Load().(string) {
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"code":%q,"aus":[{"isSatisfied":1},{"isSatisfied":%t}]}`, reg.Load(), done.Load())
	}))
	defer service.Close()
	a.cfg.Catapult = config.Catapult{URL: service.URL, User: "key", Password: "secret", Tenant: 3}
	c, path := externalCourse(t, a, "cmi5")
	c.want(400, "", "POST", path+"/complete", "")
	titles := parse[struct{ Titles []string }](t, c.want(200, "", "GET", path+"/cmi5/units", "")).Titles
	if len(titles) != 2 || titles[0] != "Getting started" || titles[1] != "Thực hành" {
		t.Fatal(titles)
	}
	c.want(400, "", "GET", path+"/cmi5?unit=-1", "")
	c.want(303, "", "GET", path+"/cmi5", "")
	if parse[struct{ Completed bool }](t, c.want(200, "", "POST", path+"/cmi5", "")).Completed {
		t.Fatal("early completion")
	}
	done.Store(true)
	if !parse[struct{ Completed bool }](t, c.want(200, "", "POST", path+"/cmi5", "")).Completed {
		t.Fatal("missing completion")
	}
}
