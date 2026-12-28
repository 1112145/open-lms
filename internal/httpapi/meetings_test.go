package httpapi

import (
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestMeetingAttendance(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("owner@example.org", auth.Instructor)
	learner := a.addUser("person@example.org", auth.Learner)
	owner, c := a.signIn("owner@example.org"), a.signIn(learner.Email)
	path, _, _ := owner.newCourse(1)
	owner.want(200, "", "POST", path+"/publish", "")
	schedule := path + "/meetings"
	body := `{"title":"Training","starts_at":"2090-01-01T12:00:00Z","minutes":90,"provider":"link","join_url":"https://example.org/join"}`
	owner.want(400, "", "POST", schedule, strings.Replace(body, "https://", "http://", 1))
	m := parse[created](t, owner.want(201, "", "POST", schedule, body))
	mine := func() string { return c.want(200, "", "GET", "/api/my/meetings", "").Body.String() }
	if strings.Contains(mine(), "Training") {
		t.Fatal("unassigned")
	}
	owner.assign(path, str(learner.ID), "")
	if !strings.Contains(mine(), "https://example.org/join") {
		t.Fatal("missing meeting")
	}
	attendance := schedule + "/" + str(m.ID) + "/attendance"
	c.want(403, "", "GET", attendance, "")
	owner.want(204, "", "PUT", attendance, `{"id":`+str(learner.ID)+`,"present":true}`)
	if !strings.Contains(mine(), `"attended":true`) {
		t.Fatal("not marked")
	}
	owner.want(204, "", "DELETE", schedule+"/"+str(m.ID), "")
	if strings.Contains(mine(), "Training") {
		t.Fatal("still listed")
	}
}
