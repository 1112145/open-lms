package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/oauth"
)

const (
	claudeCallback  = "https://claude.ai/api/mcp/auth_callback"
	chatGPTCallback = "https://chatgpt.com/connector_platform_oauth_redirect"
	geminiCallback  = "https://oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-0a1b"
	localCallback   = "http://localhost:51234/callback"
	verifier        = "a-verifier-that-is-long-enough-for-everyone-1234"
)

// assistant behaves like Claude, ChatGPT or Gemini on the other side of the internet.
type assistant struct {
	a                *app
	client, callback string
	// secret and basic are for apps that an administrator has added.
	secret          string
	basic           bool
	access, refresh string
	scope           string
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string
	Error        string
}

func (a *app) assistantsOn(admin *client, write bool, names ...string) {
	a.t.Helper()
	b, _ := json.Marshal(map[string]any{"assistants": append([]string{}, names...), "write": write})
	admin.want(200, "", "PUT", "/api/settings/assistants", string(b))
}

func (as *assistant) request() url.Values {
	h := sha256.Sum256([]byte(verifier))
	return url.Values{"response_type": {"code"}, "client_id": {as.client}, "redirect_uri": {as.callback}, "state": {"s t&1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}, "code_challenge_method": {"S256"},
		"resource": {"https://lms.example.com/mcp"}, "scope": {"lms.read lms.write"}}
}

// ask lets a person decide about the request. It returns the parameters of the answer.
func (as *assistant) ask(c *client, request url.Values, allow, write bool) url.Values {
	as.a.t.Helper()
	b, _ := json.Marshal(map[string]any{"query": request.Encode(), "allow": allow, "write": write})
	to := parse[struct{ Redirect string }](as.a.t, c.want(200, "", "POST", "/api/oauth/authorize", string(b))).Redirect
	u, err := url.Parse(to)
	if err != nil || !strings.HasPrefix(to, as.callback+"?") {
		as.a.t.Fatalf("the answer goes to %s", to)
	}
	q := u.Query()
	if q.Get("iss") != "https://lms.example.com" || q.Get("state") != request.Get("state") {
		as.a.t.Errorf("unexpected answer: %s", to)
	}
	return q
}

func (as *assistant) token(form url.Values) (int, tokenAnswer) {
	as.a.t.Helper()
	r := httptest.NewRequest("POST", "https://lms.example.com/oauth/token", nil)
	if as.basic {
		r.SetBasicAuth(url.QueryEscape(as.client), as.secret)
	} else {
		form.Set("client_id", as.client)
		if as.secret != "" {
			form.Set("client_secret", as.secret)
		}
	}
	r = withBody(r, "application/x-www-form-urlencoded", form.Encode())
	w := httptest.NewRecorder()
	as.a.handler.ServeHTTP(w, r)
	out := parse[tokenAnswer](as.a.t, w)
	if w.Code == 200 {
		as.access, as.refresh, as.scope = out.AccessToken, out.RefreshToken, out.Scope
		if out.TokenType != "Bearer" || out.ExpiresIn != 3600 || w.Header().Get("Cache-Control") != "no-store" {
			as.a.t.Errorf("unexpected tokens: %+v", out)
		}
	}
	return w.Code, out
}

func withBody(r *http.Request, kind, body string) *http.Request {
	n := httptest.NewRequest(r.Method, r.URL.String(), strings.NewReader(body))
	n.Header = r.Header
	n.Header.Set("Content-Type", kind)
	return n
}

func (as *assistant) exchange(code string) (int, tokenAnswer) {
	as.a.t.Helper()
	return as.token(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {as.callback}, "code_verifier": {verifier}})
}

func (as *assistant) renew(token string) (int, tokenAnswer) {
	as.a.t.Helper()
	return as.token(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}})
}

// connect goes through all the steps of a new connection.
func (a *app) connect(c *client, name, callback string, write bool) *assistant {
	a.t.Helper()
	as := &assistant{a: a, client: name, callback: callback}
	code := as.ask(c, as.request(), true, write).Get("code")
	if status, out := as.exchange(code); status != 200 {
		a.t.Fatalf("no tokens: %d %+v", status, out)
	}
	return as
}

// status is what the MCP address answers to a request with the current token.
func (as *assistant) status() int {
	return as.send("", `{"jsonrpc":"2.0","id":1,"method":"ping"}`).Code
}

