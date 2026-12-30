package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/microcosm-cc/bluemonday"

	"github.com/1112145/open-lms/internal/authoring"
	"github.com/1112145/open-lms/internal/content"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/survey"
)

var errModel = apiError{http.StatusBadGateway, "model_failed"}
var errReview = apiError{http.StatusConflict, "review_required"}

func aiError(err error) error {
	if errors.Is(err, authoring.ErrSize) {
		return errTooLarge
	}
	if errors.Is(err, authoring.ErrFile) {
		return errBadFile
	}
	return errModel
}

func (s *server) model(w http.ResponseWriter, r *http.Request, u store.User) (authoring.Model, error) {
	if s.cfg.AIURL == "" {
		return authoring.Model{}, errNotFound
	}
	branch, err := s.q.BranchBySlug(r.Context(), s.cfg.AIBranch)
	if err != nil {
		return authoring.Model{}, err
	}
	if branch != u.BranchID {
		return authoring.Model{}, errNotFound
	}
	key := strconv.FormatInt(u.ID, 10)
	if !s.aiRequests.Allow(key) {
		return authoring.Model{}, errRateLimited
	}
	s.aiRequests.Add(key)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(100 * time.Second))
	return authoring.Model{URL: s.cfg.AIURL, Key: s.cfg.AIKey, Name: s.cfg.AIModel}, nil
}

type courseDraft struct {
	title, description string
	ordered            bool
	chapters           []store.ListChaptersRow
	lessons            []store.Lesson
	questions          []question
}

// addQuiz ends the course with a quiz about it.
func (d *courseDraft) addQuiz(lang string, questions []quiz.Question) {
	settings := quiz.Settings{PassScore: 80, Shuffle: true}
	for i, q := range questions {
		// saveDraft replaces these numbers.
		id := int64(i + 1)
		settings.QuestionIDs = append(settings.QuestionIDs, id)
		d.questions = append(d.questions, question{id, q})
	}
	title := "Knowledge check"
	if lang == "vi" {
		title = "Kiểm tra kiến thức"
	}
	b, _ := json.Marshal(settings)
	d.lessons = append(d.lessons, store.Lesson{Title: title, Kind: "quiz", Settings: b})
}

func (s *server) generateCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	model, err := s.model(w, r, u)
	if err != nil {
		return err
	}
	lang := r.URL.Query().Get("locale")
	if !validLocale(lang) {
		return errInvalid
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return errTooLarge
	}
	doc, err := authoring.Document(raw)
	if err != nil {
		return aiError(err)
	}
	var result struct {
		Title, Description string
		Lessons            []struct{ Title, Text string }
		Questions          []quiz.Question
	}
	prompt := `Draft a short staff training course in the requested language using only the document. Return JSON {"title":"...","description":"...","lessons":[{"title":"...","text":"plain text"}],"questions":[{"type":"single","prompt":"...","options":["...","..."],"correct":[0]}]}. Use 1 to 8 lessons and 1 to 10 multiple-choice questions with a single zero-based correct option. Titles must have at most 200 characters.`
	if err := model.Generate(r.Context(), prompt, map[string]string{"language": lang, "document": doc}, &result); err != nil {
		return aiError(err)
	}
	if len(result.Lessons) < 1 || len(result.Lessons) > 8 || len(result.Questions) < 1 || len(result.Questions) > 10 {
		return errModel
	}
	d := courseDraft{title: result.Title, description: result.Description, ordered: true, chapters: []store.ListChaptersRow{{Title: result.Title}}}
	for _, item := range result.Lessons {
		if strings.TrimSpace(item.Text) == "" || len(item.Text) > 100000 {
			return errModel
		}
		body := "<p>" + strings.ReplaceAll(html.EscapeString(item.Text), "\n", "<br>") + "</p>"
		d.lessons = append(d.lessons, store.Lesson{Title: item.Title, Body: body, Kind: "page"})
	}
	for _, q := range result.Questions {
		if q.Type != quiz.Single {
			return errModel
		}
	}
	d.addQuiz(lang, result.Questions)
	id, err := s.saveDraft(r.Context(), u, d, nil, lang)
	if err != nil {
		return err
	}
	return reply(w, 201, map[string]int64{"id": id})
}

func (s *server) translateCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	lang := r.URL.Query().Get("locale")
	if !validLocale(lang) {
		return errInvalid
	}
	model, err := s.model(w, r, u)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	d := courseDraft{title: c.Title, description: c.Description, ordered: c.Ordered}
	if d.chapters, err = s.q.ListChapters(ctx, c.ID); err != nil {
		return err
	}
	if d.lessons, err = s.q.DraftContent(ctx, c.ID); err != nil {
		return err
	}
	if d.questions, err = courseQuestions(ctx, s.q, c.ID); err != nil {
		return err
	}
	var texts authoring.Texts
	texts.Add(&d.title, &d.description)
	for i := range d.chapters {
		texts.Add(&d.chapters[i].Title)
	}
	for i := range d.questions {
		q := &d.questions[i]
		texts.Add(&q.Prompt)
		texts.List(q.Options)
		texts.List(q.Matches)
		for _, answers := range q.Accepted {
			texts.List(answers)
		}
	}
	surveys := map[int]*survey.Settings{}
	for i := range d.lessons {
		l := &d.lessons[i]
		texts.Add(&l.Title)
		if err := texts.HTML(&l.Body); err != nil {
			return err
		}
		if l.Kind == "survey" && l.Settings != nil {
			var settings survey.Settings
			if err := json.Unmarshal(l.Settings, &settings); err != nil {
				return err
			}
			for j := range settings.Questions {
				texts.Add(&settings.Questions[j].Prompt)
				texts.List(settings.Questions[j].Options)
			}
			surveys[i] = &settings
		}
	}
	if err := texts.Translate(ctx, model, lang); err != nil {
		return aiError(err)
	}
	for i, settings := range surveys {
		clean, err := settings.Clean()
		if err != nil {
			return errModel
		}
		d.lessons[i].Settings, _ = json.Marshal(clean)
	}
	id, err := s.saveDraft(ctx, u, d, &c.ID, lang)
	if err != nil {
		return err
	}
	return reply(w, 201, map[string]int64{"id": id})
}

