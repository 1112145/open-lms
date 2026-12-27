package httpapi

import (
	"fmt"
	"mime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/report"
	"github.com/1112145/open-lms/internal/sheet"
)

// reportOf is the input for a report. The rest replaces or adds fields.
func reportOf(name string, rest string) string {
	return fmt.Sprintf(`{"name":%q,"content":"progress","courses":{"type":"all"},"people":{"type":"all"},"status":"","format":"csv","every":"never","recipient_ids":[]%s}`, name, rest)
}

func (c *client) saveReport(name, rest string) savedReport {
	c.a.t.Helper()
	return parse[savedReport](c.a.t, c.want(201, "", "POST", "/api/reports/saved", reportOf(name, rest)))
}

// reportRows downloads a report and returns the name, the course and the status of each row.
func (c *client) reportRows(id int64) string {
	c.a.t.Helper()
	w := c.want(200, "", "GET", "/api/reports/saved/"+str(id)+"/file", "")
	rows, err := sheet.Read(w.Body.Bytes(), 100)
	if err != nil {
		c.a.t.Fatal(err)
	}
	status := slices.Index(rows[0], "Status")
	var out []string
	for _, r := range rows[1:] {
		out = append(out, strings.TrimSuffix(r[1], "@example.com")+" "+r[2]+" "+r[status])
	}
	return strings.Join(out, ", ")
}

func (c *client) reportNames() string {
	c.a.t.Helper()
	var out []string
	for _, r := range parse[struct{ Reports []savedReport }](c.a.t, c.want(200, "", "GET", "/api/reports/saved", "")).Reports {
		out = append(out, r.Name)
	}
	return strings.Join(out, ", ")
}

