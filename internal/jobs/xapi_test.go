package jobs

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/google/uuid"
)

func TestXAPI(t *testing.T) {
	id := uuid.New()
	bodies := make(chan []byte, 2)
	lrs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		if user != "test" || password != "local" || r.Method != "PUT" || r.URL.Path != "/statements" || r.URL.Query().Get("statementId") != id.String() || r.Header.Get("X-Experience-API-Version") != "1.0.3" {
			t.Error("invalid LRS request")
		}
		data, _ := io.ReadAll(r.Body)
		bodies <- data
		w.WriteHeader(204)
	}))
	defer lrs.Close()
	c := config.Config{BaseURL: "https://lms.example.org", XAPIURL: lrs.URL, XAPIUser: "test", XAPIPassword: "local"}
	s := enroll.Statement{ID: id, Course: 82, User: 12, At: time.Now()}
	for range 2 {
		if err := sendStatement(t.Context(), c, s); err != nil {
			t.Fatal(err)
		}
	}
	first := <-bodies
	if !bytes.Equal(first, <-bodies) || !bytes.Contains(first, []byte(`"completion":true`)) {
		t.Fatal(string(first))
	}
	if os.Getenv("TEST_XAPI_VALIDATOR") != "" {
		cmd := exec.CommandContext(t.Context(), "node", "-e", `const warnings=require('@learninglocker/xapi-validation').default(JSON.parse(require('node:fs').readFileSync(0,'utf8'))); if(warnings.length) {console.error(warnings);process.exit(1)}`)
		cmd.Stdin = bytes.NewReader(first)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, output)
		}
	}
}
