// Package testdb gives each test its own database.
package testdb

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-lms/internal/db"
)

// New returns a migrated, empty database that is removed when the test ends. Migrations run
// once into a template, and copying a template takes a fraction of a second.
func New(t testing.TB, tracer pgx.QueryTracer) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is not set")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	template := templateName(t)
	name := fmt.Sprintf("test_%d_%x", os.Getpid(), sha256.Sum256([]byte(t.Name())))[:40]
	create := func() error {
		// Test packages run at the same time, and only one may build the template.
		if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock(7231)"); err != nil {
			return err
		}
		defer admin.Exec(ctx, "SELECT pg_advisory_unlock(7231)")
		var ready bool
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", template).Scan(&ready); err != nil {
			return err
		}
		if !ready {
			if err := buildTemplate(ctx, admin, url, template); err != nil {
				return err
			}
		}
		_, err := admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+template)
		return err
	}
	if err := create(); err != nil {
		t.Fatal(err)
	}
	pool, err := open(ctx, url, name, tracer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	return pool
}

func buildTemplate(ctx context.Context, admin *pgx.Conn, url, template string) error {
	// Built under another name, so that a failed migration does not leave a broken template.
	draft := template + "_draft"
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+draft); err != nil {
		return err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+draft); err != nil {
		return err
	}
	pool, err := open(ctx, url, draft, nil)
	if err != nil {
		return err
	}
	err = db.Migrate(ctx, pool)
	pool.Close()
	if err != nil {
		return err
	}
	_, err = admin.Exec(ctx, "ALTER DATABASE "+draft+" RENAME TO "+template)
	return err
}

func open(ctx context.Context, url, name string, tracer pgx.QueryTracer) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.Database = name
	cfg.ConnConfig.Tracer = tracer
	return pgxpool.NewWithConfig(ctx, cfg)
}

// templateName changes with the migrations, so a changed migration gets a new template.
func templateName(t testing.TB) string {
	_, self, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(self), "..", "..")
	h := sha256.New()
	files, err := filepath.Glob(filepath.Join(root, "internal/db/migrations/*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatal("no migrations found", err)
	}
	for _, f := range append(files, filepath.Join(root, "go.mod")) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(b)
	}
	return fmt.Sprintf("template_%x", h.Sum(nil)[:8])
}
