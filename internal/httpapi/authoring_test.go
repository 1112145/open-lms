package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestAIDraftTranslationAndTutor(t *testing.T) {
	a := newApp(t, nil)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) != 2 || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("bad model request")
			w.WriteHeader(400)
			return
		}
		var result any
		source := request.Messages[1].Content
		switch {
		case strings.Contains(source, `"document"`):
			result = map[string]any{"title": "Safety", "description": "Test", "lessons": []any{map[string]string{"title": "At work", "text": "Wear glasses. <script>no()</script>"}}, "questions": []any{map[string]any{"type": "single", "prompt": "Choose one", "correct": []int{0}, "options": []string{"Glasses", "Paper"}}}}
		case strings.Contains(source, `"texts"`):
			var in struct {
				Texts []string `json:"texts"`
			}
			json.Unmarshal([]byte(source), &in)
			for i, v := range in.Texts {
				in.Texts[i] = strings.ReplaceAll(v, "Safety", "An toàn")
			}
			result = in
		default:
			if strings.Contains(source, "correct") || strings.Contains(source, "Paper") {
				t.Error("answer key leaked")
			}
			quote := "Wear glasses"
			if strings.Contains(source, "other") {
				quote = "not in the lesson"
			}
			result = map[string]string{"answer": "Use eye protection", "quote": quote}
		}
		b, _ := json.Marshal(result)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(b)}}}})
	}))
	defer provider.Close()
	a.cfg.AIURL = provider.URL
	a.cfg.AIKey = "test"
	a.cfg.AIBranch = "main"
	a.start(nil)
	a.addUser("teacher@example.com", auth.Instructor)
	u := a.addUser("learner@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn(u.Email)
	id := parse[created](t, teacher.want(201, "", "POST", "/api/courses/generate?locale=en", "Protect your eyes")).ID
	course := "/api/courses/" + str(id)
	teacher.want(409, "review_required", "POST", course+"/publish", "")
	copyID := parse[created](t, teacher.want(201, "", "POST", course+"/translate?locale=vi", "")).ID
	copied := "/api/courses/" + str(copyID)
	if got := teacher.want(200, "", "GET", course, "").Body.String(); !strings.Contains(got, "An toàn") {
		t.Fatal(got)
	}
	if got := teacher.want(200, "", "GET", copied, "").Body.String(); !strings.Contains(got, "Safety") {
		t.Fatal(got)
	}
	teacher.want(204, "", "POST", copied+"/review", "")
	view := parse[courseView](t, teacher.want(200, "", "POST", copied+"/publish", ""))
	if len(view.Chapters) != 1 || len(view.Chapters[0].Lessons) != 2 {
		t.Fatal(view)
	}
	tutor := "/api/my/courses/" + str(copyID) + "/lessons/" + str(view.Chapters[0].Lessons[0].ID) + "/tutor"
	learner.want(404, "", "POST", tutor, `{"question":"why"}`)
	teacher.assign(copied, str(u.ID), "")
	if got := learner.want(200, "", "POST", tutor, `{"question":"why"}`).Body.String(); !strings.Contains(got, "Wear glasses") || !strings.Contains(got, "At work") {
		t.Fatal(got)
	}
	if got := learner.want(200, "", "POST", tutor, `{"question":"other"}`).Body.String(); !strings.Contains(got, `"answer":""`) {
		t.Fatal(got)
	}
}
