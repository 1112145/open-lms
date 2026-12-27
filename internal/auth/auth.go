package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
)

type Role string

const (
	Admin      Role = "admin"
	Instructor Role = "instructor"
	Learner    Role = "learner"
)

type Permission string

const (
	ManageUsers  Permission = "users.manage"
	ManageGroups Permission = "groups.manage"
	// EditCourses covers a person's own courses, including who they are assigned to.
	EditCourses    Permission = "courses.edit"
	EditAnyCourses Permission = "courses.edit_any"
	// ViewReports covers everyone. Instructors see reports on their own courses without it.
	ViewReports         Permission = "reports.view"
	ManageAnnouncements Permission = "announcements.manage"
	ManageSettings      Permission = "settings.manage"
)

var permissions = map[Role][]Permission{
	Admin:      {ManageUsers, ManageGroups, EditCourses, EditAnyCourses, ViewReports, ManageAnnouncements, ManageSettings},
	Instructor: {EditCourses},
	Learner:    {},
}

func (r Role) Valid() bool { _, ok := permissions[r]; return ok }

func (r Role) Can(p Permission) bool { return slices.Contains(permissions[r], p) }

// Permissions is never nil, so that it becomes [] rather than null in JSON.
func (r Role) Permissions() []Permission { return append([]Permission{}, permissions[r]...) }

// NewToken returns a random token for the user and the hash to store. Someone who reads
// the database cannot use the hash to sign in.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NormalizeEmail lower-cases a plain address and rejects anything else.
func NormalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", false
	}
	return s, true
}

// Limiter counts events per key in fixed time windows. Counts are kept in memory, so each
// web process has its own.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu        sync.Mutex
	counts    map[string]count
	nextSweep time.Time
}

type count struct {
	n     int
	until time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, counts: map[string]count{}}
}

// Allow reports whether the key is still under its limit. It does not count anything.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.counts[key]
	return c.n < l.max || !l.now().Before(c.until)
}

func (l *Limiter) Add(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.After(l.nextSweep) {
		for k, c := range l.counts {
			if !now.Before(c.until) {
				delete(l.counts, k)
			}
		}
		l.nextSweep = now.Add(l.window)
	}
	c := l.counts[key]
	if !now.Before(c.until) {
		c = count{until: now.Add(l.window)}
	}
	c.n++
	l.counts[key] = c
}
