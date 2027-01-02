package httpapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
)

// fakeProvider stands in for Google and Microsoft.
type fakeProvider struct {
	*httptest.Server
	t   *testing.T
	key *rsa.PrivateKey
	// says holds the claims about the next person who signs in.
	says map[string]any
	// challenge comes from the last browser that was sent here.
	challenge string
	forge     bool
	// slash ends the name of the issuer at some providers.
	slash string
}

func newFakeProvider(t *testing.T) *fakeProvider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{t: t, key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{id}/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		issuer := p.URL + "/" + r.PathValue("id")
		p.answer(w, map[string]any{"issuer": issuer + p.slash, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
			"jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("GET /{id}/keys", func(w http.ResponseWriter, _ *http.Request) {
		p.answer(w, map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("POST /{id}/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok {
			id, secret = r.FormValue("client_id"), r.FormValue("client_secret")
		}
		verifier := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if id != "the-client" || secret != "the-secret" || r.FormValue("code") != "the-code" || encode(verifier[:]) != p.challenge ||
			!strings.HasSuffix(r.FormValue("redirect_uri"), "/api/auth/sso/"+r.PathValue("id")+"/callback") {
			w.WriteHeader(http.StatusBadRequest)
			p.answer(w, map[string]any{"error": "invalid_grant"})
			return
		}
		claims := map[string]any{"iss": p.URL + "/" + r.PathValue("id") + p.slash, "aud": "the-client", "exp": time.Now().Add(time.Hour).Unix()}
		maps.Copy(claims, p.says)
		p.answer(w, map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": p.sign(claims)})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (p *fakeProvider) answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		p.t.Error(err)
	}
}

func (p *fakeProvider) sign(claims map[string]any) string {
	body, err := json.Marshal(claims)
	if err != nil {
		p.t.Error(err)
	}
	text := encode([]byte(`{"alg":"RS256","kid":"1"}`)) + "." + encode(body)
	hash := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(nil, p.key, crypto.SHA256, hash[:])
	if err != nil {
		p.t.Error(err)
	}
	if p.forge {
		signature[0]++
	}
	return text + "." + encode(signature)
}

func newSSOApp(t *testing.T) (*app, *fakeProvider) {
	a, p := newApp(t, nil), newFakeProvider(t)
	for _, id := range []string{config.Google, config.Microsoft} {
		a.cfg.SSO = append(a.cfg.SSO, config.SSO{ID: id, Issuer: p.URL + "/" + id, ClientID: "the-client", ClientSecret: "the-secret"})
	}
	a.start(nil)
	return a, p
}

// visit goes to the provider and returns the parameters of its sign-in page.
func (p *fakeProvider) visit(c *client, id string) url.Values {
	p.t.Helper()
	w := c.want(303, "", "GET", "/api/auth/sso/"+id+"?locale=vi", "")
	to, err := url.Parse(w.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(to.String(), p.URL+"/"+id+"/authorize?") {
		p.t.Fatalf("sent to %s, %v", to, err)
	}
	q := to.Query()
	p.challenge = q.Get("code_challenge")
	return q
}

// signIn goes all the way and returns the page that the browser ends up on.
func (p *fakeProvider) signIn(c *client, id string, says map[string]any) string {
	p.t.Helper()
	q := p.visit(c, id)
	p.says = map[string]any{"nonce": q.Get("nonce")}
	maps.Copy(p.says, says)
	return c.want(303, "", "GET", "/api/auth/sso/"+id+"/callback?code=the-code&state="+url.QueryEscape(q.Get("state")), "").Header().Get("Location")
}

func TestSSO(t *testing.T) {
	a, p := newSSOApp(t)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	admin.want(201, "", "POST", "/api/users", `{"email":"an@example.com","name":"An","role":"instructor","locale":"en"}`)
	if b := admin.want(200, "", "GET", "/api/branding", "").Body.String(); !strings.Contains(b, `"sso":["google","microsoft"]`) {
		t.Errorf("the sign-in page does not know about the providers: %s", b)
	}
	admin.want(404, "not_found", "GET", "/api/auth/sso/other", "")
	admin.want(404, "not_found", "GET", "/api/auth/sso/other/callback", "")

	// Someone whom an administrator has added.
	google := map[string]any{"sub": "an-1", "email": "An@example.com", "email_verified": true, "hd": "example.com", "name": "Ann"}
	an := &client{a: a}
	if got := p.signIn(an, "google", google); got != "/" {
		t.Fatalf("ended up on %s", got)
	}
	if me := an.want(200, "", "GET", "/api/me", "").Body.String(); !strings.Contains(me, `"name":"An"`) || !strings.Contains(me, `"role":"instructor"`) {
		t.Errorf("signed in as %s", me)
	}
	if users := admin.want(200, "", "GET", "/api/users?q=an%40", "").Body.String(); !strings.Contains(users, `"invited":false`) {
		t.Errorf("someone who has signed in still counts as invited: %s", users)
	}
	// The account stays theirs when their address changes, or is no longer checked.
	google["email"], google["email_verified"] = "ann@example.com", false
	if got := p.signIn(an, "google", google); got != "/" {
		t.Errorf("ended up on %s", got)
	}

	// Addresses count only if the provider is sure about them.
	for _, says := range []map[string]any{
		{"sub": "x", "email": "an@example.com", "email_verified": true}, // A Google account with the address of a company.
		{"sub": "x", "email": "an@example.com", "email_verified": false, "hd": "example.com"},
		{"sub": "x"},
	} {
		if got := p.signIn(&client{a: a}, "google", says); got != "/login?error=sso_unverified" {
			t.Errorf("%v: ended up on %s", says, got)
		}
	}
	// Microsoft gives the user name when someone has no mailbox. The account is the same.
	if got := p.signIn(an, "microsoft", map[string]any{"sub": "ms-an", "preferred_username": "an@example.com"}); got != "/" {
		t.Errorf("ended up on %s", got)
	}

	// Strangers follow the settings for sign-up.
	binh := map[string]any{"sub": "binh", "email": "binh@gmail.com", "email_verified": true, "name": "Bình"}
	visitor := &client{a: a}
	if got := p.signIn(visitor, "google", binh); got != "/login?error=sso_unknown" {
		t.Errorf("ended up on %s", got)
	}
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":["example.com"],"approval":true}`)
	if got := p.signIn(visitor, "google", binh); got != "/login?error=signup_domain" {
		t.Errorf("ended up on %s", got)
	}
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":true}`)
	for range 2 {
		if got := p.signIn(visitor, "google", binh); got != "/login?error=signup_waiting" {
			t.Errorf("ended up on %s", got)
		}
	}
	waiting := parse[struct{ Signups []struct{ ID int64 } }](t, admin.want(200, "", "GET", "/api/signups", "")).Signups
	if len(waiting) != 1 || a.jobs("approval_email") != 1 {
		t.Fatalf("%d people wait, and the administrator got %d emails", len(waiting), a.jobs("approval_email"))
	}
	visitor.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"binh@gmail.com","password":""}`)
	admin.want(204, "", "POST", "/api/signups/"+str(waiting[0].ID)+"/approve", "")
	if got := p.signIn(visitor, "google", binh); got != "/" {
		t.Errorf("ended up on %s", got)
	}
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":false}`)
	if got := p.signIn(visitor, "microsoft", map[string]any{"sub": "chi", "email": "chi@example.com"}); got != "/" {
		t.Errorf("ended up on %s", got)
	}
	me := parse[user](t, visitor.want(200, "", "GET", "/api/me", ""))
	if me.Name != "chi" || me.Role != "learner" {
		t.Errorf("unexpected account: %+v", me)
	}
	admin.want(200, "", "PUT", "/api/users/"+str(me.ID), `{"name":"Chi","role":"learner","disabled":true}`)
	if got := p.signIn(visitor, "microsoft", map[string]any{"sub": "chi", "email": "chi@example.com"}); got != "/login?error=account_disabled" {
		t.Errorf("ended up on %s", got)
	}
}

func TestSSOOpen(t *testing.T) {
	a, p := newApp(t, nil), newFakeProvider(t)
	for _, id := range []string{config.Google, config.Enterprise} {
		a.cfg.SSO = append(a.cfg.SSO, config.SSO{ID: id, Issuer: p.URL + "/" + id, ClientID: "the-client", ClientSecret: "the-secret", Open: id == config.Enterprise})
	}
	a.start(nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	binh := map[string]any{"sub": "binh", "email": "binh@gmail.com", "email_verified": true, "name": "Bình"}
	// Neither a closed form nor its rules keep people of the provider out.
	for i, settings := range []string{`{"open":false,"domains":[],"approval":true}`, `{"open":true,"domains":["example.com"],"approval":true}`} {
		admin.want(200, "", "PUT", "/api/settings/sign-up", settings)
		visitor := &client{a: a}
		if got := p.signIn(visitor, "google", binh); i == 0 && got != "/login?error=sso_unknown" {
			t.Errorf("another provider: ended up on %s", got)
		}
		person := map[string]any{"sub": "p" + str(int64(i)), "email": "p" + str(int64(i)) + "@gmail.com", "email_verified": true, "name": "Person"}
		for range 2 {
			if got := p.signIn(visitor, config.Enterprise, person); got != "/" {
				t.Errorf("%s: ended up on %s", settings, got)
			}
		}
		if me := parse[user](t, visitor.want(200, "", "GET", "/api/me", "")); me.Name != "Person" || me.Role != "learner" {
			t.Errorf("unexpected account: %+v", me)
		}
	}
	// Someone who waits for approval after using the form gets in as well.
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":true}`)
	visitor := &client{a: a}
	if got := p.signIn(visitor, "google", binh); got != "/login?error=signup_waiting" {
		t.Errorf("ended up on %s", got)
	}
	if got := p.signIn(visitor, config.Enterprise, binh); got != "/" {
		t.Errorf("ended up on %s", got)
	}
	if waiting := admin.want(200, "", "GET", "/api/signups", "").Body.String(); strings.Contains(waiting, "binh") {
		t.Errorf("still waiting: %s", waiting)
	}
	me := parse[user](t, visitor.want(200, "", "GET", "/api/me", ""))
	admin.want(200, "", "PUT", "/api/users/"+str(me.ID), `{"name":"Bình","role":"learner","disabled":true}`)
	if got := p.signIn(visitor, config.Enterprise, binh); got != "/login?error=account_disabled" {
		t.Errorf("ended up on %s", got)
	}
	unverified := map[string]any{"sub": "x", "email": "x@gmail.com"}
	if got := p.signIn(&client{a: a}, config.Enterprise, unverified); got != "/login?error=sso_unverified" {
		t.Errorf("ended up on %s", got)
	}
}

func TestSSOIssuerSlash(t *testing.T) {
	for _, slash := range []string{"", "/"} {
		for _, setting := range []string{"", "/"} {
			t.Run("issuer"+slash+" setting"+setting, func(t *testing.T) {
				a, p := newApp(t, nil), newFakeProvider(t)
				p.slash = slash
				a.cfg.SSO = []config.SSO{{ID: config.Enterprise, Issuer: p.URL + "/enterprise" + setting, ClientID: "the-client", ClientSecret: "the-secret"}}
				a.start(nil)
				a.addUser("an@example.com", auth.Admin)
				says := map[string]any{"sub": "an", "email": "an@example.com", "email_verified": true}
				if got := p.signIn(&client{a: a}, config.Enterprise, says); got != "/" {
					t.Errorf("ended up on %s", got)
				}
			})
		}
	}
}

func TestSSORefusesBadAnswers(t *testing.T) {
	a, p := newSSOApp(t)
	a.addUser("an@gmail.com", auth.Learner)
	an := map[string]any{"sub": "an", "email": "an@gmail.com", "email_verified": true}
	callback := "/api/auth/sso/google/callback?code=the-code&state="
	with := func(key string, value any) map[string]any {
		says := maps.Clone(an)
		says[key] = value
		return says
	}
	failed := func(what, got string) {
		t.Helper()
		if got != "/login?error=sso_failed" {
			t.Errorf("%s: ended up on %s", what, got)
		}
	}
	location := func(c *client, path string) string {
		t.Helper()
		return c.want(303, "", "GET", path, "").Header().Get("Location")
	}

	failed("another attempt", p.signIn(&client{a: a}, "google", with("nonce", "x")))
	failed("another site", p.signIn(&client{a: a}, "google", with("aud", "x")))
	failed("another provider", p.signIn(&client{a: a}, "google", with("iss", p.URL+"/microsoft")))
	failed("an old answer", p.signIn(&client{a: a}, "google", with("exp", time.Now().Add(-time.Hour).Unix())))
	p.forge = true
	failed("a forged signature", p.signIn(&client{a: a}, "google", an))
	p.forge = false

	c := &client{a: a}
	state := p.visit(c, "google").Get("state")
	failed("another browser", location(&client{a: a}, callback+state))
	failed("a made-up state", location(c, callback+"x"))
	failed("a second try with the same answer", location(c, callback+state))
	state = p.visit(c, "google").Get("state")
	failed("the wrong provider", location(c, strings.Replace(callback, "google", "microsoft", 1)+state))
	state = p.visit(c, "google").Get("state")
	p.challenge = "x"
	failed("a stolen code", location(c, callback+state))
	state = p.visit(c, "google").Get("state")
	if got := location(c, "/api/auth/sso/google/callback?error=access_denied&state="+state); got != "/login" {
		t.Errorf("someone who went back ended up on %s", got)
	}
	state = p.visit(c, "google").Get("state")
	failed("a problem at the provider", location(c, "/api/auth/sso/google/callback?error=server_error&state="+state))

	if got := p.signIn(c, "google", an); got != "/" {
		t.Errorf("a good answer: ended up on %s", got)
	}
}

// The provider is asked for its addresses only when someone wants to sign in.
func TestSSOWithoutProvider(t *testing.T) {
	a, p := newSSOApp(t)
	p.Close()
	c := &client{a: a}
	c.want(200, "", "GET", "/api/branding", "")
	if got := c.want(303, "", "GET", "/api/auth/sso/google", "").Header().Get("Location"); got != "/login?error=sso_failed" {
		t.Errorf("ended up on %s", got)
	}
}

// A provider without a list of accounts would sign in the last person again.
func TestSSOAnotherAccount(t *testing.T) {
	a, _ := newSSOApp(t)
	for query, want := range map[string]string{"": "select_account", "?prompt=login": "login", "?prompt=none": "select_account"} {
		to, err := url.Parse((&client{a: a}).want(303, "", "GET", "/api/auth/sso/google"+query, "").Header().Get("Location"))
		if err != nil || to.Query().Get("prompt") != want {
			t.Errorf("%q: sent to %s, %v", query, to, err)
		}
	}
}

// People come back to the address that they started from, because it has the cookie.
func TestSSOReturnAddress(t *testing.T) {
	a, p := newSSOApp(t)
	if _, err := a.pool.Exec(t.Context(), "UPDATE branches SET domain = 'hoc.example.vn'"); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{"lms.example.com": "https://lms.example.com", "hoc.example.vn": "https://hoc.example.vn", "evil.example": "https://lms.example.com"} {
		r := httptest.NewRequest("GET", "https://"+host+"/api/auth/sso/google", nil)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		to, err := url.Parse(w.Header().Get("Location"))
		if err != nil || !strings.HasPrefix(to.String(), p.URL) || to.Query().Get("redirect_uri") != want+"/api/auth/sso/google/callback" || to.Query().Get("prompt") != "select_account" {
			t.Errorf("%s: sent to %s, %v", host, to, err)
		}
	}
}
