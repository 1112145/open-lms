package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/certificate"
	"github.com/1112145/open-lms/internal/files"
)

// upload stores a file and returns its id.
func (c *client) upload(kind string, data []byte) string {
	c.a.t.Helper()
	f := parse[struct {
		ID     string
		Upload files.Upload
	}](c.a.t, c.want(201, "", "POST", "/api/files", fmt.Sprintf(`{"name":"file","content_type":%q,"size":%d}`, kind, len(data))))
	c.want(204, "", "PUT", f.Upload.URL, string(data))
	c.want(200, "", "POST", "/api/files/"+f.ID+"/finish", "")
	return f.ID
}

// certificateOf returns the code of the learner's certificate for the only course.
func (c *client) certificateOf() string {
	c.a.t.Helper()
	return parse[struct {
		Courses []struct{ Certificate string }
	}](c.a.t, c.want(200, "", "GET", "/api/my/courses", "")).Courses[0].Certificate
}

func TestCertificateTemplates(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	const all = "/api/certificate-templates"
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 40, 10))); err != nil {
		t.Fatal(err)
	}
	logo := admin.upload("image/png", picture.Bytes())
	admin.want(200, "", "PUT", "/api/branding", `{"name":"Acme","color":"#1d4ed8","logo_id":"`+logo+`"}`)
	admin.want(400, "invalid_input", "POST", all, `{"name":" "}`)
	one := all + "/" + str(parse[created](t, admin.want(201, "", "POST", all, `{"name":"Standard"}`)).ID)

	v := parse[struct {
		Name    string
		Design  certificate.Design
		Samples map[string]map[string]string
	}](t, admin.want(200, "", "GET", one, ""))
	first := v.Design.Blocks[0]
	if first.Kind != "picture" || first.Picture.String() != logo || first.Width != 60 || v.Design.Blocks[1].Text != "Acme" || v.Samples["vi"]["name"] == "" {
		t.Errorf("unexpected start: %+v", v)
	}
	save := func(status int, code string, d certificate.Design) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"name": "Yearly", "design": d})
		if err != nil {
			t.Fatal(err)
		}
		admin.want(status, code, "PUT", one, string(body))
	}
	v.Design.Landscape = false
	save(400, "invalid_input", v.Design) // Now some texts are wider than the page.
	v.Design.Landscape, v.Design.Background = true, first.Picture
	save(204, "", v.Design)
	for _, bad := range []string{admin.upload("image/png", []byte("not a picture")), "7b0bfbfc-68df-50de-a0aa-8a0f9a3b99cf"} {
		d := v.Design
		if err := d.Background.UnmarshalText([]byte(bad)); err != nil {
			t.Fatal(err)
		}
		save(400, "bad_picture", d)
	}
	if w := admin.want(200, "", "GET", one+"/sample", ""); w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF-") {
		t.Errorf("the sample is not a PDF file: %v", w.Header())
	}
	admin.want(200, "", "GET", "/api/certificate-fonts/serif-bold", "")
	admin.want(404, "not_found", "GET", "/api/certificate-fonts/other", "")

	path, _, _ := admin.newCourse(1)
	setCertificate := func(status int, code, fields string) {
		t.Helper()
		admin.want(status, code, "PUT", path, `{"title":"Safety","description":"","category":"","ordered":false`+fields+`}`)
	}
	id := one[strings.LastIndex(one, "/")+1:]
	setCertificate(404, "not_found", `,"certificate_id":99999`)
	setCertificate(400, "invalid_input", `,"certificate_id":`+id+`,"valid_months":0`)
	setCertificate(204, "", `,"certificate_id":`+id+`,"valid_months":12`)
	setCertificate(204, "", "") // Someone who does not mention the certificate keeps it.
	if b := admin.want(200, "", "GET", path, "").Body.String(); !strings.Contains(b, `"certificate_id":`+id+`,"valid_months":12`) {
		t.Error(b)
	}
	admin.want(409, "template_in_use", "DELETE", one, "")
	setCertificate(204, "", `,"certificate_id":null`)
	if b := admin.want(200, "", "GET", path, "").Body.String(); !strings.Contains(b, `"certificate_id":null,"valid_months":null`) {
		t.Error(b)
	}
	admin.want(204, "", "DELETE", one, "")
	admin.want(404, "not_found", "GET", one, "")
	var designs int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM certificate_designs").Scan(&designs); err != nil || designs != 0 {
		t.Errorf("%d designs are left over, %v", designs, err)
	}
	if e := admin.events(); e[0] != "certificate_template.deleted Yearly {}" || !strings.Contains(strings.Join(e, "\n"), `certificate_template.changed Yearly {"before":"Standard"}`) {
		t.Error(e)
	}
}

