package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

// rule adds a rule and returns its ID.
func (c *client) rule(on string, onID int64, give string, giveID int64) int64 {
	c.a.t.Helper()
	body := fmt.Sprintf(`{"on":{"type":%q,"id":%d},"give":{"type":%q,"id":%d}}`, on, onID, give, giveID)
	return parse[rule](c.a.t, c.want(201, "", "POST", "/api/rules", body)).ID
}

// automatic lists what the system has done on its own, the newest first.
func (c *client) automatic() []string {
	c.a.t.Helper()
	out := []string{}
	for _, e := range parse[struct {
		Events []struct {
			Action  string
			Actor   string `json:"actor_name"`
			Target  string `json:"target_name"`
			Details struct{ Names []string }
		}
	}](c.a.t, c.want(200, "", "GET", "/api/events", "")).Events {
		if e.Actor == "" {
			out = append(out, e.Action+" "+e.Target+": "+strings.Join(e.Details.Names, ", "))
		}
	}
	return out
}

func TestRules(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	old := a.addUser("old@example.com", auth.Learner).ID
	admin := a.signIn("admin@example.com")
	safety, lesson := admin.published("Safety")
	aid, aidLesson := admin.published("First aid")
	extra, _ := admin.published("Extra")
	group := func(name string) int64 {
		return parse[struct{ ID int64 }](t, admin.want(201, "", "POST", "/api/groups", fmt.Sprintf(`{"name":%q}`, name))).ID
	}
	staff, trained := group("Staff"), group("Trained")
	path := parse[struct{ ID int64 }](t, admin.want(201, "", "POST", "/api/paths", `{"name":"Next steps"}`)).ID
	setPath := func(courses string) {
		admin.want(204, "", "PUT", "/api/paths/"+str(path), `{"name":"Next steps","description":"","ordered":true,"due_days":null,"course_ids":[`+courses+`]}`)
	}
	setPath(str(aid))

	// Everyone who gets an account joins the staff. The staff takes a course, then a path, and
	// those who complete the path join another group.
	admin.rule("account", 0, "group", staff)
	admin.rule("group", staff, "course", safety)
	admin.rule("course", safety, "path", path)
	admin.rule("path", path, "group", trained)
	last := admin.rule("group", trained, "course", extra)
	// Two groups that lead to each other must not go on forever.
	admin.rule("group", trained, "group", staff)

	if got := admin.automatic(); len(got) != 0 {
		t.Errorf("a new rule changed something for people who are already there: %v", got)
	}
	admin.want(201, "", "POST", "/api/users", `{"email":"an@example.com","name":"An","role":"learner","locale":"en"}`)
	// The password that every other user of the tests has.
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET password_hash = (SELECT password_hash FROM users WHERE id = $1) WHERE email = 'an@example.com'", old); err != nil {
		t.Fatal(err)
	}
	an := a.signIn("an@example.com")
	if got := an.mine(); got != "Safety" {
		t.Fatalf("a new user has %q", got)
	}
	an.complete(200, "", safety, lesson)
	if got := an.mine(); got != "First aid, Safety" {
		t.Fatalf("after the first course: %q", got)
	}
	an.complete(200, "", aid, aidLesson)
	if got := an.mine(); got != "Extra, First aid, Safety" {
		t.Fatalf("after the path: %q", got)
	}
	want := []string{"rule.course_assigned Extra: An", "rule.group_joined Trained: An", "rule.path_assigned Next steps: An",
		"rule.course_assigned Safety: An", "rule.group_joined Staff: An"}
	if got := admin.automatic(); !slices.Equal(got, want) {
		t.Errorf("log: %v", got)
	}
	if n := a.jobs("assignment_email"); n != 2 {
		t.Errorf("%d emails about courses", n)
	}

	// Someone who joins by hand and has completed the course before gets the rest at once.
	admin.want(204, "", "DELETE", "/api/rules/"+str(last), "")
	admin.want(404, "not_found", "DELETE", "/api/rules/"+str(last), "")
	admin.want(204, "", "POST", "/api/groups/"+str(staff)+"/members", fmt.Sprintf(`{"user_ids":[%d]}`, old))
	oldClient := a.signIn("old@example.com")
	oldClient.complete(200, "", safety, lesson)
	oldClient.complete(200, "", aid, aidLesson)
	if got := oldClient.mine(); got != "First aid, Safety" {
		t.Errorf("a deleted rule still applies: %q", got)
	}

	// An import applies the rules to everybody.
	admin.want(200, "", "POST", "/api/users/import", "Name,Email,Groups\nBinh,binh@example.com,Staff\nChi,chi@example.com,\n")
	want = []string{"rule.course_assigned Safety: Chi", "rule.group_joined Staff: Chi", "rule.course_assigned Safety: Binh"}
	if got := admin.automatic(); !slices.Equal(got[:3], want) {
		t.Errorf("import: %v", got)
	}

	post := func(status int, code, body string) { admin.want(status, code, "POST", "/api/rules", body) }
	post(409, "rule_exists", fmt.Sprintf(`{"on":{"type":"account"},"give":{"type":"group","id":%d}}`, staff))
	post(400, "invalid_input", fmt.Sprintf(`{"on":{"type":"group","id":%d},"give":{"type":"group","id":%d}}`, staff, staff))
	post(400, "invalid_input", fmt.Sprintf(`{"on":{"type":"group","id":%d},"give":{"type":"account"}}`, staff))
	post(404, "not_found", `{"on":{"type":"account"},"give":{"type":"group","id":999}}`)
	post(404, "not_found", fmt.Sprintf(`{"on":{"type":"path","id":999},"give":{"type":"group","id":%d}}`, staff))
	_, draft, _ := admin.newCourse(1)
	post(409, "course_not_published", fmt.Sprintf(`{"on":{"type":"account"},"give":{"type":"course","id":%d}}`, draft))

	// A rule disappears with its group.
	admin.want(204, "", "DELETE", "/api/groups/"+str(staff), "")
	rules := parse[struct{ Rules []rule }](t, admin.want(200, "", "GET", "/api/rules", "")).Rules
	if len(rules) != 2 || rules[0].On.Name != "Safety" || rules[0].Give.Name != "Next steps" || rules[1].On.Type != "path" || rules[1].Give.Name != "Trained" {
		t.Errorf("rules: %+v", rules)
	}
}