func TestSavedReports(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	teacher1 := a.addUser("teacher@example.com", auth.Instructor).ID
	a.addUser("other@example.com", auth.Instructor)
	an, binh, chi := a.addUser("an@example.com", auth.Learner).ID, a.addUser("binh@example.com", auth.Learner).ID, a.addUser("chi@example.com", auth.Learner).ID
	left := a.addUser("left@example.com", auth.Learner).ID
	admin, teacher, other := a.signIn("admin@example.com"), a.signIn("teacher@example.com"), a.signIn("other@example.com")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	safety, _ := admin.published("Safety")
	fire, _ := teacher.published("Fire")
	group := parse[struct{ ID int64 }](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Warehouse"}`)).ID
	exec("INSERT INTO group_members (group_id, user_id) VALUES ($1, $2)", group, binh)
	path := parse[struct{ ID int64 }](t, admin.want(201, "", "POST", "/api/paths", `{"name":"Start"}`)).ID
	exec("INSERT INTO path_courses (path_id, course_id, position) VALUES ($1, $2, 1)", path, safety)
	exec("INSERT INTO path_enrollments (path_id, user_id) VALUES ($1, $2)", path, an)
	exec("UPDATE users SET manager_id = $1 WHERE id = $2", an, binh)
	exec("UPDATE users SET manager_id = $1 WHERE id = $2", binh, chi)
	// An has completed both courses, Binh is late with Safety and Chi has handed in Fire.
	exec(`INSERT INTO enrollments (user_id, course_id, completed_at, due_at, handed_in) VALUES
		($1, $4, now() - interval '40 days', NULL, false), ($1, $5, now(), NULL, false), ($2, $4, NULL, now() - interval '1 day', false),
		($3, $4, NULL, NULL, false), ($3, $5, NULL, now() - interval '1 day', true), ($6, $4, now(), NULL, false)`, an, binh, chi, safety, fire, left)
	exec("INSERT INTO certificate_designs (content) VALUES ('{}')")
	exec(`INSERT INTO certificates (code, user_id, course_id, design_id, name, title, issued_at, expires_at)
		SELECT v.code, v.user_id, v.course_id, 1, 'X', v.title, now() - v.age::interval, now() + v.life::interval FROM (VALUES
			('A1', $1::bigint, $4::bigint, 'Safety', '400 days', '-35 days'), ('A2', $1, $4, 'Safety', '40 days', '325 days'), ('A3', $1, $5, 'Fire', '1 day', NULL),
			('B1', $2, $4, 'Safety', '360 days', '5 days 1 hour'), ('C1', $3, $4, 'Safety', '366 days', '-1 day'), ('L1', $6, $4, 'Safety', '366 days', '-1 day')
		) v(code, user_id, course_id, title, age, life)`, an, binh, chi, safety, fire, left)
	exec("UPDATE users SET disabled_at = now() WHERE id = $1", left)

	about := func(what, kind string, id int64) string {
		return fmt.Sprintf(`,%q:{"type":%q,"id":%d}`, what, kind, id)
	}
	all := "an Safety Completed, an Fire Completed, binh Safety Overdue, chi Safety Not started, chi Fire Waiting for a grade"
	for _, c := range []struct{ rest, want string }{
		{"", all},
		{about("courses", "course", fire), "an Fire Completed, chi Fire Waiting for a grade"},
		// Only the people who have the path, and only its courses.
		{about("courses", "path", path), "an Safety Completed"},
		{about("people", "group", group), "binh Safety Overdue"},
		{about("people", "team", an), "binh Safety Overdue, chi Safety Not started, chi Fire Waiting for a grade"},
		{about("people", "team", chi), ""},
		{`,"status":"completed"`, "an Safety Completed, an Fire Completed"},
		{`,"status":"completed","days":7`, "an Fire Completed"},
		{`,"status":"open"`, "binh Safety Overdue, chi Safety Not started, chi Fire Waiting for a grade"},
		{`,"status":"overdue"`, "binh Safety Overdue"},
		{`,"content":"certificates"`, "an Safety Valid, an Fire Valid, binh Safety Valid, chi Safety Expired"},
		{`,"content":"certificates"` + about("courses", "course", fire), "an Fire Valid"},
		{`,"content":"certificates"` + about("courses", "path", path), "an Safety Valid"},
		{`,"content":"certificates"` + about("people", "group", group), "binh Safety Valid"},
		{`,"content":"certificates"` + about("people", "team", binh), "chi Safety Expired"},
		{`,"content":"certificates","status":"valid"`, "an Safety Valid, an Fire Valid, binh Safety Valid"},
		{`,"content":"certificates","status":"expired"`, "chi Safety Expired"},
		{`,"content":"certificates","status":"expiring","days":4`, "chi Safety Expired"},
		{`,"content":"certificates","status":"expiring","days":6`, "binh Safety Valid, chi Safety Expired"},
	} {
		if got := admin.reportRows(admin.saveReport("Test", c.rest).ID); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.rest, got, c.want)
		}
	}
	exec("DELETE FROM reports")

	// Instructors have reports about their own courses, which nobody else sees but administrators.
	mine := teacher.saveReport("My courses", "")
	if got, want := teacher.reportRows(mine.ID), "an Fire Completed, chi Fire Waiting for a grade"; got != want || admin.reportRows(mine.ID) != want {
		t.Errorf("of an instructor: %q", got)
	}
	teacher.want(404, "not_found", "POST", "/api/reports/saved", reportOf("Not mine", about("courses", "course", safety)))
	everything := admin.saveReport("Everything", "")
	file := "/api/reports/saved/" + str(mine.ID)
	for _, c := range []*client{other, a.signIn("binh@example.com")} {
		status, code := 404, "not_found"
		if c != other {
			status, code = 403, "forbidden"
		}
		c.want(status, code, "GET", file+"/file", "")
		c.want(status, code, "PUT", file, reportOf("Mine now", ""))
		c.want(status, code, "POST", file+"/send", "")
		c.want(status, code, "DELETE", file, "")
	}
	teacher.want(404, "not_found", "GET", "/api/reports/saved/"+str(everything.ID)+"/file", "")
	if got := []string{admin.reportNames(), teacher.reportNames(), other.reportNames()}; !slices.Equal(got, []string{"Everything, My courses", "My courses", ""}) {
		t.Errorf("lists: %q", got)
	}
	// An administrator can change the report of an instructor, but it does not show more then.
	admin.want(404, "not_found", "PUT", file, reportOf("My courses", about("courses", "course", safety)))
	changed := parse[savedReport](t, admin.want(200, "", "PUT", file, reportOf("Fire", "")))
	if changed.Owner.ID != teacher1 || teacher.reportRows(mine.ID) != "an Fire Completed, chi Fire Waiting for a grade" {
		t.Errorf("changed by an administrator: %+v", changed)
	}

	exec("UPDATE users SET role = 'learner' WHERE id = $1", teacher1)
	admin.want(409, "report_stopped", "GET", file+"/file", "")
	admin.want(409, "report_stopped", "POST", file+"/send", "")
	if list := parse[struct{ Reports []savedReport }](t, admin.want(200, "", "GET", "/api/reports/saved", "")).Reports; list[0].Stopped || !list[1].Stopped {
		t.Errorf("stopped: %+v", list)
	}
	admin.want(204, "", "DELETE", file, "")
	admin.want(404, "not_found", "DELETE", file, "")
	// The reports about a group go together with it, instead of showing everyone.
	admin.saveReport("Warehouse", about("people", "group", group))
	admin.want(204, "", "DELETE", "/api/groups/"+str(group), "")
	if got := admin.reportNames(); got != "Everything" {
		t.Errorf("without the group: %q", got)
	}
}