func (as *assistant) send(version, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://lms.example.com/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if as.access != "" {
		r.Header.Set("Authorization", "Bearer "+as.access)
	}
	if version != "" {
		r.Header.Set("MCP-Protocol-Version", version)
		var m struct {
			Method string
			Params struct{ Name string }
		}
		_ = json.Unmarshal([]byte(body), &m)
		r.Header.Set("Mcp-Method", m.Method)
		if m.Params.Name != "" {
			r.Header.Set("Mcp-Name", m.Params.Name)
		}
	}
	w := httptest.NewRecorder()
	as.a.handler.ServeHTTP(w, r)
	return w
}

func newAssistantApp(t *testing.T, write bool) (*app, *client) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	a.assistantsOn(admin, write, oauth.Assistants...)
	return a, admin
}

func TestAssistantsAreOffAtFirst(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin, visitor := a.signIn("admin@example.com"), &client{a: a}
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server", "/mcp"} {
		visitor.want(404, "assistants_off", "GET", path, "")
	}
	visitor.want(404, "assistants_off", "POST", "/mcp", "{}")
	visitor.want(404, "assistants_off", "POST", "/oauth/register", "{}")
	admin.want(404, "assistants_off", "GET", "/api/oauth/authorize", "")
	if b := visitor.want(200, "", "GET", "/api/branding", "").Body.String(); !strings.Contains(b, `"assistants":null`) {
		t.Error(b)
	}
	// Nothing else may look like a document about sign-in, not even a page of the frontend.
	visitor.want(404, "not_found", "GET", "/.well-known/openid-configuration", "")

	admin.want(400, "invalid_input", "PUT", "/api/settings/assistants", `{"assistants":["claude","skynet"],"write":false}`)
	admin.want(400, "invalid_input", "PUT", "/api/settings/assistants", `{"assistants":["claude"]}`)
	out := parse[struct {
		Address    string
		Assistants []string
		Write      bool
	}](t, admin.want(200, "", "PUT", "/api/settings/assistants", `{"assistants":["gemini","claude","claude"],"write":true}`))
	if out.Address != "https://lms.example.com" || !slices.Equal(out.Assistants, []string{"claude", "gemini"}) || !out.Write {
		t.Errorf("unexpected settings: %+v", out)
	}
	if b := visitor.want(200, "", "GET", "/api/branding", "").Body.String(); !strings.Contains(b, `"assistants":{"names":["claude","gemini"],"url":"https://lms.example.com/mcp"}`) {
		t.Error(b)
	}
	if b := admin.want(200, "", "GET", "/api/events", "").Body.String(); !strings.Contains(b, `"assistants.changed"`) {
		t.Error(b)
	}
}

