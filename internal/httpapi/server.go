// Package httpapi serves the JSON API and the frontend.
package httpapi

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/internal/sso"
)

//go:embed openapi.yaml
var openapi []byte

type server struct {
	aiRequests *auth.Limiter
	toolCalls  *auth.Limiter
	// api has every route. The tools of assistants use it too.
	api     http.Handler
	cfg     config.Config
	pool    *pgxpool.Pool
	q       *store.Queries
	reports *store.Queries // For queries with many optional filters.
	jobs    *jobs.Client
	storage files.Storage
	sso     []*sso.Provider

	loginByAccount, loginByIP, resetByIP, signupByIP, verifyByIP *auth.Limiter
}

// handler gets the signed-in user, or an empty one on public routes.
type handler func(w http.ResponseWriter, r *http.Request, u store.User) error

// access says who may call a route. The zero value is refused at startup, so a new route
// cannot be left open by accident.
type access struct {
	kind       string
	permission auth.Permission
}

var (
	public   = access{kind: "public"}
	signedIn = access{kind: "signed in"}
)

func needs(p auth.Permission) access { return access{kind: "permission", permission: p} }

type route struct {
	method, path string
	access       access
	handle       handler
}

func (s *server) routes() []route {
	return []route{
		{"GET", "/api/my/courses/{id}/lessons/{lesson}/cmi5/units", signedIn, s.cmiOutline},
		{"POST", "/api/my/courses/{id}/lessons/{lesson}/cmi5", signedIn, s.cmiUnit},
		{"GET", "/api/my/courses/{id}/lessons/{lesson}/cmi5", signedIn, s.cmiUnit},
		{"GET", "/api/my/courses/{id}/lessons/{lesson}/lti", signedIn, s.launchLTI},
		{"GET", "/api/lti/authorize", signedIn, s.authorizeTool},
		{"GET", "/api/lti/jwks", public, s.toolKeys},
		{"GET", "/api/mobile/me", public, s.mobileUser(s.me)},
		{"POST", "/api/mobile/courses/{id}/lessons/{lesson}/complete", public, s.mobileUser(s.syncPage)},
		{"GET", "/api/mobile/courses/{id}/lessons/{lesson}", public, s.mobileUser(s.downloadPage)},
		{"GET", "/api/mobile/courses/{id}", public, s.mobileUser(s.myCourse)},
		{"GET", "/api/mobile/courses", public, s.mobileUser(s.myCourses)},
		{"DELETE", "/api/my/device", signedIn, s.device},
		{"POST", "/api/my/device", signedIn, s.device},
		{"DELETE", "/api/settings/roles/{id}", needs(auth.ManageSettings), s.customRoles},
		{"POST", "/api/settings/roles", needs(auth.ManageSettings), s.customRoles},
		{"GET", "/api/settings/roles", needs(auth.ManageSettings), s.customRoles},
		{"POST", "/api/my/courses/{id}/lessons/{lesson}/tutor", signedIn, s.tutor},
		{"POST", "/api/courses/{id}/review", needs(auth.EditCourses), s.reviewCourse},
		{"POST", "/api/courses/{id}/translate", needs(auth.EditCourses), s.translateCourse},
		{"POST", "/api/courses/generate", needs(auth.EditCourses), s.generateCourse},
		{"PUT", "/api/courses/{id}/meetings/{meeting}/attendance", needs(auth.EditCourses), s.attendance},
		{"GET", "/api/courses/{id}/meetings/{meeting}/attendance", needs(auth.EditCourses), s.attendance},
		{"DELETE", "/api/courses/{id}/meetings/{meeting}", needs(auth.EditCourses), s.meetings},
		{"POST", "/api/courses/{id}/meetings", needs(auth.EditCourses), s.meetings},
		{"GET", "/api/courses/{id}/meetings", needs(auth.EditCourses), s.meetings},
		{"GET", "/api/my/meetings", signedIn, s.myMeetings},
		{"DELETE", "/api/scim/v2/Users/{id}", public, s.bearer("directory.sync", s.directoryUser)},
		{"PATCH", "/api/scim/v2/Users/{id}", public, s.bearer("directory.sync", s.directoryUser)},
		{"PUT", "/api/scim/v2/Users/{id}", public, s.bearer("directory.sync", s.directoryUser)},
		{"POST", "/api/scim/v2/Users", public, s.bearer("directory.sync", s.directoryUser)},
		{"GET", "/api/scim/v2/Users/{id}", public, s.bearer("directory.sync", s.directoryUser)},
		{"GET", "/api/scim/v2/Users", public, s.bearer("directory.sync", s.directoryUsers)},
		{"GET", "/api/v1/progress", public, s.bearer("progress.read", s.courseReport)},
		{"GET", "/api/v1/courses", public, s.bearer("courses.read", s.listCourses)},
		{"GET", "/api/v1/users", public, s.bearer("users.read", s.listUsers)},
		{"DELETE", "/api/settings/keys/{id}", needs(auth.ManageSettings), s.keys},
		{"POST", "/api/settings/keys", needs(auth.ManageSettings), s.keys},
		{"GET", "/api/settings/keys", needs(auth.ManageSettings), s.keys},
		{"DELETE", "/api/courses/{id}/posts/{post}", signedIn, s.posts},
		{"POST", "/api/courses/{id}/posts", signedIn, s.posts},
		{"GET", "/api/courses/{id}/posts", signedIn, s.posts},
		{"PUT", "/api/courses/{id}/skills", needs(auth.EditCourses), s.courseSkills},
		{"GET", "/api/courses/{id}/skills", needs(auth.EditCourses), s.courseSkills},
		{"PUT", "/api/settings/rankings", needs(auth.ManageSettings), s.setRankings},
		{"GET", "/api/my/profile", signedIn, s.profile},
		{"GET", "/api/reports/analytics", needs(auth.ViewReports), s.analytics},
		{"POST", "/api/auth/login", public, s.login},
		{"POST", "/api/auth/logout", public, s.logout},
		{"POST", "/api/auth/forgot-password", public, s.forgotPassword},
		{"POST", "/api/auth/set-password", public, s.setPassword},
		{"POST", "/api/auth/sign-up", public, s.signUp},
		{"GET", "/api/auth/sso/{provider}", public, s.startSSO},
		{"GET", "/api/auth/sso/{provider}/callback", public, s.finishSSO},
		{"GET", "/api/oauth/authorize", signedIn, s.askPermission},
		{"POST", "/api/oauth/authorize", signedIn, s.givePermission},
		{"POST", "/oauth/register", public, s.registerClient},
		{"POST", "/oauth/token", public, s.issueTokens},
		{"POST", "/oauth/revoke", public, s.revokeToken},
		{"GET", "/.well-known/oauth-authorization-server", public, s.describeServer},
		{"GET", resourceDocument, public, s.describeResource},
		{"GET", resourceDocument + "/mcp", public, s.describeResource},
		{"GET", "/api/my/assistants", signedIn, s.myAssistants},
		{"DELETE", "/api/my/assistants/{id}", signedIn, s.disconnect},
		{"GET", "/api/settings/assistants", needs(auth.ManageSettings), s.getAssistants},
		{"PUT", "/api/settings/assistants", needs(auth.ManageSettings), s.setAssistants},
		{"POST", "/api/settings/assistants/apps", needs(auth.ManageSettings), s.addApp},
		{"DELETE", "/api/settings/assistants/apps/{id}", needs(auth.ManageSettings), s.deleteApp},
		{"GET", "/api/me", signedIn, s.me},
		{"PUT", "/api/me/locale", signedIn, s.setLocale},
		{"GET", "/api/users", needs(auth.ManageUsers), s.listUsers},
		{"POST", "/api/users", needs(auth.ManageUsers), s.createUser},
		{"PUT", "/api/users/{id}", needs(auth.ManageUsers), s.updateUser},
		{"POST", "/api/users/{id}/password-link", needs(auth.ManageUsers), s.createPasswordLink},
		{"GET", "/api/signups", needs(auth.ManageUsers), s.listSignups},
		{"POST", "/api/signups/{id}/approve", needs(auth.ManageUsers), s.approveSignup},
		{"DELETE", "/api/signups/{id}", needs(auth.ManageUsers), s.refuseSignup},

		{"GET", "/api/groups", needs(auth.ManageGroups), s.listGroups},
		{"POST", "/api/groups", needs(auth.ManageGroups), s.createGroup},
		{"GET", "/api/groups/{id}", needs(auth.ManageGroups), s.getGroup},
		{"PUT", "/api/groups/{id}", needs(auth.ManageGroups), s.renameGroup},
		{"DELETE", "/api/groups/{id}", needs(auth.ManageGroups), s.deleteGroup},
		{"POST", "/api/groups/{id}/members", needs(auth.ManageGroups), s.addMembers},
		{"DELETE", "/api/groups/{id}/members/{user}", needs(auth.ManageGroups), s.removeMember},
		{"DELETE", "/api/groups/{id}/courses/{course}", needs(auth.ManageGroups), s.removeGroupCourse},
		{"DELETE", "/api/groups/{id}/paths/{path}", needs(auth.ManageGroups), s.removeGroupPath},

		{"GET", "/api/my/announcements", signedIn, s.myAnnouncements},
		{"POST", "/api/my/announcements/{id}/close", signedIn, s.closeAnnouncement},
		{"GET", "/api/announcements", signedIn, s.listAnnouncements},
		{"POST", "/api/announcements", needs(auth.ManageAnnouncements), s.createAnnouncement},
		{"GET", "/api/announcements/{id}", needs(auth.ManageAnnouncements), s.getAnnouncement},
		{"PUT", "/api/announcements/{id}", needs(auth.ManageAnnouncements), s.updateAnnouncement},
		{"DELETE", "/api/announcements/{id}", needs(auth.ManageAnnouncements), s.deleteAnnouncement},

		{"GET", "/api/people", needs(auth.EditCourses), s.findPeople},
		{"GET", "/api/categories", needs(auth.EditCourses), s.listCategories},
		{"GET", "/api/courses", needs(auth.EditCourses), s.listCourses},
		{"POST", "/api/courses", needs(auth.EditCourses), s.createCourse},
		{"GET", "/api/courses/{id}", needs(auth.EditCourses), s.getCourse},
		{"PUT", "/api/courses/{id}", needs(auth.EditCourses), s.updateCourse},
		{"DELETE", "/api/courses/{id}", needs(auth.EditCourses), s.deleteCourse},
		{"PUT", "/api/courses/{id}/outline", needs(auth.EditCourses), s.saveOutline},
		{"POST", "/api/courses/{id}/publish", needs(auth.EditCourses), s.publishCourse},
		{"POST", "/api/courses/{id}/lessons", needs(auth.EditCourses), s.createLesson},
		{"GET", "/api/courses/{id}/lessons/{lesson}", needs(auth.EditCourses), s.getLesson},
		{"PUT", "/api/courses/{id}/lessons/{lesson}", needs(auth.EditCourses), s.updateLesson},
		{"DELETE", "/api/courses/{id}/lessons/{lesson}", needs(auth.EditCourses), s.deleteLesson},
		{"GET", "/api/courses/{id}/learners", needs(auth.EditCourses), s.listLearners},
		{"POST", "/api/courses/{id}/learners", needs(auth.EditCourses), s.assignCourse},
		{"DELETE", "/api/courses/{id}/learners/{user}", needs(auth.EditCourses), s.unassign},

		{"GET", "/api/paths", needs(auth.EditCourses), s.listPaths},
		{"POST", "/api/paths", needs(auth.EditCourses), s.createPath},
		{"GET", "/api/paths/{id}", needs(auth.EditCourses), s.getPath},
		{"PUT", "/api/paths/{id}", needs(auth.EditCourses), s.updatePath},
		{"DELETE", "/api/paths/{id}", needs(auth.EditCourses), s.deletePath},
		{"GET", "/api/paths/{id}/learners", needs(auth.EditCourses), s.listPathLearners},
		{"POST", "/api/paths/{id}/learners", needs(auth.EditCourses), s.assignPath},
		{"DELETE", "/api/paths/{id}/learners/{user}", needs(auth.EditCourses), s.unassignPath},

		{"POST", "/api/files", needs(auth.EditCourses), s.createFile},
		// These two only work for uploads that the same user has announced.
		{"PUT", "/api/files/{id}/content", signedIn, s.saveFile},
		{"POST", "/api/files/{id}/finish", signedIn, s.finishFile},
		{"GET", "/api/files/{id}", signedIn, s.getFile},
		{"GET", "/api/files/{id}/info", signedIn, s.getFileInfo},
		{"GET", "/api/files/{id}/pdf", signedIn, s.getFilePDF},
		{"GET", "/api/files/{id}/hls/{part}", signedIn, s.getFilePart},
		{"GET", "/api/files/{id}/subtitles", signedIn, s.getSubtitles},

		{"GET", "/api/courses/{id}/questions", needs(auth.EditCourses), s.listQuestions},
		{"POST", "/api/courses/{id}/questions", needs(auth.EditCourses), s.createQuestion},
		{"POST", "/api/courses/{id}/questions/import", needs(auth.EditCourses), s.importQuestions},
		{"GET", "/api/questions/sample", needs(auth.EditCourses), s.questionSample},
		{"PUT", "/api/courses/{id}/questions/{question}", needs(auth.EditCourses), s.updateQuestion},
		{"DELETE", "/api/courses/{id}/questions/{question}", needs(auth.EditCourses), s.deleteQuestion},
		{"GET", "/api/courses/{id}/learners/{user}/attempts", needs(auth.EditCourses), s.learnerAttempts},
		{"POST", "/api/courses/{id}/learners/{user}/forgive", needs(auth.EditCourses), s.forgiveAttempts},
		{"POST", "/api/my/courses/{id}/lessons/{lesson}/attempts", signedIn, s.startAttempt},
		{"GET", "/api/my/attempts/{id}", signedIn, s.getAttempt},
		{"PUT", "/api/my/attempts/{id}", signedIn, s.saveAttempt},
		{"POST", "/api/my/attempts/{id}/submit", signedIn, s.submitAttempt},

		{"POST", "/api/my/courses/{id}/lessons/{lesson}/files", signedIn, s.createWorkFile},
		{"PUT", "/api/my/courses/{id}/lessons/{lesson}/submission", signedIn, s.handIn},
		{"GET", "/api/courses/{id}/submissions", needs(auth.EditCourses), s.listSubmissions},
		{"GET", "/api/courses/{id}/submissions/{submission}", needs(auth.EditCourses), s.getSubmission},
		{"PUT", "/api/courses/{id}/submissions/{submission}/grade", needs(auth.EditCourses), s.grade},

		{"POST", "/api/my/courses/{id}/lessons/{lesson}/survey", signedIn, s.answerSurvey},
		{"GET", "/api/courses/{id}/surveys", needs(auth.EditCourses), s.surveyResults},
		{"GET", "/api/courses/{id}/surveys/{lesson}/export", needs(auth.EditCourses), s.exportSurvey},

		{"GET", "/api/reports/courses", needs(auth.EditCourses), s.courseReport},
		{"GET", "/api/reports/paths", needs(auth.EditCourses), s.pathReport},
		{"GET", "/api/reports/people", needs(auth.ViewReports), s.peopleReport},
		{"GET", "/api/reports/groups", needs(auth.ViewReports), s.groupReport},
		{"GET", "/api/reports/export", needs(auth.EditCourses), s.exportReport},
		{"GET", "/api/reports/saved", needs(auth.EditCourses), s.listSavedReports},
		{"POST", "/api/reports/saved", needs(auth.EditCourses), s.createSavedReport},
		{"PUT", "/api/reports/saved/{id}", needs(auth.EditCourses), s.updateSavedReport},
		{"DELETE", "/api/reports/saved/{id}", needs(auth.EditCourses), s.deleteSavedReport},
		{"GET", "/api/reports/saved/{id}/file", needs(auth.EditCourses), s.downloadSavedReport},
		{"POST", "/api/reports/saved/{id}/send", needs(auth.EditCourses), s.sendSavedReport},
		{"GET", "/api/events", needs(auth.ViewReports), s.listEvents},
		{"POST", "/api/users/import", needs(auth.ManageUsers), s.importUsers},
		{"GET", "/api/users/export", needs(auth.ManageUsers), s.exportUsers},

		{"GET", "/api/branding", public, s.getBranding},
		{"GET", "/api/branding/logo", public, s.getLogo},
		{"PUT", "/api/branding", needs(auth.ManageSettings), s.setBranding},
		{"GET", "/api/settings/reminders", needs(auth.ManageSettings), s.getReminders},
		{"PUT", "/api/settings/reminders", needs(auth.ManageSettings), s.setReminders},
		{"GET", "/api/settings/sign-up", needs(auth.ManageSettings), s.getSignupSettings},
		{"PUT", "/api/settings/sign-up", needs(auth.ManageSettings), s.setSignupSettings},
		{"GET", "/api/rules", needs(auth.ManageSettings), s.listRules},
		{"POST", "/api/rules", needs(auth.ManageSettings), s.createRule},
		{"DELETE", "/api/rules/{id}", needs(auth.ManageSettings), s.deleteRule},

		{"GET", "/api/certificate-templates", needs(auth.EditCourses), s.listTemplates},
		{"POST", "/api/certificate-templates", needs(auth.ManageSettings), s.createTemplate},
		{"GET", "/api/certificate-templates/{id}", needs(auth.ManageSettings), s.getTemplate},
		{"PUT", "/api/certificate-templates/{id}", needs(auth.ManageSettings), s.updateTemplate},
		{"DELETE", "/api/certificate-templates/{id}", needs(auth.ManageSettings), s.deleteTemplate},
		{"GET", "/api/certificate-templates/{id}/sample", needs(auth.ManageSettings), s.sampleCertificate},
		{"GET", "/api/certificate-fonts/{name}", needs(auth.ManageSettings), s.certificateFont},
		{"GET", "/api/certificates/{code}", public, s.verifyCertificate},
		{"GET", "/api/certificates/{code}/pdf", signedIn, s.certificatePDF},
		{"GET", "/api/my/certificates", signedIn, s.myCertificates},

		{"GET", "/api/team", signedIn, s.teamReport},
		{"GET", "/api/team/export", signedIn, s.exportTeam},
		{"GET", "/api/team/{id}", signedIn, s.teamMember},

		{"GET", "/api/my/courses", signedIn, s.myCourses},
		{"GET", "/api/my/courses/{id}", signedIn, s.myCourse},
		{"GET", "/api/my/courses/{id}/lessons/{lesson}", signedIn, s.myLesson},
		{"POST", "/api/my/courses/{id}/lessons/{lesson}/scorm", signedIn, s.launchSCORM},
		{"POST", "/api/my/courses/{id}/lessons/{lesson}/complete", signedIn, s.completeLesson},
	}
}