func TestReportSchedule(t *testing.T) {
	a := newApp(t, nil)
	admin1 := a.addUser("admin@example.com", auth.Admin).ID
	an, left := a.addUser("an@example.com", auth.Learner).ID, a.addUser("left@example.com", auth.Learner).ID
	admin := a.signIn("admin@example.com")
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET disabled_at = now() WHERE id = $1", left); err != nil {
		t.Fatal(err)
	}

	for _, rest := range []string{`,"name":" "`, `,"name":"a\nb"`, `,"content":"people"`, `,"status":"late"`, `,"status":"valid"`, `,"content":"certificates","status":"overdue"`,
		`,"days":5`, `,"status":"open","days":5`, `,"status":"completed","days":0`, `,"content":"certificates","status":"expiring"`, `,"format":"pdf"`, `,"every":"hour"`,
		`,"courses":{"type":"group","id":1}`, `,"courses":{"type":""}`, `,"people":{"type":"path","id":1}`, `,"on_day":1`, `,"every":"day"`,
		`,"every":"day","on_day":1,"recipient_ids":[1]`, `,"every":"week","recipient_ids":[1]`, `,"every":"week","on_day":8,"recipient_ids":[1]`,
		`,"every":"month","on_day":32,"recipient_ids":[1]`, `,"every":"month","on_day":-1,"recipient_ids":[1]`, `,"recipient_ids":[` + strings.Repeat("1,", 50) + `1]`} {
		admin.want(400, "invalid_input", "POST", "/api/reports/saved", reportOf("Test", rest))
	}
	for _, rest := range []string{`,"courses":{"type":"course","id":99}`, `,"courses":{"type":"path","id":99}`, `,"people":{"type":"group","id":99}`, `,"people":{"type":"team","id":99}`,
		`,"recipient_ids":[99]`, `,"recipient_ids":[` + str(left) + `]`, fmt.Sprintf(`,"recipient_ids":[%d,%d]`, an, an)} {
		admin.want(404, "not_found", "POST", "/api/reports/saved", reportOf("Test", rest))
	}

	to := fmt.Sprintf(`,"recipient_ids":[%d,%d]`, admin1, an)
	r := admin.saveReport("Tiến độ kho/xưởng", `,"every":"month","on_day":15`+to)
	first := time.Now().UTC()
	if first.Hour() >= 8 {
		first = first.AddDate(0, 0, 1)
	}
	if want := report.Next("month", 15, first).Format(time.DateOnly); r.NextOn == nil || *r.NextOn != want {
		t.Errorf("first email on %v, want %s", r.NextOn, want)
	}
	if len(r.Recipients) != 2 || r.Recipients[0].Email != "admin@example.com" || r.Owner.ID != admin1 || r.Stopped {
		t.Errorf("got %+v", r)
	}
	url := "/api/reports/saved/" + str(r.ID)
	disposition := admin.want(200, "", "GET", url+"/file", "").Header().Get("Content-Disposition")
	if _, params, err := mime.ParseMediaType(disposition); err != nil || params["filename"] != "Tiến độ kho-xưởng "+time.Now().UTC().Format(time.DateOnly)+".csv" {
		t.Errorf("file name: %q", disposition)
	}

	// The day stays the same as long as the schedule does.
	if _, err := a.pool.Exec(t.Context(), "UPDATE reports SET next_on = '2020-01-01'"); err != nil {
		t.Fatal(err)
	}
	put := func(rest string) string {
		t.Helper()
		if day := parse[savedReport](t, admin.want(200, "", "PUT", url, reportOf("Monthly", rest))).NextOn; day != nil {
			return *day
		}
		return ""
	}
	if got := put(`,"every":"month","on_day":15,"status":"open"` + to); got != "2020-01-01" {
		t.Errorf("another status moved the day to %s", got)
	}
	if got, want := put(`,"every":"month","on_day":16`+to), report.Next("month", 16, first).Format(time.DateOnly); got != want {
		t.Errorf("another day: %s, want %s", got, want)
	}
	if got := put(to); got != "" {
		t.Errorf("without a schedule: %s", got)
	}

	// Sending it now, as long as the last email is waiting only once.
	admin.want(204, "", "POST", url+"/send", "")
	admin.want(204, "", "POST", url+"/send", "")
	if n := a.jobs("report_email"); n != 2 {
		t.Errorf("%d emails", n)
	}
	put("")
	admin.want(400, "invalid_input", "POST", url+"/send", "")
	admin.want(204, "", "DELETE", url, "")
	want := []string{`report.deleted Monthly {}`, `report.changed Monthly {"recipients":[]}`, `report.sent Monthly {"recipients":["Test","Test"]}`}
	if got := admin.events(); !slices.Equal(got[:3], want) {
		t.Errorf("log: %q", got[:4])
	}

	if _, err := a.pool.Exec(t.Context(), `INSERT INTO reports (branch_id, owner_id, name, content, status, format, every, on_day, recipient_ids)
		SELECT 1, $1, 'Report ' || i, 'progress', '', 'csv', 'never', 0, '{}' FROM generate_series(1, 199) i`, admin1); err != nil {
		t.Fatal(err)
	}
	admin.saveReport("The last one", "")
	admin.want(409, "too_many_reports", "POST", "/api/reports/saved", reportOf("One more", ""))
}
