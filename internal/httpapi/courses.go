package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/content"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/survey"
)

const (
	coursesPerPage = 50
	maxLessons     = 500
)

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, errNotFound
	}
	return id, nil
}

func queryID(r *http.Request, name string, fallback int64) (int64, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return fallback, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, errInvalid
	}
	return id, nil
}

// search returns the trimmed "q" parameter, with the wildcards of LIKE escaped.
func search(r *http.Request) string {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 || strings.Contains(q, "\x00") {
		q = ""
	}
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

// mayEdit also decides who can see the work and the results of the learners.
func mayEdit(u store.User, c store.Course) bool {
	role := auth.Role(u.Role)
	return role.Can(auth.EditAnyCourses) || role.Can(auth.EditCourses) && c.OwnerID == u.ID
}

// editable returns the course in the path if this user may change it. To everyone else it does
// not exist.
func (s *server) editable(r *http.Request, u store.User) (store.Course, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return store.Course{}, err
	}
	c, err := s.q.CourseInBranch(r.Context(), store.CourseInBranchParams{ID: id, BranchID: u.BranchID})
	if err == nil && !mayEdit(u, c) {
		return store.Course{}, errNotFound
	}
	return c, err
}

type courseItem struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	OwnerName string    `json:"owner_name"`
	Published bool      `json:"published"`
	UpdatedAt time.Time `json:"updated_at"`
	// Waiting is how much work there is to grade.
	Waiting int32 `json:"waiting"`
}

func (s *server) listCourses(w http.ResponseWriter, r *http.Request, u store.User) error {
	before, err := queryID(r, "before", math.MaxInt64)
	if err != nil {
		return err
	}
	var owner *int64
	if !auth.Role(u.Role).Can(auth.EditAnyCourses) {
		owner = &u.ID
	}
	var rows []store.ListCoursesRow
	if q := search(r); q == "" {
		rows, err = s.q.ListCourses(r.Context(), store.ListCoursesParams{BranchID: u.BranchID, BeforeID: before, OwnerID: owner, MaxRows: coursesPerPage + 1})
	} else {
		var found []store.SearchCoursesRow
		found, err = s.q.SearchCourses(r.Context(), store.SearchCoursesParams{BranchID: u.BranchID, BeforeID: before, OwnerID: owner, Query: q, MaxRows: coursesPerPage + 1})
		for _, f := range found {
			rows = append(rows, store.ListCoursesRow(f))
		}
	}
	if err != nil {
		return err
	}
	out := struct {
		Courses []courseItem `json:"courses"`
		Next    *int64       `json:"next"`
	}{Courses: []courseItem{}}
	if len(rows) > coursesPerPage {
		rows = rows[:coursesPerPage]
		out.Next = &rows[coursesPerPage-1].ID
	}
	ids := make([]int64, len(rows))
	for i, c := range rows {
		ids[i] = c.ID
	}
	waiting, err := s.waiting(r.Context(), ids...)
	if err != nil {
		return err
	}
	for _, c := range rows {
		out.Courses = append(out.Courses, courseItem{c.ID, c.Title, c.Category, c.OwnerName, c.PublishedAt != nil, c.UpdatedAt, waiting[c.ID]})
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) createCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Title string }](r)
	if err != nil {
		return err
	}
	title, ok := cleanName(in.Title)
	if !ok {
		return errInvalid
	}
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if id, err = q.CreateCourse(r.Context(), store.CreateCourseParams{BranchID: u.BranchID, OwnerID: u.ID, Title: title}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "course.created", title, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]int64{"id": id})
}

type lessonItem struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

type courseRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type chapterItem struct {
	ID      int64        `json:"id"`
	Title   string       `json:"title"`
	Lessons []lessonItem `json:"lessons"`
}

func (s *server) getCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	return s.replyCourse(w, r, c)
}

