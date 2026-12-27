package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
)

func (c *client) announce(title, more string) int64 {
	c.a.t.Helper()
	return parse[created](c.a.t, c.want(201, "", "POST", "/api/announcements", `{"title":"`+title+`","body":"See https://example.com",`+more+`}`)).ID
}

// titles lists the announcements that a request returns.
func (c *client) titles(path string) string {
	c.a.t.Helper()
	var out []string
	for _, a := range parse[struct{ Announcements []struct{ Title string } }](c.a.t, c.want(200, "", "GET", path, "")).Announcements {
		out = append(out, a.Title)
	}
	return strings.Join(out, ", ")
}

func TestAnnouncements(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	an := a.addUser("an@example.com", auth.Learner).ID
	a.addUser("binh@example.com", auth.Learner)
	gone := a.addUser("gone@example.com", auth.Learner).ID
	admin, anClient, binhClient := a.signIn("admin@example.com"), a.signIn("an@example.com"), a.signIn("binh@example.com")
	admin.want(200, "", "PUT", "/api/users/"+str(gone), `{"name":"Gone","role":"learner","disabled":true}`)
	staff := parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Staff"}`)).ID
	admin.want(204, "", "POST", "/api/groups/"+str(staff)+"/members", `{"user_ids":[`+str(an)+`]}`)
	future, past := time.Now().Add(time.Hour).Format(time.RFC3339), time.Now().Add(-time.Hour).Format(time.RFC3339)
	everybody := `"group_ids":[],"ends_at":"` + future + `"`

	admin.announce("Over", `"group_ids":[],"ends_at":"`+past+`"`)
	all := admin.announce("For all", everybody+`,"email":true`)
	some := admin.announce("For staff", fmt.Sprintf(`"group_ids":[%d,%d],"ends_at":"%s","email":true`, staff, staff, future))
	if got := a.jobs("announcement_email"); got != 4 {
		t.Errorf("%d emails, want one for each of 3 people and one for the group", got)
	}

	// The first page has what is current, and the list has everything.
	if got := anClient.titles("/api/my/announcements"); got != "For staff, For all" {
		t.Errorf("the first page of a member shows %q", got)
	}
	if got := binhClient.titles("/api/my/announcements"); got != "For all" {
		t.Errorf("the first page of somebody else shows %q", got)
	}
	if got := binhClient.titles("/api/announcements"); got != "For all, Over" {
		t.Errorf("somebody else finds %q", got)
	}
	if got := anClient.want(200, "", "GET", "/api/announcements", "").Body.String(); strings.Contains(got, "Staff") || strings.Contains(got, "everybody") || !strings.Contains(got, "For staff") {
		t.Errorf("a learner should see the announcement but not whom it is for: %s", got)
	}
	if got := admin.want(200, "", "GET", "/api/announcements", "").Body.String(); !strings.Contains(got, `"groups":[{"id":`+str(staff)+`,"name":"Staff"}]`) || strings.Count(got, `"everybody":true`) != 2 {
		t.Errorf("an administrator should see whom it is for: %s", got)
	}

	// Closing one only concerns the person who closes it.
	for range 2 {
		anClient.want(204, "", "POST", "/api/my/announcements/"+str(all)+"/close", "")
	}
	if got := anClient.titles("/api/my/announcements"); got != "For staff" {
		t.Errorf("after closing one, the first page shows %q", got)
	}
	if got := binhClient.titles("/api/my/announcements"); got != "For all" {
		t.Errorf("somebody else lost an announcement: %q", got)
	}

	path := "/api/announcements/" + str(some)
	admin.want(200, "", "PUT", path, `{"title":"Changed","body":"","group_ids":[`+str(staff)+`],"ends_at":"`+future+`"}`)
	if got := admin.want(200, "", "GET", path, "").Body.String(); !strings.Contains(got, `"title":"Changed","body":""`) {
		t.Errorf("unexpected announcement: %s", got)
	}
	// Without its group, an announcement must not reach everybody, or look as if it did.
	admin.want(204, "", "DELETE", "/api/groups/"+str(staff), "")
	if got := admin.want(200, "", "GET", path, "").Body.String(); strings.Contains(got, "everybody") {
		t.Errorf("after deleting the group: %s", got)
	}
	for _, c := range []*client{anClient, binhClient} {
		if got := c.titles("/api/announcements"); got != "For all, Over" {
			t.Errorf("after deleting the group: %q", got)
		}
	}
	admin.want(204, "", "DELETE", path, "")
	admin.want(404, "not_found", "DELETE", path, "")
	admin.want(404, "not_found", "GET", path, "")
	admin.want(404, "not_found", "PUT", path, `{"title":"x","body":"",`+everybody+`}`)
	if got := strings.Join(admin.events(), "\n"); !strings.Contains(got, "announcement.created") || !strings.Contains(got, "announcement.changed") || !strings.Contains(got, "announcement.deleted") {
		t.Errorf("unexpected log:\n%s", got)
	}

	for _, wrong := range []string{
		`{"title":" ","body":"",` + everybody + `}`,
		`{"title":"x","body":"","ends_at":"` + future + `"}`,
		`{"title":"x","body":"","group_ids":[]}`,
		`{"title":"x","body":"","group_ids":[999],"ends_at":"` + future + `"}`,
		`{"title":"x","body":"` + strings.Repeat("x", 10_001) + `",` + everybody + `}`,
	} {
		admin.want(400, "invalid_input", "POST", "/api/announcements", wrong)
	}
}

func TestAnnouncementPages(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("an@example.com", auth.Learner)
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO announcements (branch_id, title, body, ends_at) SELECT $1, i, '', now() FROM generate_series(1, 45) i`, a.branch); err != nil {
		t.Fatal(err)
	}
	c := a.signIn("an@example.com")
	var sizes []int
	for next := ""; ; {
		page := parse[struct {
			Announcements []announcement
			Next          *int64
		}](t, c.want(200, "", "GET", "/api/announcements"+next, ""))
		sizes = append(sizes, len(page.Announcements))
		if page.Next == nil {
			break
		}
		next = "?before=" + str(*page.Next)
	}
	if fmt.Sprint(sizes) != "[20 20 5]" {
		t.Errorf("pages of %v", sizes)
	}
}
