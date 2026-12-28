package jobs

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestSignedRetry(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t, nil)
	q := store.New(pool)
	branch, err := q.MainBranchID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Subscribe(ctx, branch); err != nil {
		t.Fatal(err)
	}
	if err = q.LogEvent(ctx, store.LogEventParams{BranchID: branch, Action: "published", Details: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte("secret"))
		mac.Write(append([]byte(r.Header.Get("X-LMS-Timestamp")+"."), b...))
		if "sha256="+hex.EncodeToString(mac.Sum(nil)) != r.Header.Get("X-LMS-Signature") {
			t.Error("bad signature")
		}
		if calls == 1 {
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	send := func() error {
		return deliver(ctx, q, branch, config.Config{WebhookURL: srv.URL, WebhookSecret: "secret"}, srv.Client())
	}
	if send() == nil || !errors.Is(send(), pgx.ErrNoRows) {
		t.Fatal("a refused event was retried immediately")
	}
	if _, err := pool.Exec(ctx, "UPDATE webhook_outbox SET available_at=now()"); err != nil {
		t.Fatal(err)
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(send(), pgx.ErrNoRows) || calls != 2 {
		t.Fatal("delivery repeated")
	}
}
