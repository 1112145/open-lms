package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

func TestBranchIsolation(t *testing.T) {
	a := newApp(t, nil)
	alice := a.addUser("alice@example.com", auth.Admin)
	main := a.signIn(alice.Email)
	course, _, _ := main.newCourse(1)
	main.want(200, "", "POST", course+"/publish", "")
	main.assign(course, str(alice.ID), "")
	file := main.upload("text/plain", []byte("private"))
	id, err := a.q.CreateBranch(t.Context(), store.CreateBranchParams{Slug: "north", Domain: "north.example.com", Name: "North Office"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.q.CreateUser(t.Context(), store.CreateUserParams{BranchID: id, Email: "bob@example.com", Name: "Bob", Role: "admin", Locale: "en", PasswordHash: alice.PasswordHash})
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	call := func(method, path, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "https://north.example.com"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		for _, ck := range w.Result().Cookies() {
			cookie = ck
		}
		return w.Body.String()
	}
	if !strings.Contains(call("GET", "/api/branding", "", 200), "North Office") {
		t.Fatal("wrong branding")
	}
	cookie = main.cookie
	call("GET", "/api/users", "", 401)
	call("POST", "/api/auth/login", `{"email":"alice@example.com","password":"`+password+`"}`, 401)
	call("POST", "/api/auth/login", `{"email":"bob@example.com","password":"`+password+`"}`, 200)
	if users := call("GET", "/api/users", "", 200); strings.Contains(users, "alice") || !strings.Contains(users, "bob") {
		t.Fatal(users)
	}
	for _, path := range []string{course, "/api/files/" + file} {
		call("GET", path, "", 404)
	}
	call("POST", "/api/users/"+str(alice.ID)+"/password-link", "", 404)
	call("PUT", "/api/branding", `{"name":"Other","color":"#112233","domain":"lms.example.com"}`, 400)
	call("PUT", "/api/branding", `{"name":"New North","color":"#112233"}`, 200)
	if strings.Contains(main.want(200, "", "GET", "/api/branding", "").Body.String(), "New North") {
		t.Fatal("branding leaked")
	}
	if report := call("GET", "/api/reports/analytics", "", 200); !strings.Contains(report, `"assigned":0`) {
		t.Fatal(report)
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE enrollments SET due_at=now()-interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	totals := parse[struct {
		Assigned, Overdue, Completed int
		Days                         []struct{ Logins int }
	}](t, main.want(200, "", "GET", "/api/reports/analytics", ""))
	if totals.Assigned != 1 || totals.Overdue != 1 || totals.Completed != 0 || len(totals.Days) != 14 || totals.Days[13].Logins != 1 {
		t.Fatal(totals)
	}
}
