package httpapi

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/internal/sheet"
)

const maxImport = 5000

// Column titles and values are accepted in both languages, so an exported file can be
// imported again.
var (
	importColumns = map[string]string{
		"name": "name", "full name": "name", "họ tên": "name", "họ và tên": "name",
		"email": "email", "role": "role", "vai trò": "role",
		"language": "locale", "ngôn ngữ": "locale", "groups": "groups", "group": "groups", "nhóm": "groups",
	}
	importRoles = map[string]auth.Role{
		"": auth.Learner, "learner": auth.Learner, "học viên": auth.Learner,
		"instructor": auth.Instructor, "giảng viên": auth.Instructor,
		"admin": auth.Admin, "administrator": auth.Admin, "quản trị viên": auth.Admin,
	}
	importLocales = map[string]string{"en": "en", "english": "en", "tiếng anh": "en", "vi": "vi", "vietnamese": "vi", "tiếng việt": "vi"}
)

type importRow struct {
	name, email, locale string
	role                auth.Role
	groups              []string
}

type importProblem struct {
	// Row is the number shown in Excel.
	Row   int    `json:"row"`
	Error string `json:"error"`
	Value string `json:"value"`
}

func parseImport(rows [][]string, fallbackLocale string) ([]importRow, []importProblem, error) {
	if len(rows) < 2 {
		return nil, nil, errBadFile
	}
	column := map[string]int{}
	for i, title := range rows[0] {
		if field, ok := importColumns[strings.ToLower(strings.TrimSpace(title))]; ok {
			column[field] = i
		}
	}
	if _, ok := column["name"]; !ok {
		return nil, nil, errBadFile
	}
	if _, ok := column["email"]; !ok {
		return nil, nil, errBadFile
	}
	var people []importRow
	problems := []importProblem{}
	seen := map[string]bool{}
	for i, row := range rows[1:] {
		get := func(field string) string {
			c, ok := column[field]
			if !ok || c >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[c])
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		problem := func(code, value string) {
			problems = append(problems, importProblem{i + 2, code, value})
		}
		p := importRow{locale: fallbackLocale}
		var ok bool
		if p.name, ok = cleanName(get("name")); !ok {
			problem("import_name", get("name"))
		}
		if p.email, ok = auth.NormalizeEmail(get("email")); !ok {
			problem("import_email", get("email"))
		} else if seen[p.email] {
			problem("import_duplicate", p.email)
		}
		seen[p.email] = true
		if p.role, ok = importRoles[strings.ToLower(get("role"))]; !ok {
			problem("import_role", get("role"))
		}
		if l := get("locale"); l != "" {
			if p.locale, ok = importLocales[strings.ToLower(l)]; !ok {
				problem("import_language", l)
			}
		}
		for name := range strings.SplitSeq(get("groups"), ";") {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if _, ok := cleanName(name); !ok {
				problem("import_group", name)
				continue
			}
			p.groups = append(p.groups, name)
		}
		people = append(people, p)
	}
	return people, problems, nil
}

// importUsers adds the people in a file. With ?preview=1 it only reports what would happen.
// Nothing is saved while the file has problems. People who already have an account are left
// as they are.
func (s *server) importUsers(w http.ResponseWriter, r *http.Request, u store.User) error {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return errTooLarge
	}
	rows, err := sheet.Read(b, maxImport+1)
	if err != nil {
		return errBadFile
	}
	people, problems, err := parseImport(rows, u.Locale)
	if err != nil {
		return err
	}
	ctx := r.Context()
	out := struct {
		New      int             `json:"new"`
		Existing int             `json:"existing"`
		Saved    bool            `json:"saved"`
		Problems []importProblem `json:"problems"`
	}{}
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		var emails []string
		for _, p := range people {
			emails = append(emails, p.email)
		}
		existing, err := q.ExistingUsers(ctx, emails)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, e := range existing {
			if e.BranchID != u.BranchID {
				problems = append(problems, importProblem{0, "email_taken", e.Email})
			}
			known[e.Email] = true
		}
		people = slices.DeleteFunc(people, func(p importRow) bool { return known[p.email] })
		out.New, out.Existing, out.Problems = len(people), len(known), problems
		if r.URL.Query().Get("preview") != "" || len(problems) > 0 || len(people) == 0 {
			return nil
		}
		return s.saveImport(r, q, tx, u, people)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return errEmailTaken
	}
	if err != nil {
		return err
	}
	out.Saved = r.URL.Query().Get("preview") == "" && len(problems) == 0
	return reply(w, http.StatusOK, out)
}

