package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/quizfile"
	"github.com/1112145/open-lms/internal/sheet"
)

type importedQuestion struct {
	// ID is 0 for a question that is not in the question bank yet.
	ID  int64 `json:"id"`
	Row int   `json:"row"`
	quiz.Question
}

// importQuestions adds the questions in a file to the question bank. With ?preview=1 it only
// reports what would happen. Questions with problems are left out, because files from other
// systems often have kinds of questions that do not exist here. Questions that are already in the
// bank are not added again, so a corrected file can be imported once more.
func (s *server) importQuestions(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return errTooLarge
	}
	file, err := quizfile.Read(b, quiz.MaxQuestions)
	switch {
	case errors.Is(err, quizfile.ErrNone):
		return errNoQuestions
	case errors.Is(err, quizfile.ErrMany):
		return errManyQuestions
	case err != nil:
		return errBadFile
	}
	out := struct {
		Format    string             `json:"format"`
		Questions []importedQuestion `json:"questions"`
		Problems  []quizfile.Problem `json:"problems"`
		Saved     bool               `json:"saved"`
	}{Format: file.Format, Questions: []importedQuestion{}, Problems: file.Problems, Saved: r.URL.Query().Get("preview") == ""}
	if out.Problems == nil {
		out.Problems = []quizfile.Problem{}
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.LockCourse(r.Context(), c.ID); err != nil {
			return err
		}
		bank, err := courseQuestions(r.Context(), q, c.ID)
		if err != nil {
			return err
		}
		known := map[string]int64{}
		for _, item := range bank {
			key, err := json.Marshal(item.Question)
			if err != nil {
				return err
			}
			known[string(key)] = item.ID
		}
		var contents [][]byte
		for _, found := range file.Questions {
			content, err := json.Marshal(found.Question)
			if err != nil {
				return err
			}
			item := importedQuestion{known[string(content)], found.Row, found.Question}
			if item.ID == 0 {
				contents = append(contents, content)
			}
			out.Questions = append(out.Questions, item)
		}
		if len(bank)+len(contents) > quiz.MaxQuestions {
			return errManyQuestions
		}
		if !out.Saved || len(contents) == 0 {
			return nil
		}
		ids, err := q.CreateQuestions(r.Context(), store.CreateQuestionsParams{CourseID: c.ID, Contents: contents})
		if err != nil {
			return err
		}
		for i := range out.Questions {
			if item := &out.Questions[i]; item.ID == 0 {
				item.ID, ids = ids[0], ids[1:]
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) questionSample(w http.ResponseWriter, r *http.Request, u store.User) error {
	name := pick(u, []string{"questions"}, []string{"cau-hoi"})[0]
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
	w.Header().Set("Content-Type", sheet.ContentType("xlsx"))
	if err := quizfile.Sample(w, u.Locale == "vi"); err != nil {
		brokenDownload(r, err)
	}
	return nil
}