func TestAssistantsFindTheirWay(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	as := &assistant{a: a}
	w := as.send("", "{}")
	if got, want := w.Header().Get("WWW-Authenticate"), `Bearer resource_metadata="https://lms.example.com/.well-known/oauth-protected-resource/mcp", scope="lms.read lms.write"`; w.Code != 401 || got != want {
		t.Errorf("%d %s, want %s", w.Code, got, want)
	}
	as.access = "made-up"
	if w = as.send("", "{}"); w.Code != 401 || !strings.HasSuffix(w.Header().Get("WWW-Authenticate"), `, error="invalid_token"`) {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	visitor := &client{a: a}
	resource := parse[struct {
		Resource string
		Servers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}](t, visitor.want(200, "", "GET", "/.well-known/oauth-protected-resource/mcp", ""))
	if resource.Resource != "https://lms.example.com/mcp" || !slices.Equal(resource.Servers, []string{"https://lms.example.com"}) || !slices.Equal(resource.Scopes, []string{"lms.read", "lms.write"}) {
		t.Errorf("unexpected resource: %+v", resource)
	}
	server := parse[map[string]any](t, visitor.want(200, "", "GET", "/.well-known/oauth-authorization-server", ""))
	for key, want := range map[string]any{
		"issuer": "https://lms.example.com", "authorization_endpoint": "https://lms.example.com/oauth/authorize",
		"token_endpoint": "https://lms.example.com/oauth/token", "registration_endpoint": "https://lms.example.com/oauth/register",
		"client_id_metadata_document_supported": true, "authorization_response_iss_parameter_supported": true,
	} {
		if server[key] != want {
			t.Errorf("%s is %v, want %v", key, server[key], want)
		}
	}
	// Without changes, nothing asks for more than reading.
	a.assistantsOn(admin, false, oauth.Claude)
	as.access = ""
	if h := as.send("", "{}").Header().Get("WWW-Authenticate"); !strings.HasSuffix(h, `scope="lms.read"`) {
		t.Error(h)
	}

	// The servers of the assistants are other sites, which is fine because they have no cookies.
	r := httptest.NewRequest("POST", "https://lms.example.com/mcp", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://claude.ai")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, r)
	if rec.Code != 401 {
		t.Errorf("a request from another site: got %d", rec.Code)
	}
}

func TestAssistantsRegister(t *testing.T) {
	a, _ := newAssistantApp(t, false)
	c := &client{a: a}
	six := []string{}
	for _, host := range []string{"oauth-redirect", "oauth-redirect-sandbox", "oauth-redirect-test"} {
		for _, kind := range []string{"r", "a"} {
			six = append(six, "https://"+host+".googleusercontent.com/"+kind+"/user_bound_custom-mcp-0a1b")
		}
	}
	for want, uris := range map[string][]string{
		"claude": {claudeCallback}, "chatgpt": {chatGPTCallback}, "gemini": six, "computer": {localCallback, "http://127.0.0.1:51234/callback"},
	} {
		b, _ := json.Marshal(map[string]any{"client_name": "X", "redirect_uris": append(uris, "https://example.com/x"), "token_endpoint_auth_method": "client_secret_post", "application_type": "web"})
		out := parse[map[string]any](t, c.want(201, "", "POST", "/oauth/register", string(b)))
		if out["client_id"] != want || out["token_endpoint_auth_method"] != "none" || out["client_secret"] != nil || len(out["redirect_uris"].([]any)) != len(uris) {
			t.Errorf("%s got %v", want, out)
		}
	}
	for _, body := range []string{`{"redirect_uris":["https://example.com/callback"]}`, `{"redirect_uris":["https://oauth-redirect.googleusercontent.com/r/some-project"]}`, `{}`} {
		c.want(400, "invalid_redirect_uri", "POST", "/oauth/register", body)
	}
	c.want(400, "invalid_client_metadata", "POST", "/oauth/register", `[`)
}

func TestConnectAnAssistant(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	a.addUser("an@example.com", auth.Learner)
	an := a.signIn("an@example.com")
	as := &assistant{a: a, client: "https://claude.ai/oauth/claude-client", callback: claudeCallback}

	(&client{a: a}).want(401, "not_signed_in", "GET", "/api/oauth/authorize?"+as.request().Encode(), "")
	shown := func(c *client) string {
		t.Helper()
		return strings.TrimSpace(c.want(200, "", "GET", "/api/oauth/authorize?"+as.request().Encode(), "").Body.String())
	}
	if got, want := shown(an), `{"assistant":"claude","host":"claude.ai","write":false,"redirect":"","name":"Test","email":"an@example.com"}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := shown(admin); !strings.Contains(got, `"write":true`) {
		t.Errorf("an administrator can change things: %s", got)
	}
	if q := as.ask(an, as.request(), false, false); q.Get("error") != "access_denied" || q.Has("code") {
		t.Errorf("unexpected answer: %v", q)
	}

	code := as.ask(an, as.request(), true, true).Get("code")
	if as.status() != 401 {
		t.Error("connected without a token")
	}
	form := func(change ...string) url.Values {
		f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {claudeCallback}, "code_verifier": {verifier}, "resource": {"https://lms.example.com/mcp/"}}
		for i := 0; i < len(change); i += 2 {
			f.Set(change[i], change[i+1])
		}
		return f
	}
	for want, f := range map[string]url.Values{
		"unsupported_grant_type": form("grant_type", "password"),
		"invalid_target":         form("resource", "https://other.example.com/mcp"),
	} {
		if status, out := as.token(f); status != 400 || out.Error != want {
			t.Errorf("got %d %s, want %s", status, out.Error, want)
		}
	}
	for name, f := range map[string]url.Values{
		"code": form("code", "made-up"), "verifier": form("code_verifier", "wrong"), "no verifier": form("code_verifier", ""), "redirect": form("redirect_uri", chatGPTCallback),
	} {
		if status, out := as.token(f); status != 400 || out.Error != "invalid_grant" {
			t.Errorf("wrong %s: got %d %s", name, status, out.Error)
		}
	}
	other := &assistant{a: a, client: "chatgpt", callback: claudeCallback}
	if status, out := other.exchange(code); status != 401 || out.Error != "invalid_client" {
		t.Errorf("another client: got %d %s", status, out.Error)
	}
	if status, out := as.token(form()); status != 200 || as.status() != 200 {
		t.Fatalf("no connection: %d %+v", status, out)
	}
	if as.scope != "lms.read" {
		t.Errorf("a learner cannot change anything, but the scope is %s", as.scope)
	}

	list := func() []struct {
		ID        int64
		Assistant string
		Write     bool
	} {
		return parse[struct {
			Connections []struct {
				ID        int64
				Assistant string
				Write     bool
			}
		}](t, an.want(200, "", "GET", "/api/my/assistants", "")).Connections
	}
	mine := list()
	if len(mine) != 1 || mine[0].Assistant != "claude" || mine[0].Write {
		t.Fatalf("unexpected connections: %+v", mine)
	}
	admin.want(404, "not_found", "DELETE", "/api/my/assistants/"+str(mine[0].ID), "")
	an.want(204, "", "DELETE", "/api/my/assistants/"+str(mine[0].ID), "")
	if status, out := as.renew(as.refresh); as.status() != 401 || status != 400 || out.Error != "invalid_grant" || len(list()) != 0 {
		t.Errorf("still connected: %d %+v", status, out)
	}
	if b := admin.want(200, "", "GET", "/api/events", "").Body.String(); strings.Count(b, `"assistant.connected"`) != 1 || strings.Count(b, `"assistant.disconnected"`) != 1 {
		t.Error(b)
	}
}

// Requests that are certainly from an assistant but wrong go back to it. All others go nowhere,
// because the answer could reach a stranger.
func TestWrongRequestsForPermission(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	as := &assistant{a: a, client: "claude", callback: claudeCallback}
	with := func(change ...string) url.Values {
		q := as.request()
		for i := 0; i < len(change); i += 2 {
			q.Set(change[i], change[i+1])
		}
		return q
	}
	for want, q := range map[string]url.Values{
		"unsupported_response_type": with("response_type", "token"),
		"invalid_request":           with("code_challenge", ""),
		"invalid_target":            with("resource", "https://example.com/mcp"),
	} {
		if got := as.ask(admin, q, true, true); got.Get("error") != want || got.Has("code") {
			t.Errorf("got %v, want %s", got, want)
		}
		if b := admin.want(200, "", "GET", "/api/oauth/authorize?"+q.Encode(), "").Body.String(); !strings.Contains(b, "error="+want) {
			t.Error(b)
		}
	}
	if got := as.ask(admin, with("code_challenge_method", "plain"), true, true); got.Get("error") != "invalid_request" {
		t.Errorf("got %v", got)
	}
	for _, q := range []url.Values{with("redirect_uri", "https://example.com/callback"), with("redirect_uri", ""), with("client_id", "chatgpt"), with("client_id", "app-1"), with("client_id", "")} {
		admin.want(400, "app_unknown", "GET", "/api/oauth/authorize?"+q.Encode(), "")
		b, _ := json.Marshal(map[string]any{"query": q.Encode(), "allow": true})
		admin.want(400, "app_unknown", "POST", "/api/oauth/authorize", string(b))
	}
	a.assistantsOn(admin, true, oauth.Gemini)
	admin.want(404, "assistant_off", "GET", "/api/oauth/authorize?"+as.request().Encode(), "")
}

func TestRefreshTokens(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	age := func(what string) {
		t.Helper()
		if _, err := a.pool.Exec(t.Context(), "UPDATE connection_tokens SET "+what); err != nil {
			t.Fatal(err)
		}
	}
	claude := a.connect(admin, "claude", claudeCallback, true)
	if claude.scope != "lms.read lms.write" {
		t.Errorf("the scope is %s", claude.scope)
	}
	first, access := claude.refresh, claude.access
	if status, _ := claude.renew(first); status != 200 || claude.refresh == first || claude.access == access {
		t.Fatal("no new tokens")
	}
	second := claude.refresh
	// The answer may have been lost.
	if status, _ := claude.renew(first); status != 200 || claude.status() != 200 {
		t.Error("the token did not work a second time right away")
	}
	age("used_at = used_at - interval '6 minutes'")
	if status, out := claude.renew(first); status != 400 || out.Error != "invalid_grant" {
		t.Errorf("an old token: got %d %+v", status, out)
	}
	if status, _ := claude.renew(second); status != 400 || claude.status() != 401 {
		t.Error("the connection is still there after somebody used an old token")
	}

	gemini := a.connect(admin, "gemini", geminiCallback, true)
	gemini.basic, gemini.secret = true, "it sends something"
	first = gemini.refresh
	age("expires_at = now() + interval '1 day' WHERE kind = 'refresh'")
	for range 2 {
		if status, _ := gemini.renew(first); status != 200 || gemini.refresh != first {
			t.Error("Gemini lost its refresh token")
		}
	}
	var life time.Duration
	if err := a.pool.QueryRow(t.Context(), "SELECT max(expires_at) - now() FROM connection_tokens WHERE kind = 'refresh'").Scan(&life); err != nil || life < 89*24*time.Hour {
		t.Errorf("the refresh token lives for %s, %v", life, err)
	}
	age("expires_at = now() - interval '1 second' WHERE kind = 'access'")
	if gemini.status() != 401 {
		t.Error("the access token does not expire")
	}
	age("expires_at = now() - interval '1 second'")
	if status, _ := gemini.renew(first); status != 400 {
		t.Error("the refresh token does not expire")
	}
	if err := a.q.DeleteExpiredConnections(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := a.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM connections) + (SELECT count(*) FROM connection_tokens)").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows are left, %v", left, err)
	}
}

func TestStolenCode(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	as := &assistant{a: a, client: "chatgpt", callback: chatGPTCallback}
	code := as.ask(admin, as.request(), true, true).Get("code")
	if status, _ := as.exchange(code); status != 200 {
		t.Fatal("no tokens")
	}
	access := as.access
	if status, out := as.exchange(code); status != 400 || out.Error != "invalid_grant" {
		t.Errorf("the code worked twice: %d %+v", status, out)
	}
	if as.access = access; as.status() != 401 {
		t.Error("the connection is still there after somebody used the code again")
	}
	code = as.ask(admin, as.request(), true, true).Get("code")
	if _, err := a.pool.Exec(t.Context(), "UPDATE connection_tokens SET expires_at = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	if status, _ := as.exchange(code); status != 400 {
		t.Error("the code does not expire")
	}
}

func TestWhatEndsAConnection(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	u := a.addUser("an@example.com", auth.Instructor)
	an := a.signIn("an@example.com")
	as := a.connect(an, "claude", claudeCallback, true)

	// Turning an assistant off is a switch.
	a.assistantsOn(admin, true, oauth.Gemini)
	if status, _ := as.renew(as.refresh); status != 400 || as.status() != 401 {
		t.Error("the assistant works although it is off")
	}
	a.assistantsOn(admin, false, oauth.Claude)
	if status, _ := as.renew(as.refresh); status != 200 || as.status() != 200 || as.scope != "lms.read" {
		t.Errorf("the assistant does not work again, or the scope %s is wrong", as.scope)
	}

	form := url.Values{"token": {as.refresh}}
	r := withBody(httptest.NewRequest("POST", "https://lms.example.com/oauth/revoke", nil), "application/x-www-form-urlencoded", form.Encode())
	for range 2 {
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, withBody(r, "application/x-www-form-urlencoded", form.Encode()))
		if w.Code != 200 || as.status() != 401 {
			t.Errorf("got %d %s", w.Code, w.Body)
		}
	}

	as = a.connect(an, "claude", claudeCallback, true)
	admin.want(200, "", "PUT", "/api/users/"+str(u.ID), `{"name":"An","role":"instructor","disabled":true}`)
	admin.want(200, "", "PUT", "/api/users/"+str(u.ID), `{"name":"An","role":"instructor","disabled":false}`)
	if as.status() != 401 {
		t.Error("the assistant of a disabled person works")
	}
	as = a.connect(a.signIn("an@example.com"), "claude", claudeCallback, true)
	if err := a.q.DeleteUserSessions(t.Context(), u.ID); err != nil || as.status() != 401 {
		t.Errorf("signing out everywhere leaves the assistant connected, %v", err)
	}
}

func TestOtherBranchesHaveTheirOwnAssistants(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	if _, err := a.q.CreateBranch(t.Context(), store.CreateBranchParams{Slug: "north", Name: "north", Domain: "north.example.com"}); err != nil {
		t.Fatal(err)
	}
	as := a.connect(admin, "claude", claudeCallback, true)
	at := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://north.example.com"+path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+as.access)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		return w
	}
	if w := at("/mcp"); w.Code != 404 {
		t.Errorf("the other branch has no assistants, but answers %d", w.Code)
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE branches SET assistants = '{claude}'"); err != nil {
		t.Fatal(err)
	}
	if w := at("/mcp"); w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), `"https://north.example.com/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("a token of one branch in another: got %d %v", w.Code, w.Header())
	}
}

func TestAppsWithASecret(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	a.assistantsOn(admin, true)
	const callback = "https://vertexaisearch.cloud.google.com/oauth-redirect"
	admin.want(400, "bad_url", "POST", "/api/settings/assistants/apps", `{"name":"Gemini Enterprise","redirect_uri":"http://example.com"}`)
	admin.want(400, "invalid_input", "POST", "/api/settings/assistants/apps", `{"name":" ","redirect_uri":"`+callback+`"}`)
	app := parse[struct {
		ID       int64
		ClientID string `json:"client_id"`
		Secret   string
	}](t, admin.want(201, "", "POST", "/api/settings/assistants/apps", `{"name":"Gemini Enterprise","redirect_uri":"`+callback+`"}`))
	if b := admin.want(200, "", "GET", "/api/settings/assistants", "").Body.String(); !strings.Contains(b, app.ClientID) || strings.Contains(b, app.Secret) {
		t.Error(b)
	}
	as := &assistant{a: a, client: app.ClientID, callback: callback, secret: app.Secret}
	plain := as.request()
	plain.Del("code_challenge")
	plain.Del("code_challenge_method")
	plain.Del("resource")
	without := func(code string) url.Values {
		return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback}}
	}
	for _, as.basic = range []bool{true, false} {
		code := as.ask(admin, plain, true, true).Get("code")
		as.secret = "wrong"
		if status, out := as.token(without(code)); status != 401 || out.Error != "invalid_client" {
			t.Errorf("a wrong secret: got %d %s", status, out.Error)
		}
		as.secret = app.Secret
		if status, out := as.exchange(code); status != 400 || out.Error != "invalid_grant" {
			t.Errorf("a verifier that was never announced: got %d %s", status, out.Error)
		}
		if status, _ := as.token(url.Values{"grant_type": {"authorization_code"}, "code": {code}}); status != 400 {
			t.Error("the redirect URI was not needed")
		}
		if status, out := as.token(without(code)); status != 200 || as.status() != 200 {
			t.Fatalf("no tokens: %d %s", status, out.Error)
		}
		refresh := as.refresh
		if status, _ := as.renew(refresh); status != 200 || as.refresh != refresh {
			t.Error("the refresh token changed")
		}
	}
	// With a code challenge as well.
	if status, _ := as.exchange(as.ask(admin, as.request(), true, false).Get("code")); status != 200 || as.scope != "lms.read" {
		t.Errorf("got %d with the scope %s", status, as.scope)
	}
	if b := admin.want(200, "", "GET", "/api/my/assistants", "").Body.String(); strings.Count(b, `"Gemini Enterprise"`) != 3 {
		t.Error(b)
	}
	admin.want(204, "", "DELETE", "/api/settings/assistants/apps/"+str(app.ID), "")
	admin.want(404, "not_found", "DELETE", "/api/settings/assistants/apps/"+str(app.ID), "")
	if as.status() != 404 {
		t.Error("the app works after it was removed")
	}
}