func TestCertificates(t *testing.T) {
	a := newApp(t, nil)
	admin, teacher := a.addUser("admin@example.com", auth.Admin), a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	an, binh := a.addUser("an@example.com", auth.Learner).ID, a.addUser("binh@example.com", auth.Learner).ID
	a.addUser("boss@example.com", auth.Learner)
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET manager_id = (SELECT id FROM users WHERE email = 'boss@example.com') WHERE id = $1", an); err != nil {
		t.Fatal(err)
	}
	adminClient, teacherClient := a.signIn(admin.Email), a.signIn(teacher.Email)
	anClient, binhClient, visitor := a.signIn("an@example.com"), a.signIn("binh@example.com"), &client{a: a}
	template := parse[created](t, adminClient.want(201, "", "POST", "/api/certificate-templates", `{"name":"Standard"}`)).ID

	path, id, lessons := teacherClient.newCourse(1)
	teacherClient.want(200, "", "POST", path+"/publish", "")
	teacherClient.assign(path, str(an)+","+str(binh), "")
	complete := func(c *client) {
		t.Helper()
		c.want(200, "", "POST", fmt.Sprintf("/api/my/courses/%d/lessons/%d/complete", id, lessons[0]), "")
	}
	complete(anClient)
	if got := anClient.certificateOf(); got != "" {
		t.Errorf("a course without a certificate gave %s", got)
	}

	// Once the course has a certificate, those who completed it before get theirs as well.
	teacherClient.want(204, "", "PUT", path, fmt.Sprintf(`{"title":"An toàn","description":"","category":"","ordered":false,"certificate_id":%d,"valid_months":12}`, template))
	teacherClient.want(200, "", "POST", path+"/publish", "")
	complete(binhClient)
	code := anClient.certificateOf()
	if code == "" || binhClient.certificateOf() == "" || code == binhClient.certificateOf() {
		t.Fatalf("got %q and %q", code, binhClient.certificateOf())
	}
	if b := anClient.want(200, "", "GET", "/api/me", "").Body.String(); !strings.Contains(b, `"has_certificates":true`) {
		t.Error(b)
	}
	if b := teacherClient.want(200, "", "GET", path+"/learners", "").Body.String(); !strings.Contains(b, code) {
		t.Error(b)
	}

	// Being assigned again, or publishing again, does not give a second one.
	teacherClient.want(204, "", "DELETE", path+"/learners/"+str(an), "")
	teacherClient.assign(path, str(an), "")
	teacherClient.want(200, "", "POST", path+"/publish", "")
	type item struct {
		Code      string
		Title     string
		IssuedAt  time.Time  `json:"issued_at"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	mine := parse[struct{ Certificates []item }](t, anClient.want(200, "", "GET", "/api/my/certificates", "")).Certificates
	if len(mine) != 1 || mine[0].Code != code || mine[0].Title != "An toàn" || mine[0].ExpiresAt == nil || !mine[0].ExpiresAt.Equal(mine[0].IssuedAt.AddDate(1, 0, 0)) {
		t.Errorf("got %+v", mine)
	}

	// A new design is for new certificates only.
	design := adminClient.want(200, "", "GET", "/api/certificate-templates/"+str(template), "").Body.String()
	_, design, _ = strings.Cut(design, `"design":`)
	design, _, _ = strings.Cut(design, `,"id":`)
	for range 2 {
		adminClient.want(204, "", "PUT", "/api/certificate-templates/"+str(template), `{"name":"Standard","design":`+design+`}`)
	}
	var kept bool
	var designs int
	if err := a.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM certificate_designs),
		NOT EXISTS (SELECT FROM certificates c JOIN certificate_templates t ON t.design_id = c.design_id)`).Scan(&designs, &kept); err != nil || designs != 2 || !kept {
		t.Errorf("%d designs, kept: %v, %v", designs, kept, err)
	}

	pdf := "/api/certificates/" + code + "/pdf"
	for _, who := range []string{"an", "admin", "teacher", "boss"} {
		if w := a.signIn(who+"@example.com").want(200, "", "GET", pdf, ""); !strings.HasPrefix(w.Body.String(), "%PDF-") || !strings.Contains(w.Header().Get("Content-Disposition"), "filename") {
			t.Errorf("%s got %v", who, w.Header())
		}
	}
	for _, who := range []string{"binh", "other"} {
		a.signIn(who+"@example.com").want(404, "not_found", "GET", pdf, "")
	}
	visitor.want(401, "not_signed_in", "GET", pdf, "")

	for _, typed := range []string{code, strings.ToLower(strings.ReplaceAll(code, "-", "")), "%20" + strings.ReplaceAll(code, "-", "%20")} {
		if b := visitor.want(200, "", "GET", "/api/certificates/"+typed, "").Body.String(); !strings.Contains(b, `"name":"Test","course":"An toàn"`) {
			t.Error(b)
		}
	}
	visitor.want(404, "not_found", "GET", "/api/certificates/hello", "")
	for range 50 {
		visitor.want(404, "not_found", "GET", "/api/certificates/0000-0000-0000", "")
	}
	visitor.want(429, "too_many_attempts", "GET", "/api/certificates/0000-0000-0000", "")
}
