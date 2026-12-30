package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/content"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/subtitle"
)

const (
	// ChatGPT shows with this tool which account is connected.
	profileTool = "get_my_profile"
	// lessonPart is how many characters of a lesson fit into one answer. Assistants cut off or
	// refuse answers that are much longer.
	lessonPart = 50_000
)

type nothing struct{}

type paging struct {
	Next int64 `json:"next,omitempty" jsonschema:"The next value of the previous answer, to get the rows after it. Leave it out at first."`
}

// lessonID is what assistants use for a lesson. It says which course the lesson is in, and which
// part of a long text is meant.
type lessonID struct{ course, lesson, part int64 }

func (id lessonID) String() string {
	s := fmt.Sprintf("%d-%d", id.course, id.lesson)
	if id.part > 1 {
		s += fmt.Sprintf("-%d", id.part)
	}
	return s
}

func parseLessonID(s string) (lessonID, error) {
	numbers := []int64{0, 0, 1}
	parts := strings.Split(strings.TrimSpace(s), "-")
	if len(parts) < 2 || len(parts) > 3 {
		return lessonID{}, errNotFound
	}
	for i, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 1 {
			return lessonID{}, errNotFound
		}
		numbers[i] = n
	}
	return lessonID{numbers[0], numbers[1], numbers[2]}, nil
}

// from adds the place in a long list to a path of the API.
func from(path, name string, next int64) string {
	if next == 0 {
		return path
	}
	return path + "?" + name + "=" + strconv.FormatInt(next, 10)
}

// tools are everything that assistants can do. None of them completes a lesson, answers a quiz,
// hands in work, grades or publishes, because those have to be the work of a person. The
// questions of a quiz never leave the server this way either.
func (s *server) tools() *mcp.Server {
	b := newToolbox(s.toolCalls, s.cfg.Location)
	s.learnerTools(b)
	s.readingTools(b)
	s.reportTools(b)
	s.courseTools(b)
	s.authorTools(b)
	return b.mcp
}

