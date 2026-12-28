package httpapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestSCORM(t *testing.T) {
	a := newApp(t, nil)
	a.cfg.SCORMURL = "https://player.example.net"
	a.start(nil)
	u := a.addUser("u@example.com", auth.Admin)
	c := a.signIn(u.Email)
	course, id, _ := c.newCourse(0)
	chapter := parse[courseView](t, c.want(200, "", "GET", course, "")).Chapters[0].ID
	l := c.addLesson(course, chapter, "Safety", "scorm")
	draft := course + "/lessons/" + str(l)
	my := "/api/my/courses/" + str(id)
	lesson := my + "/lessons/" + str(l)
	put := func(content []byte, status int) {
		file := c.upload("application/zip", content)
		c.want(status, "", "PUT", draft, fmt.Sprintf(`{"title":"Safety","file_id":%q}`, file))
	}
	put([]byte("not a zip"), 400)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	m, _ := z.Create("imsmanifest.xml")
	fmt.Fprint(m, `<manifest><metadata><schemaversion>2004 3rd Edition</schemaversion></metadata>
 <organizations><organization><item identifierref="a"/><item identifierref="b"/></organization></organizations>
 <resources><resource identifier="a" href="one.html"/><resource identifier="b" href="two.html"/></resources></manifest>`)
	for _, name := range []string{"one.html", "two.html"} {
		f, _ := z.Create(name)
		fmt.Fprint(f, "package page")
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	put(b.Bytes(), 200)
	c.want(200, "", "POST", course+"/publish", "")
	c.want(404, "", "POST", lesson+"/scorm", "{}")
	c.assign(course, str(u.ID), "")
	c.want(400, "invalid_input", "POST", lesson+"/complete", "")
	c.want(404, "", "POST", lesson+"/scorm", `{"item":2}`)
	launch := func(item int) string {
		v := parse[struct{ URL string }](t, c.want(200, "", "POST", lesson+"/scorm", fmt.Sprintf(`{"item":%d}`, item)))
		if !strings.HasPrefix(v.URL, a.cfg.SCORMURL+"/run/") {
			t.Fatal(v.URL)
		}
		return strings.TrimPrefix(v.URL, a.cfg.SCORMURL+"/run/")
	}
	call := func(status int, pathname, body string) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, a.cfg.SCORMURL+pathname, strings.NewReader(body))
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", pathname, w.Code, w.Body)
		}
		return w.Body.String()
	}
	call(404, "/api/me", "")
	token := launch(0)
	c.want(404, "", "GET", "/run/"+token, "")
	if call(200, "/asset/"+token+"/one.html", "") != "package page" {
		t.Fatal("missing page")
	}
	call(200, "/commit/"+token, `{"cmi":{"location":"chapter-3","completion_status":"completed","success_status":"failed"}}`)
	newToken := launch(0)
	call(404, "/run/"+token, "")
	if !strings.Contains(call(200, "/run/"+newToken, ""), "chapter-3") {
		t.Fatal("lost bookmark")
	}
	pass := `{"cmi":{"completion_status":"completed","success_status":"passed"}}`
	call(404, "/commit/"+token, pass)
	second := launch(1)
	call(200, "/commit/"+second, pass)
	if parse[myCourseView](t, c.want(200, "", "GET", my, "")).CompletedAt != nil {
		t.Fatal("failed item counted")
	}
	call(200, "/commit/"+newToken, pass)
	call(200, "/commit/"+newToken, pass)
	if parse[myCourseView](t, c.want(200, "", "GET", my, "")).CompletedAt == nil {
		t.Fatal("course incomplete")
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE enrollments SET assigned_at=now()"); err != nil {
		t.Fatal(err)
	}
	call(404, "/commit/"+newToken, pass)
	call(404, "/asset/"+second+"/two.html", "")
}