func (s *server) replyCourse(w http.ResponseWriter, r *http.Request, c store.Course) error {
	chapters, err := s.q.ListChapters(r.Context(), c.ID)
	if err != nil {
		return err
	}
	lessons, err := s.q.ListLessons(r.Context(), c.ID)
	if err != nil {
		return err
	}
	waiting, err := s.waiting(r.Context(), c.ID)
	if err != nil {
		return err
	}
	out := struct {
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Ordered     bool   `json:"ordered"`
		// CertificateID is the template of the certificate, which is valid for ValidMonths or
		// does not expire. The course is assigned again ReassignDays before that, or never.
		CertificateID *int64 `json:"certificate_id"`
		ValidMonths   *int32 `json:"valid_months"`
		ReassignDays  *int32 `json:"reassign_days"`
		// Requires are the courses that have to be completed first.
		Requires []courseRef `json:"requires"`
		// DueDays is how many days people have when no due date is given, or null.
		DueDays     *int32     `json:"due_days"`
		PublishedAt *time.Time `json:"published_at"`
		// Changed is true when learners do not see the latest version yet.
		Changed bool `json:"changed"`
		// Waiting is how much work there is to grade.
		Waiting  int32         `json:"waiting"`
		Chapters []chapterItem `json:"chapters"`
	}{c.ID, c.Title, c.Description, "", c.Ordered, c.CertificateID, c.ValidMonths, c.ReassignDays, []courseRef{}, c.DueDays,
		c.PublishedAt, c.PublishedAt == nil || c.UpdatedAt.After(*c.PublishedAt), waiting[c.ID], []chapterItem{}}
	if len(c.Requires) > 0 {
		rows, err := s.q.CourseTitles(r.Context(), c.Requires)
		if err != nil {
			return err
		}
		for _, k := range rows {
			out.Requires = append(out.Requires, courseRef(k))
		}
	}
	if c.CategoryID != nil {
		if out.Category, err = s.q.CategoryName(r.Context(), *c.CategoryID); err != nil {
			return err
		}
	}
	for _, ch := range chapters {
		item := chapterItem{ch.ID, ch.Title, []lessonItem{}}
		for _, l := range lessons {
			if l.ChapterID == ch.ID {
				item.Lessons = append(item.Lessons, lessonItem{l.ID, l.Title, l.Kind})
			}
		}
		out.Chapters = append(out.Chapters, item)
	}
	return reply(w, http.StatusOK, out)
}

// usable checks the courses that someone chose for a path or as a requirement. They must be
// published, and it must be possible for this person to assign them. What was chosen before may
// stay.
func usable(ctx context.Context, q *store.Queries, u store.User, ids, before []int64) error {
	rows, err := q.CoursesInBranch(ctx, store.CoursesInBranchParams{Ids: ids, BranchID: u.BranchID})
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return errNotFound
	}
	for _, c := range rows {
		if slices.Contains(before, c.ID) {
			continue
		}
		if c.OwnerID != u.ID && !auth.Role(u.Role).Can(auth.EditAnyCourses) {
			return errNotFound
		}
		if c.PublishedAt == nil {
			return errNotPublished
		}
	}
	return nil
}

func validDays(days *int32) bool { return days == nil || *days >= 1 && *days <= 3650 }

