package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/internal/testdb"
)

const password = "correct horse battery"

type queryCounter struct{ atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type app struct {
	t       testing.TB
	pool    *pgxpool.Pool
	q       *store.Queries
	branch  int64
	cfg     config.Config
	storage files.Storage
	handler http.Handler
	queries queryCounter
}

func newApp(t testing.TB, frontend fs.FS) *app {
	if t, ok := t.(*testing.T); ok && os.Getenv("SPEED_TEST") == "" {
		// Each test has its own database.
		t.Parallel()
	}
	a := &app{t: t}
	a.pool = testdb.New(t, &a.queries)
	a.q = store.New(a.pool)
	a.cfg = config.Config{BaseURL: "https://lms.example.com", StorageDir: t.TempDir(), MaxUploadBytes: 1 << 20, Location: time.UTC}
	a.start(frontend)
	var err error
	if a.branch, err = a.q.MainBranchID(context.Background()); err != nil {
		t.Fatal(err)
	}
	return a
}

// start creates the server. Tests call it again after they have changed the settings.
func (a *app) start(frontend fs.FS) {
	a.t.Helper()
	client, err := jobs.NewClient(a.pool)
	if err != nil {
		a.t.Fatal(err)
	}
	if a.storage, err = files.New(a.cfg); err != nil {
		a.t.Fatal(err)
	}
	if a.handler, err = New(a.cfg, a.pool, client, a.storage, frontend); err != nil {
		a.t.Fatal(err)
	}
}

func (a *app) addUser(email string, role auth.Role) store.User {
	a.t.Helper()
	hash, err := auth.HashPassword(context.Background(), password)
	if err != nil {
		a.t.Fatal(err)
	}
	u, err := a.q.CreateUser(context.Background(), store.CreateUserParams{
		BranchID: a.branch, Email: email, Name: "Test", Role: string(role), Locale: "en", PasswordHash: &hash,
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return u
}

type client struct {
	a      *app
	cookie *http.Cookie
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://lms.example.com"+path, strings.NewReader(body))
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.a.handler.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		c.cookie = ck
	}
	return w
}

func (c *client) want(status int, code, method, path, body string) *httptest.ResponseRecorder {
	c.a.t.Helper()
	w := c.do(method, path, body)
	var e struct{ Error string }
	if code != "" {
		_ = json.Unmarshal(w.Body.Bytes(), &e)
	}
	if w.Code != status || e.Error != code {
		c.a.t.Fatalf("%s %s: got %d %s, want %d %s", method, path, w.Code, w.Body, status, code)
	}
	return w
}

func (a *app) signIn(email string) *client {
	a.t.Helper()
	c := &client{a: a}
	c.want(200, "", "POST", "/api/auth/login", `{"email":"`+email+`","password":"`+password+`"}`)
	return c
}

func TestSignInAndOut(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("an@example.com", auth.Learner)
	c := &client{a: a}
	c.want(401, "not_signed_in", "GET", "/api/me", "")
	c.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"an@example.com","password":"wrong"}`)
	c.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"nobody@example.com","password":"wrong"}`)
	c.want(400, "invalid_input", "POST", "/api/auth/login", `{"email":`)

	c = a.signIn("AN@example.com")
	if ck := c.cookie; ck.Name != "__Host-session" || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteLaxMode {
		t.Errorf("unsafe cookie: %+v", ck)
	}
	c.want(200, "", "GET", "/api/me", "")
	c.want(204, "", "PUT", "/api/me/locale", `{"locale":"vi"}`)
	if body := c.want(200, "", "GET", "/api/me", "").Body.String(); !strings.Contains(body, `"locale":"vi"`) {
		t.Error(body)
	}
	c.want(400, "invalid_input", "PUT", "/api/me/locale", `{"locale":"xx"}`)

	old := *c.cookie
	c.want(204, "", "POST", "/api/auth/logout", "")
	(&client{a, &old}).want(401, "not_signed_in", "GET", "/api/me", "")
}

func TestSessionsExpire(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("an@example.com", auth.Learner)
	c := a.signIn("an@example.com")
	if _, err := a.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	c.want(401, "not_signed_in", "GET", "/api/me", "")
}

