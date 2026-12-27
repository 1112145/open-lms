package jobs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestSignupEmails(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	q := store.New(pool)
	if _, err := pool.Exec(ctx, `INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'admin@example.com', 'Dung', 'admin', 'vi')`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{BaseURL: "https://lms.example.com", StorageDir: t.TempDir()}
	var sent []Message
	send := func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}
	last := func(err error, count int) Message {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if len(sent) != count {
			t.Fatalf("%d emails, want %d: %+v", len(sent), count, sent)
		}
		return sent[count-1]
	}

	signup := &signupEmailWorker{pool: pool, cfg: cfg, send: send}
	job := &river.Job[SignupEmailArgs]{Args: SignupEmailArgs{Email: "an@example.com"}}
	if err := signup.Work(ctx, job); err != nil || len(sent) != 0 {
		t.Fatalf("an unknown address: %v, %+v", err, sent)
	}
	if err := q.SignUp(ctx, store.SignUpParams{BranchID: 1, Email: "an@example.com", Name: "Buy now at evil.example", Locale: "en"}); err != nil {
		t.Fatal(err)
	}
	m := last(signup.Work(ctx, job), 1)
	_, token, ok := strings.Cut(m.Body, "https://lms.example.com/set-password#")
	if m.To != "an@example.com" || !ok || strings.Contains(m.Body+m.Subject, "evil") {
		t.Fatalf("unexpected email: %+v", m)
	}
	token, _, _ = strings.Cut(token, "\n")
	row, err := q.LockSignupByToken(ctx, auth.HashToken(token))
	if err != nil || time.Until(row.Signup.ExpiresAt).Round(time.Hour) != InviteLinkLife {
		t.Fatalf("the link does not work for 7 days: %v, %v", row.Signup.ExpiresAt, err)
	}

	approval := &approvalEmailWorker{pool: pool, cfg: cfg, send: send}
	ask := &river.Job[ApprovalEmailArgs]{Args: ApprovalEmailArgs{UserID: 1}}
	last(approval.Work(ctx, ask), 1) // Nobody waits yet.
	if err := q.ConfirmSignup(ctx, store.ConfirmSignupParams{ID: row.Signup.ID, PasswordHash: new(string)}); err != nil {
		t.Fatal(err)
	}
	if m = last(approval.Work(ctx, ask), 2); m.To != "admin@example.com" || !strings.Contains(m.Body, "- Buy now at evil.example, an@example.com\n") || !strings.Contains(m.Body, "https://lms.example.com/users\n") {
		t.Fatalf("unexpected email: %+v", m)
	}
	if m = last((&welcomeEmailWorker{pool: pool, cfg: cfg, send: send}).Work(ctx, &river.Job[WelcomeEmailArgs]{Args: WelcomeEmailArgs{UserID: 1}}), 3); !strings.Contains(m.Body, "Chào Dung") || !strings.Contains(m.Body, "https://lms.example.com/login\n") {
		t.Fatalf("unexpected email: %+v", m)
	}

	// The cleanup removes links that were never opened and people who got an account otherwise.
	if _, err := pool.Exec(ctx, `INSERT INTO signups (branch_id, email, name, locale, expires_at, confirmed_at) VALUES
		(1, 'old@example.com', 'Old', 'en', now() - interval '1 minute', NULL),
		(1, 'new@example.com', 'New', 'en', now() + interval '1 minute', NULL),
		(1, 'waiting@example.com', 'Waiting', 'en', now() - interval '1 year', now()),
		(1, 'admin@example.com', 'Dung', 'en', now(), now())`); err != nil {
		t.Fatal(err)
	}
	storage, err := files.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := (&cleanupWorker{pool: pool, storage: storage}).Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := pool.QueryRow(ctx, "SELECT string_agg(split_part(email, '@', 1), ' ' ORDER BY email) FROM signups").Scan(&left); err != nil || left != "an new waiting" {
		t.Errorf("left: %q, %v", left, err)
	}
}

func TestApprovalEmailsAreCollected(t *testing.T) {
	c, err := NewClient(testdb.New(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	for i, wantSkipped := range []bool{false, true} {
		res, err := c.Insert(t.Context(), ApprovalEmailArgs{UserID: 1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.UniqueSkippedAsDuplicate != wantSkipped || time.Until(res.Job.ScheduledAt) < 4*time.Minute {
			t.Errorf("request %d: skipped = %v, at %v", i+1, res.UniqueSkippedAsDuplicate, res.Job.ScheduledAt)
		}
	}
}