func (s *server) learnerTools(b *toolbox) {
	add(b, tool{name: profileTool, title: "Get my profile", who: everyone,
		about: "Returns the name and email address of the person whose Open LMS account is connected."},
		func(_ context.Context, v visitor, _ nothing) (any, error) {
			return map[string]string{"id": strconv.FormatInt(v.User.ID, 10), "name": v.User.Name, "email": v.User.Email}, nil
		})

	type course struct {
		ID          int64       `json:"id"`
		Title       string      `json:"title"`
		Description string      `json:"description,omitempty"`
		Status      string      `json:"status"`
		Overdue     bool        `json:"overdue"`
		DueAt       *time.Time  `json:"due_at,omitempty"`
		CompletedAt *time.Time  `json:"completed_at,omitempty"`
		LessonsDone int32       `json:"lessons_done"`
		LessonCount int32       `json:"lesson_count"`
		Category    string      `json:"category,omitempty"`
		RenewBefore *time.Time  `json:"renew_before,omitempty"`
		HandedIn    bool        `json:"handed_in,omitempty"`
		WaitsFor    []courseRef `json:"waits_for,omitempty"`
		URL         string      `json:"url"`
	}
	add(b, tool{name: "list_my_courses", title: "List my courses", who: everyone,
		about:   "Lists the courses and learning paths that are assigned to the person, with progress and due dates. A course with waits_for opens after those courses. handed_in means that work waits for a grade, and renew_before is when an earlier certificate expires.",
		choices: map[string][]any{"status": {"open", "overdue", "completed"}}},
		func(ctx context.Context, v visitor, in struct {
			Status string `json:"status,omitempty" jsonschema:"Only courses with this status. open means not completed, and includes the overdue ones. Without it, every course is listed."`
		}) (any, error) {
			var out struct {
				Courses []course `json:"courses"`
				Paths   []myPath `json:"paths"`
			}
			if err := s.call(ctx, "GET", "/api/my/courses", nil, &out); err != nil {
				return nil, err
			}
			courses := []course{}
			for _, c := range out.Courses {
				switch {
				case c.CompletedAt != nil:
					c.Status = "completed"
				case len(c.WaitsFor) > 0:
					c.Status = "locked"
				case c.LessonsDone > 0:
					c.Status = "in_progress"
				default:
					c.Status = "not_started"
				}
				// Nobody is overdue while their work waits for a grade.
				c.Overdue = c.CompletedAt == nil && !c.HandedIn && c.DueAt != nil && c.DueAt.Before(time.Now())
				c.URL = v.address + fmt.Sprintf("/learn/%d", c.ID)
				if in.Status == "" || in.Status == "open" && c.CompletedAt == nil || in.Status == "overdue" && c.Overdue || in.Status == c.Status {
					courses = append(courses, c)
				}
			}
			out.Courses = courses
			return out, nil
		})

	type lesson struct {
		ID      string `json:"id"`
		Chapter string `json:"chapter"`
		Title   string `json:"title"`
		Kind    string `json:"kind"`
		Done    bool   `json:"done"`
		Locked  bool   `json:"locked"`
		URL     string `json:"url"`
	}
	add(b, tool{name: "get_my_course", title: "Get one of my courses", who: everyone,
		about: "Returns the lessons of one assigned course and which of them the person has done. Pass the id of a lesson to fetch to read it. A locked lesson opens after the ones before it."},
		func(ctx context.Context, v visitor, in struct {
			CourseID int64 `json:"course_id" jsonschema:"The id of a course from list_my_courses."`
		}) (any, error) {
			var c struct {
				Title       string
				Description string
				DueAt       *time.Time  `json:"due_at"`
				CompletedAt *time.Time  `json:"completed_at"`
				HandedIn    bool        `json:"handed_in"`
				WaitsFor    []courseRef `json:"waits_for"`
				Lessons     []myLesson
			}
			if err := s.call(ctx, "GET", fmt.Sprintf("/api/my/courses/%d", in.CourseID), nil, &c); err != nil {
				return nil, err
			}
			lessons := []lesson{}
			for _, l := range c.Lessons {
				lessons = append(lessons, lesson{lessonID{in.CourseID, l.ID, 1}.String(), l.ChapterTitle, l.Title, l.Kind, l.Done, l.Locked,
					v.address + fmt.Sprintf("/learn/%d/%d", in.CourseID, l.ID)})
			}
			return struct {
				ID          int64       `json:"id"`
				Title       string      `json:"title"`
				Description string      `json:"description,omitempty"`
				DueAt       *time.Time  `json:"due_at,omitempty"`
				CompletedAt *time.Time  `json:"completed_at,omitempty"`
				HandedIn    bool        `json:"handed_in,omitempty"`
				WaitsFor    []courseRef `json:"waits_for,omitempty"`
				URL         string      `json:"url"`
				Lessons     []lesson    `json:"lessons"`
			}{in.CourseID, c.Title, c.Description, c.DueAt, c.CompletedAt, c.HandedIn, c.WaitsFor, v.address + fmt.Sprintf("/learn/%d", in.CourseID), lessons}, nil
		})

	type certificate struct {
		Title     string     `json:"title"`
		CourseID  int64      `json:"course_id"`
		IssuedAt  time.Time  `json:"issued_at"`
		ExpiresAt *time.Time `json:"expires_at,omitempty"`
		Code      string     `json:"code"`
		URL       string     `json:"url"`
	}
	add(b, tool{name: "list_my_certificates", title: "List my certificates", who: everyone,
		about: "Lists the certificates that the person has earned and when they expire. Anyone can check at the url whether a certificate is genuine."},
		func(ctx context.Context, v visitor, _ nothing) (any, error) {
			var out struct {
				Certificates []certificate `json:"certificates"`
			}
			err := s.call(ctx, "GET", "/api/my/certificates", nil, &out)
			for i := range out.Certificates {
				c := &out.Certificates[i]
				c.URL = v.address + "/verify/" + c.Code
			}
			return out, err
		})
}