func (s *server) updateCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Title, Description, Category *string
		Ordered                      *bool
		CertificateID                optional[int64] `json:"certificate_id"`
		ValidMonths                  optional[int32] `json:"valid_months"`
		ReassignDays                 optional[int32] `json:"reassign_days"`
		RequireIDs                   *[]int64        `json:"require_ids"`
		DueDays                      optional[int32] `json:"due_days"`
	}](r)
	if err != nil {
		return err
	}
	if in.Title == nil || in.Description == nil || in.Category == nil || in.Ordered == nil {
		return errInvalid
	}
	title, ok := cleanName(*in.Title)
	if !ok || utf8.RuneCountInString(*in.Description) > 5000 || strings.Contains(*in.Description, "\x00") {
		return errInvalid
	}
	category, ok := cleanName(*in.Category)
	if !ok && category != "" {
		return errInvalid
	}
	if !in.CertificateID.Given {
		in.CertificateID.Value = c.CertificateID
	}
	if !in.ValidMonths.Given {
		in.ValidMonths.Value = c.ValidMonths
	}
	if !in.ReassignDays.Given {
		in.ReassignDays.Value = c.ReassignDays
	}
	if id := in.CertificateID.Value; id == nil {
		in.ValidMonths.Value = nil
	} else if _, err := s.q.CertificateTemplate(r.Context(), store.CertificateTemplateParams{ID: *id, BranchID: u.BranchID}); err != nil {
		return err
	}
	if m := in.ValidMonths.Value; m != nil && (*m < 1 || *m > 1200) {
		return errInvalid
	}
	// Otherwise people would get the course back as soon as they complete it.
	if d, m := in.ReassignDays.Value, in.ValidMonths.Value; d != nil && (*d < 0 || m != nil && *d >= *m*28) {
		return errInvalid
	}
	if !in.DueDays.Given {
		in.DueDays.Value = c.DueDays
	}
	requires := c.Requires
	if in.RequireIDs != nil {
		requires = append([]int64{}, unique(*in.RequireIDs)...)
	}
	if !validDays(in.DueDays.Value) || len(requires) > 50 {
		return errInvalid
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if len(requires) > 0 {
			// Otherwise two courses could be made to require each other at the same moment.
			if err := q.LockBranch(r.Context(), u.BranchID); err != nil {
				return err
			}
			if err := usable(r.Context(), q, u, requires, c.Requires); err != nil {
				return err
			}
			if loop, err := q.RequiresLoop(r.Context(), store.RequiresLoopParams{ID: c.ID, Requires: requires}); err != nil {
				return err
			} else if loop {
				return errRequiresLoop
			}
		}
		var categoryID *int64
		if category != "" {
			id, err := q.EnsureCategory(r.Context(), store.EnsureCategoryParams{BranchID: c.BranchID, Name: category})
			if err != nil {
				return err
			}
			categoryID = &id
		}
		if err := q.UpdateCourse(r.Context(), store.UpdateCourseParams{ID: c.ID, Title: title,
			Description: strings.TrimSpace(*in.Description), Ordered: *in.Ordered, CategoryID: categoryID,
			CertificateID: in.CertificateID.Value, ValidMonths: in.ValidMonths.Value, ReassignDays: in.ReassignDays.Value,
			Requires: requires, DueDays: in.DueDays.Value}); err != nil {
			return err
		}
		return q.DeleteEmptyCategories(r.Context(), c.BranchID)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) deleteCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	// A published course has learners and their results, so it cannot be deleted.
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.DeleteDraftCourse(r.Context(), c.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return errPublished
		}
		return logEvent(r.Context(), q, u, "course.deleted", c.Title, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) listCategories(w http.ResponseWriter, r *http.Request, u store.User) error {
	names, err := s.q.ListCategories(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string][]string{"categories": append([]string{}, names...)})
}

// changeCourse runs a change to the draft and records that it changed.
func (s *server) changeCourse(r *http.Request, id int64, change func(q *store.Queries) error) error {
	return pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockCourse(r.Context(), id); err != nil {
			return err
		}
		if err := change(q); err != nil {
			return err
		}
		return q.TouchCourse(r.Context(), id)
	})
}