func (s *server) saveImport(r *http.Request, q *store.Queries, tx pgx.Tx, u store.User, people []importRow) error {
	ctx := r.Context()
	users := store.CreateUsersParams{BranchID: u.BranchID}
	var emails []river.InsertManyParams
	for _, p := range people {
		users.Emails = append(users.Emails, p.email)
		users.Names = append(users.Names, p.name)
		users.Roles = append(users.Roles, string(p.role))
		users.Locales = append(users.Locales, p.locale)
		emails = append(emails, river.InsertManyParams{Args: jobs.PasswordEmailArgs{Email: p.email, Invite: true}})
	}
	created, err := q.CreateUsers(ctx, users)
	if err != nil {
		return err
	}
	ids := map[string]int64{}
	for _, c := range created {
		ids[c.Email] = c.ID
	}
	members := map[string][]int64{}
	for _, p := range people {
		for _, g := range p.groups {
			members[g] = append(members[g], ids[p.email])
		}
	}
	var names []string
	for name := range members {
		names = append(names, name)
	}
	// A fixed order, so that two imports cannot wait for each other.
	slices.Sort(names)
	for _, name := range names {
		// This also locks the group.
		group, err := q.EnsureGroup(ctx, store.EnsureGroupParams{BranchID: u.BranchID, Name: name})
		if err != nil {
			return err
		}
		if err := enroll.In(tx, s.jobs).JoinGroup(ctx, group, unique(members[name])); err != nil {
			return err
		}
	}
	if _, err := s.jobs.InsertManyTx(ctx, tx, emails); err != nil {
		return err
	}
	return logEvent(ctx, q, u, "user.imported", "", affected(len(people), users.Names))
}

func (s *server) exportUsers(w http.ResponseWriter, r *http.Request, u store.User) error {
	p := store.ExportUsersParams{BranchID: u.BranchID, MaxRows: exportBatch}
	rows, err := s.q.ExportUsers(r.Context(), p)
	if err != nil {
		return err
	}
	out, err := download(w, r, "users")
	if err != nil {
		return err
	}
	if err := s.writeUsers(r, u, out, p, rows); err != nil {
		brokenDownload(r, err)
	}
	return nil
}

func (s *server) writeUsers(r *http.Request, u store.User, out *sheet.Writer, p store.ExportUsersParams, rows []store.ExportUsersRow) (err error) {
	if err := out.Row(pick(u, []string{"Name", "Email", "Role", "Language", "Groups", "Status"},
		[]string{"Họ tên", "Email", "Vai trò", "Ngôn ngữ", "Nhóm", "Trạng thái"})); err != nil {
		return err
	}
	status := pick(u, []string{"Active", "Disabled"}, []string{"Đang hoạt động", "Đã khóa"})
	for {
		for _, e := range rows {
			state := status[0]
			if e.DisabledAt != nil {
				state = status[1]
			}
			if err := out.Row(e.Name, e.Email, e.Role, e.Locale, e.Groups, state); err != nil {
				return err
			}
		}
		if len(rows) < exportBatch {
			return out.Close()
		}
		p.AfterID = rows[len(rows)-1].ID
		if rows, err = s.q.ExportUsers(r.Context(), p); err != nil {
			return err
		}
	}
}