// readingTools have the names and the answers that ChatGPT expects of a source for its research.
func (s *server) readingTools(b *toolbox) {
	type result struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	add(b, tool{name: "search", title: "Search lessons", who: everyone,
		about: "Finds lessons by words in their title and text, best match first. It covers the courses of the person, and for instructors also the courses that they may edit. Read a result with fetch."},
		func(ctx context.Context, v visitor, in struct {
			Query string `json:"query" jsonschema:"Words to look for, in the language of the lessons. Accents and capital letters do not matter."`
		}) (any, error) {
			rows, err := s.reports.SearchLessons(ctx, store.SearchLessonsParams{UserID: v.User.ID, BranchID: v.User.BranchID,
				Editor: auth.Can(v.User, auth.EditCourses), AnyCourse: auth.Can(v.User, auth.EditAnyCourses),
				Query: strings.ReplaceAll(in.Query, "\x00", " "), MaxRows: 20})
			if err != nil {
				return nil, err
			}
			results := []result{}
			for _, l := range rows {
				results = append(results, result{lessonID{l.CourseID, l.LessonID, 1}.String(), l.Course + ": " + l.Title, lessonURL(v, l.CourseID, l.LessonID, l.Assigned)})
			}
			return map[string]any{"results": results}, nil
		})

	add(b, tool{name: "fetch", title: "Read a lesson", who: everyone,
		about: "Returns the text of one lesson. For a video it is what people say in it, if there are subtitles. Reading here does not complete the lesson. If metadata has a next_id, fetch that one for the rest of a long text."},
		func(ctx context.Context, v visitor, in struct {
			ID string `json:"id" jsonschema:"The id of a lesson from search, get_my_course or get_course."`
		}) (any, error) {
			id, err := parseLessonID(in.ID)
			if err != nil {
				return nil, err
			}
			l, assigned, err := s.readableLesson(ctx, v, id)
			if err != nil {
				return nil, err
			}
			address := lessonURL(v, id.course, id.lesson, assigned)
			text, err := s.lessonText(ctx, l, address)
			if err != nil {
				return nil, err
			}
			parts := split(text, lessonPart)
			if id.part > int64(len(parts)) {
				return nil, errNotFound
			}
			about := map[string]string{"course": l.Course, "chapter": l.ChapterTitle, "kind": l.Kind}
			if len(parts) > 1 {
				about["part"] = fmt.Sprintf("%d of %d", id.part, len(parts))
			}
			if id.part < int64(len(parts)) {
				about["next_id"] = lessonID{id.course, id.lesson, id.part + 1}.String()
			}
			return struct {
				ID       string            `json:"id"`
				Title    string            `json:"title"`
				Text     string            `json:"text"`
				URL      string            `json:"url"`
				Metadata map[string]string `json:"metadata"`
			}{id.String(), l.Title, parts[id.part-1], address, about}, nil
		})
}

// lessonURL is where the person can open a lesson. Instructors do not have most of their own
// courses assigned to them.
func lessonURL(v visitor, course, lesson int64, assigned bool) string {
	if assigned {
		return v.address + fmt.Sprintf("/learn/%d/%d", course, lesson)
	}
	return v.address + fmt.Sprintf("/courses/%d/lessons/%d", course, lesson)
}

type readLesson struct {
	store.PublishedLessonRow
	Course string
}

// readableLesson returns a published lesson that the person has reached in an assigned course, or
// that is in a course that the person may edit.
func (s *server) readableLesson(ctx context.Context, v visitor, id lessonID) (l readLesson, assigned bool, err error) {
	c, err := s.q.CourseInBranch(ctx, store.CourseInBranchParams{ID: id.course, BranchID: v.User.BranchID})
	if err != nil {
		return l, false, err
	}
	assigned = true
	if _, err = reachedLesson(ctx, s.q, v.User.ID, id.course, id.lesson); err != nil {
		if !mayEdit(v.User, c) {
			return l, false, err
		}
		assigned = !errors.Is(err, pgx.ErrNoRows)
	}
	l.Course = c.PublishedTitle
	l.PublishedLessonRow, err = s.q.PublishedLesson(ctx, store.PublishedLessonParams{CourseID: id.course, LessonID: id.lesson})
	return l, assigned, err
}

// lessonText is what an assistant can read of a lesson. The rest of it is only in Open LMS.
func (s *server) lessonText(ctx context.Context, l readLesson, address string) (string, error) {
	text := []string{}
	if t := content.Text(l.Body); t != "" {
		text = append(text, t)
	}
	switch l.Kind {
	case "page":
	case "file":
		var video recording
		if l.Settings != nil {
			if err := json.Unmarshal(l.Settings, &video); err != nil {
				return "", err
			}
		}
		text = append(text, "This lesson has the file "+l.FileName+". People open it at "+address+".")
		if spoken, err := s.spoken(ctx, video); err != nil {
			return "", err
		} else if spoken != "" {
			text = append(text, "What people say in it:", spoken)
		}
	case "embed":
		text = append(text, "This lesson shows the page "+l.Url+". People open it at "+address+".")
	case "assignment":
		text = append(text, "This is the task of an assignment. People hand in their own work at "+address+".")
	default:
		kind := map[string]string{"quiz": "a quiz", "survey": "a survey"}[l.Kind]
		if kind == "" {
			kind = "an interactive lesson"
		}
		text = append(text, "This is "+kind+". People take it at "+address+".")
	}
	return strings.Join(text, "\n\n"), nil
}

