package db_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/testdb"
)

var param = regexp.MustCompile(`@\w+|sqlc\.narg\('\w+'\)`)
var embed = regexp.MustCompile(`sqlc\.embed\((\w+)\)`)

// Every query must have an index it can use. With sequential scans discouraged, PostgreSQL
// falls back to one only when no index fits, which would be slow once the table is large.
func TestQueriesUseIndexes(t *testing.T) {
	pool := testdb.New(t, nil)
	conn, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), "SET enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("queries/*.sql")
	checked := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range strings.Split(string(b), "-- name: ")[1:] {
			name, sql, _ := strings.Cut(q, "\n")
			sql = embed.ReplaceAllString(sql, "$1.*")
			numbers := map[string]string{}
			sql = param.ReplaceAllStringFunc(sql, func(p string) string {
				if numbers[p] == "" {
					numbers[p] = "$" + strconv.Itoa(len(numbers)+1)
				}
				return numbers[p]
			})
			// The simple protocol sends the placeholders as they are, which GENERIC_PLAN needs.
			res, err := conn.Conn().PgConn().Exec(t.Context(), "EXPLAIN (GENERIC_PLAN) "+sql).ReadAll()
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			var plan strings.Builder
			for _, row := range res[0].Rows {
				plan.WriteString(string(row[0]) + "\n")
			}
			if strings.Contains(plan.String(), "Seq Scan") {
				t.Errorf("%s has no index to use:\n%s", name, plan.String())
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no queries were checked")
	}
}
