package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/oauth"
)

var errAssistantsOff = apiError{http.StatusNotFound, "assistants_off"}

// assistantSite is what an assistant has to know about the site that a request came to.
type assistantSite struct {
	store.AssistantSiteRow
	address string
}

func (a assistantSite) mcp() string { return a.address + "/mcp" }

// assistantSite fails where the administrators have not turned on any assistant.
func (s *server) assistantSite(r *http.Request) (assistantSite, error) {
	row, err := s.q.AssistantSite(r.Context(), requestHost(r))
	if err == nil && !row.Open {
		err = errAssistantsOff
	}
	return assistantSite{row, s.siteAddress(r, row.Domain)}, err
}

func (s *server) getAssistants(w http.ResponseWriter, r *http.Request, u store.User) error {
	site, err := s.q.AssistantSite(r.Context(), requestHost(r))
	if err != nil {
		return err
	}
	rows, err := s.q.Apps(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	type app struct {
		ID          int64     `json:"id"`
		Name        string    `json:"name"`
		ClientID    string    `json:"client_id"`
		RedirectURI string    `json:"redirect_uri"`
		CreatedAt   time.Time `json:"created_at"`
	}
	apps := []app{}
	for _, a := range rows {
		apps = append(apps, app{a.ID, a.Name, appClient(a.ID), a.RedirectUri, a.CreatedAt})
	}
	return reply(w, http.StatusOK, map[string]any{"address": s.siteAddress(r, site.Domain), "assistants": site.Assistants,
		"write": site.AssistantsWrite, "apps": apps})
}

func (s *server) setAssistants(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		Assistants []string
		// Write lets assistants change things for people who allow it.
		Write *bool
	}](r)
	if err != nil {
		return err
	}
	if in.Assistants == nil || in.Write == nil ||
		slices.ContainsFunc(in.Assistants, func(a string) bool { return !slices.Contains(oauth.Assistants, a) }) {
		return errInvalid
	}
	chosen := slices.DeleteFunc(slices.Clone(oauth.Assistants), func(a string) bool { return !slices.Contains(in.Assistants, a) })
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.SetAssistants(r.Context(), store.SetAssistantsParams{ID: u.BranchID, Assistants: chosen, AssistantsWrite: *in.Write}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "assistants.changed", "", details{"assistants": chosen, "write": *in.Write})
	})
	if err != nil {
		return err
	}
	return s.getAssistants(w, r, u)
}

// appClient is the client ID of an app that an administrator has added.
func appClient(id int64) string { return "app-" + strconv.FormatInt(id, 10) }

// addApp is for assistants that need a secret, and for those that nobody here has heard of. Only
// this answer contains the secret.
func (s *server) addApp(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		Name        string
		RedirectURI string `json:"redirect_uri"`
	}](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	if !oauth.ValidRedirect(in.RedirectURI) {
		return errBadURL
	}
	secret, hash := auth.NewToken()
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err = q.AddApp(r.Context(), store.AddAppParams{BranchID: u.BranchID, Name: name, RedirectUri: in.RedirectURI, SecretHash: hash})
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "app.created", name, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]any{"id": id, "client_id": appClient(id), "secret": secret})
}

// deleteApp also ends every connection of the app.
func (s *server) deleteApp(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		name, err := q.DeleteApp(r.Context(), store.DeleteAppParams{ID: id, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "app.deleted", name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// myAssistants lists what the person has connected.
func (s *server) myAssistants(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.Connections(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type connection struct {
		ID int64 `json:"id"`
		// Assistant is one of oauth.Assistants, or the name of an app.
		Assistant string    `json:"assistant"`
		Write     bool      `json:"write"`
		CreatedAt time.Time `json:"created_at"`
		UsedAt    time.Time `json:"used_at"`
	}
	out := []connection{}
	for _, c := range rows {
		out = append(out, connection{c.ID, c.Assistant, c.MayWrite, c.CreatedAt, c.UsedAt})
	}
	return reply(w, http.StatusOK, map[string][]connection{"connections": out})
}

func (s *server) disconnect(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		name, err := q.Disconnect(r.Context(), store.DisconnectParams{ID: id, UserID: u.ID})
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "assistant.disconnected", name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