// spoken returns the subtitles of a video as text, in the language of the person if there are any.
func (s *server) spoken(ctx context.Context, video recording) (string, error) {
	if len(video.Subtitles) == 0 {
		return "", nil
	}
	v, _ := visitorOf(ctx)
	chosen := video.Subtitles[0].FileID
	for _, t := range video.Subtitles {
		if strings.HasPrefix(t.Language, v.User.Locale) {
			chosen = t.FileID
		}
	}
	var file []byte
	if err := s.call(ctx, "GET", "/api/files/"+chosen.String()+"/subtitles", nil, &file); err != nil {
		return "", err
	}
	return subtitle.Text(file), nil
}

// split cuts a long text into parts, between two lines if possible. There is always one part.
func split(text string, size int) []string {
	var parts []string
	for utf8.RuneCountInString(text) > size {
		end := 0
		for range size {
			_, n := utf8.DecodeRuneInString(text[end:])
			end += n
		}
		if line := strings.LastIndexByte(text[:end], '\n'); line > end/2 {
			end = line
		}
		parts = append(parts, strings.TrimSpace(text[:end]))
		text = strings.TrimSpace(text[end:])
	}
	return append(parts, text)
}

type progress struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	Reports   int32  `json:"reports,omitempty"`
	Assigned  int32  `json:"assigned"`
	Completed int32  `json:"completed"`
	Overdue   int32  `json:"overdue"`
}

type progressPage struct {
	Rows []progress `json:"rows"`
	Next *int64     `json:"next,omitempty"`
}

func (s *server) reportTools(b *toolbox) {
	add(b, tool{name: "list_my_team", title: "List my team", who: managers,
		about: "Lists the people who report to the person, with how many courses each of them has, has completed and is overdue with. reports is how many people report to them in turn."},
		func(ctx context.Context, _ visitor, in struct {
			PersonID int64 `json:"person_id,omitempty" jsonschema:"The id of somebody in the team, to list the people who report to them instead."`
			paging
		}) (any, error) {
			q := url.Values{}
			if in.PersonID != 0 {
				q.Set("of", strconv.FormatInt(in.PersonID, 10))
			}
			if in.Next != 0 {
				q.Set("after", strconv.FormatInt(in.Next, 10))
			}
			var out progressPage
			err := s.call(ctx, "GET", "/api/team?"+q.Encode(), nil, &out)
			return out, err
		})

	add(b, tool{name: "get_team_member", title: "Get a person in my team", who: managers,
		about: "Returns the courses of one person in the team, with progress and due dates."},
		func(ctx context.Context, v visitor, in struct {
			PersonID int64 `json:"person_id" jsonschema:"The id of a person from list_my_team."`
		}) (any, error) {
			var out struct {
				person
				Courses []struct {
					ID          int64      `json:"id"`
					Title       string     `json:"title"`
					LessonsDone int32      `json:"lessons_done"`
					LessonCount int32      `json:"lesson_count"`
					DueAt       *time.Time `json:"due_at,omitempty"`
					CompletedAt *time.Time `json:"completed_at,omitempty"`
					HandedIn    bool       `json:"handed_in,omitempty"`
				} `json:"courses"`
				URL string `json:"url"`
			}
			err := s.call(ctx, "GET", fmt.Sprintf("/api/team/%d", in.PersonID), nil, &out)
			out.URL = v.address + fmt.Sprintf("/team/%d", in.PersonID)
			return out, err
		})

	add(b, tool{name: "get_training_overview", title: "Get the training overview", who: reporters,
		about: "Returns how many courses are assigned, completed and overdue in the whole organization, and the sign-ins and completions of each of the last 14 days."},
		func(ctx context.Context, v visitor, _ nothing) (any, error) {
			var out struct {
				Assigned  int64           `json:"assigned"`
				Completed int64           `json:"completed"`
				Overdue   int64           `json:"overdue"`
				Days      json.RawMessage `json:"days"`
				URL       string          `json:"url"`
			}
			err := s.call(ctx, "GET", "/api/reports/analytics", nil, &out)
			out.URL = v.address + "/reports"
			return out, err
		})

	add(b, tool{name: "get_progress_report", title: "Get a progress report", who: func(v visitor) bool { return editors(v) || reporters(v) },
		about:   "Compares courses, learning paths, people or groups by how many assignments there are, how many are completed and how many are overdue. Instructors get only their own courses and paths.",
		choices: map[string][]any{"by": {"courses", "paths", "people", "groups"}}},
		func(ctx context.Context, _ visitor, in struct {
			By string `json:"by" jsonschema:"What each row of the report stands for."`
			paging
		}) (any, error) {
			var out progressPage
			err := s.call(ctx, "GET", from("/api/reports/"+in.By, "after", in.Next), nil, &out)
			return out, err
		})
}

