package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestReader(t *testing.T) {
	a := newApp(t, nil)
	admin := a.signIn(a.addUser("admin@example.org", auth.Admin).Email)
	learner := a.addUser("reader@example.org", auth.Learner)
	c := a.signIn(learner.Email)
	course, id, lessons := admin.newCourse(1)
	admin.want(200, "", "POST", course+"/publish", "")
	pair := func() string {
		return parse[struct{ Token string }](t, c.want(201, "", "POST", "/api/my/device", "")).Token
	}
	token := pair()
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://lms.example.com"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("got %d %s", w.Code, w.Body)
		}
		return w
	}
	page := "/api/mobile/courses/" + str(id) + "/lessons/" + str(lessons[0])
	call("GET", "/api/me", "", 401)
	call("GET", page, "", 404)
	admin.assign(course, str(learner.ID), "")
	download := func() string {
		t.Helper()
		return parse[struct{ Revision string }](t, call("GET", page, "", 200)).Revision
	}
	rejectStale := func(rev string) {
		t.Helper()
		call("POST", page+"/complete", `{"revision":"`+rev+`"}`, 409)
		view := parse[myCourseView](t, c.want(200, "", "GET", "/api/my/courses/"+str(id), ""))
		if view.CompletedAt != nil || view.Lessons[0].Done {
			t.Fatal("stale offline submission credited on the web")
		}
	}

	// Queue the actual revision returned by the server, then replace the enrollment
	// while the learner is offline. The lesson ID alone is insufficient.
	first := download()
	admin.want(204, "", "DELETE", course+"/learners/"+str(learner.ID), "")
	call("GET", page, "", 404)
	admin.assign(course, str(learner.ID), "")
	rejectStale(first)

	// A new publication must also invalidate a previously downloaded page.
	second := download()
	admin.want(200, "", "PUT", course+"/lessons/"+str(lessons[0]), `{"title":"Updated","body":"<p>New page</p>"}`)
	admin.want(200, "", "POST", course+"/publish", "")
	rejectStale(second)
	rev := download()
	for range 2 {
		call("POST", page+"/complete", `{"revision":"`+rev+`"}`, 204)
	}
	if !strings.Contains(call("GET", "/api/mobile/courses", "", 200).Body.String(), `"lessons_done":1`) {
		t.Fatal("completion not idempotent")
	}
	next := pair()
	call("GET", page, "", 401)
	token = next
	call("GET", page, "", 200)
	c.want(204, "", "POST", "/api/auth/logout", "")
	call("GET", page, "", 401)
}
