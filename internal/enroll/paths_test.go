package enroll

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
)

func TestWaiting(t *testing.T) {
	path := int64(1)
	// course describes a course as "id<required ones", followed by d for direct, s for started
	// or c for completed.
	course := func(s string) store.MyCoursesRow {
		c := store.MyCoursesRow{PathID: &path}
		s, flags, _ := strings.Cut(s, " ")
		id, requires, _ := strings.Cut(s, "<")
		_, _ = fmt.Sscan(id, &c.ID)
		for _, r := range strings.Fields(strings.ReplaceAll(requires, ",", " ")) {
			var n int64
			_, _ = fmt.Sscan(r, &n)
			c.Requires = append(c.Requires, n)
		}
		switch flags {
		case "d":
			c.PathID = nil
		case "s":
			c.Started = true
		case "c":
			c.CompletedAt = &time.Time{}
		}
		return c
	}
	ordered := func(ids ...int64) store.MyPathsRow { return store.MyPathsRow{Ordered: true, CourseIds: ids} }
	free := func(ids ...int64) store.MyPathsRow { return store.MyPathsRow{CourseIds: ids} }
	done := ordered(1, 2)
	done.CompletedAt = &time.Time{}
	for _, c := range []struct {
		name    string
		courses []string
		paths   []store.MyPathsRow
		want    string
	}{
		{"nothing special", []string{"1 d", "2 d"}, nil, ""},
		{"a requirement", []string{"1 d", "2<1 d"}, nil, "2:1"},
		{"a completed requirement", []string{"1 c", "2<1 d"}, nil, ""},
		{"a requirement that was taken away", []string{"2<1 d"}, nil, ""},
		{"an ordered path", []string{"1", "2", "3"}, []store.MyPathsRow{ordered(1, 2, 3)}, "2:1 3:1,2"},
		{"the first course is completed", []string{"1 c", "2", "3"}, []store.MyPathsRow{ordered(1, 2, 3)}, "3:2"},
		{"started courses stay open", []string{"1", "2 s", "3"}, []store.MyPathsRow{ordered(1, 2, 3)}, "3:1,2"},
		{"a course that was assigned by itself stays open", []string{"1", "2 d", "3"}, []store.MyPathsRow{ordered(1, 2, 3)}, "3:1,2"},
		{"any order", []string{"1", "2"}, []store.MyPathsRow{free(1, 2)}, ""},
		{"any order with a requirement", []string{"1<2", "2"}, []store.MyPathsRow{free(1, 2)}, "1:2"},
		{"a completed path", []string{"1", "2"}, []store.MyPathsRow{done}, ""},
		{"a requirement from outside the path", []string{"1", "2<9", "9 d"}, []store.MyPathsRow{ordered(1, 2)}, "2:1,9"},
		// These would never open if the order were followed to the letter.
		{"a path against a requirement", []string{"1<2", "2"}, []store.MyPathsRow{ordered(1, 2)}, "1:2"},
		{"a path against a distant requirement", []string{"1<3", "2", "3"}, []store.MyPathsRow{ordered(1, 2, 3)}, "1:3 2:3,1"},
		{"two paths in opposite order", []string{"1", "2"}, []store.MyPathsRow{ordered(1, 2), ordered(2, 1)}, ""},
		{"a path where the course comes sooner", []string{"1", "2", "3"}, []store.MyPathsRow{ordered(1, 2, 3), ordered(2, 3)}, "3:2"},
		{"requirements in a circle", []string{"1<2", "2<1"}, []store.MyPathsRow{ordered(1, 2)}, "1:2 2:1"},
	} {
		var courses []store.MyCoursesRow
		for _, s := range c.courses {
			courses = append(courses, course(s))
		}
		waiting := Waiting(courses, c.paths)
		var got []string
		for id, first := range waiting {
			var ids []string
			for _, f := range first {
				ids = append(ids, fmt.Sprint(f.ID))
			}
			got = append(got, fmt.Sprintf("%d:%s", id, strings.Join(ids, ",")))
		}
		slices.Sort(got)
		if got := strings.Join(got, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