func (s *server) courseTools(b *toolbox) {
	type course struct {
		ID        int64     `json:"id"`
		Title     string    `json:"title"`
		Category  string    `json:"category,omitempty"`
		Owner     string    `json:"owner_name"`
		Published bool      `json:"published"`
		UpdatedAt time.Time `json:"updated_at"`
		Lessons   int32     `json:"lessons"`
		Waiting   int32     `json:"waiting"`
		URL       string    `json:"url"`
	}
	add(b, tool{name: "list_courses", title: "List courses to edit", who: editors,
		about: "Lists the courses that the person may edit and assign, newest first. waiting is how much handed-in work there is to grade."},
		func(ctx context.Context, v visitor, in struct {
			Query string `json:"query,omitempty" jsonschema:"Only courses with these words in the title."`
			paging
		}) (any, error) {
			q := url.Values{"q": {in.Query}}
			if in.Next != 0 {
				q.Set("before", strconv.FormatInt(in.Next, 10))
			}
			var out struct {
				Courses []course `json:"courses"`
				Next    *int64   `json:"next,omitempty"`
			}
			err := s.call(ctx, "GET", "/api/courses?"+q.Encode(), nil, &out)
			for i := range out.Courses {
				out.Courses[i].URL = v.address + fmt.Sprintf("/courses/%d", out.Courses[i].ID)
			}
			return out, err
		})

	add(b, tool{name: "get_course", title: "Get a course to edit", who: editors,
		about: "Returns the draft of a course with its chapters and lessons. changed means that learners do not see the latest version yet. needs_review means that a person has to review the draft in Open LMS before it can be published."},
		func(ctx context.Context, v visitor, in struct {
			CourseID int64 `json:"course_id" jsonschema:"The id of a course from list_courses."`
		}) (any, error) {
			c, err := s.draft(ctx, in.CourseID)
			if err != nil {
				return nil, err
			}
			type lesson struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Kind  string `json:"kind"`
			}
			type chapter struct {
				Title   string   `json:"title"`
				Lessons []lesson `json:"lessons"`
			}
			chapters := []chapter{}
			for _, ch := range c.Chapters {
				item := chapter{ch.Title, []lesson{}}
				for _, l := range ch.Lessons {
					item.Lessons = append(item.Lessons, lesson{lessonID{c.ID, l.ID, 1}.String(), l.Title, l.Kind})
				}
				chapters = append(chapters, item)
			}
			return struct {
				ID          int64      `json:"id"`
				Title       string     `json:"title"`
				Description string     `json:"description,omitempty"`
				Category    string     `json:"category,omitempty"`
				Owner       string     `json:"owner_name"`
				PublishedAt *time.Time `json:"published_at,omitempty"`
				Changed     bool       `json:"changed"`
				NeedsReview bool       `json:"needs_review"`
				URL         string     `json:"url"`
				Chapters    []chapter  `json:"chapters"`
			}{c.ID, c.Title, c.Description, c.Category, c.OwnerName, c.PublishedAt, c.Changed, c.NeedsReview, v.address + fmt.Sprintf("/courses/%d", c.ID), chapters}, nil
		})

	add(b, tool{name: "get_lesson_draft", title: "Get the draft of a lesson", who: editors,
		about: "Returns the latest draft of a lesson with its text as HTML, for editing. What learners see now is returned by fetch."},
		func(ctx context.Context, v visitor, in struct {
			LessonID string `json:"lesson_id" jsonschema:"The id of a lesson from get_course."`
		}) (any, error) {
			id, l, err := s.lessonDraft(ctx, in.LessonID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": id.String(), "title": l.Title, "kind": l.Kind, "body": l.Body, "url": lessonURL(v, id.course, id.lesson, false)}, nil
		})

	add(b, tool{name: "list_course_learners", title: "List the learners of a course", who: editors,
		about: "Lists the people who have a course, with their progress and due dates. lessons_done counts towards lesson_count. handed_in means that work waits for a grade."},
		func(ctx context.Context, _ visitor, in struct {
			CourseID int64 `json:"course_id" jsonschema:"The id of a course from list_courses."`
			paging
		}) (any, error) {
			var out struct {
				LessonCount int32 `json:"lesson_count"`
				Learners    []struct {
					person
					LessonsDone int32      `json:"lessons_done"`
					AssignedAt  time.Time  `json:"assigned_at"`
					DueAt       *time.Time `json:"due_at,omitempty"`
					CompletedAt *time.Time `json:"completed_at,omitempty"`
					HandedIn    bool       `json:"handed_in,omitempty"`
				} `json:"learners"`
				Next *int64 `json:"next,omitempty"`
			}
			err := s.call(ctx, "GET", from(fmt.Sprintf("/api/courses/%d/learners", in.CourseID), "after", in.Next), nil, &out)
			return out, err
		})

	add(b, tool{name: "find_people", title: "Find people and groups", who: editors,
		about: "Finds people by name or email address, and groups by name, with the ids that assign_course needs. It returns at most 20 of each."},
		func(ctx context.Context, _ visitor, in struct {
			Query string `json:"query" jsonschema:"Part of a name or of an email address."`
		}) (any, error) {
			var out struct {
				People []person `json:"people"`
				Groups []group  `json:"groups"`
			}
			err := s.call(ctx, "GET", "/api/people?"+url.Values{"q": {in.Query}}.Encode(), nil, &out)
			return out, err
		})

	add(b, tool{name: "assign_course", title: "Assign a course", who: editors, write: true,
		about: "Assigns a published course to people and groups. Everyone who gets it receives an email, and people who join a group later get the course too. For those who already have it, only the due date changes."},
		func(ctx context.Context, v visitor, in struct {
			CourseID int64   `json:"course_id" jsonschema:"The id of a published course from list_courses."`
			UserIDs  []int64 `json:"user_ids,omitempty" jsonschema:"The ids of people from find_people."`
			GroupIDs []int64 `json:"group_ids,omitempty" jsonschema:"The ids of groups from find_people."`
			DueOn    string  `json:"due_on,omitempty" jsonschema:"The last day to complete the course, such as 2026-12-31. Leave it out for no due date."`
		}) (any, error) {
			a := assignment{UserIDs: in.UserIDs, GroupIDs: in.GroupIDs}
			if len(a.UserIDs)+len(a.GroupIDs) == 0 {
				return nil, problem("Choose at least one person or group. find_people returns their ids.")
			}
			if in.DueOn != "" {
				day, err := time.ParseInLocation(time.DateOnly, in.DueOn, s.cfg.Location)
				if err != nil {
					return nil, problem("due_on has to be a date such as 2026-12-31.")
				}
				end := time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 59, 0, s.cfg.Location)
				if end.Before(time.Now()) {
					return nil, problem("due_on is in the past.")
				}
				a.DueAt = &end
			}
			if err := s.call(ctx, "POST", fmt.Sprintf("/api/courses/%d/learners", in.CourseID), a, nil); err != nil {
				return nil, err
			}
			return map[string]any{"result": "The course is assigned.", "due_at": a.DueAt, "url": v.address + fmt.Sprintf("/courses/%d", in.CourseID)}, nil
		})
}

