package jobs

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"time"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

type Message struct {
	To, Subject, Body string
}

type SendFunc func(context.Context, Message) error

func passwordEmail(u store.User, link string, invite bool) Message {
	var subject, body string
	switch {
	case u.Locale == "vi" && invite:
		subject = "Bạn được mời tham gia hệ thống đào tạo"
		body = "Chào %s,\n\nBạn đã có tài khoản trên hệ thống đào tạo. Hãy chọn mật khẩu để bắt đầu. Liên kết này dùng được trong 7 ngày:\n\n%s\n"
	case u.Locale == "vi":
		subject = "Đặt lại mật khẩu"
		body = "Chào %s,\n\nHãy mở liên kết này để chọn mật khẩu mới. Liên kết dùng được trong 1 giờ:\n\n%s\n\nNếu bạn không yêu cầu việc này, hãy bỏ qua email.\n"
	case invite:
		subject = "You have been invited to the training system"
		body = "Hello %s,\n\nAn account on the training system has been created for you. Choose a password to get started. This link works for 7 days:\n\n%s\n"
	default:
		subject = "Reset your password"
		body = "Hello %s,\n\nOpen this link to choose a new password. It works for 1 hour:\n\n%s\n\nIf you did not ask for this, you can ignore this email.\n"
	}
	return Message{To: u.Email, Subject: subject, Body: fmt.Sprintf(body, u.Name, link)}
}

func assignmentEmail(a store.AssignmentEmailRow, baseURL string, loc *time.Location) Message {
	link := fmt.Sprintf("%s/learn/%d", baseURL, a.CourseID)
	due := ""
	if a.Locale == "vi" {
		if a.DueAt != nil {
			due = "Hạn hoàn thành: " + a.DueAt.In(loc).Format("02/01/2006") + ".\n\n"
		}
		return Message{To: a.Email, Subject: "Bạn có khóa học mới: " + a.Title,
			Body: fmt.Sprintf("Chào %s,\n\nBạn được giao khóa học \"%s\".\n\n%sBắt đầu học tại đây:\n\n%s\n", a.Name, a.Title, due, link)}
	}
	if a.DueAt != nil {
		due = "Please complete it by " + a.DueAt.In(loc).Format("2 January 2006") + ".\n\n"
	}
	return Message{To: a.Email, Subject: "You have a new course: " + a.Title,
		Body: fmt.Sprintf("Hello %s,\n\nThe course \"%s\" has been assigned to you.\n\n%sStart here:\n\n%s\n", a.Name, a.Title, due, link)}
}

// SMTP returns a sender. It uses TLS on port 465, and otherwise STARTTLS when the server
// offers it. Go refuses to send the password over an unencrypted connection.
func SMTP(c config.SMTP) SendFunc {
	return func(ctx context.Context, m Message) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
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
		if _, err := w.Write(encode(c.From, m, time.Now())); err != nil {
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
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", from, m.To,
		mime.BEncoding.Encode("utf-8", m.Subject), now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	body := base64.StdEncoding.EncodeToString([]byte(m.Body))
	for len(body) > 76 {
		b.WriteString(body[:76] + "\r\n")
		body = body[76:]
	}
	b.WriteString(body + "\r\n")
	return b.Bytes()
}
