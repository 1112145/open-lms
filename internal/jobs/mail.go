package jobs

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

type Message struct {
	To, Subject, Body string
	File              *Attachment
}

type Attachment struct {
	Name, Type string
	Content    []byte
}

type SendFunc func(context.Context, Message) error

// pick returns the text in the language of the reader.
func pick(locale, en, vi string) string {
	if locale == "vi" {
		return vi
	}
	return en
}

func hello(locale, name string) string { return pick(locale, "Hello ", "Chào ") + name + ",\n\n" }

func day(t time.Time, loc *time.Location, locale string) string {
	return t.In(loc).Format(pick(locale, "2 January 2006", "02/01/2006"))
}

func passwordEmail(u store.User, link string, invite bool) Message {
	m := Message{To: u.Email, Subject: pick(u.Locale, "Reset your password", "Đặt lại mật khẩu")}
	if invite {
		m.Subject = pick(u.Locale, "You have been invited to the training system", "Bạn được mời tham gia hệ thống đào tạo")
		m.Body = hello(u.Locale, u.Name) + pick(u.Locale,
			"An account on the training system has been created for you. Choose a password to get started. This link works for 7 days:",
			"Bạn đã có tài khoản trên hệ thống đào tạo. Hãy chọn mật khẩu để bắt đầu. Liên kết này dùng được trong 7 ngày:") +
			"\n\n" + link + "\n"
		return m
	}
	m.Body = hello(u.Locale, u.Name) + pick(u.Locale,
		"Open this link to choose a new password. It works for 1 hour:",
		"Hãy mở liên kết này để chọn mật khẩu mới. Liên kết dùng được trong 1 giờ:") +
		"\n\n" + link + "\n\n" + pick(u.Locale,
		"If you did not ask for this, you can ignore this email.",
		"Nếu bạn không yêu cầu việc này, hãy bỏ qua email.") + "\n"
	return m
}

// assignmentEmail also names the courses that have to be completed first.
func assignmentEmail(a store.AssignmentEmailRow, first []enroll.Course, site string, loc *time.Location) Message {
	m := Message{To: a.Email, Subject: pick(a.Locale, "You have a new course: ", "Bạn có khóa học mới: ") + a.Title}
	text := fmt.Sprintf(pick(a.Locale, "The course \"%s\" has been assigned to you.", "Bạn được giao khóa học \"%s\"."), a.Title)
	if a.RenewBefore != nil {
		m.Subject = pick(a.Locale, "Renew your certificate: ", "Gia hạn chứng chỉ: ") + a.Title
		text = pick(a.Locale, "Your certificate for the course \"%s\" expires on %s. Take the course again to renew it.",
			"Chứng chỉ khóa học \"%s\" của bạn hết hạn ngày %s. Hãy học lại khóa học để gia hạn.")
		if a.RenewBefore.Before(time.Now()) {
			text = pick(a.Locale, "Your certificate for the course \"%s\" expired on %s. Take the course again to renew it.",
				"Chứng chỉ khóa học \"%s\" của bạn đã hết hạn ngày %s. Hãy học lại khóa học để gia hạn.")
		}
		text = fmt.Sprintf(text, a.Title, day(*a.RenewBefore, loc, a.Locale))
	}
	m.Body = hello(a.Locale, a.Name) + text + "\n\n"
	if a.DueAt != nil {
		m.Body += dueText(a.Locale, *a.DueAt, loc)
	}
	start := a.CourseID
	if len(first) > 0 {
		m.Body += pick(a.Locale, "Complete these courses first:", "Bạn cần hoàn thành các khóa học này trước:") + "\n\n"
		for _, c := range first {
			m.Body += "- " + c.Title + "\n"
		}
		m.Body += "\n"
		start = first[0].ID
	}
	m.Body += pick(a.Locale, "Start here:", "Bắt đầu học tại đây:") + fmt.Sprintf("\n\n%s/learn/%d\n", site, start)
	return m
}

func dueText(locale string, due time.Time, loc *time.Location) string {
	return fmt.Sprintf(pick(locale, "Please complete it by %s.", "Hạn hoàn thành: %s."), day(due, loc, locale)) + "\n\n"
}

func pathEmail(p store.PathEmailRow, site string, loc *time.Location) Message {
	m := Message{To: p.Email, Subject: pick(p.Locale, "You have a new learning path: ", "Bạn có lộ trình học mới: ") + p.Path}
	m.Body = hello(p.Locale, p.Name) +
		fmt.Sprintf(pick(p.Locale, "The learning path \"%s\" has been assigned to you.", "Bạn được giao lộ trình học \"%s\"."), p.Path) + "\n\n"
	if p.DueAt != nil {
		m.Body += dueText(p.Locale, *p.DueAt, loc)
	}
	if len(p.Courses) > 0 {
		m.Body += pick(p.Locale, "Courses to complete:", "Các khóa học cần hoàn thành:") + "\n\n"
		for i, title := range p.Courses {
			m.Body += fmt.Sprintf("%d. %s\n", i+1, title)
		}
		m.Body += "\n"
	}
	m.Body += pick(p.Locale, "Start here:", "Bắt đầu học tại đây:") + "\n\n" + site + "/\n"
	return m
}