func TestRepeatedFailuresAreBlocked(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("an@example.com", auth.Learner)
	a.addUser("binh@example.com", auth.Learner)
	c := &client{a: a}
	for range 10 {
		c.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"an@example.com","password":"wrong"}`)
	}
	c.want(429, "too_many_attempts", "POST", "/api/auth/login", `{"email":"an@example.com","password":"`+password+`"}`)
	a.signIn("binh@example.com")
}

func TestSetPassword(t *testing.T) {
	a := newApp(t, nil)
	u := a.addUser("an@example.com", auth.Learner)
	signedIn := a.signIn("an@example.com")
	newLink := func(life time.Duration) string {
		t.Helper()
		link, _, err := jobs.PasswordLink(t.Context(), a.q, a.cfg, u, life)
		if err != nil {
			t.Fatal(err)
		}
		_, token, _ := strings.Cut(link, "#")
		return token
	}
	c := &client{a: a}
	set := func(token, pw string) string { return `{"token":"` + token + `","password":"` + pw + `"}` }

	c.want(400, "link_expired", "POST", "/api/auth/set-password", set("made-up", password))
	c.want(400, "link_expired", "POST", "/api/auth/set-password", set(newLink(-time.Second), password))
	token, other := newLink(time.Hour), newLink(time.Hour)
	c.want(400, "weak_password", "POST", "/api/auth/set-password", set(token, "short"))
	c.want(200, "", "POST", "/api/auth/set-password", set(token, "a brand new one"))
	c.want(400, "link_expired", "POST", "/api/auth/set-password", set(token, password))
	c.want(400, "link_expired", "POST", "/api/auth/set-password", set(other, password))
	signedIn.want(401, "not_signed_in", "GET", "/api/me", "")
	c.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"an@example.com","password":"`+password+`"}`)
	c.want(200, "", "POST", "/api/auth/login", `{"email":"an@example.com","password":"a brand new one"}`)
}

func TestPasswordLinkFromAdministrator(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	an := parse[created](t, admin.want(201, "", "POST", "/api/users", `{"email":"an@example.com","name":"An","role":"learner","locale":"vi"}`)).ID
	path := "/api/users/" + str(an)
	link := func() (token string, life time.Duration) {
		t.Helper()
		out := parse[struct {
			Link      string
			ExpiresAt time.Time `json:"expires_at"`
		}](t, admin.want(200, "", "POST", path+"/password-link", ""))
		token, ok := strings.CutPrefix(out.Link, "https://lms.example.com/set-password#")
		if !ok {
			t.Errorf("unexpected link: %s", out.Link)
		}
		return token, time.Until(out.ExpiresAt).Round(time.Hour)
	}
	c := &client{a: a}
	token, life := link()
	if life != 7*24*time.Hour {
		t.Errorf("an invited person's link works for %s", life)
	}
	c.want(200, "", "POST", "/api/auth/set-password", `{"token":"`+token+`","password":"`+password+`"}`)
	a.signIn("an@example.com")
	if _, life = link(); life != time.Hour {
		t.Errorf("a link for a new password works for %s", life)
	}
	if b := admin.want(200, "", "GET", "/api/events", "").Body.String(); strings.Count(b, `"user.link_created"`) != 2 || strings.Contains(b, token) {
		t.Errorf("unexpected log: %s", b)
	}
	admin.want(200, "", "PUT", path, `{"name":"An","role":"learner","disabled":true}`)
	admin.want(400, "invalid_input", "POST", path+"/password-link", "")
	admin.want(404, "not_found", "POST", "/api/users/9999/password-link", "")
}

func TestForgotPasswordRevealsNothing(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("an@example.com", auth.Learner)
	c := &client{a: a}
	known := c.want(204, "", "POST", "/api/auth/forgot-password", `{"email":"an@example.com"}`)
	unknown := c.want(204, "", "POST", "/api/auth/forgot-password", `{"email":"nobody@example.com"}`)
	if known.Body.String() != unknown.Body.String() {
		t.Error("the answers differ")
	}
}

