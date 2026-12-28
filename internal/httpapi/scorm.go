package httpapi

import (
	"archive/zip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/scorm"
)

var errPackage = apiError{http.StatusBadRequest, "invalid_scorm"}
var errNoPlayer = apiError{http.StatusBadRequest, "scorm_disabled"}

// importSCORM validates before extracting. The upload remains an attachment on
// the main site. Even HTML and scripts get opaque keys outside the web root.
func (s *server) importSCORM(r *http.Request, f store.File) error {
	ctx := r.Context()
	if s.cfg.SCORMURL == "" {
		return errNoPlayer
	}
	if ok, err := s.q.HasPackage(ctx, f.ID); ok || err != nil {
		return err
	}
	src, err := s.storage.Open(ctx, f.ID)
	if err != nil {
		return err
	}
	defer src.Close()
	reader, ok := src.(io.ReaderAt)
	if !ok {
		return errors.New("storage does not support random access")
	}
	z, err := zip.NewReader(reader, f.Size)
	if err != nil {
		return errPackage
	}
	p, err := scorm.Inspect(z)
	if err != nil {
		return errPackage
	}
	manifest, err := json.Marshal(p)
	if err != nil {
		return err
	}
	assets := store.AddAssetsParams{FileID: f.ID}
	saved := false
	defer func() {
		if saved {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		for _, id := range assets.Objects {
			_ = s.storage.Delete(cleanup, id)
		}
	}()
	for _, file := range z.File {
		if file.FileInfo().IsDir() {
			continue
		}
		in, err := file.Open()
		if err != nil {
			return errPackage
		}
		id := uuid.New()
		err = s.storage.Put(ctx, id, in)
		in.Close()
		if err != nil {
			if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) || errors.Is(err, io.ErrUnexpectedEOF) {
				return errPackage
			}
			return err
		}
		assets.Paths = append(assets.Paths, file.Name)
		assets.Objects = append(assets.Objects, id)
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.AddPackage(ctx, store.AddPackageParams{FileID: f.ID, Manifest: manifest}); err != nil {
			return err
		}
		return q.AddAssets(ctx, assets)
	})
	saved = err == nil
	return err
}

func (s *server) launchSCORM(w http.ResponseWriter, r *http.Request, u store.User) error {
	if s.cfg.SCORMURL == "" {
		return errNoPlayer
	}
	in, err := decode[struct{ Item int32 }](r)
	if err != nil {
		return err
	}
	course, l, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	ctx := r.Context()
	token, err := s.q.LaunchSCORM(ctx, store.LaunchSCORMParams{UserID: u.ID, CourseID: course, LessonID: l.ID, Item: in.Item})
	if err != nil {
		return err
	}
	row, err := s.q.SCORMRun(ctx, token)
	if err != nil {
		return err
	}
	var p scorm.Package
	if err = json.Unmarshal(row.Manifest, &p); err != nil {
		return err
	}
	titles := make([]string, len(p.Items))
	for i, item := range p.Items {
		titles[i] = item.Title
	}
	return reply(w, 200, map[string]any{"url": s.cfg.SCORMURL + "/run/" + token.String(), "items": titles})
}

//go:embed scorm.html
var playerHTML string
var player = template.Must(template.New("player").Parse(playerHTML))

// scormSite has no session endpoints, cookies or fallback to the application.
// Launch tokens are short-lived bearer credentials. Never log these paths.
func (s *server) scormSite(frontend fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /runtime.js", func(w http.ResponseWriter, r *http.Request) {
		if frontend == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript")
		http.ServeFileFS(w, r, frontend, "scorm-again.min.js")
	})
	handle := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Permissions-Policy", "unload=(self)")
			token, err := uuid.Parse(r.PathValue("token"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if err := fn(w, r, token); err != nil {
				// Avoid writing the capability to server logs on an internal error.
				r.URL.Path = "/scorm"
				fail(w, r, err)
			}
		}
	}
	mux.HandleFunc("GET /run/{token}", handle(s.runSCORM))
	mux.HandleFunc("GET /asset/{token}/{path...}", handle(s.scormAsset))
	mux.HandleFunc("POST /commit/{token}", handle(s.commitSCORM))
	csp := "default-src 'self' blob: data:; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob:; style-src 'self' 'unsafe-inline'; worker-src 'none'; object-src 'none'; base-uri 'self'; form-action 'self'"
	return secureHeaders(csp, s.cfg.SecureCookies(), http.NewCrossOriginProtection().Handler(mux))
}

func (s *server) scormAsset(w http.ResponseWriter, r *http.Request, token uuid.UUID) error {
	name := r.PathValue("path")
	if r.Header.Get("Service-Worker") != "" || !fs.ValidPath(name) {
		return errNotFound
	}
	id, err := s.q.SCORMAsset(r.Context(), store.SCORMAssetParams{Token: token, Path: name})
	if err != nil {
		return err
	}
	src, err := s.storage.Open(r.Context(), id)
	if err != nil {
		return err
	}
	defer src.Close()
	if typ := mime.TypeByExtension(strings.ToLower(path.Ext(name))); typ != "" {
		w.Header().Set("Content-Type", typ)
	}
	http.ServeContent(w, r, name, time.Time{}, src)
	return nil
}

func (s *server) runSCORM(w http.ResponseWriter, r *http.Request, token uuid.UUID) error {
	row, err := s.q.SCORMRun(r.Context(), token)
	if err != nil {
		return err
	}
	var p scorm.Package
	if err = json.Unmarshal(row.Manifest, &p); err != nil {
		return err
	}
	run := row.ScormRun
	item := p.Items[run.Item]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return player.Execute(w, map[string]any{
		"version": p.Version, "src": "/asset/" + token.String() + "/" + item.Href,
		"commit": "/commit/" + token.String(), "state": json.RawMessage(run.State),
		"id": run.UserID, "name": row.Name, "data": item.Data,
	})
}

func (s *server) commitSCORM(w http.ResponseWriter, r *http.Request, token uuid.UUID) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var in struct{ CMI json.RawMessage }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		return errInvalid
	}
	ctx := r.Context()
	row, err := s.q.SCORMRun(ctx, token)
	if err != nil {
		return err
	}
	run := row.ScormRun
	var p scorm.Package
	if err = json.Unmarshal(row.Manifest, &p); err != nil {
		return err
	}
	done, err := scorm.Completed(p.Version, in.CMI)
	if err != nil {
		return errInvalid
	}
	finished := false
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: run.UserID, CourseID: run.CourseID}); err != nil {
			return err
		}
		// Publishing a replacement or renewing a course invalidates earlier launches.
		if _, err := q.SCORMRun(ctx, token); err != nil {
			return err
		}
		n, err := q.StoreSCORM(ctx, store.StoreSCORMParams{Token: token, State: in.CMI, Done: done})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		if !done {
			return nil
		}
		count, err := q.FinishedSCORM(ctx, store.FinishedSCORMParams{UserID: run.UserID, CourseID: run.CourseID, LessonID: run.LessonID, FileID: run.FileID, AssignedAt: run.AssignedAt})
		if err != nil {
			return err
		}
		finished = int(count) == len(p.Items)
		if !finished {
			return nil
		}
		return c.CompleteLesson(ctx, run.UserID, run.CourseID, run.LessonID)
	})
	if err != nil {
		return err
	}
	return reply(w, 200, map[string]any{"result": true, "errorCode": 0, "finished": finished})
}