// Someone who signs in with the organization's account comes back to the question about the assistant.
func TestSSOLeadsBackToTheQuestion(t *testing.T) {
	a, p := newSSOApp(t)
	a.addUser("an@example.com", auth.Learner)
	visit := func(c *client, query string) string {
		t.Helper()
		u, err := url.Parse(c.want(303, "", "GET", "/api/auth/sso/google?locale=vi"+query, "").Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		p.says = map[string]any{"sub": "1", "email": "an@example.com", "email_verified": true, "hd": "example.com", "name": "An", "nonce": q.Get("nonce")}
		p.challenge = q.Get("code_challenge")
		return "/api/auth/sso/google/callback?" + url.Values{"state": {q.Get("state")}, "code": {"the-code"}}.Encode()
	}
	for query, want := range map[string]string{"": "/", "&then=connect": "/oauth/authorize", "&then=https://example.com": "/"} {
		c := &client{a: a}
		if got := c.want(303, "", "GET", visit(c, query), "").Header().Get("Location"); got != want {
			t.Errorf("%q leads to %s, want %s", query, got, want)
		}
		c.want(200, "", "GET", "/api/me", "")
	}
	c := &client{a: a}
	back := visit(c, "&then=connect")
	if got := c.want(303, "", "GET", strings.Replace(back, "the-code", "wrong", 1), "").Header().Get("Location"); !strings.HasPrefix(got, "/oauth/authorize?error=") {
		t.Errorf("a failed sign-in leads to %s", got)
	}
}
