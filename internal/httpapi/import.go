package httpapi

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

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
		"manager": "manager", "quản lý": "manager",
	}
	importRoles = map[string]auth.Role{
		"": auth.Learner, "learner": auth.Learner, "học viên": auth.Learner,
		"instructor": auth.Instructor, "giảng viên": auth.Instructor,
		"admin": auth.Admin, "administrator": auth.Admin, "quản trị viên": auth.Admin,
	}
	importLocales = map[string]string{"en": "en", "english": "en", "tiếng anh": "en", "vi": "vi", "vietnamese": "vi", "tiếng việt": "vi"}
)

type importRow struct {
	// number is the one shown in Excel.
	number              int
	name, email, locale string
	role                auth.Role
	groups              []string
	// manager is an email address.
	manager string
}

type importProblem struct {
	// Row is 0 when the problem is not about one row.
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
		p := importRow{number: i + 2, locale: fallbackLocale}
		problem := func(code, value string) {
			problems = append(problems, importProblem{p.number, code, value})
		}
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
		if m := get("manager"); m != "" {
			if p.manager, ok = auth.NormalizeEmail(m); !ok {
				problem("import_manager", m)
			}
		}
		people = append(people, p)
	}
	return people, problems, nil
}

// checkManagers finds managers who do not exist, and people who would report to themselves
// through others. It also counts the people with an account who get another manager.
func checkManagers(people []importRow, users []store.ManagersRow) (changed int, problems []importProblem) {
	byID := map[int64]string{}
	canManage := map[string]bool{}
	for _, u := range users {
		byID[u.ID] = u.Email
		canManage[u.Email] = u.DisabledAt == nil
	}
	above := map[string]string{}
	for _, u := range users {
		if u.ManagerID != nil {
			above[u.Email] = byID[*u.ManagerID]
		}
	}
	known := maps.Clone(canManage)
	for _, p := range people {
		if _, ok := known[p.email]; !ok {
			canManage[p.email] = true
		}
	}
	for _, p := range people {
		if p.manager == "" {
			continue
		}
		if !canManage[p.manager] {
			problems = append(problems, importProblem{p.number, "import_manager", p.manager})
			continue
		}
		if _, ok := known[p.email]; ok && above[p.email] != p.manager {
			changed++
		}
		above[p.email] = p.manager
	}
	for _, p := range people {
		// A walk that takes more steps than there are people is in a circle without this person.
		for next, steps := p.manager, 0; next != "" && steps <= len(above); next, steps = above[next], steps+1 {
			if next == p.email {
				problems = append(problems, importProblem{p.number, "import_manager_loop", p.manager})
				break
			}
		}
	}
	return changed, problems
}

// importUsers adds the people in a file. With ?preview=1 it only reports what would happen.
// Nothing is saved while the file has problems. For people who already have an account, it only
// sets the manager.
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
		New      int `json:"new"`
		Existing int `json:"existing"`
		// Managers counts the existing people who get another manager.
		Managers int             `json:"managers"`
		Saved    bool            `json:"saved"`
		Problems []importProblem `json:"problems"`
	}{}
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		people, problems := slices.Clone(people), slices.Clone(problems)
		var emails []string
		managers := store.SetManagersParams{BranchID: u.BranchID}
		for _, p := range people {
			emails = append(emails, p.email)
			if p.manager != "" {
				managers.Emails = append(managers.Emails, p.email)
				managers.Managers = append(managers.Managers, p.manager)
			}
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
		if len(managers.Emails) > 0 {
			if _, err := q.LockActiveAdmins(ctx, u.BranchID); err != nil {
				return err
			}
			users, err := q.Managers(ctx, u.BranchID)
			if err != nil {
				return err
			}
			var more []importProblem
			out.Managers, more = checkManagers(people, users)
			problems = append(problems, more...)
			slices.SortStableFunc(problems, func(a, b importProblem) int { return a.Row - b.Row })
		}
		people = slices.DeleteFunc(people, func(p importRow) bool { return known[p.email] })
		out.New, out.Existing, out.Problems = len(people), len(known), problems
		if r.URL.Query().Get("preview") != "" || len(problems) > 0 {
			return nil
		}
		if len(people) > 0 {
			if err := saveImport(ctx, q, c, u, people); err != nil {
				return err
			}
		}
		changed, err := q.SetManagers(ctx, managers)
		if err != nil || out.Managers == 0 {
			return err
		}
		return logEvent(ctx, q, u, "user.managers_set", "", enroll.Affected(len(changed), changed))
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return errEmailTaken
	}
	if err != nil {
		return err
	}
	out.Saved = r.URL.Query().Get("preview") == "" && len(out.Problems) == 0
	return reply(w, http.StatusOK, out)
}

func saveImport(ctx context.Context, q *store.Queries, c *enroll.Changes, u store.User, people []importRow) error {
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
	for _, n := range created {
		ids[n.Email] = n.ID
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
		if _, err := c.JoinGroup(ctx, group, unique(members[name])); err != nil {
			return err
		}
	}
	c.UsersCreated(slices.Collect(maps.Values(ids)))
	if err := c.Queue(ctx, emails); err != nil {
		return err
	}
	return logEvent(ctx, q, u, "user.imported", "", enroll.Affected(len(people), users.Names))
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
	if err := out.Row(pick(u, []string{"Name", "Email", "Role", "Language", "Groups", "Manager", "Status"},
		[]string{"Họ tên", "Email", "Vai trò", "Ngôn ngữ", "Nhóm", "Quản lý", "Trạng thái"})); err != nil {
		return err
	}
	status := pick(u, []string{"Active", "Disabled"}, []string{"Đang hoạt động", "Đã khóa"})
	for {
		for _, e := range rows {
			state := status[0]
			if e.DisabledAt != nil {
				state = status[1]
			}
			if err := out.Row(e.Name, e.Email, e.Role, e.Locale, e.Groups, e.Manager, state); err != nil {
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
