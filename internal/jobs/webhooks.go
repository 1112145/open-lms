package jobs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// Webhooks run outside the email queues. The target and signing key are
// operator settings, so course authors cannot direct requests to arbitrary hosts.
func StartWebhooks(ctx context.Context, q *store.Queries, cfg config.Config) error {
	if cfg.WebhookURL == "" {
		return nil
	}
	branch, err := q.BranchBySlug(ctx, cfg.WebhookBranch)
	if err != nil {
		return err
	}
	if err := q.Subscribe(ctx, branch); err != nil {
		return err
	}
	go func() {
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		for ctx.Err() == nil {
			err := deliver(ctx, q, branch, cfg, client)
			if err == nil {
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				slog.Warn("webhook delivery failed, retry scheduled", "branch", branch)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
	return nil
}

func deliver(ctx context.Context, q *store.Queries, branch int64, cfg config.Config, client *http.Client) error {
	e, err := q.ClaimWebhook(ctx, branch)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"id": e.ID, "event": e.Action, "actor_id": e.ActorID, "target": e.TargetName, "created_at": e.CreatedAt})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", cfg.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LMS-Timestamp", stamp)
	req.Header.Set("X-LMS-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("webhook refused")
	}
	return q.FinishWebhook(ctx, e.ID)
}
