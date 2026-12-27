package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
)

// published creates and publishes a course with one lesson.
func (c *client) published(title string) (id, lesson int64) {
	c.a.t.Helper()
	path, id, lessons := c.newCourse(1)
	c.setCourse(204, "", id, title, "")
	c.want(200, "", "POST", path+"/publish", "")
	return id, lessons[0]
}

// setCourse changes the title of a course and other fields, which are given as JSON.
func (c *client) setCourse(status int, code string, id int64, title, more string) {
	c.a.t.Helper()
	c.want(status, code, "PUT", "/api/courses/"+str(id), fmt.Sprintf(`{"title":%q,"description":"","category":"","ordered":false%s}`, title, more))
}

func (c *client) complete(status int, code string, course, lesson int64) {
	c.a.t.Helper()
	c.want(status, code, "POST", fmt.Sprintf("/api/my/courses/%d/lessons/%d/complete", course, lesson), "")
}

type myListView struct {
	Courses []struct {
		ID       int64
		Title    string
		DueAt    *time.Time  `json:"due_at"`
		WaitsFor []courseRef `json:"waits_for"`
	}
	Paths []myPath
}

// mine describes the courses that someone has: the title, the day it is due and what comes first.
func (c *client) mine() string {
	c.a.t.Helper()
	var out []string
	for _, k := range parse[myListView](c.a.t, c.want(200, "", "GET", "/api/my/courses", "")).Courses {
		s := k.Title
		if k.DueAt != nil {
			s += " " + k.DueAt.UTC().Format(time.DateOnly)
		}
		for _, w := range k.WaitsFor {
			s += " <" + w.Title
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (a *app) jobs(kind string) (n int) {
	a.t.Helper()
	if err := a.pool.QueryRow(a.t.Context(), "SELECT count(*) FROM river_job WHERE kind = $1", kind).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func TestPaths(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	a.addUser("admin@example.com", auth.Admin)
	an, binh, chi := a.addUser("an@example.com", auth.Learner).ID, a.addUser("binh@example.com", auth.Learner).ID, a.addUser("chi@example.com", auth.Learner).ID
	teacher, other, admin := a.signIn("teacher@example.com"), a.signIn("other@example.com"), a.signIn("admin@example.com")
	anClient, binhClient, chiClient := a.signIn("an@example.com"), a.signIn("binh@example.com"), a.signIn("chi@example.com")
	one, oneLesson := teacher.published("One")
	two, twoLesson := teacher.published("Two")
	three, _ := teacher.published("Three")
	_, draft, _ := teacher.newCourse(1)
	foreign, _ := other.published("Foreign")

	id := parse[created](t, teacher.want(201, "", "POST", "/api/paths", `{"name":"Kho mới"}`)).ID
	path := "/api/paths/" + str(id)
	save := func(c *client, status int, code string, more string, courses ...int64) {
		t.Helper()
		ids := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(courses)), ","), "[]")
		c.want(status, code, "PUT", path, `{"name":"Kho mới","description":"D","ordered":true,"course_ids":[`+ids+`]`+more+`}`)
	}
	teacher.want(409, "path_empty", "POST", path+"/learners", `{"user_ids":[`+str(an)+`],"group_ids":[]}`)
	save(teacher, 409, "course_not_published", "", one, draft)
	save(teacher, 404, "not_found", "", one, foreign)
	save(teacher, 404, "not_found", "", one, 9999)
	save(teacher, 400, "invalid_input", "", one, one)
	save(teacher, 400, "invalid_input", `,"due_days":0`, one)
	save(teacher, 204, "", "", one, two)
	other.want(404, "not_found", "GET", path, "")
	other.want(404, "not_found", "DELETE", path, "")
	if b := other.want(200, "", "GET", "/api/paths", "").Body.String(); strings.Contains(b, "Kho") {
		t.Errorf("the list shows someone else's path: %s", b)
	}
	if b := admin.want(200, "", "GET", "/api/paths", "").Body.String(); !strings.Contains(b, `"courses":2`) {
		t.Errorf("the administrator's list: %s", b)
	}

	// Two has been completed once, which counts again. Bình has One already, and keeps its date.
	teacher.assign("/api/courses/"+str(two), str(chi), "")
	chiClient.complete(200, "", two, twoLesson)
	teacher.want(204, "", "DELETE", fmt.Sprintf("/api/courses/%d/learners/%d", two, chi), "")
	teacher.want(204, "", "POST", fmt.Sprintf("/api/courses/%d/learners", one), `{"user_ids":[`+str(binh)+`],"group_ids":[],"due_at":"2098-01-01T00:00:00Z"}`)
	group := parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Kho"}`)).ID
	members := "/api/groups/" + str(group) + "/members"
	admin.want(204, "", "POST", members, `{"user_ids":[`+str(binh)+`]}`)
	before := a.jobs("assignment_email")
	teacher.want(204, "", "POST", path+"/learners", `{"user_ids":[`+str(an)+`],"group_ids":[`+str(group)+`],"due_at":"2099-01-01T00:00:00Z"}`)
	admin.want(204, "", "POST", members, `{"user_ids":[`+str(chi)+`]}`)
	if n, more := a.jobs("path_email"), a.jobs("assignment_email")-before; n != 3 || more != 0 {
		t.Errorf("%d emails about the path and %d about its courses", n, more)
	}
	if got, want := anClient.mine(), "One 2099-01-01, Two 2099-01-01 <One"; got != want {
		t.Errorf("An has %s, want %s", got, want)
	}
	if got, want := binhClient.mine(), "One 2098-01-01, Two 2099-01-01 <One"; got != want {
		t.Errorf("Bình has %s, want %s", got, want)
	}
	if got, want := chiClient.mine(), "One 2099-01-01, Two 2099-01-01"; got != want {
		t.Errorf("Chi has %s, want %s", got, want)
	}
	my := parse[struct {
		WaitsFor []courseRef `json:"waits_for"`
		Lessons  []myLesson
	}](t, anClient.want(200, "", "GET", "/api/my/courses/"+str(two), ""))
	if len(my.WaitsFor) != 1 || my.WaitsFor[0] != (courseRef{one, "One"}) || !my.Lessons[0].Locked {
		t.Errorf("a locked course: %+v", my)
	}
	anClient.complete(403, "course_locked", two, twoLesson)
	anClient.want(403, "course_locked", "GET", fmt.Sprintf("/api/my/courses/%d/lessons/%d", two, twoLesson), "")

	// progress lists the people who have the path.
	progress := func() string {
		t.Helper()
		var out []string
		for _, l := range parse[struct {
			Learners []struct {
				ID, Courses int64
				Done        int        `json:"courses_done"`
				CompletedAt *time.Time `json:"completed_at"`
			}
		}](t, teacher.want(200, "", "GET", path+"/learners", "")).Learners {
			out = append(out, fmt.Sprintf("%d:%d/%d %v", l.ID-an, l.Done, l.Courses, l.CompletedAt != nil))
		}
		return strings.Join(out, ", ")
	}
	if got, want := progress(), "0:0/2 false, 1:0/2 false, 2:1/2 false"; got != want {
		t.Errorf("progress %s, want %s", got, want)
	}
	anClient.complete(200, "", one, oneLesson)
	anClient.complete(200, "", two, twoLesson)
	chiClient.complete(200, "", one, oneLesson)
	if got, want := progress(), "0:2/2 true, 1:0/2 false, 2:2/2 true"; got != want {
		t.Errorf("progress %s, want %s", got, want)
	}
	if n := strings.Count(strings.Join(admin.events(), "\n"), "path.completed Kho mới"); n != 2 {
		t.Errorf("%d people are said to have completed the path", n)
	}

	// Changes reach only those who have not completed the path.
	save(teacher, 204, "", "", three, two)
	if got, want := binhClient.mine(), "One 2098-01-01, Three 2099-01-01, Two 2099-01-01 <Three"; got != want {
		t.Errorf("Bình has %s, want %s", got, want)
	}
	if got, want := progress(), "0:1/1 true, 1:0/2 false, 2:1/1 true"; got != want {
		t.Errorf("progress %s, want %s", got, want)
	}
	if more := a.jobs("assignment_email") - before; more != 1 {
		t.Errorf("%d emails about the added course", more)
	}
	teacher.want(204, "", "POST", path+"/learners", `{"user_ids":[`+str(binh)+`],"group_ids":[],"due_at":"2097-01-01T00:00:00Z"}`)
	if got, want := binhClient.mine(), "One 2098-01-01, Three 2097-01-01, Two 2097-01-01 <Three"; got != want {
		t.Errorf("Bình has %s, want %s", got, want)
	}
	if b := teacher.want(200, "", "GET", "/api/reports/paths", "").Body.String(); !strings.Contains(b, `"assigned":3,"completed":2,"overdue":0`) {
		t.Errorf("report: %s", b)
	}
	if b := teacher.want(200, "", "GET", "/api/reports/export?format=csv&path="+str(id), "").Body.String(); strings.Count(b, "\n") != 5 || strings.Contains(b, "One") {
		t.Errorf("export: %s", b)
	}
	if b := other.want(200, "", "GET", "/api/reports/paths", "").Body.String(); strings.Contains(b, "Kho") {
		t.Errorf("the report shows someone else's path: %s", b)
	}

	// What was assigned by itself stays.
	teacher.want(204, "", "DELETE", path+"/learners/"+str(binh), "")
	teacher.want(404, "not_found", "DELETE", path+"/learners/"+str(binh), "")
	if got, want := binhClient.mine(), "One 2098-01-01"; got != want {
		t.Errorf("Bình has %s, want %s", got, want)
	}
	admin.want(204, "", "DELETE", fmt.Sprintf("/api/groups/%d/paths/%d", group, id), "")
	admin.want(404, "not_found", "DELETE", fmt.Sprintf("/api/groups/%d/paths/%d", group, id), "")
	teacher.want(204, "", "DELETE", path, "")
	if got, want := anClient.mine(), "One 2099-01-01, Two 2099-01-01"; got != want {
		t.Errorf("An has %s after the path was deleted, want %s", got, want)
	}
}

func TestSharedPathCourses(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	an := a.addUser("an@example.com", auth.Learner).ID
	admin, learner := a.signIn("admin@example.com"), a.signIn("an@example.com")
	one, _ := admin.published("One")
	two, twoLesson := admin.published("Two")
	three, _ := admin.published("Three")
	needed, _ := admin.published("Needed")
	admin.setCourse(204, "", three, "Three", `,"require_ids":[`+str(needed)+`]`)
	admin.want(200, "", "POST", fmt.Sprintf("/api/courses/%d/publish", three), "")
	newPath := func(courses string) string {
		t.Helper()
		path := "/api/paths/" + str(parse[created](t, admin.want(201, "", "POST", "/api/paths", `{"name":"P"}`)).ID)
		admin.want(204, "", "PUT", path, `{"name":"P","description":"","ordered":false,"due_days":null,"course_ids":[`+courses+`]}`)
		admin.want(204, "", "POST", path+"/learners", `{"user_ids":[`+str(an)+`],"group_ids":[],"due_at":null}`)
		return path
	}
	first, second := newPath(str(one)+","+str(two)), newPath(str(one)+","+str(three))
	if got, want := learner.mine(), "Needed, One, Three <Needed, Two"; got != want {
		t.Errorf("An has %s, want %s", got, want)
	}
	learner.want(200, "", "GET", fmt.Sprintf("/api/my/courses/%d/lessons/%d", two, twoLesson), "")
	admin.want(204, "", "DELETE", first+"/learners/"+str(an), "")
	if got, want := learner.mine(), "Needed, One, Three <Needed, Two"; got != want {
		t.Errorf("An has %s without the first path, want %s", got, want)
	}
	admin.want(204, "", "DELETE", second+"/learners/"+str(an), "")
	if got, want := learner.mine(), "Two"; got != want {
		t.Errorf("An has %s without both paths, want %s", got, want)
	}
}

func TestLastCoursesCompletedAtOnce(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	an := a.addUser("an@example.com", auth.Learner).ID
	admin, learner := a.signIn("admin@example.com"), a.signIn("an@example.com")
	path := "/api/paths/" + str(parse[created](t, admin.want(201, "", "POST", "/api/paths", `{"name":"P"}`)).ID)
	var courses, lessons []int64
	for range 6 {
		course, lesson := admin.published("C")
		courses, lessons = append(courses, course), append(lessons, lesson)
	}
	ids := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(courses)), ","), "[]")
	admin.want(204, "", "PUT", path, `{"name":"P","description":"","ordered":false,"course_ids":[`+ids+`]}`)
	admin.assign(path, str(an), "")
	var wg sync.WaitGroup
	for i := range courses {
		wg.Go(func() {
			c := &client{a, learner.cookie}
			if w := c.do("POST", fmt.Sprintf("/api/my/courses/%d/lessons/%d/complete", courses[i], lessons[i]), ""); w.Code != 200 {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	if p := parse[myListView](t, learner.want(200, "", "GET", "/api/my/courses", "")).Paths; len(p) != 1 || p[0].CompletedAt == nil || len(p[0].CourseIDs) != 6 {
		t.Errorf("the path is not completed: %+v", p)
	}
}

func TestRequirementsAndTimeLimits(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	an, binh := a.addUser("an@example.com", auth.Learner).ID, a.addUser("binh@example.com", auth.Learner).ID
	a.addUser("admin@example.com", auth.Admin)
	teacher, other, admin := a.signIn("teacher@example.com"), a.signIn("other@example.com"), a.signIn("admin@example.com")
	anClient, binhClient := a.signIn("an@example.com"), a.signIn("binh@example.com")
	basic, basicLesson := teacher.published("Basic")
	middle, _ := teacher.published("Middle")
	expert, expertLesson := teacher.published("Expert")
	foreign, _ := other.published("Foreign")
	_, draft, _ := teacher.newCourse(1)
	require := func(status int, code string, course int64, title string, ids string) {
		t.Helper()
		teacher.setCourse(status, code, course, title, `,"require_ids":[`+ids+`]`)
	}
	publish := func(course int64) {
		t.Helper()
		teacher.want(200, "", "POST", fmt.Sprintf("/api/courses/%d/publish", course), "")
	}
	day := func(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }

	require(409, "requires_loop", basic, "Basic", str(basic))
	require(404, "not_found", basic, "Basic", str(foreign))
	require(409, "course_not_published", basic, "Basic", str(draft))
	require(204, "", middle, "Middle", str(basic))
	require(204, "", expert, "Expert", str(middle))
	// The drafts already count, even though they are not published yet.
	require(409, "requires_loop", basic, "Basic", str(expert))
	teacher.setCourse(400, "invalid_input", expert, "Expert", `,"due_days":0`)
	teacher.setCourse(204, "", expert, "Expert", `,"due_days":14`)
	if b := teacher.want(200, "", "GET", "/api/courses/"+str(expert), "").Body.String(); !strings.Contains(b, `"requires":[{"id":`+str(middle)+`,"title":"Middle"}],"due_days":14`) {
		t.Errorf("the course: %s", b)
	}

	// Until they are published, nothing changes for learners.
	teacher.assign("/api/courses/"+str(expert), str(an), "")
	if got, want := anClient.mine(), "Expert"; got != want {
		t.Errorf("An has %s, want %s", got, want)
	}
	publish(middle)
	emails := a.jobs("assignment_email")
	publish(expert)
	if got, want := anClient.mine(), "Basic, Expert <Middle, Middle <Basic"; got != want {
		t.Errorf("An has %s, want %s", got, want)
	}
	if more := a.jobs("assignment_email") - emails; more != 2 {
		t.Errorf("%d emails about the two courses that came with it", more)
	}

	// With the course, its requirements are assigned for the same day.
	emails = a.jobs("assignment_email")
	teacher.assign("/api/courses/"+str(expert), str(binh), "")
	if got, want := binhClient.mine(), fmt.Sprintf("Basic %[1]s, Expert %[1]s <Middle, Middle %[1]s <Basic", day(14)); got != want {
		t.Errorf("Bình has %s, want %s", got, want)
	}
	if more := a.jobs("assignment_email") - emails; more != 1 {
		t.Errorf("%d emails about one course", more)
	}
	events := strings.Join(admin.events(), "\n")
	if !strings.Contains(events, `course.required Basic {"count":1,"names":["Test"],"course":"Expert"}`) {
		t.Errorf("events: %s", events)
	}

	// Someone who does not need a course can be let off.
	binhClient.complete(200, "", basic, basicLesson)
	teacher.want(204, "", "DELETE", fmt.Sprintf("/api/courses/%d/learners/%d", middle, binh), "")
	binhClient.complete(200, "", expert, expertLesson)
	publish(expert)
	if got := binhClient.mine(); strings.Contains(got, "Middle") {
		t.Errorf("publishing without a new requirement gave Bình %s", got)
	}
	// Assigning again without a date starts the time limit again.
	teacher.want(204, "", "POST", fmt.Sprintf("/api/courses/%d/learners", expert), `{"user_ids":[`+str(an)+`],"group_ids":[],"due_at":null}`)
	if got, want := anClient.mine(), fmt.Sprintf("Basic, Expert %s <Middle, Middle <Basic", day(14)); got != want {
		t.Errorf("An has %s, want %s", got, want)
	}
}
