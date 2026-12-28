// Command open-lms runs the training system.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/convert"
	"github.com/1112145/open-lms/internal/db"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/httpapi"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/web"
)

const usage = `Usage: open-lms <command>

  serve         run the web server
  worker        run background jobs, such as sending email
  migrate       create or update the database tables
  create-admin  add an administrator and print a link to choose a password
                  -email address  -name "Full Name"  -locale en or vi
                  [-branch slug] [-domain host for a new branch]
  health        check that the web server on this machine is ready
  video         convert videos for the worker, which needs ffmpeg but no settings
`

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "open-lms:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	commands := map[string]func(context.Context, config.Config, *pgxpool.Pool, []string) error{
		"serve": serve, "worker": work, "migrate": migrate, "create-admin": createAdmin,
	}
	if len(args) == 0 {
		return errors.New("no command given\n\n" + usage)
	}
	switch args[0] {
	case "health":
		return health(ctx)
	case "video":
		return video(ctx)
	}
	command, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL, nil)
	if err != nil {
		return err
	}
	defer pool.Close()
	return command(ctx, cfg, pool, args[1:])
}

func serve(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, _ []string) error {
	client, err := jobs.NewClient(pool)
	if err != nil {
		return err
	}
	storage, err := files.New(cfg)
	if err != nil {
		return err
	}
	h, err := httpapi.New(cfg, pool, client, storage, web.Files)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: cfg.ListenAddr, Handler: h, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("web server started", "address", cfg.ListenAddr, "frontend", web.Files != nil)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Let requests that are already running finish.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func work(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, _ []string) error {
	storage, err := files.New(cfg)
	if err != nil {
		return err
	}
	worker, err := jobs.NewWorker(pool, cfg, storage, jobs.SMTP(cfg.SMTP))
	if err != nil {
		return err
	}
	// The signal must not cancel running jobs, so they get their own context.
	background := context.WithoutCancel(ctx)
	if err := worker.Start(background); err != nil {
		return err
	}
	if err := jobs.StartWebhooks(ctx, store.New(pool), cfg); err != nil {
		return err
	}
	slog.Info("worker started")
	<-ctx.Done()
	stop, cancel := context.WithTimeout(background, 20*time.Second)
	defer cancel()
	return worker.Stop(stop)
}

func migrate(ctx context.Context, _ config.Config, pool *pgxpool.Pool, _ []string) error {
	return db.Migrate(ctx, pool)
}

func createAdmin(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, args []string) error {
	flags := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	slug := flags.String("branch", "main", "branch slug")
	domain := flags.String("domain", "", "create a new branch on this host")
	rawEmail := flags.String("email", "", "email address")
	name := flags.String("name", "", "full name")
	locale := flags.String("locale", "en", "language, en or vi")
	if err := flags.Parse(args); err != nil {
		return err
	}
	email, ok := auth.NormalizeEmail(*rawEmail)
	if !ok || *name == "" || (*locale != "en" && *locale != "vi") {
		return errors.New("a valid -email and a -name are required, and -locale must be en or vi")
	}
	var link string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		var branch int64
		var err error
		if *domain != "" {
			host := strings.ToLower(strings.TrimSpace(*domain))
			base, _ := url.Parse(cfg.BaseURL)
			if *slug == "main" || !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`).MatchString(*slug) || !httpapi.ValidBranchDomain(host) || cfg.SCORMHost(host) || strings.EqualFold(base.Hostname(), (&url.URL{Host: host}).Hostname()) {
				return errors.New("a new branch needs a separate domain and a slug of lower-case letters, digits or dashes")
			}
			branch, err = q.CreateBranch(ctx, store.CreateBranchParams{Slug: *slug, Name: *slug, Domain: host})
		} else {
			branch, err = q.BranchBySlug(ctx, *slug)
		}
		if err != nil {
			return err
		}
		u, err := q.CreateUser(ctx, store.CreateUserParams{
			BranchID: branch, Email: email, Name: *name, Role: string(auth.Admin), Locale: *locale,
		})
		if err != nil {
			return err
		}
		link, _, err = jobs.PasswordLink(ctx, q, cfg, u, jobs.InviteLinkLife)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Println("Open this link within 7 days to choose a password:")
	fmt.Println(link)
	return nil
}

// video runs in a container of its own, see deploy/video.Dockerfile. It knows neither the settings
// nor the database, because it opens files that come from many people.
func video(ctx context.Context) error {
	srv, err := convert.VideoServer(cmp.Or(os.Getenv("LISTEN_ADDR"), ":8080"))
	if err != nil {
		return err
	}
	// Nobody waits for a video that may take hours. The worker sends it again.
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	slog.Info("video converter started", "address", srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// health lets the container check itself, because the image has no shell or curl.
func health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	port := "8080"
	if addr := os.Getenv("LISTEN_ADDR"); addr != "" {
		var err error
		if _, port, err = net.SplitHostPort(addr); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}
