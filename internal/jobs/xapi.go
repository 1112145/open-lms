package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

type statementWorker struct {
	river.WorkerDefaults[enroll.Statement]
	pool *pgxpool.Pool
	cfg  config.Config
}

func (w *statementWorker) Work(ctx context.Context, job *river.Job[enroll.Statement]) error {
	if w.cfg.XAPIURL == "" {
		return nil
	}
	q := store.New(w.pool)
	main, err := q.MainBranchID(ctx)
	if err != nil {
		return err
	}
	if _, err := q.UserInBranch(ctx, store.UserInBranchParams{BranchID: main, ID: job.Args.User}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	return sendStatement(ctx, w.cfg, job.Args)
}

// PUT with a persistent statement id makes a retry after a lost response safe.
func sendStatement(ctx context.Context, c config.Config, s enroll.Statement) error {
	payload, err := json.Marshal(map[string]any{
		"id":        s.ID,
		"actor":     map[string]any{"objectType": "Agent", "account": map[string]string{"homePage": c.BaseURL, "name": strconv.FormatInt(s.User, 10)}},
		"verb":      map[string]any{"id": "http://adlnet.gov/expapi/verbs/completed", "display": map[string]string{"en": "completed"}},
		"object":    map[string]string{"objectType": "Activity", "id": fmt.Sprintf("%s/learn/%d", c.BaseURL, s.Course)},
		"timestamp": s.At.UTC().Format(time.RFC3339Nano),
		"result":    map[string]bool{"completion": true},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", c.XAPIURL+"/statements?statementId="+s.ID.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.XAPIUser, c.XAPIPassword)
	req.Header.Set("X-Experience-API-Version", "1.0.3")
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 {
		return fmt.Errorf("xAPI statement returned status %d", resp.StatusCode)
	}
	return nil
}
