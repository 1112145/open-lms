package httpapi

import (
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

func TestCustomRole(t *testing.T) {
	a := newApp(t, nil)
	admin := a.signIn(a.addUser("admin@example.com", auth.Admin).Email)
	learner := a.addUser("student@example.com", auth.Learner)
	c := a.signIn(learner.Email)
	const roles = "/api/settings/roles"
	c.want(403, "", "GET", "/api/groups", "")
	admin.want(400, "", "POST", roles, `{"name":"Escalate","permissions":["settings.manage"]}`)
	id := str(parse[created](t, admin.want(201, "", "POST", roles, `{"name":"Team","permissions":["groups.manage"]}`)).ID)
	admin.want(200, "", "PUT", "/api/users/"+str(learner.ID), `{"name":"Team","role":"learner","disabled":false,"custom_role_id":`+id+`}`)
	c.want(200, "", "GET", "/api/groups", "")
	c.want(403, "", "GET", roles, "")
	admin.want(204, "", "DELETE", roles+"/"+id, "")
	c.want(403, "", "GET", "/api/groups", "")
}
