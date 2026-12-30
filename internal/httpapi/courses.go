package httpapi

import (
	"context"
	"encoding/json"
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
	"github.com/1112145/open-lms/internal/openvod"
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
	return auth.Can(u, auth.EditAnyCourses) || auth.Can(u, auth.EditCourses) && c.OwnerID == u.ID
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
	// Lessons is how many the draft has.
	Lessons int32 `json:"lessons"`
	// Waiting is how much work there is to grade.
	Waiting int32 `json:"waiting"`
}

func (s *server) listCourses(w http.ResponseWriter, r *http.Request, u store.User) error {
	before, err := queryID(r, "before", math.MaxInt64)
	if err != nil {
		return err
	}
	var owner *int64
	if !auth.Can(u, auth.EditAnyCourses) {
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
		out.Courses = append(out.Courses, courseItem{c.ID, c.Title, c.Category, c.OwnerName, c.PublishedAt != nil, c.UpdatedAt, c.Lessons, waiting[c.ID]})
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
	// ContentType is the one of the file, if the lesson has a file.
	ContentType string `json:"content_type"`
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
	return s.replyCourse(w, r, c, u)
}

func (s *server) replyCourse(w http.ResponseWriter, r *http.Request, c store.Course, u store.User) error {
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
	review, err := s.q.NeedsReview(r.Context(), c.ID)
	if err != nil {
		return err
	}
	owner, err := s.q.UserNames(r.Context(), []int64{c.OwnerID})
	if err != nil {
		return err
	}
	linked, err := s.q.Translations(r.Context(), store.TranslationsParams{CourseID: c.ID, BranchID: u.BranchID, Viewer: u.ID, AllCourses: auth.Can(u, auth.EditAnyCourses)})
	if err != nil {
		return err
	}
	out := struct {
		NeedsReview  bool        `json:"needs_review"`
		Translations []courseRef `json:"translations"`
		ID           int64       `json:"id"`
		Title        string      `json:"title"`
		Description  string      `json:"description"`
		Category     string      `json:"category"`
		OwnerName    string      `json:"owner_name"`
		Ordered      bool        `json:"ordered"`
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
	}{review, []courseRef{}, c.ID, c.Title, c.Description, "", strings.Join(owner, ""), c.Ordered, c.CertificateID, c.ValidMonths, c.ReassignDays, []courseRef{}, c.DueDays,
		c.PublishedAt, c.PublishedAt == nil || c.UpdatedAt.After(*c.PublishedAt), waiting[c.ID], []chapterItem{}}
	for _, row := range linked {
		out.Translations = append(out.Translations, courseRef{row.ID, row.Title})
	}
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
				item.Lessons = append(item.Lessons, lessonItem{l.ID, l.Title, l.Kind, l.ContentType})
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
		if c.OwnerID != u.ID && !auth.Can(u, auth.EditAnyCourses) {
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
		if v, ok := visitorOf(r.Context()); ok {
			if err := q.AskForReview(r.Context(), store.AskForReviewParams{CourseID: id, Locale: v.User.Locale}); err != nil {
				return err
			}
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
		if review, err := q.NeedsReview(ctx, c.ID); err != nil {
			return err
		} else if review {
			return errReview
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
	if !ok || !slices.Contains([]string{"page", "file", "embed", "quiz", "survey", "assignment", "scorm", "lti", "cmi5"}, in.Kind) {
		return errInvalid
	}
	if in.Kind == "cmi5" || in.Kind == "lti" {
		main, err := s.q.MainBranchID(r.Context())
		if err != nil {
			return err
		}
		if main != u.BranchID || in.Kind == "cmi5" && s.cfg.Catapult.URL == "" || in.Kind == "lti" && s.cfg.LTI.Key == nil {
			return errInvalid
		}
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
		PlayerURL  string           `json:"player_url,omitempty"`
		File       *fileInfo        `json:"file"`
		MustPlay   bool             `json:"must_play"`
		Quiz       *quiz.Settings   `json:"quiz"`
		Survey     *survey.Settings `json:"survey"`
		Assignment *task            `json:"assignment"`
		recording
	}{ID: l.ID, Title: l.Title, Kind: l.Kind, Body: l.Body, URL: l.Url, MustPlay: l.MustPlay}
	if out.PlayerURL, err = s.playerURL(r.Context(), u, l.Kind, l.Url); err != nil {
		return err
	}
	var settings any
	switch l.Kind {
	case "file":
		settings = &out.recording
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
		info := s.fileInfo(f)
		out.File = &info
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
		recording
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
	case l.Kind == "cmi5":
		if !unitID(in.URL) {
			return errInvalid
		}
		update.Url = in.URL
	case l.Kind == "embed" && in.URL != "":
		domain, err := s.q.Domain(r.Context(), u.BranchID)
		if err != nil {
			return err
		}
		own, _ := url.Parse(s.cfg.BaseURL)
		if update.Url, ok = content.EmbedURL(in.URL, own.Host, domain, r.Host); !ok {
			return errBadURL
		}
		library, err := s.videoLibrary(r.Context(), u.BranchID)
		if err != nil {
			return err
		}
		if video, ok := openvod.Address(library, update.Url); ok {
			update.Url = video
		} else if openvod.NeedsToken(update.Url) {
			return errVideosOff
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
	case (l.Kind == "file" || l.Kind == "scorm") && in.FileID != nil:
		f, err := s.q.FileInBranch(r.Context(), store.FileInBranchParams{ID: *in.FileID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		if !f.Ready {
			return errInvalid
		}
		update.FileID = &f.ID
		if l.Kind == "scorm" {
			if err := s.importSCORM(r, f); err != nil {
				return err
			}
			break
		}
		update.MustPlay = in.MustPlay && (strings.HasPrefix(f.ContentType, "video/") || strings.HasPrefix(f.ContentType, "audio/"))
		if in.Subtitles != nil {
			if err := s.checkSubtitles(r, u, in.Subtitles); err != nil {
				return err
			}
			if settings, err = json.Marshal(in.recording); err != nil {
				return err
			}
		}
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
		case settings != nil || (l.Kind == "file" && !equal(l.FileID, update.FileID)):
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