func TestManageUsers(t *testing.T) {
	a := newApp(t, nil)
	admin := a.addUser("admin@example.com", auth.Admin)
	c := a.signIn("admin@example.com")
	add := `{"email":"New@example.com","name":" Bình ","role":"learner","locale":"vi"}`
	w := c.want(201, "", "POST", "/api/users", add)
	var created user
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Email != "new@example.com" || created.Name != "Bình" || !created.Invited {
		t.Errorf("unexpected user: %+v", created)
	}
	c.want(409, "email_taken", "POST", "/api/users", add)
	c.want(400, "invalid_input", "POST", "/api/users", `{"email":"x@example.com","name":"X","role":"owner","locale":"en"}`)
	var invites int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM river_job WHERE kind = 'password_email'").Scan(&invites); err != nil || invites != 1 {
		t.Errorf("invitations: %d, %v", invites, err)
	}

	id := func(u int64) string { b, _ := json.Marshal(u); return "/api/users/" + string(b) }
	c.want(400, "invalid_input", "PUT", id(created.ID), `{"name":"Bình","role":"learner"}`)
	c.want(404, "not_found", "PUT", id(9999), `{"name":"X","role":"learner","disabled":false}`)
	c.want(409, "last_admin", "PUT", id(admin.ID), `{"name":"A","role":"learner","disabled":false}`)
	c.want(409, "last_admin", "PUT", id(admin.ID), `{"name":"A","role":"admin","disabled":true}`)
	c.want(200, "", "PUT", id(created.ID), `{"name":"Bình","role":"admin","disabled":false}`)
	c.want(200, "", "PUT", id(admin.ID), `{"name":"A","role":"learner","disabled":false}`)
	c.want(403, "forbidden", "GET", "/api/users", "")
}