func newServer(cfg config.Config, pool *pgxpool.Pool, client *jobs.Client, storage files.Storage) *server {
	s := &server{
		aiRequests: auth.NewLimiter(30, time.Hour),
		toolCalls:  auth.NewLimiter(120, time.Minute),
		cfg:        cfg, pool: pool, q: store.New(pool), reports: store.New(db.FreshPlans{DBTX: pool}), jobs: client, storage: storage,
		loginByAccount: auth.NewLimiter(10, 15*time.Minute),
		loginByIP:      auth.NewLimiter(100, 15*time.Minute),
		resetByIP:      auth.NewLimiter(20, time.Hour),
		signupByIP:     auth.NewLimiter(20, time.Hour),
		verifyByIP:     auth.NewLimiter(50, time.Hour),
	}
	for _, p := range cfg.SSO {
		s.sso = append(s.sso, &sso.Provider{SSO: p})
	}
	return s
}

// New returns the complete handler. The frontend may be nil.
func New(cfg config.Config, pool *pgxpool.Pool, client *jobs.Client, storage files.Storage, frontend fs.FS) (http.Handler, error) {
	s := newServer(cfg, pool, client, storage)
	mux := http.NewServeMux()
	for _, rt := range s.routes() {
		if rt.access.kind == "" {
			return nil, errors.New("no access rule for " + rt.method + " " + rt.path)
		}
		mux.Handle(rt.method+" "+rt.path, s.wrap(rt))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(openapi)
	})
	s.api = mux
	mux.Handle("/mcp", s.assistantServer())
	missing := func(w http.ResponseWriter, r *http.Request) { fail(w, r, errNotFound) }
	mux.HandleFunc("/api/", missing)
	// Assistants look for more documents here, and must not get a page of the frontend instead.
	mux.HandleFunc("/.well-known/", missing)
	// Lessons can embed any https page, and files may live on the storage service's own address.
	origin := storage.Origin()
	csp := "default-src 'self'; frame-ancestors 'none'; base-uri 'self'; object-src 'none'; style-src 'self' 'unsafe-inline'" +
		"; img-src 'self' data: " + origin + "; media-src 'self' blob: " + origin + "; connect-src 'self' " + origin + "; frame-src 'self' https: " + origin + " " + cfg.SCORMURL
	if frontend != nil {
		site, scripts, err := newSite(frontend)
		if err != nil {
			return nil, err
		}
		mux.Handle("/", site)
		csp += "; script-src 'self'" + scripts
	}

	// Assistants call these from their own sites. They never use the cookie of a browser.
	protection := http.NewCrossOriginProtection()
	for _, path := range []string{"/mcp", "/oauth/register", "/oauth/token", "/oauth/revoke"} {
		protection.AddInsecureBypassPattern(path)
	}
	app := logRequests(secureHeaders(csp, s.cfg.SecureCookies(), protection.Handler(mux)))
	if cfg.SCORMURL == "" {
		return app, nil
	}
	packages := s.scormSite(frontend)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.SCORMHost(r.Host) {
			packages.ServeHTTP(w, r)
			return
		}
		// Older SCORM packages use unload to submit their final bookmark.
		w.Header().Set("Permissions-Policy", `unload=(self "`+cfg.SCORMURL+`")`)
		app.ServeHTTP(w, r)
	}), nil
}

