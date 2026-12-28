package httpapi

import (
	"github.com/1112145/open-lms/internal/auth"
	"strings"
	"testing"
)

func TestLearningCommunity(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.org", auth.Admin)
	a.addUser("owner@example.org", auth.Instructor)
	u := a.addUser("one@example.org", auth.Learner)
	v := a.addUser("two@example.org", auth.Learner)
	admin, owner, one, two := a.signIn("admin@example.org"), a.signIn("owner@example.org"), a.signIn(u.Email), a.signIn(v.Email)
	course, id, lessons := owner.newCourse(1)
	owner.want(200, "", "POST", course+"/publish", "")
	feed := course + "/posts"
	one.want(404, "", "GET", feed, "")
	owner.assign(course, str(u.ID)+","+str(v.ID), "")
	owner.want(204, "", "PUT", course+"/skills", `{"skills":[{"skill":"Safety","roles":["learner"]},{"skill":"Teaching","roles":["instructor"]}]}`)
	profile := func() string { return one.want(200, "", "GET", "/api/my/profile", "").Body.String() }
	if p := profile(); !strings.Contains(p, "Safety") || strings.Contains(p, "Teaching") || !strings.Contains(p, `"earned":false`) {
		t.Fatal(p)
	}
	one.want(400, "", "POST", feed, `{"rating":4}`)
	one.want(404, "", "POST", feed, `{"body":"oops","learner_id":`+str(v.ID)+`}`)
	one.want(204, "", "POST", feed, `{"body":"personal","learner_id":`+str(u.ID)+`}`)
	owner.want(204, "", "POST", feed, `{"body":"private reply","learner_id":`+str(u.ID)+`}`)
	if got := two.want(200, "", "GET", feed, "").Body.String(); strings.Contains(got, "personal") || strings.Contains(got, "private reply") {
		t.Fatal(got)
	}
	if got := one.want(200, "", "GET", feed, "").Body.String(); !strings.Contains(got, "private reply") {
		t.Fatal(got)
	}
	one.want(200, "", "POST", "/api/my/courses/"+str(id)+"/lessons/"+str(lessons[0])+"/complete", "")
	one.want(204, "", "POST", feed, `{"body":"helpful","rating":4}`)
	one.want(204, "", "POST", feed, `{"rating":5}`)
	view := parse[struct {
		Reviews, Stars int
		Posts          []created
	}](t, two.want(200, "", "GET", feed, ""))
	if view.Reviews != 1 || view.Stars != 5 || len(view.Posts) != 1 {
		t.Fatal(view)
	}
	path := feed + "/" + str(view.Posts[0].ID)
	two.want(404, "", "DELETE", path, "")
	owner.want(204, "", "DELETE", path, "")
	if p := profile(); !strings.Contains(p, `"leaders":[]`) || !strings.Contains(p, `"earned":true`) {
		t.Fatal(p)
	}
	admin.want(204, "", "PUT", "/api/settings/rankings", `{"enabled":true}`)
	if p := profile(); !strings.Contains(p, `"points":110`) || !strings.Contains(p, `"place":1`) {
		t.Fatal(p)
	}
	admin.want(204, "", "PUT", "/api/settings/rankings", `{"enabled":false}`)
	if p := profile(); !strings.Contains(p, `"leaders":[]`) {
		t.Fatal(p)
	}
}