type draftCourse struct {
	ID          int64
	Title       string
	Description string
	Category    string
	OwnerName   string     `json:"owner_name"`
	PublishedAt *time.Time `json:"published_at"`
	Changed     bool
	NeedsReview bool `json:"needs_review"`
	Chapters    []chapterItem
}

func (s *server) draft(ctx context.Context, course int64) (c draftCourse, err error) {
	return c, s.call(ctx, "GET", fmt.Sprintf("/api/courses/%d", course), nil, &c)
}

type draftLesson struct{ Title, Kind, Body string }

func (s *server) lessonDraft(ctx context.Context, lesson string) (id lessonID, l draftLesson, err error) {
	if id, err = parseLessonID(lesson); err != nil {
		return
	}
	err = s.call(ctx, "GET", fmt.Sprintf("/api/courses/%d/lessons/%d", id.course, id.lesson), nil, &l)
	return
}

// A choice question is the only kind that assistants write. The right options are given as text,
// because language models are bad at counting.
type choiceQuestion struct {
	Question string   `json:"question" jsonschema:"The question."`
	Options  []string `json:"options" jsonschema:"2 to 20 different options."`
	Answers  []string `json:"answers" jsonschema:"The right options, word for word as in options. With more than one, learners have to find all of them."`
}

func (c choiceQuestion) read() (quiz.Question, error) {
	q := quiz.Question{Type: quiz.Single, Prompt: c.Question, Options: c.Options}
	for i, o := range c.Options {
		if slices.Contains(c.Options[:i], o) {
			return q, problem("The question \"" + c.Question + "\" has the same option twice.")
		}
	}
	for _, a := range c.Answers {
		i := slices.Index(c.Options, a)
		if i < 0 {
			return q, problem("In the question \"" + c.Question + "\", the answer \"" + a + "\" is not one of the options.")
		}
		q.Correct = append(q.Correct, i)
	}
	if len(q.Correct) > 1 {
		q.Type = quiz.Multiple
	}
	q, err := q.Clean()
	if err != nil {
		return q, problem("The question \"" + c.Question + "\" needs a text, 2 to 20 options and at least one answer.")
	}
	return q, nil
}

