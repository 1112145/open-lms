// Speed test prototype, not product code.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	// Planned libraries, imported so that build times are realistic.
	_ "github.com/coreos/go-oidc/v3/oidc"
	_ "github.com/crewjam/saml/samlsp"
	_ "github.com/minio/minio-go/v7"
	_ "github.com/pressly/goose/v3"
	_ "github.com/riverqueue/river"
	_ "github.com/riverqueue/river/riverdriver/riverpgxv5"
)

type course struct {
	ID      int64      `json:"id"`
	Title   string     `json:"title"`
	DueAt   *time.Time `json:"due_at"`
	Lessons int        `json:"lessons"`
	Done    int        `json:"done"`
}

const dashboardSQL = `
SELECT c.id, c.title, e.due_at,
  (SELECT count(*) FROM lessons l WHERE l.course_id = c.id)::int,
  (SELECT count(*) FROM lesson_progress p WHERE p.user_id = e.user_id AND p.course_id = c.id)::int
FROM enrollments e JOIN courses c ON c.id = e.course_id
WHERE e.user_id = $1 ORDER BY e.due_at, c.id`

const completeSQL = `
INSERT INTO lesson_progress (user_id, course_id, lesson_id) VALUES ($1, $2, $3)
ON CONFLICT (user_id, course_id, lesson_id) DO UPDATE SET completed_at = now()`

func main() {
	start := time.Now()
	db, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Ping(context.Background()); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/users/{id}/dashboard", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		rows, err := db.Query(r.Context(), dashboardSQL, id)
		if err != nil {
			http.Error(w, "db", http.StatusInternalServerError)
			return
		}
		out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[course])
		if err != nil {
			http.Error(w, "db", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("PUT /api/users/{id}/courses/{course}/lessons/{lesson}/complete", func(w http.ResponseWriter, r *http.Request) {
		var v [3]int64
		for i, k := range []string{"id", "course", "lesson"} {
			n, err := strconv.ParseInt(r.PathValue(k), 10, 64)
			if err != nil {
				http.Error(w, "bad id", http.StatusBadRequest)
				return
			}
			v[i] = n
		}
		if _, err := db.Exec(r.Context(), completeSQL, v[0], v[1], v[2]); err != nil {
			http.Error(w, "db", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	log.Printf("ready after %s", time.Since(start))
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
