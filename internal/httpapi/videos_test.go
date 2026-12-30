package httpapi

import (
	"net/url"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
)

func TestVideosOfOpenVOD(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	learner := a.addUser("learner@example.com", auth.Learner)
	teacher := a.signIn("teacher@example.com")
	path, _, _ := teacher.newCourse(0)
	type view struct {
		URL       string
		PlayerURL string `json:"player_url"`
	}
	chapter := parse[courseView](t, teacher.want(200, "", "GET", path, "")).Chapters[0].ID
	id := teacher.addLesson(path, chapter, "Fire drill", "embed")
	draft := path + "/lessons/" + str(id)
	code := `{"title":"Fire drill","url":"<iframe src=\"https://player.example.com/embed/default/v1?token={token}\" allow=\"fullscreen\" height=\"600px\"></iframe>"}`

	// Without a library nobody could play it.
	teacher.want(409, "videos_off", "PUT", draft, code)
	a.cfg.OpenVOD = config.OpenVOD{URL: "https://player.example.com", KeyID: "k_1", Secret: strings.Repeat("s", 43), Branch: "north"}
	a.start(nil)
	teacher = a.signIn("teacher@example.com")
	teacher.want(409, "videos_off", "PUT", draft, code)

	a.cfg.OpenVOD.Branch = "main"
	a.start(nil)
	teacher = a.signIn("teacher@example.com")
	other := a.signIn("learner@example.com")
	const address = "https://player.example.com/embed/default/v1"
	saved := parse[view](t, teacher.want(200, "", "PUT", draft, code))
	if saved.URL != address || !strings.HasPrefix(saved.PlayerURL, address+"?") {
		t.Errorf("%+v", saved)
	}
	teacher.want(200, "", "POST", path+"/publish", "")

	// Only people who may see the lesson get a token, and each gets their own.
	mine := strings.Replace(path, "/api/", "/api/my/", 1) + "/lessons/" + str(id)
	other.want(404, "not_found", "GET", mine, "")
	teacher.want(204, "", "POST", path+"/learners", `{"user_ids":[`+str(learner.ID)+`],"group_ids":[],"due_at":null}`)
	got := parse[view](t, other.want(200, "", "GET", mine, ""))
	token := func(v view) string {
		u, err := url.Parse(v.PlayerURL)
		if err != nil {
			t.Fatal(err)
		}
		return u.Query().Get("token")
	}
	if got.URL != address || token(got) == "" || token(got) == token(saved) {
		t.Errorf("%+v", got)
	}
	teacher.want(204, "", "DELETE", path+"/learners/"+str(learner.ID), "")
	other.want(404, "not_found", "GET", mine, "")

	// Other pages stay as they are.
	page := parse[view](t, teacher.want(200, "", "PUT", draft, `{"title":"Fire drill","url":"https://youtu.be/dQw4w9WgXcQ"}`))
	if page.PlayerURL != "" || page.URL != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Errorf("%+v", page)
	}
}