func TestDisabledUserLosesAccess(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	u := a.addUser("an@example.com", auth.Learner)
	admin, c := a.signIn("admin@example.com"), a.signIn("an@example.com")
	b, _ := json.Marshal(u.ID)
	admin.want(200, "", "PUT", "/api/users/"+string(b), `{"name":"An","role":"learner","disabled":true}`)
	c.want(401, "not_signed_in", "GET", "/api/me", "")
	c.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"an@example.com","password":"`+password+`"}`)
}

func TestBranchesAreSeparate(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	main := a.branch
	if err := a.pool.QueryRow(t.Context(), "INSERT INTO branches (slug, name) VALUES ('other', 'Other') RETURNING id").Scan(&a.branch); err != nil {
		t.Fatal(err)
	}
	other := a.addUser("other@example.com", auth.Learner)
	a.branch = main
	c := a.signIn("admin@example.com")
	if body := c.want(200, "", "GET", "/api/users", "").Body.String(); strings.Contains(body, "other@example.com") {
		t.Error("the list shows a user of another branch")
	}
	b, _ := json.Marshal(other.ID)
	c.want(404, "not_found", "PUT", "/api/users/"+string(b), `{"name":"X","role":"learner","disabled":true}`)
}

var pathParam = regexp.MustCompile(`\{\w+\}`)

// Calls every route as every kind of visitor, so a new route cannot skip its access rule.
func TestEveryRouteEnforcesAccess(t *testing.T) {
	a := newApp(t, nil)
	visitors := map[string]*client{"": {a: a}}
	for _, role := range []auth.Role{auth.Admin, auth.Instructor, auth.Learner} {
		a.addUser(string(role)+"@example.com", role)
		visitors[string(role)] = a.signIn(string(role) + "@example.com")
	}
	for _, rt := range (&server{}).routes() {
		if rt.access == public {
			continue
		}
		for role, c := range visitors {
			got := c.do(rt.method, pathParam.ReplaceAllString(rt.path, "0"), "{}").Code
			allowed := role != "" && (rt.access.permission == "" || auth.Role(role).Can(rt.access.permission))
			switch {
			case role == "" && got != 401:
				t.Errorf("%s %s without signing in: got %d", rt.method, rt.path, got)
			case role != "" && allowed == (got == 403):
				t.Errorf("%s %s as %s: got %d", rt.method, rt.path, role, got)
			}
		}
	}
}

func TestOtherSitesCannotSendRequests(t *testing.T) {
	a := newApp(t, nil)
	r := httptest.NewRequest("POST", "https://lms.example.com/api/auth/logout", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("got %d", w.Code)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	r.Header.Set("CF-Connecting-IP", "198.51.100.7")
	for _, c := range []struct {
		cfg  config.Config
		want string
	}{
		{config.Config{ClientIPHeader: "X-Forwarded-For"}, "10.0.0.1"},
		{config.Config{TrustProxy: true, ClientIPHeader: "X-Forwarded-For"}, "203.0.113.9"},
		{config.Config{TrustProxy: true, ClientIPHeader: "CF-Connecting-IP"}, "198.51.100.7"},
		{config.Config{TrustProxy: true, ClientIPHeader: "X-Real-IP"}, "10.0.0.1"},
	} {
		if ip := (&server{cfg: c.cfg}).clientIP(r); ip != c.want {
			t.Errorf("%+v: got %s, want %s", c.cfg, ip, c.want)
		}
	}
}

func TestOpenAPIMatchesRoutes(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]any
	}
	if err := yaml.Unmarshal(openapi, &doc); err != nil {
		t.Fatal(err)
	}
	var described, served []string
	for path, methods := range doc.Paths {
		for m := range methods {
			described = append(described, strings.ToUpper(m)+" "+path)
		}
	}
	for _, rt := range (&server{}).routes() {
		served = append(served, rt.method+" "+rt.path)
	}
	slices.Sort(described)
	slices.Sort(served)
	if !slices.Equal(described, served) {
		t.Errorf("described: %v\nserved:    %v", described, served)
	}

	var whole any
	if err := yaml.Unmarshal(openapi, &whole); err != nil {
		t.Fatal(err)
	}
	var check func(any)
	check = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, v := range v {
				check(v)
			}
		case map[string]any:
			if ref, ok := v["$ref"].(string); ok {
				at := whole
				for name := range strings.SplitSeq(strings.TrimPrefix(ref, "#/"), "/") {
					parent, _ := at.(map[string]any)
					at = parent[name]
				}
				if at == nil {
					t.Errorf("%s does not exist", ref)
				}
			}
			for _, v := range v {
				check(v)
			}
		}
	}
	check(whole)
}

func TestSite(t *testing.T) {
	a := newApp(t, fstest.MapFS{
		"index.html":               {Data: []byte("<script>start()</script>")},
		"_app/immutable/app.js":    {Data: []byte("plain")},
		"_app/immutable/app.js.br": {Data: []byte("brotli")},
	})
	get := func(path, encoding string) *http.Response {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		return w.Result()
	}
	page := get("/users", "")
	if b, _ := io.ReadAll(page.Body); page.StatusCode != 200 || !strings.Contains(string(b), "start()") {
		t.Error("a frontend address should return the page")
	}
	if csp := page.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'sha256-") {
		t.Errorf("policy: %s", csp)
	}
	js := get("/_app/immutable/app.js", "gzip, br")
	if b, _ := io.ReadAll(js.Body); string(b) != "brotli" || js.Header.Get("Content-Encoding") != "br" ||
		!strings.Contains(js.Header.Get("Cache-Control"), "immutable") || !strings.HasPrefix(js.Header.Get("Content-Type"), "text/javascript") {
		t.Errorf("script: %q %v", b, js.Header)
	}
	for _, path := range []string{"/_app/immutable/missing.js", "/api/missing"} {
		if got := get(path, "").StatusCode; got != 404 {
			t.Errorf("%s: got %d", path, got)
		}
	}
}

func TestQueryLimits(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	c := a.signIn("admin@example.com")
	for path, limit := range map[string]int64{"/api/me": 2, "/api/users": 2, "/api/team": 2, "/api/my/announcements": 2} {
		a.queries.Store(0)
		c.want(200, "", "GET", path, "")
		if n := a.queries.Load(); n > limit {
			t.Errorf("%s ran %d queries, the limit is %d", path, n, limit)
		}
	}
}

// Checks the target in docs/technology.md. It runs only when asked, because the result
// depends on the machine being otherwise idle.
func TestSpeed(t *testing.T) {
	if os.Getenv("SPEED_TEST") == "" {
		t.Skip("SPEED_TEST is not set")
	}
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO users (branch_id, email, name, role)
		SELECT $1, 'user' || i || '@example.com', 'User ' || i, 'learner' FROM generate_series(1, 10000) i`, a.branch); err != nil {
		t.Fatal(err)
	}
	c := a.signIn("admin@example.com")
	for _, path := range []string{"/api/me", "/api/users", "/api/users?after=9000"} {
		times := make([]time.Duration, 300)
		for i := range times {
			start := time.Now()
			c.want(200, "", "GET", path, "")
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		p95 := times[len(times)*95/100]
		t.Logf("%s: median %s, p95 %s", path, times[len(times)/2], p95)
		if p95 > 50*time.Millisecond {
			t.Errorf("%s: p95 is %s, the target is 50ms", path, p95)
		}
	}
}