func reminderEmail(to store.ContactRow, courses []store.DueCoursesRow, site string, now time.Time, loc *time.Location) Message {
	var overdue, soon strings.Builder
	for _, c := range courses {
		part := &soon
		if c.DueAt.Before(now) {
			part = &overdue
		}
		fmt.Fprintf(part, "- %s, %s %s\n  %s/learn/%d\n", c.Title, pick(to.Locale, "due", "hạn"), day(c.DueAt, loc, to.Locale), site, c.ID)
	}
	m := Message{To: to.Email, Subject: pick(to.Locale, "Your courses are due soon", "Khóa học của bạn sắp đến hạn"), Body: hello(to.Locale, to.Name)}
	if overdue.Len() > 0 {
		m.Subject = pick(to.Locale, "You have overdue courses", "Bạn có khóa học đã quá hạn")
		m.Body += pick(to.Locale, "These courses are overdue:", "Các khóa học đã quá hạn:") + "\n\n" + overdue.String()
	}
	if overdue.Len() > 0 && soon.Len() > 0 {
		m.Body += "\n"
	}
	if soon.Len() > 0 {
		m.Body += pick(to.Locale, "These courses are due soon:", "Các khóa học sắp đến hạn:") + "\n\n" + soon.String()
	}
	return m
}

func overdueEmail(to store.ContactRow, courses []store.OverdueInTeamRow, site string, loc *time.Location) Message {
	const shown = 100
	var list strings.Builder
	for i, c := range courses {
		if i == shown {
			fmt.Fprintf(&list, pick(to.Locale, "- and %d more\n", "- và %d mục khác\n"), len(courses)-shown)
			break
		}
		fmt.Fprintf(&list, "- %s: %s, %s %s\n", c.Name, c.Title, pick(to.Locale, "due", "hạn"), day(c.DueAt, loc, to.Locale))
	}
	return Message{To: to.Email, Subject: pick(to.Locale, "Overdue courses in your team", "Khóa học quá hạn trong đội của bạn"),
		Body: hello(to.Locale, to.Name) +
			pick(to.Locale, "People who report to you have overdue courses:", "Những người báo cáo cho bạn có khóa học đã quá hạn:") +
			"\n\n" + list.String() + "\n" +
			pick(to.Locale, "See the progress of your team here:", "Xem tiến độ của cả đội tại đây:") + "\n\n" + site + "/team\n"}
}

// SMTP returns a sender. It uses TLS on port 465, and otherwise STARTTLS when the server
// offers it. Go refuses to send the password over an unencrypted connection.
func SMTP(c config.SMTP) SendFunc {
	return func(ctx context.Context, m Message) error {
		data := encode(c.From, m, time.Now())
		// A slow connection has to manage 100 kB per second.
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second+time.Duration(len(data))*10*time.Microsecond)
		defer cancel()
		addr := net.JoinHostPort(c.Host, c.Port)
		tlsConfig := &tls.Config{ServerName: c.Host}
		var conn net.Conn
		var err error
		if c.Port == "465" {
			conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", addr)
		} else {
			conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		}
		if err != nil {
			return fmt.Errorf("connect to mail server: %w", err)
		}
		defer conn.Close()
		deadline, _ := ctx.Deadline()
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
		s, err := smtp.NewClient(conn, c.Host)
		if err != nil {
			return err
		}
		if ok, _ := s.Extension("STARTTLS"); ok && c.Port != "465" {
			if err := s.StartTLS(tlsConfig); err != nil {
				return err
			}
		}
		if c.Username != "" {
			if err := s.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
				return err
			}
		}
		if err := s.Mail(c.From); err != nil {
			return err
		}
		if err := s.Rcpt(m.To); err != nil {
			return err
		}
		w, err := s.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		// The server has accepted the message. Failing now would send it twice.
		_ = s.Quit()
		return nil
	}
}

func encode(from string, m Message, now time.Time) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n", from, m.To,
		mime.BEncoding.Encode("utf-8", m.Subject), now.Format(time.RFC1123Z))
	const text = "text/plain; charset=utf-8"
	if m.File == nil {
		b.WriteString("Content-Type: " + text + "\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		writeBase64(&b, []byte(m.Body))
		return b.Bytes()
	}
	parts := multipart.NewWriter(&b)
	b.WriteString("Content-Type: multipart/mixed; boundary=" + parts.Boundary() + "\r\n\r\n")
	// Writing to a buffer never fails.
	w, _ := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {text}, "Content-Transfer-Encoding": {"base64"}})
	writeBase64(w, []byte(m.Body))
	w, _ = parts.CreatePart(textproto.MIMEHeader{"Content-Type": {m.File.Type}, "Content-Transfer-Encoding": {"base64"},
		"Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": m.File.Name})}})
	writeBase64(w, m.File.Content)
	_ = parts.Close()
	return b.Bytes()
}

// writeBase64 writes lines of 76 characters, the most that emails may have.
func writeBase64(w io.Writer, content []byte) {
	for line := range slices.Chunk(content, 57) {
		_, _ = io.WriteString(w, base64.StdEncoding.EncodeToString(line)+"\r\n")
	}
}
