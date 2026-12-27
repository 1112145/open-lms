package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/sheet"
)

type teamPage struct {
	Rows []struct {
		ID                                    int64
		Name                                  string
		Disabled                              bool
		Reports, Assigned, Completed, Overdue int
	}
}

func TestTeam(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	boss, lead := a.addUser("boss@example.com", auth.Learner).ID, a.addUser("lead@example.com", auth.Learner).ID
	an, other := a.addUser("an@example.com", auth.Learner).ID, a.addUser("other@example.com", auth.Learner).ID
	setManager := func(status int, code string, user int64, manager string) {
		t.Helper()
		admin.want(status, code, "PUT", "/api/users/"+str(user), `{"name":"Name `+str(user)+`","role":"learner","disabled":false`+manager+`}`)
	}
	setManager(200, "", lead, `,"manager_id":`+str(boss))
	setManager(200, "", an, `,"manager_id":`+str(lead))
	setManager(409, "manager_loop", boss, `,"manager_id":`+str(an))
	setManager(409, "manager_loop", boss, `,"manager_id":`+str(boss))
	setManager(404, "not_found", boss, `,"manager_id":99999`)
	// A client that does not mention the manager does not remove it.
	setManager(200, "", an, "")

	path, _, _ := admin.newCourse(2)
	admin.want(200, "", "POST", path+"/publish", "")
	admin.assign(path, str(an)+","+str(other), "")
	if _, err := a.pool.Exec(t.Context(), "UPDATE enrollments SET due_at = now() - interval '1 day'"); err != nil {
		t.Fatal(err)
	}

	bossClient, leadClient := a.signIn("boss@example.com"), a.signIn("lead@example.com")
	anClient, otherClient := a.signIn("an@example.com"), a.signIn("other@example.com")
	for c, want := range map[*client]bool{bossClient: true, leadClient: true, anClient: false, otherClient: false} {
		if me := parse[struct {
			HasTeam bool `json:"has_team"`
		}](t, c.want(200, "", "GET", "/api/me", "")); me.HasTeam != want {
			t.Errorf("has_team is %v, want %v", me.HasTeam, want)
		}
	}
	team := func(c *client, query string) string {
		t.Helper()
		out := ""
		for _, r := range parse[teamPage](t, c.want(200, "", "GET", "/api/team"+query, "")).Rows {
			out += fmt.Sprintf("%d reports=%d assigned=%d overdue=%d;", r.ID, r.Reports, r.Assigned, r.Overdue)
		}
		return out
	}
	if got, want := team(bossClient, ""), fmt.Sprintf("%d reports=1 assigned=0 overdue=0;", lead); got != want {
		t.Errorf("the boss's team: %s, want %s", got, want)
	}
	anRow := fmt.Sprintf("%d reports=0 assigned=1 overdue=1;", an)
	if got := team(bossClient, "?of="+str(lead)); got != anRow {
		t.Errorf("the lead's team as the boss sees it: %s", got)
	}
	if got := team(leadClient, ""); got != anRow {
		t.Errorf("the lead's team: %s", got)
	}
	if got := team(otherClient, ""); got != "" {
		t.Errorf("someone without a team sees %s", got)
	}

	// Managers see only their own team.
	leadClient.want(404, "not_found", "GET", "/api/team?of="+str(boss), "")
	otherClient.want(404, "not_found", "GET", "/api/team?of="+str(lead), "")
	for _, id := range []int64{boss, lead, other} {
		leadClient.want(404, "not_found", "GET", "/api/team/"+str(id), "")
	}
	anClient.want(404, "not_found", "GET", "/api/team/"+str(an), "")
	member := parse[struct {
		Name    string
		Courses []struct {
			Title       string
			LessonCount int `json:"lesson_count"`
		}
	}](t, bossClient.want(200, "", "GET", "/api/team/"+str(an), ""))
	if member.Name != "Name "+str(an) || len(member.Courses) != 1 || member.Courses[0].LessonCount != 2 {
		t.Errorf("a member of the team: %+v", member)
	}
	exported := func(c *client) (emails []string) {
		t.Helper()
		rows, err := sheet.Read(c.want(200, "", "GET", "/api/team/export?format=csv", "").Body.Bytes(), 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows[1:] {
			emails = append(emails, r[1])
		}
		return emails
	}
	if got := exported(bossClient); !slices.Equal(got, []string{"an@example.com"}) {
		t.Errorf("the boss exports %v", got)
	}
	if got := exported(anClient); len(got) != 0 {
		t.Errorf("someone without a team exports %v", got)
	}

	// People who leave disappear from the list, unless others still report to them.
	admin.want(200, "", "PUT", "/api/users/"+str(an), `{"name":"An","role":"learner","disabled":true}`)
	admin.want(200, "", "PUT", "/api/users/"+str(lead), `{"name":"Lead","role":"learner","disabled":true}`)
	if got := team(bossClient, "?of="+str(lead)); got != "" {
		t.Errorf("a person who left is listed: %s", got)
	}
	if rows := parse[teamPage](t, bossClient.want(200, "", "GET", "/api/team", "")).Rows; len(rows) != 1 || !rows[0].Disabled {
		t.Errorf("a lead who left: %+v", rows)
	}
	setManager(400, "invalid_input", other, `,"manager_id":`+str(lead))
	setManager(200, "", lead, `,"manager_id":null`)
	if got := team(bossClient, ""); got != "" {
		t.Errorf("still in the team: %s", got)
	}
	events := strings.Join(admin.events(), "\n")
	if !strings.Contains(events, `"manager":"Name `+str(lead)+`"`) || !strings.Contains(events, `"manager":""`) {
		t.Errorf("events: %s", events)
	}
}

func TestImportManagers(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	a.addUser("known@example.com", auth.Learner)
	admin := a.signIn("admin@example.com")
	type result struct {
		New, Existing, Managers int
		Saved                   bool
		Problems                []importProblem
	}
	send := func(query, body string) result {
		t.Helper()
		return parse[result](t, admin.want(200, "", "POST", "/api/users/import"+query, "Name,Email,Quản lý\n"+body))
	}
	problems := func(r result) (out []string) {
		for _, p := range r.Problems {
			out = append(out, fmt.Sprintf("%d %s %s", p.Row, p.Error, p.Value))
		}
		return out
	}

	if got := problems(send("", "An,an@example.com,nobody@example.com\nBa,ba@example.com,?\n")); !slices.Equal(got, []string{
		"2 import_manager nobody@example.com", "3 import_manager ?"}) {
		t.Errorf("unknown managers: %v", got)
	}
	circle := "An,an@example.com,ba@example.com\nBa,ba@example.com,known@example.com\nKnown,known@example.com,an@example.com\nCy,cy@example.com,an@example.com\n"
	if got := problems(send("?preview=1", circle)); !slices.Equal(got, []string{
		"2 import_manager_loop ba@example.com", "3 import_manager_loop known@example.com", "4 import_manager_loop an@example.com"}) {
		t.Errorf("a circle: %v", got)
	}
	good := "An,an@example.com,KNOWN@example.com\nBa,ba@example.com,an@example.com\nKnown,known@example.com,admin@example.com\n"
	if r := send("?preview=1", good); r.New != 2 || r.Existing != 1 || r.Managers != 1 || r.Saved {
		t.Errorf("preview: %+v", r)
	}
	if r := send("", good); !r.Saved || r.Managers != 1 {
		t.Errorf("import: %+v", r)
	}
	if r := send("", good); r.New != 0 || r.Existing != 3 || r.Managers != 0 {
		t.Errorf("second import: %+v", r)
	}
	// Someone already above in the database closes a circle too.
	if got := problems(send("", "Admin,admin@example.com,ba@example.com\n")); !slices.Equal(got, []string{"2 import_manager_loop ba@example.com"}) {
		t.Errorf("a circle through the database: %v", got)
	}
	// The whole company is below the administrator now.
	if rows := parse[teamPage](t, admin.want(200, "", "GET", "/api/team", "")).Rows; len(rows) != 1 || rows[0].Reports != 1 {
		t.Errorf("team: %+v", rows)
	}
	exported := admin.want(200, "", "GET", "/api/users/export?format=csv", "").Body.String()
	if !strings.Contains(exported, "ba@example.com,learner,en,,an@example.com,Active") {
		t.Errorf("export: %s", exported)
	}
}