// saveOutline replaces the chapters and the order of the lessons. It must mention every
// lesson exactly once, which also stops someone with an old page from undoing newer changes.
func (s *server) saveOutline(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Chapters []struct {
			// ID is null for a new chapter.
			ID      *int64
			Title   string
			Lessons []int64
		}
	}](r)
	if err != nil {
		return err
	}
	var mentioned, keep []int64
	for i, ch := range in.Chapters {
		title, ok := cleanName(ch.Title)
		if !ok {
			return errInvalid
		}
		in.Chapters[i].Title = title
		mentioned = append(mentioned, ch.Lessons...)
		if ch.ID != nil {
			keep = append(keep, *ch.ID)
		}
	}
	if len(in.Chapters) > maxLessons {
		return errInvalid
	}
	err = s.changeCourse(r, c.ID, func(q *store.Queries) error {
		lessons, err := q.ListLessons(r.Context(), c.ID)
		if err != nil {
			return err
		}
		var existing []int64
		for _, l := range lessons {
			existing = append(existing, l.ID)
		}
		slices.Sort(mentioned)
		slices.Sort(existing)
		if !slices.Equal(mentioned, existing) {
			return errOutlineChanged
		}
		for i, ch := range in.Chapters {
			var id int64
			if ch.ID == nil {
				if id, err = q.CreateChapter(r.Context(), store.CreateChapterParams{CourseID: c.ID, Position: int32(i), Title: ch.Title}); err != nil {
					return err
				}
				keep = append(keep, id)
			} else {
				id = *ch.ID
				n, err := q.UpdateChapter(r.Context(), store.UpdateChapterParams{ID: id, CourseID: c.ID, Position: int32(i), Title: ch.Title})
				if err != nil {
					return err
				}
				if n == 0 {
					return errOutlineChanged
				}
			}
			for j, lesson := range ch.Lessons {
				if err := q.MoveLesson(r.Context(), store.MoveLessonParams{ID: lesson, CourseID: c.ID, ChapterID: id, Position: int32(j)}); err != nil {
					return err
				}
			}
		}
		return q.DeleteOtherChapters(r.Context(), store.DeleteOtherChaptersParams{CourseID: c.ID, Keep: append([]int64{}, keep...)})
	})
	if err != nil {
		return err
	}
	return s.getCourse(w, r, u)
}

func (s *server) publishCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, changes *enroll.Changes) error {
		before, err := q.LockCourse(ctx, c.ID)
		if err != nil {
			return err
		}
		incomplete, err := q.IncompleteLessons(ctx, c.ID)
		if err != nil {
			return err
		}
		if len(incomplete) > 0 {
			return errIncompleteLesson
		}
		// Enrollments come before the lessons, in the same order as completeLesson.
		learners, err := q.LockEnrollments(ctx, c.ID)
		if err != nil {
			return err
		}
		if err := q.ClearPublishedLessons(ctx, c.ID); err != nil {
			return err
		}
		n, err := q.CopyDraftLessons(ctx, c.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNoLessons
		}
		if err := publishQuizzes(ctx, q, c.ID); err != nil {
			return err
		}
		if err := q.ArchiveRemovedWork(ctx, c.ID); err != nil {
			return err
		}
		if err := q.MarkPublished(ctx, store.MarkPublishedParams{ID: c.ID, LessonCount: int32(n)}); err != nil {
			return err
		}
		done, err := q.RecountProgress(ctx, store.RecountProgressParams{CourseID: c.ID, LessonCount: int32(n)})
		if err != nil {
			return err
		}
		changes.Completed(c.ID, done)
		// The course may have a certificate only now.
		if err := changes.IssueCertificates(ctx, c.ID, learners); err != nil {
			return err
		}
		if err := logEvent(ctx, q, u, "course.published", c.Title, nil); err != nil {
			return err
		}
		return changes.Require(ctx, c.ID, before.PublishedRequires)
	})
	if err != nil {
		return err
	}
	return s.getCourse(w, r, u)
}

func (s *server) createLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		ChapterID int64 `json:"chapter_id"`
		Title     string
		Kind      string
	}](r)
	if err != nil {
		return err
	}
	title, ok := cleanName(in.Title)
	if !ok || !slices.Contains([]string{"page", "file", "embed", "quiz", "survey", "assignment"}, in.Kind) {
		return errInvalid
	}
	var id int64
	err = s.changeCourse(r, c.ID, func(q *store.Queries) error {
		lessons, err := q.ListLessons(r.Context(), c.ID)
		if err != nil {
			return err
		}
		if len(lessons) >= maxLessons {
			return errInvalid
		}
		id, err = q.CreateLesson(r.Context(), store.CreateLessonParams{CourseID: c.ID, ChapterID: in.ChapterID, Title: title, Kind: in.Kind})
		return err
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *server) lessonParams(r *http.Request, c store.Course) (store.LessonParams, error) {
	id, err := pathID(r, "lesson")
	return store.LessonParams{ID: id, CourseID: c.ID}, err
}

type fileInfo struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
}

