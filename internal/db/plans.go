package db

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
)

// FreshPlans makes PostgreSQL plan each query for the values it is called with. After a few calls
// it can otherwise switch to one plan for all values. For queries with many optional filters that
// plan is a bad guess, which can take a thousand times as long.
type FreshPlans struct{ store.DBTX }

func (f FreshPlans) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return f.DBTX.Query(ctx, sql, append([]any{pgx.QueryExecModeCacheDescribe}, args...)...)
}