func (s *server) wrap(rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch rt.path {
		case "/api/files/{id}/content":
			// Limited to the announced size instead.
		case "/api/courses/generate", "/api/users/import", "/api/courses/{id}/questions/import":
			r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		default:
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		w.Header().Set("Cache-Control", "no-store")
		var u store.User
		if rt.access != public {
			var err error
			if u, err = s.currentUser(r); err != nil {
				fail(w, r, err)
				return
			}
			if p := rt.access.permission; p != "" && !auth.Can(u, p) {
				fail(w, r, errForbidden)
				return
			}
		}
		if err := rt.handle(w, r, u); err != nil {
			fail(w, r, err)
		}
	})
}

// apiError is an error the client may see. The frontend translates the code.
type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }

var (
	errInvalid      = apiError{http.StatusBadRequest, "invalid_input"}
	errUnauthorized = apiError{http.StatusUnauthorized, "not_signed_in"}
	errForbidden    = apiError{http.StatusForbidden, "forbidden"}
	errNotFound     = apiError{http.StatusNotFound, "not_found"}
	errRateLimited  = apiError{http.StatusTooManyRequests, "too_many_attempts"}
	errBadLogin     = apiError{http.StatusUnauthorized, "wrong_email_or_password"}
	errWeakPassword = apiError{http.StatusBadRequest, "weak_password"}
	errBadLink      = apiError{http.StatusBadRequest, "link_expired"}
	errEmailTaken   = apiError{http.StatusConflict, "email_taken"}
	errLastAdmin    = apiError{http.StatusConflict, "last_admin"}
	errManagerLoop  = apiError{http.StatusConflict, "manager_loop"}

	errNameTaken        = apiError{http.StatusConflict, "name_taken"}
	errPublished        = apiError{http.StatusConflict, "course_published"}
	errNotPublished     = apiError{http.StatusConflict, "course_not_published"}
	errOutlineChanged   = apiError{http.StatusConflict, "outline_changed"}
	errIncompleteLesson = apiError{http.StatusConflict, "incomplete_lesson"}
	errNoLessons        = apiError{http.StatusConflict, "no_lessons"}
	errBadURL           = apiError{http.StatusBadRequest, "bad_url"}
	errVideosOff        = apiError{http.StatusConflict, "videos_off"}
	errTooLarge         = apiError{http.StatusRequestEntityTooLarge, "file_too_large"}
	errUploadFailed     = apiError{http.StatusConflict, "upload_failed"}
	errQuestionInUse    = apiError{http.StatusConflict, "question_in_use"}
	errNoQuestions      = apiError{http.StatusBadRequest, "no_questions"}
	errManyQuestions    = apiError{http.StatusConflict, "too_many_questions"}
	errQuizNotPassed    = apiError{http.StatusConflict, "quiz_not_passed"}
	errNoAttemptsLeft   = apiError{http.StatusConflict, "no_attempts_left"}
	errAttemptOver      = apiError{http.StatusConflict, "attempt_over"}
	errSurveyChanged    = apiError{http.StatusConflict, "survey_changed"}
	errWorkChanged      = apiError{http.StatusConflict, "work_changed"}
	errBadFile          = apiError{http.StatusBadRequest, "bad_file"}
	errBadSubtitles     = apiError{http.StatusBadRequest, "bad_subtitles"}
	errBadColor         = apiError{http.StatusBadRequest, "bad_color"}
	errBadDomain        = apiError{http.StatusBadRequest, "bad_domain"}
	errLocked           = apiError{http.StatusForbidden, "lesson_locked"}
	errBadPicture       = apiError{http.StatusBadRequest, "bad_picture"}
	errTemplateInUse    = apiError{http.StatusConflict, "template_in_use"}
	errRequiresLoop     = apiError{http.StatusConflict, "requires_loop"}
	errCourseLocked     = apiError{http.StatusForbidden, "course_locked"}
	errEmptyPath        = apiError{http.StatusConflict, "path_empty"}
	errRuleExists       = apiError{http.StatusConflict, "rule_exists"}
	errManyReports      = apiError{http.StatusConflict, "too_many_reports"}
	errReportStopped    = apiError{http.StatusConflict, "report_stopped"}
	errSignupClosed     = apiError{http.StatusForbidden, "signup_closed"}
	errSignupDomain     = apiError{http.StatusForbidden, "signup_domain"}
	errSignupWaiting    = apiError{http.StatusForbidden, "signup_waiting"}
	errSSOUnknown       = apiError{http.StatusForbidden, "sso_unknown"}
	errSSOUnverified    = apiError{http.StatusForbidden, "sso_unverified"}
	errAccountDisabled  = apiError{http.StatusForbidden, "account_disabled"}
)

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var e apiError
	switch {
	case errors.As(err, &e):
	case errors.Is(err, pgx.ErrNoRows):
		e = errNotFound
	default:
		if r.Context().Err() == nil {
			slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		e = apiError{http.StatusInternalServerError, "server_error"}
	}
	_ = reply(w, e.status, map[string]string{"error": e.code})
}

func reply(w http.ResponseWriter, status int, body any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(body)
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// optional tells a field that was left out from one that is null.
type optional[T any] struct {
	Given bool
	Value *T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Given = true
	return json.Unmarshal(b, &o.Value)
}

func decode[T any](r *http.Request) (T, error) {
	var v T
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, errInvalid
	}
	return v, nil
}

func (s *server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		// The last address is the one our own proxy added.
		all := strings.Split(strings.Join(r.Header.Values(s.cfg.ClientIPHeader), ","), ",")
		if ip := strings.TrimSpace(all[len(all)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func secureHeaders(csp string, https bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(rec, r)
		if !strings.HasPrefix(r.URL.Path, "/_app/") && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			slog.InfoContext(r.Context(), "request", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration", time.Since(start))
		}
	})
}