const reviewNotice = "Saved as a draft. Learners see it after a person has reviewed and published it in Open LMS."

// lessonBody accepts plain text as well, in which the lines would otherwise run together.
func lessonBody(s string) (string, error) {
	if strings.TrimSpace(s) == "" || strings.Contains(s, "\x00") {
		return "", problem("The text of the lesson is empty.")
	}
	if !strings.Contains(s, "</") {
		var out strings.Builder
		for p := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
			if p = strings.TrimSpace(p); p != "" {
				out.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(p), "\n", "<br>") + "</p>")
			}
		}
		s = out.String()
	}
	return content.CleanHTML(s), nil
}

func validTitle(s string) error {
	if _, ok := cleanName(s); !ok {
		return problem("Every title needs 1 to 200 characters on a single line.")
	}
	return nil
}

func (s *server) authorTools(b *toolbox) {
	add(b, tool{name: "create_course_draft", title: "Create a course draft", who: editors, write: true,
		about:   "Creates a new course with pages and, if there are questions, a quiz at the end that is passed with 80%. Learners cannot get it until a person has reviewed and published it in Open LMS.",
		choices: map[string][]any{"language": {"en", "vi"}}},
		func(ctx context.Context, v visitor, in struct {
			Title       string `json:"title" jsonschema:"The title of the course, at most 200 characters."`
			Description string `json:"description,omitempty" jsonschema:"What people learn in it, at most 5000 characters."`
			Language    string `json:"language,omitempty" jsonschema:"The language of the course. Without it, the language of the person."`
			Lessons     []struct {
				Title string `json:"title" jsonschema:"The title of the lesson, at most 200 characters."`
				Body  string `json:"body" jsonschema:"The text of the lesson as simple HTML with p, h2, h3, ul, ol, li, strong, em, a, blockquote, pre and code. Everything else is removed. Plain text works too."`
			} `json:"lessons" jsonschema:"The lessons in their order, 1 to 50."`
			Questions []choiceQuestion `json:"questions,omitempty" jsonschema:"The questions of the quiz, at most 100."`
		}) (any, error) {
			lang := v.User.Locale
			if in.Language != "" {
				lang = in.Language
			}
			if err := validTitle(in.Title); err != nil {
				return nil, err
			}
			if utf8.RuneCountInString(in.Description) > 5000 || strings.Contains(in.Description, "\x00") {
				return nil, problem("The description is too long.")
			}
			if len(in.Lessons) < 1 || len(in.Lessons) > 50 || len(in.Questions) > 100 {
				return nil, problem("A new course needs 1 to 50 lessons and at most 100 questions.")
			}
			title := strings.TrimSpace(in.Title)
			d := courseDraft{title: title, description: strings.TrimSpace(in.Description), ordered: true, chapters: []store.ListChaptersRow{{Title: title}}}
			for _, l := range in.Lessons {
				if err := validTitle(l.Title); err != nil {
					return nil, err
				}
				body, err := lessonBody(l.Body)
				if err != nil {
					return nil, err
				}
				d.lessons = append(d.lessons, store.Lesson{Title: l.Title, Body: body, Kind: "page"})
			}
			var questions []quiz.Question
			for _, q := range in.Questions {
				read, err := q.read()
				if err != nil {
					return nil, err
				}
				questions = append(questions, read)
			}
			if len(questions) > 0 {
				d.addQuiz(lang, questions)
			}
			id, err := s.saveDraft(ctx, v.User, d, nil, lang)
			if err != nil {
				return nil, err
			}
			return map[string]any{"result": reviewNotice, "course_id": id, "url": v.address + fmt.Sprintf("/courses/%d", id)}, nil
		})

	add(b, tool{name: "add_lesson_draft", title: "Add a lesson", who: editors, write: true,
		about: "Adds a page at the end of a course. Learners do not see it until a person has reviewed the course and published it again in Open LMS."},
		func(ctx context.Context, v visitor, in struct {
			CourseID int64  `json:"course_id" jsonschema:"The id of a course from list_courses."`
			Title    string `json:"title" jsonschema:"The title of the lesson, at most 200 characters."`
			Body     string `json:"body" jsonschema:"The text of the lesson as simple HTML with p, h2, h3, ul, ol, li, strong, em, a, blockquote, pre and code. Everything else is removed. Plain text works too."`
		}) (any, error) {
			if err := validTitle(in.Title); err != nil {
				return nil, err
			}
			body, err := lessonBody(in.Body)
			if err != nil {
				return nil, err
			}
			id, err := s.addPage(ctx, v, in.CourseID, strings.TrimSpace(in.Title), body)
			if err != nil {
				return nil, err
			}
			return map[string]any{"result": reviewNotice, "lesson_id": lessonID{in.CourseID, id, 1}.String(), "url": lessonURL(v, in.CourseID, id, false)}, nil
		})

	add(b, tool{name: "update_lesson_draft", title: "Change a lesson", who: editors, write: true, replaces: true,
		about: "Replaces the title or the text in the draft of a page. Read the latest draft with get_lesson_draft first, because the new text replaces all of it. Learners do not see the change until a person has reviewed the course and published it again in Open LMS."},
		func(ctx context.Context, v visitor, in struct {
			LessonID string `json:"lesson_id" jsonschema:"The id of a lesson of the kind page from get_course."`
			Title    string `json:"title,omitempty" jsonschema:"The new title. Without it, the title stays."`
			Body     string `json:"body,omitempty" jsonschema:"The complete new text of the lesson as simple HTML with p, h2, h3, ul, ol, li, strong, em, a, blockquote, pre and code. Without it, the text stays."`
		}) (any, error) {
			id, l, err := s.lessonDraft(ctx, in.LessonID)
			if err != nil {
				return nil, err
			}
			if l.Kind != "page" {
				return nil, problem("Only lessons of the kind page can be changed here. This one is of the kind " + l.Kind + ".")
			}
			if in.Title == "" && in.Body == "" {
				return nil, problem("There is neither a new title nor a new text.")
			}
			if in.Title != "" {
				if err := validTitle(in.Title); err != nil {
					return nil, err
				}
				l.Title = strings.TrimSpace(in.Title)
			}
			if in.Body != "" {
				if l.Body, err = lessonBody(in.Body); err != nil {
					return nil, err
				}
			}
			if err := s.call(ctx, "PUT", fmt.Sprintf("/api/courses/%d/lessons/%d", id.course, id.lesson), map[string]string{"title": l.Title, "body": l.Body}, nil); err != nil {
				return nil, err
			}
			return map[string]any{"result": reviewNotice, "lesson_id": id.String(), "url": lessonURL(v, id.course, id.lesson, false)}, nil
		})

	add(b, tool{name: "add_quiz_questions", title: "Add quiz questions", who: editors, write: true,
		about: "Adds multiple-choice questions to the question bank of a course. Learners see them only after an instructor has put them into a quiz and published the course in Open LMS."},
		func(ctx context.Context, v visitor, in struct {
			CourseID  int64            `json:"course_id" jsonschema:"The id of a course from list_courses."`
			Questions []choiceQuestion `json:"questions" jsonschema:"The new questions, 1 to 50."`
		}) (any, error) {
			if len(in.Questions) < 1 || len(in.Questions) > 50 {
				return nil, problem("Add 1 to 50 questions at a time.")
			}
			// All of them are checked before the first one is saved.
			var questions []quiz.Question
			for _, q := range in.Questions {
				read, err := q.read()
				if err != nil {
					return nil, err
				}
				questions = append(questions, read)
			}
			for _, q := range questions {
				if err := s.call(ctx, "POST", fmt.Sprintf("/api/courses/%d/questions", in.CourseID), q, nil); err != nil {
					return nil, err
				}
			}
			return map[string]any{"result": "The questions are in the question bank of the course.", "added": len(questions), "url": v.address + fmt.Sprintf("/courses/%d", in.CourseID)}, nil
		})
}

// addPage adds a lesson to the last chapter, and a chapter to a course that has none.
func (s *server) addPage(ctx context.Context, v visitor, course int64, title, body string) (int64, error) {
	c, err := s.draft(ctx, course)
	if err != nil {
		return 0, err
	}
	if len(c.Chapters) == 0 {
		outline := map[string]any{"chapters": []map[string]any{{"title": c.Title, "lessons": []int64{}}}}
		if err := s.call(ctx, "PUT", fmt.Sprintf("/api/courses/%d/outline", course), outline, &c); err != nil {
			return 0, err
		}
	}
	var made struct{ ID int64 }
	in := map[string]any{"chapter_id": c.Chapters[len(c.Chapters)-1].ID, "title": title, "kind": "page"}
	if err := s.call(ctx, "POST", fmt.Sprintf("/api/courses/%d/lessons", course), in, &made); err != nil {
		return 0, err
	}
	return made.ID, s.call(ctx, "PUT", fmt.Sprintf("/api/courses/%d/lessons/%d", course, made.ID), map[string]string{"title": title, "body": body}, nil)
}