// Drafts are saved atomically after model calls finish. No enrollments,
// certificates or release settings are inherited from a source course.
func (s *server) saveDraft(ctx context.Context, u store.User, d courseDraft, source *int64, lang string) (id int64, err error) {
	title, ok := cleanName(d.title)
	if !ok || utf8.RuneCountInString(d.description) > 5000 {
		return 0, errModel
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		id, err = q.CreateCourse(ctx, store.CreateCourseParams{BranchID: u.BranchID, OwnerID: u.ID, Title: title})
		if err != nil {
			return err
		}
		if err = q.UpdateCourse(ctx, store.UpdateCourseParams{ID: id, Title: title, Description: d.description, Ordered: d.ordered, Requires: []int64{}}); err != nil {
			return err
		}
		if err = q.Authored(ctx, store.AuthoredParams{CourseID: id, SourceID: source, Locale: lang}); err != nil {
			return err
		}
		chapters, questions := map[int64]int64{}, map[int64]int64{}
		for i, ch := range d.chapters {
			name, ok := cleanName(ch.Title)
			if !ok {
				return errModel
			}
			chapters[ch.ID], err = q.CreateChapter(ctx, store.CreateChapterParams{CourseID: id, Position: int32(i), Title: name})
			if err != nil {
				return err
			}
		}
		for _, item := range d.questions {
			clean, err := item.Clean()
			if err != nil {
				return errModel
			}
			b, _ := json.Marshal(clean)
			questions[item.ID], err = q.CreateQuestion(ctx, store.CreateQuestionParams{CourseID: id, Content: b})
			if err != nil {
				return err
			}
		}
		for _, l := range d.lessons {
			name, ok := cleanName(l.Title)
			if !ok {
				return errModel
			}
			newID, err := q.CreateLesson(ctx, store.CreateLessonParams{CourseID: id, ChapterID: chapters[l.ChapterID], Title: name, Kind: l.Kind})
			if err != nil {
				return err
			}
			_, err = q.UpdateLesson(ctx, store.UpdateLessonParams{CourseID: id, ID: newID, Title: name, Body: content.CleanHTML(l.Body), Url: l.Url, MustPlay: l.MustPlay, FileID: l.FileID})
			if err != nil {
				return err
			}
			if l.Settings == nil {
				continue
			}
			if l.Kind == "quiz" {
				var settings quiz.Settings
				if err = json.Unmarshal(l.Settings, &settings); err != nil {
					return err
				}
				for i, old := range settings.QuestionIDs {
					if questions[old] == 0 {
						return errInvalid
					}
					settings.QuestionIDs[i] = questions[old]
				}
				l.Settings, _ = json.Marshal(settings)
			}
			if err = q.SetLessonSettings(ctx, store.SetLessonSettingsParams{ID: newID, CourseID: id, Settings: l.Settings}); err != nil {
				return err
			}
		}
		return logEvent(ctx, q, u, "course.drafted", title, details{"source": source, "locale": lang})
	})
	return id, err
}

func (s *server) reviewCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.ReviewDraft(r.Context(), store.ReviewDraftParams{CourseID: c.ID, Reviewer: u.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return logEvent(r.Context(), q, u, "course.reviewed", c.Title, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

var plain = bluemonday.StrictPolicy()

// Only the text of the open, published lesson is provided. The learner
// receives an exact quote, and the server supplies the citation itself.
func (s *server) tutor(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, l, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	in, err := decode[struct{ Question string }](r)
	if err != nil || strings.TrimSpace(in.Question) == "" || len(in.Question) > 3000 {
		return errInvalid
	}
	model, err := s.model(w, r, u)
	if err != nil {
		return err
	}
	lesson, err := s.q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: l.ID})
	if err != nil {
		return err
	}
	text := strings.TrimSpace(html.UnescapeString(plain.Sanitize(lesson.Body)))
	var result struct{ Answer, Quote string }
	if text != "" {
		err = model.Generate(r.Context(), `Answer the question in the user's language from the lesson alone. Return JSON {"answer":"brief explanation","quote":"exact supporting excerpt copied verbatim from the lesson"}. When unsupported, return both fields empty.`, map[string]string{"lesson": text, "question": in.Question}, &result)
		if err != nil {
			return aiError(err)
		}
	}
	if strings.TrimSpace(result.Quote) == "" || !strings.Contains(text, result.Quote) || len(result.Answer) > 8000 {
		result.Answer = ""
		result.Quote = ""
	}
	return reply(w, 200, map[string]any{"answer": result.Answer, "quote": result.Quote, "lesson": courseRef{l.ID, l.Title}})
}
