package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// SignupEmailArgs asks for an email with a link to someone who wants an account. The link shows
// that the address is theirs.
type SignupEmailArgs struct {
	Email string `json:"email"`
}

func (SignupEmailArgs) Kind() string { return "signup_email" }

// InsertOpts sends at most one email per address every five minutes.
func (SignupEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 5 * time.Minute}}
}

type signupEmailWorker struct {
	river.WorkerDefaults[SignupEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *signupEmailWorker) Work(ctx context.Context, job *river.Job[SignupEmailArgs]) error {
	token, hash := auth.NewToken()
	s, err := store.New(w.pool).SetSignupToken(ctx, store.SetSignupTokenParams{Email: job.Args.Email, TokenHash: hash, ExpiresAt: time.Now().Add(InviteLinkLife)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return w.send(ctx, signupEmail(job.Args.Email, s.Locale, w.cfg.SiteURL(s.Domain)+"/set-password#"+token))
}

// signupEmail does not repeat the name, because anybody can enter any text and address.
func signupEmail(to, locale, link string) Message {
	return Message{To: to, Subject: pick(locale, "Confirm your email address", "Xác nhận địa chỉ email"),
		Body: pick(locale, "Hello,\n\nSomeone wants to use this address for an account on the training system. If that was you, choose a password to continue. This link works for 7 days:",
			"Xin chào,\n\nCó người muốn dùng địa chỉ này để tạo tài khoản trên hệ thống đào tạo. Nếu đó là bạn, hãy chọn mật khẩu để tiếp tục. Liên kết này dùng được trong 7 ngày:") +
			"\n\n" + link + "\n\n" + pick(locale, "If it was not you, you can ignore this email.", "Nếu không phải bạn, hãy bỏ qua email này.") + "\n"}
}

// ApprovalEmailArgs tells an administrator who is waiting for approval.
type ApprovalEmailArgs struct {
	UserID int64 `json:"user_id"`
}

func (ApprovalEmailArgs) Kind() string { return "approval_email" }

// InsertOpts collects the people of the next few minutes in one email.
func (ApprovalEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{ScheduledAt: time.Now().Add(5 * time.Minute), UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateRetryable, rivertype.JobStateScheduled}}}
}

type approvalEmailWorker struct {
	river.WorkerDefaults[ApprovalEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *approvalEmailWorker) Work(ctx context.Context, job *river.Job[ApprovalEmailArgs]) error {
	q := store.New(w.pool)
	to, err := q.Contact(ctx, job.Args.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	const shown = 50
	waiting, err := q.WaitingSignups(ctx, store.WaitingSignupsParams{BranchID: to.BranchID, MaxRows: shown})
	if err != nil || len(waiting) == 0 {
		return err
	}
	return w.send(ctx, approvalEmail(to, waiting, w.cfg.SiteURL(to.Domain)))
}

func approvalEmail(to store.ContactRow, waiting []store.WaitingSignupsRow, site string) Message {
	var list strings.Builder
	for _, s := range waiting {
		fmt.Fprintf(&list, "- %s, %s\n", s.Name, s.Email)
	}
	return Message{To: to.Email, Subject: pick(to.Locale, "People are waiting for an account", "Có người đang chờ duyệt tài khoản"),
		Body: hello(to.Locale, to.Name) + pick(to.Locale, "These people would like an account on the training system:", "Những người sau muốn có tài khoản trên hệ thống đào tạo:") +
			"\n\n" + list.String() + "\n" + pick(to.Locale, "Approve or refuse them here:", "Duyệt hoặc từ chối tại đây:") + "\n\n" + site + "/users\n"}
}

// WelcomeEmailArgs tells someone that their account has been approved.
type WelcomeEmailArgs struct {
	UserID int64 `json:"user_id"`
}

func (WelcomeEmailArgs) Kind() string { return "welcome_email" }

type welcomeEmailWorker struct {
	river.WorkerDefaults[WelcomeEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *welcomeEmailWorker) Work(ctx context.Context, job *river.Job[WelcomeEmailArgs]) error {
	to, err := store.New(w.pool).Contact(ctx, job.Args.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return w.send(ctx, Message{To: to.Email, Subject: pick(to.Locale, "Your account is ready", "Tài khoản của bạn đã sẵn sàng"),
		Body: hello(to.Locale, to.Name) + pick(to.Locale, "Your account on the training system has been approved. Sign in here:",
			"Tài khoản của bạn trên hệ thống đào tạo đã được duyệt. Hãy đăng nhập tại đây:") + "\n\n" + w.cfg.SiteURL(to.Domain) + "/login\n"})
}
