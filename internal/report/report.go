// Package report makes lists of who completed what, for downloads and for emails.
package report

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/sheet"
)

// batch is how many rows are read from the database at once.
const batch = 5000

// Reader is the person whom a report is for.
type Reader struct {
	Locale   string
	Location *time.Location
}

func (r Reader) pick(en, vi []string) []string {
	if r.Locale == "vi" {
		return vi
	}
	return en
}

func (r Reader) day(t *time.Time) any {
	if t == nil {
		return ""
	}
	return t.In(r.Location)
}

// Totals count the rows of a report.
type Totals struct{ Rows, Completed, Overdue, Expired int }

// Write writes a report and closes the file. The first rows have been read before, so that a
// failing query shows before any part of the file is sent.
type Write func(*sheet.Writer) (Totals, error)

// each reads one batch after the other and adds all rows.
func each[T any](rows []T, next func(last T) ([]T, error), add func(T) error) error {
	for {
		for _, row := range rows {
			if err := add(row); err != nil {
				return err
			}
		}
		if len(rows) < batch {
			return nil
		}
		var err error
		if rows, err = next(rows[len(rows)-1]); err != nil {
			return err
		}
	}
}

// Progress has a row for each person and course.
func Progress(ctx context.Context, q *store.Queries, to Reader, p store.ExportEnrollmentsParams) (Write, error) {
	p.MaxRows = batch
	first, err := q.ExportEnrollments(ctx, p)
	if err != nil {
		return nil, err
	}
	next := func(last store.ExportEnrollmentsRow) ([]store.ExportEnrollmentsRow, error) {
		p.AfterUser, p.AfterCourse = last.UserID, last.CourseID
		return q.ExportEnrollments(ctx, p)
	}
	states := to.pick([]string{"Not started", "In progress", "Completed", "Overdue", "Waiting for a grade"},
		[]string{"Chưa học", "Đang học", "Đã hoàn thành", "Quá hạn", "Chờ chấm bài"})
	return func(out *sheet.Writer) (t Totals, err error) {
		if err := out.Widths(26, 30, 40, 18, 12, 18, 12, 12, 18); err != nil {
			return t, err
		}
		if err := out.Row(to.pick(
			[]string{"Name", "Email", "Course", "Lessons completed", "Lessons", "Status", "Assigned", "Due", "Completed"},
			[]string{"Họ tên", "Email", "Khóa học", "Bài đã học", "Tổng số bài", "Trạng thái", "Ngày giao", "Hạn", "Ngày hoàn thành"})); err != nil {
			return t, err
		}
		err = each(first, next, func(e store.ExportEnrollmentsRow) error {
			t.Rows++
			state := states[1]
			switch {
			case e.CompletedAt != nil:
				state = states[2]
				t.Completed++
			case e.HandedIn:
				state = states[4]
			case e.DueAt != nil && e.DueAt.Before(time.Now()):
				state = states[3]
				t.Overdue++
			case e.LessonsDone == 0:
				state = states[0]
			}
			return out.Row(e.Name, e.Email, e.Course, e.LessonsDone, e.LessonCount, state, to.day(&e.AssignedAt), to.day(e.DueAt), to.day(e.CompletedAt))
		})
		if err != nil {
			return t, err
		}
		return t, out.Close()
	}, nil
}

// Certificates has a row for the latest certificate of each person and course.
func Certificates(ctx context.Context, q *store.Queries, to Reader, p store.ExportCertificatesParams) (Write, error) {
	p.MaxRows = batch
	first, err := q.ExportCertificates(ctx, p)
	if err != nil {
		return nil, err
	}
	next := func(last store.ExportCertificatesRow) ([]store.ExportCertificatesRow, error) {
		p.AfterUser, p.AfterCourse = last.UserID, last.CourseID
		return q.ExportCertificates(ctx, p)
	}
	states := to.pick([]string{"Valid", "Expired"}, []string{"Còn hạn", "Hết hạn"})
	return func(out *sheet.Writer) (t Totals, err error) {
		if err := out.Widths(26, 30, 40, 18, 12, 12, 12); err != nil {
			return t, err
		}
		if err := out.Row(to.pick(
			[]string{"Name", "Email", "Course", "Certificate", "Issued", "Expires", "Status"},
			[]string{"Họ tên", "Email", "Khóa học", "Mã chứng chỉ", "Ngày cấp", "Hết hạn", "Trạng thái"})); err != nil {
			return t, err
		}
		err = each(first, next, func(c store.ExportCertificatesRow) error {
			t.Rows++
			state := states[0]
			if c.ExpiresAt != nil && !c.ExpiresAt.After(time.Now()) {
				state = states[1]
				t.Expired++
			}
			return out.Row(c.Name, c.Email, c.Course, c.Code, to.day(&c.IssuedAt), to.day(c.ExpiresAt), state)
		})
		if err != nil {
			return t, err
		}
		return t, out.Close()
	}, nil
}

// OnlyOwn limits instructors to their own courses.
func OnlyOwn(u store.User) *int64 {
	if auth.Role(u.Role).Can(auth.ViewReports) {
		return nil
	}
	return &u.ID
}

// Allowed reports whether someone may still have reports.
func Allowed(owner store.User) bool {
	return owner.DisabledAt == nil && auth.Role(owner.Role).Can(auth.EditCourses)
}

// Saved is a report that someone put together. It shows what this person, the owner, may see.
func Saved(ctx context.Context, q *store.Queries, to Reader, r store.Report, owner store.User, now time.Time) (Write, error) {
	var team []int64
	if r.ManagerID != nil {
		ids, err := q.TeamIDs(ctx, *r.ManagerID)
		if err != nil {
			return nil, err
		}
		// The list must not be nil, because the query then returns everyone.
		team = append([]int64{}, ids...)
	}
	// Whole days, because reports are not sent at exactly the same time each day.
	day := func(days int32) time.Time {
		y, m, d := now.In(to.Location).Date()
		return time.Date(y, m, d+int(days), 0, 0, 0, 0, to.Location)
	}
	if r.Content == "certificates" {
		p := store.ExportCertificatesParams{BranchID: r.BranchID, OwnerID: OnlyOwn(owner), CourseID: r.CourseID, PathID: r.PathID,
			UserIds: team, GroupID: r.GroupID, Status: r.Status}
		if r.Days != nil {
			p.ExpiresBefore = day(*r.Days + 1)
		}
		return Certificates(ctx, q, to, p)
	}
	p := store.ExportEnrollmentsParams{BranchID: r.BranchID, OwnerID: OnlyOwn(owner), CourseID: r.CourseID, PathID: r.PathID,
		UserIds: team, GroupID: r.GroupID, Status: r.Status, ActiveOnly: true}
	if r.Days != nil {
		since := day(-*r.Days)
		p.CompletedSince = &since
	}
	return Progress(ctx, q, to, p)
}

// FileName names the file after the report and the day.
func FileName(name, format string, now time.Time) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || unicode.IsControl(r) {
			return '-'
		}
		return r
	}, name)
	return name + " " + now.Format(time.DateOnly) + "." + format
}

// Next returns the first day on which a report is sent, starting with the given one. In months
// that are too short this is the last day.
func Next(every string, onDay int, from time.Time) time.Time {
	y, m, d := from.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	switch every {
	case "week":
		return day.AddDate(0, 0, (onDay-int(day.Weekday())+7)%7)
	case "month":
		in := func(m time.Month) time.Time {
			last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
			return time.Date(y, m, min(onDay, last), 0, 0, 0, 0, time.UTC)
		}
		if next := in(m); !next.Before(day) {
			return next
		}
		return in(m + 1)
	}
	return day
}
