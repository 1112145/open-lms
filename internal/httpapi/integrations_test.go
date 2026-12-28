package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestIntegrationScopesAndLeavers(t *testing.T) {
	a := newApp(t, nil)
	owner := a.addUser("owner@example.com", auth.Admin)
	admin := a.signIn(owner.Email)
	type issued struct {
		ID  int64
		Key string
	}
	key := func(scope string) issued {
		return parse[issued](t, admin.want(201, "", "POST", "/api/settings/keys", `{"name":"Test","scopes":["`+scope+`"]}`))
	}
	read, sync := key("users.read"), key("directory.sync")
	if strings.Contains(admin.want(200, "", "GET", "/api/settings/keys", "").Body.String(), sync.Key) {
		t.Fatal("key exposed")
	}
	call := func(k issued, status int, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://lms.example.com"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+k.Key)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	const users = "/api/scim/v2/Users"
	for _, rt := range (&server{}).routes() {
		if strings.HasPrefix(rt.path, "/api/v1/") || strings.HasPrefix(rt.path, "/api/scim/") {
			admin.want(401, "", rt.method, pathParam.ReplaceAllString(rt.path, "0"), "")
		}
	}
	call(read, 200, "GET", "/api/v1/users", "")
	call(read, 403, "GET", "/api/v1/progress", "")
	call(read, 403, "POST", users, "{}")
	call(sync, 403, "DELETE", users+"/"+str(owner.ID), "")
	created := call(sync, 201, "POST", users, `{"userName":"staff@example.com","externalId":"42","displayName":"Lan","active":true}`)
	path := created.Header().Get("Location")
	if !strings.Contains(call(sync, 200, "GET", users+"?filter=externalId%20eq%20%2242%22", "").Body.String(), `"totalResults":1`) {
		t.Fatal("filter")
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET password_hash=$1 WHERE email='staff@example.com'", owner.PasswordHash); err != nil {
		t.Fatal(err)
	}
	learner := a.signIn("staff@example.com")
	call(sync, 200, "PATCH", path, `{"Operations":[{"op":"Replace","path":"active","value":false}]}`)
	learner.want(401, "", "GET", "/api/me", "")
	call(sync, 200, "PATCH", path, `{"Operations":[{"op":"replace","value":{"active":true}}]}`)
	learner.want(401, "", "GET", "/api/me", "")
	call(sync, 204, "DELETE", path, "")
	admin.want(204, "", "DELETE", "/api/settings/keys/"+str(sync.ID), "")
	call(sync, 401, "GET", users, "")
}
