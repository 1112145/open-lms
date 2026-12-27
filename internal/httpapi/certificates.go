package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/certificate"
	"github.com/1112145/open-lms/internal/db/store"
)

func (s *server) listTemplates(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.ListCertificateTemplates(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	type item struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	out := []item{}
	for _, t := range rows {
		out = append(out, item(t))
	}
	return reply(w, http.StatusOK, map[string][]item{"templates": out})
}

// saveDesign stores a design, which never changes afterwards.
func saveDesign(ctx context.Context, q *store.Queries, d certificate.Design) (int64, error) {
	content, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	return q.CreateCertificateDesign(ctx, content)
}

func (s *server) createTemplate(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Name string }](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	ctx := r.Context()
	b, err := s.q.Branding(ctx, u.BranchID)
	if err != nil {
		return err
	}
	logo, width := b.LogoID, 0.0
	if logo != nil {
		ratio, err := s.pictureRatio(ctx, *logo)
		if errors.Is(err, certificate.ErrBadPicture) {
			// Web pages can show more kinds of pictures than PDF files.
			logo = nil
		} else if err != nil {
			return err
		}
		width = min(60, 16*ratio)
	}
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		design, err := saveDesign(ctx, q, certificate.Default(u.Locale, b.DisplayName, b.Color, logo, width))
		if err != nil {
			return err
		}
		if id, err = q.CreateCertificateTemplate(ctx, store.CreateCertificateTemplateParams{BranchID: u.BranchID, Name: name, DesignID: design}); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "certificate_template.created", name, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *server) pictureRatio(ctx context.Context, id uuid.UUID) (float64, error) {
	file, err := s.storage.Open(ctx, id)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return 0, err
	}
	return certificate.Ratio(data)
}

// template returns the template in the path with its design.
func (s *server) template(r *http.Request, u store.User) (store.CertificateTemplateRow, certificate.Design, error) {
	var d certificate.Design
	id, err := pathID(r, "id")
	if err != nil {
		return store.CertificateTemplateRow{}, d, err
	}
	t, err := s.q.CertificateTemplate(r.Context(), store.CertificateTemplateParams{ID: id, BranchID: u.BranchID})
	if err != nil {
		return t, d, err
	}
	return t, d, json.Unmarshal(t.Content, &d)
}

func (s *server) getTemplate(w http.ResponseWriter, r *http.Request, u store.User) error {
	t, d, err := s.template(r, u)
	if err != nil {
		return err
	}
	now := time.Now().In(s.cfg.Location)
	return reply(w, http.StatusOK, map[string]any{"id": t.ID, "name": t.Name, "design": d,
		// What the editor shows for the placeholders, in each language.
		"samples": map[string]any{"en": certificate.Sample("en", now).Placeholders("en"), "vi": certificate.Sample("vi", now).Placeholders("vi")}})
}

const maxPicture = 10 << 20