func (s *server) getLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	p, err := s.lessonParams(r, c)
	if err != nil {
		return err
	}
	l, err := s.q.Lesson(r.Context(), p)
	if err != nil {
		return err
	}
	out := struct {
		ID         int64            `json:"id"`
		Title      string           `json:"title"`
		Kind       string           `json:"kind"`
		Body       string           `json:"body"`
		URL        string           `json:"url"`
		File       *fileInfo        `json:"file"`
		MustPlay   bool             `json:"must_play"`
		Quiz       *quiz.Settings   `json:"quiz"`
		Survey     *survey.Settings `json:"survey"`
		Assignment *task            `json:"assignment"`
	}{ID: l.ID, Title: l.Title, Kind: l.Kind, Body: l.Body, URL: l.Url, MustPlay: l.MustPlay}
	var settings any
	switch l.Kind {
	case "assignment":
		t, err := readTask(l.Settings)
		if err != nil {
			return err
		}
		out.Assignment = &t
	case "quiz":
		out.Quiz = &quiz.Settings{QuestionIDs: []int64{}, PassScore: 80, Shuffle: true}
		settings = out.Quiz
	case "survey":
		out.Survey = &survey.Settings{Anonymous: true, Questions: []survey.Question{}}
		settings = out.Survey
	}
	if l.Settings != nil && settings != nil {
		if err := json.Unmarshal(l.Settings, settings); err != nil {
			return err
		}
	}
	if l.FileID != nil {
		f, err := s.q.FileInBranch(r.Context(), store.FileInBranchParams{ID: *l.FileID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		out.File = &fileInfo{f.ID, f.Name, f.ContentType}
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) updateLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	p, err := s.lessonParams(r, c)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Title      string
		Body       string
		URL        string
		FileID     *uuid.UUID `json:"file_id"`
		MustPlay   bool       `json:"must_play"`
		Quiz       *quiz.Settings
		Survey     *survey.Settings
		Assignment *task
	}](r)
	if err != nil {
		return err
	}
	title, ok := cleanName(in.Title)
	if !ok || strings.Contains(in.Body, "\x00") {
		return errInvalid
	}
	l, err := s.q.Lesson(r.Context(), p)
	if err != nil {
		return err
	}
	update := store.UpdateLessonParams{ID: l.ID, CourseID: c.ID, Title: title, Body: content.CleanHTML(in.Body)}
	var settings []byte
	switch {
	case l.Kind == "embed" && in.URL != "":
		domain, err := s.q.Domain(r.Context(), u.BranchID)
		if err != nil {
			return err
		}
		own, _ := url.Parse(s.cfg.BaseURL)
		if update.Url, ok = content.EmbedURL(in.URL, own.Host, domain, r.Host); !ok {
			return errBadURL
		}
	case l.Kind == "quiz" && in.Quiz != nil:
		if !in.Quiz.Valid() {
			return errInvalid
		}
	case l.Kind == "survey" && in.Survey != nil:
		clean, err := in.Survey.Clean()
		if err != nil {
			return errInvalid
		}
		if settings, err = json.Marshal(clean); err != nil {
			return err
		}
	case l.Kind == "assignment" && in.Assignment != nil:
		if !in.Assignment.valid() {
			return errInvalid
		}
		if settings, err = json.Marshal(in.Assignment); err != nil {
			return err
		}
	case l.Kind == "file" && in.FileID != nil:
		f, err := s.q.FileInBranch(r.Context(), store.FileInBranchParams{ID: *in.FileID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		if !f.Ready {
			return errInvalid
		}
		update.FileID = &f.ID
		update.MustPlay = in.MustPlay && (strings.HasPrefix(f.ContentType, "video/") || strings.HasPrefix(f.ContentType, "audio/"))
	}
	err = s.changeCourse(r, c.ID, func(q *store.Queries) error {
		n, err := q.UpdateLesson(r.Context(), update)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		switch {
		case l.Kind == "quiz" && in.Quiz != nil:
			return saveQuiz(r.Context(), q, c.ID, l.ID, *in.Quiz)
		case settings != nil:
			return q.SetLessonSettings(r.Context(), store.SetLessonSettingsParams{ID: l.ID, CourseID: c.ID, Settings: settings})
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.getLesson(w, r, u)
}

func (s *server) deleteLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	p, err := s.lessonParams(r, c)
	if err != nil {
		return err
	}
	err = s.changeCourse(r, c.ID, func(q *store.Queries) error {
		n, err := q.DeleteLesson(r.Context(), store.DeleteLessonParams(p))
		if err == nil && n == 0 {
			err = errNotFound
		}
		return err
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// createFile announces an upload. The browser then sends the file to the returned address and
// calls finishFile.
func (s *server) createFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.announceFile(w, r, u, nil)
}

// announceFile creates a file. If it is for the work of a learner, it belongs to a course.
func (s *server) announceFile(w http.ResponseWriter, r *http.Request, u store.User, course *int64) error {
	in, err := decode[struct {
		Name        string
		ContentType string `json:"content_type"`
		Size        int64
	}](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok || in.Size < 1 || len(in.ContentType) > 200 || strings.Contains(in.ContentType, "\x00") {
		return errInvalid
	}
	if in.Size > s.cfg.MaxUploadBytes {
		return errTooLarge
	}
	f, err := s.q.CreateFile(r.Context(), store.CreateFileParams{BranchID: u.BranchID, UploadedBy: u.ID,
		Name: name, ContentType: strings.ToLower(in.ContentType), Size: in.Size, CourseID: course})
	if err != nil {
		return err
	}
	target, err := s.storage.UploadTarget(r.Context(), f)
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]any{"id": f.ID, "upload": target})
}

func (s *server) file(r *http.Request, u store.User) (store.File, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return store.File{}, errNotFound
	}
	return s.q.AnyFileInBranch(r.Context(), store.AnyFileInBranchParams{ID: id, BranchID: u.BranchID})
}

// ownUpload returns a file that this user is still uploading.
func (s *server) ownUpload(r *http.Request, u store.User) (store.File, error) {
	f, err := s.file(r, u)
	if err == nil && (f.Ready || f.UploadedBy != u.ID) {
		err = errNotFound
	}
	return f, err
}

func (s *server) finishFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.ownUpload(r, u)
	if err != nil {
		return err
	}
	size, err := s.storage.Size(r.Context(), f.ID)
	if err != nil || size != f.Size {
		return errors.Join(errUploadFailed, err)
	}
	if err := s.q.SetFileReady(r.Context(), f.ID); err != nil {
		return err
	}
	return reply(w, http.StatusOK, fileInfo{f.ID, f.Name, f.ContentType})
}

// getFile is open to everyone signed in to the branch. Ids are random, so people can only
// open files that a lesson has shown them. What a learner hands in is only for that learner and
// the people who can edit the course.
func (s *server) getFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.file(r, u)
	if err != nil {
		return err
	}
	if !f.Ready {
		return errNotFound
	}
	if f.CourseID != nil && f.UploadedBy != u.ID {
		c, err := s.q.CourseInBranch(r.Context(), store.CourseInBranchParams{ID: *f.CourseID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		if !mayEdit(u, c) {
			return errNotFound
		}
	}
	h := w.Header()
	h.Set("Cache-Control", "private, max-age=86400")
	// Lets our own pages show PDF files, and stops a file from running anything.
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; style-src 'unsafe-inline'; img-src 'self'; media-src 'self'; object-src 'self'")
	// Large files may take longer than ordinary answers.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Hour))
	return s.storage.Serve(w, r, f)
}
