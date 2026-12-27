package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

func (c *client) signUp(status int, code, name, email string) *httptest.ResponseRecorder {
	c.a.t.Helper()
	return c.want(status, code, "POST", "/api/auth/sign-up", `{"name":"`+name+`","email":"`+email+`","locale":"vi"}`)
}

// signupLink stands in for the email with the link.
func (a *app) signupLink(email string, life time.Duration) string {
	a.t.Helper()
	token, hash := auth.NewToken()
	if _, err := a.q.SetSignupToken(a.t.Context(), store.SetSignupTokenParams{Email: email, TokenHash: hash, ExpiresAt: time.Now().Add(life)}); err != nil {
		a.t.Fatal(err)
	}
	return token
}

func (c *client) choosePassword(status int, code, token string) string {
	c.a.t.Helper()
	return c.want(status, code, "POST", "/api/auth/set-password", `{"token":"`+token+`","password":"`+password+`"}`).Body.String()
}

func TestSignUp(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	a.addUser("old@example.com", auth.Learner)
	admin, anyone := a.signIn("admin@example.com"), &client{a: a}
	branding := func() string { return anyone.want(200, "", "GET", "/api/branding", "").Body.String() }
	login := `{"email":"an@example.com","password":"` + password + `"}`

	anyone.signUp(403, "signup_closed", "An", "an@example.com")
	if !strings.Contains(branding(), `"signup":null`) {
		t.Errorf("sign-up is not closed at first: %s", branding())
	}
	for _, wrong := range []string{`{}`, `{"open":true,"domains":[]}`, `{"open":true,"approval":true}`} {
		admin.want(400, "invalid_input", "PUT", "/api/settings/sign-up", wrong)
	}
	for _, wrong := range []string{"", "example", "a@example.com", "example.com:80", "exa mple.com"} {
		admin.want(400, "bad_domain", "PUT", "/api/settings/sign-up", `{"open":true,"domains":["`+wrong+`"],"approval":true}`)
	}
	set := admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":["@Example.com","example.com"],"approval":true}`).Body.String()
	if got := admin.want(200, "", "GET", "/api/settings/sign-up", "").Body.String(); got != set || !strings.Contains(got, `{"open":true,"domains":["example.com"],"approval":true}`) {
		t.Errorf("unexpected settings: %s, then %s", set, got)
	}
	if !strings.Contains(branding(), `"signup":{"domains":["example.com"]}`) {
		t.Errorf("the sign-in page does not know about it: %s", branding())
	}

	// Only people of the company, and nobody learns who has an account.
	anyone.signUp(400, "invalid_input", " ", "an@example.com")
	anyone.signUp(400, "invalid_input", "An", "an")
	for _, other := range []string{"an@example.org", "an@evil-example.com", "an@example.com.evil.org", "an@sub.example.com"} {
		anyone.signUp(403, "signup_domain", "An", other)
	}
	anyone.signUp(204, "", "Old", "old@example.com")
	anyone.signUp(204, "", "An", "AN@example.com ")
	if a.jobs("password_email") != 1 || a.jobs("signup_email") != 1 {
		t.Errorf("%d emails about a new password and %d about a new account", a.jobs("password_email"), a.jobs("signup_email"))
	}

	// Nothing exists until the link has been opened, and nothing works until someone approves it.
	waiting := func() string { return admin.want(200, "", "GET", "/api/signups", "").Body.String() }
	if !strings.Contains(waiting(), `"signups":[]`) {
		t.Errorf("someone waits without having opened the link: %s", waiting())
	}
	anyone.want(401, "wrong_email_or_password", "POST", "/api/auth/login", login)
	anyone.choosePassword(400, "link_expired", a.signupLink("an@example.com", -time.Second))
	token := a.signupLink("an@example.com", time.Hour)
	if got := anyone.choosePassword(200, "", token); !strings.Contains(got, `"waiting":true`) {
		t.Errorf("unexpected answer: %s", got)
	}
	anyone.choosePassword(400, "link_expired", token)
	if a.jobs("approval_email") != 1 {
		t.Error("the administrator does not hear about it")
	}
	anyone.want(403, "signup_waiting", "POST", "/api/auth/login", login)
	anyone.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"an@example.com","password":"another password"}`)
	// Someone else who enters the same address changes nothing.
	anyone.signUp(204, "", "Somebody else", "an@example.com")
	type list struct {
		Signups []struct {
			ID          int64
			Name, Email string
		}
	}
	got := parse[list](t, admin.want(200, "", "GET", "/api/signups", "")).Signups
	if len(got) != 1 || got[0].Name != "An" || got[0].Email != "an@example.com" {
		t.Fatalf("unexpected list: %+v", got)
	}
	approve := "/api/signups/" + str(got[0].ID) + "/approve"
	admin.want(204, "", "POST", approve, "")
	admin.want(404, "not_found", "POST", approve, "")
	if a.jobs("welcome_email") != 1 {
		t.Error("no email about the approval")
	}
	if me := a.signIn("an@example.com").want(200, "", "GET", "/api/me", "").Body.String(); !strings.Contains(me, `"role":"learner"`) || !strings.Contains(me, `"locale":"vi"`) {
		t.Errorf("unexpected account: %s", me)
	}

	// Someone who is refused can try again.
	anyone.signUp(204, "", "Bình", "binh@example.com")
	anyone.choosePassword(200, "", a.signupLink("binh@example.com", time.Hour))
	binh := parse[list](t, admin.want(200, "", "GET", "/api/signups", "")).Signups[0].ID
	admin.want(204, "", "DELETE", "/api/signups/"+str(binh), "")
	admin.want(404, "not_found", "DELETE", "/api/signups/"+str(binh), "")
	anyone.want(401, "wrong_email_or_password", "POST", "/api/auth/login", `{"email":"binh@example.com","password":"`+password+`"}`)
	anyone.signUp(204, "", "Bình", "binh@example.com")

	// Without approval the link is enough, and the rules for new accounts apply.
	group := parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Staff"}`)).ID
	admin.rule("account", 0, "group", group)
	binhLink := a.signupLink("binh@example.com", time.Hour)
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":false}`)
	if got := anyone.choosePassword(200, "", binhLink); !strings.Contains(got, `"waiting":false`) {
		t.Errorf("unexpected answer: %s", got)
	}
	a.signIn("binh@example.com")
	if got := admin.automatic(); len(got) != 1 || got[0] != "rule.group_joined Staff: Bình" {
		t.Errorf("the rule did not apply: %v", got)
	}

	// Links stop working when sign-up closes, except for a new password.
	anyone.signUp(204, "", "Chi", "chi@other.example.org")
	chi := a.signupLink("chi@other.example.org", time.Hour)
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":false,"domains":[],"approval":false}`)
	anyone.choosePassword(400, "link_expired", chi)

	// An administrator adds someone who still waits.
	admin.want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":true}`)
	anyone.choosePassword(200, "", chi)
	id := parse[list](t, admin.want(200, "", "GET", "/api/signups", "")).Signups[0].ID
	admin.want(201, "", "POST", "/api/users", `{"email":"chi@other.example.org","name":"Chi","role":"learner","locale":"en"}`)
	if !strings.Contains(waiting(), `"signups":[]`) {
		t.Errorf("someone with an account still waits: %s", waiting())
	}
	admin.want(409, "email_taken", "POST", "/api/signups/"+str(id)+"/approve", "")

	events := strings.Join(admin.events(), "\n")
	for _, want := range []string{"signups.changed", "user.approved", "user.refused", "user.signed_up"} {
		if !strings.Contains(events, want) {
			t.Errorf("%s is not in the log:\n%s", want, events)
		}
	}
}

func TestSignUpsAreLimited(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	a.signIn("admin@example.com").want(200, "", "PUT", "/api/settings/sign-up", `{"open":true,"domains":[],"approval":true}`)
	anyone := &client{a: a}
	for i := range 20 {
		anyone.signUp(204, "", "Bot", "bot"+str(int64(i))+"@example.com")
	}
	anyone.signUp(429, "too_many_attempts", "Bot", "bot@example.com")
}