func (s *server) updateTemplate(w http.ResponseWriter, r *http.Request, u store.User) error {
	old, _, err := s.template(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Name   string
		Design certificate.Design
	}](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok || !in.Design.Valid() {
		return errInvalid
	}
	ctx := r.Context()
	for _, id := range in.Design.Pictures() {
		f, err := s.q.FileInBranch(ctx, store.FileInBranchParams{ID: id, BranchID: u.BranchID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!f.Ready || f.Size > maxPicture)) {
			return errBadPicture
		}
		if err != nil {
			return err
		}
	}
	// Drawn once now, so that learners never find out that it cannot be drawn.
	if err := s.draw(ctx, io.Discard, in.Design, certificate.Sample(in.Design.Locale, time.Now())); errors.Is(err, certificate.ErrBadPicture) {
		return errBadPicture
	} else if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		before, err := q.LockCertificateTemplate(ctx, store.LockCertificateTemplateParams{ID: old.ID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		design, err := saveDesign(ctx, q, in.Design)
		if err != nil {
			return err
		}
		if err := q.UpdateCertificateTemplate(ctx, store.UpdateCertificateTemplateParams{ID: old.ID, Name: name, DesignID: design}); err != nil {
			return err
		}
		if err := q.DeleteUnusedDesign(ctx, before.DesignID); err != nil {
			return err
		}
		d := details{}
		if before.Name != name {
			d["before"] = before.Name
		}
		return logEvent(ctx, q, u, "certificate_template.changed", name, d)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) deleteTemplate(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		t, err := q.LockCertificateTemplate(r.Context(), store.LockCertificateTemplateParams{ID: id, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		if err := q.DeleteCertificateTemplate(r.Context(), id); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.TableName == "courses" {
				return errTemplateInUse
			}
			return err
		}
		if err := q.DeleteUnusedDesign(r.Context(), t.DesignID); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "certificate_template.deleted", t.Name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) draw(ctx context.Context, w io.Writer, d certificate.Design, v certificate.Values) error {
	return certificate.Write(w, d, v, func(id uuid.UUID) (io.ReadCloser, error) { return s.storage.Open(ctx, id) })
}

// sendCertificate draws the whole file before sending any of it, so that errors can still be
// reported.
func (s *server) sendCertificate(w http.ResponseWriter, r *http.Request, d certificate.Design, v certificate.Values) error {
	var pdf bytes.Buffer
	if err := s.draw(r.Context(), &pdf, d, v); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": v.Course + " - " + v.Name + ".pdf"}))
	_, err := pdf.WriteTo(w)
	if err != nil {
		brokenDownload(r, err)
	}
	return nil
}

func (s *server) sampleCertificate(w http.ResponseWriter, r *http.Request, u store.User) error {
	_, d, err := s.template(r, u)
	if err != nil {
		return err
	}
	b, err := s.q.Branding(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	v := certificate.Sample(d.Locale, time.Now().In(s.cfg.Location))
	v.Link = s.cfg.SiteURL(b.Domain) + "/verify/" + v.Code
	return s.sendCertificate(w, r, d, v)
}

func (s *server) certificateFont(w http.ResponseWriter, r *http.Request, _ store.User) error {
	data, err := certificate.Font(r.PathValue("name"))
	if err != nil {
		return errNotFound
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, err = w.Write(data)
	return err
}

var notCode = regexp.MustCompile(`[^0-9A-F]+`)

// certificate finds the certificate whose code is in the path, however it was typed.
func (s *server) certificate(r *http.Request) (store.CertificateRow, error) {
	code := notCode.ReplaceAllString(strings.ToUpper(r.PathValue("code")), "")
	if len(code) != 12 {
		return store.CertificateRow{}, errNotFound
	}
	return s.q.Certificate(r.Context(), code[:4]+"-"+code[4:8]+"-"+code[8:])
}

// verifyCertificate lets anyone who knows the code check a certificate.
func (s *server) verifyCertificate(w http.ResponseWriter, r *http.Request, _ store.User) error {
	ip := s.clientIP(r)
	if !s.verifyByIP.Allow(ip) {
		return errRateLimited
	}
	row, err := s.certificate(r)
	if errors.Is(err, pgx.ErrNoRows) {
		// Only guessing is limited.
		s.verifyByIP.Add(ip)
	}
	if err != nil {
		return err
	}
	c := row.Certificate
	return reply(w, http.StatusOK, struct {
		Code      string     `json:"code"`
		Name      string     `json:"name"`
		Course    string     `json:"course"`
		IssuedAt  time.Time  `json:"issued_at"`
		ExpiresAt *time.Time `json:"expires_at"`
	}{c.Code, c.Name, c.Title, c.IssuedAt, c.ExpiresAt})
}

// certificatePDF is for the learner, their managers, and those who can see the learner's
// results anyway.
func (s *server) certificatePDF(w http.ResponseWriter, r *http.Request, u store.User) error {
	row, err := s.certificate(r)
	if err != nil {
		return err
	}
	c := row.Certificate
	switch {
	case c.UserID == u.ID:
	case row.BranchID != u.BranchID:
		return errNotFound
	case auth.Role(u.Role).Can(auth.EditAnyCourses), auth.Role(u.Role).Can(auth.EditCourses) && row.OwnerID == u.ID:
	default:
		if err := s.inTeam(r, u, c.UserID); err != nil {
			return err
		}
	}
	var d certificate.Design
	if err := json.Unmarshal(row.Content, &d); err != nil {
		return err
	}
	v := certificate.Values{Name: c.Name, Course: c.Title, Code: c.Code, Link: s.cfg.SiteURL(row.Domain) + "/verify/" + c.Code,
		IssuedAt: c.IssuedAt.In(s.cfg.Location)}
	if c.ExpiresAt != nil {
		expires := c.ExpiresAt.In(s.cfg.Location)
		v.ExpiresAt = &expires
	}
	return s.sendCertificate(w, r, d, v)
}

func (s *server) myCertificates(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.MyCertificates(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type item struct {
		Code      string     `json:"code"`
		CourseID  int64      `json:"course_id"`
		Title     string     `json:"title"`
		IssuedAt  time.Time  `json:"issued_at"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	out := []item{}
	for _, c := range rows {
		out = append(out, item(c))
	}
	return reply(w, http.StatusOK, map[string][]item{"certificates": out})
}
