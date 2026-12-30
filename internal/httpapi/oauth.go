package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/oauth"
)

// connectPage is the page on which people allow an assistant to work for them.
const connectPage = "/oauth/authorize"

const resourceDocument = "/.well-known/oauth-protected-resource"

var (
	errAssistantOff = apiError{http.StatusNotFound, "assistant_off"}
	errAppUnknown   = apiError{http.StatusBadRequest, "app_unknown"}
)

// describeResource tells an assistant where to ask for permission (RFC 9728).
func (s *server) describeResource(w http.ResponseWriter, r *http.Request, _ store.User) error {
	site, err := s.assistantSite(r)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{
		"resource":                 site.mcp(),
		"resource_name":            site.DisplayName,
		"authorization_servers":    []string{site.address},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         strings.Fields(oauth.Scope(site.AssistantsWrite)),
	})
}

// describeServer tells an assistant how to ask for permission (RFC 8414).
func (s *server) describeServer(w http.ResponseWriter, r *http.Request, _ store.User) error {
	site, err := s.assistantSite(r)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{
		"issuer":                   site.address,
		"authorization_endpoint":   site.address + connectPage,
		"token_endpoint":           site.address + "/oauth/token",
		"registration_endpoint":    site.address + "/oauth/register",
		"revocation_endpoint":      site.address + "/oauth/revoke",
		"response_types_supported": []string{"code"},
		"grant_types_supported":    []string{"authorization_code", "refresh_token"},
		"scopes_supported":         strings.Fields(oauth.Scope(site.AssistantsWrite)),
		// Assistants have no secret. The other two are for apps that an administrator has added.
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"code_challenge_methods_supported":               []string{"S256"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

// refuse explains a problem in the format of OAuth. Only developers read the explanation, so it is
// also in the log of the server.
func refuse(w http.ResponseWriter, r *http.Request, status int, code, why string) error {
	slog.InfoContext(r.Context(), "assistant refused", "path", r.URL.Path, "error", code, "reason", why)
	return reply(w, status, map[string]string{"error": code, "error_description": why})
}

// registerClient answers assistants that introduce themselves before they ask for permission
// (RFC 7591). Every copy of an assistant gets the same ID, so there is nothing to store.
func (s *server) registerClient(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if _, err := s.assistantSite(r); err != nil {
		return err
	}
	var in struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return refuse(w, r, http.StatusBadRequest, "invalid_client_metadata", "The body is not valid JSON.")
	}
	assistant, known := "", []string{}
	for _, uri := range in.RedirectURIs {
		if a := oauth.Assistant(uri); a != "" && (assistant == "" || a == assistant) {
			assistant, known = a, append(known, uri)
		}
	}
	if assistant == "" {
		uris := strings.Join(in.RedirectURIs, " or ")
		return refuse(w, r, http.StatusBadRequest, "invalid_redirect_uri",
			"This app is unknown here. An administrator can add it with the redirect URI "+uris[:min(len(uris), 500)]+".")
	}
	return reply(w, http.StatusCreated, map[string]any{
		"client_id":                  assistant,
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                in.Name,
		"redirect_uris":              known,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// permission is what an assistant asks a person for.
type permission struct {
	// name is one of oauth.Assistants, or the name of an app.
	name  string
	appID *int64
	// write is true if the assistant asks to change things, and this person can.
	write                                       bool
	client, redirect, state, challenge, address string
	// problem is an error in the request that the assistant has to hear about.
	problem string
}

// answer is the address to which the browser takes the answer.
func (p permission) answer(values url.Values) string {
	if p.state != "" {
		values.Set("state", p.state)
	}
	// Lets the assistant notice an answer that comes from another site (RFC 9207).
	values.Set("iss", p.address)
	return oauth.Answer(p.redirect, values)
}

// readPermission returns an error if it is not certain who is asking. The answer to such a
// request must not go anywhere.
func (s *server) readPermission(r *http.Request, u store.User, query string) (permission, error) {
	site, err := s.assistantSite(r)
	if err != nil {
		return permission{}, err
	}
	in, err := url.ParseQuery(query)
	if err != nil {
		return permission{}, errAppUnknown
	}
	p := permission{client: in.Get("client_id"), redirect: in.Get("redirect_uri"), state: in.Get("state"),
		challenge: in.Get("code_challenge"), address: site.address}
	if number, ok := strings.CutPrefix(p.client, "app-"); ok {
		id, _ := strconv.ParseInt(number, 10, 64)
		app, err := s.q.App(r.Context(), store.AppParams{ID: id, BranchID: site.ID})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && app.RedirectUri != p.redirect {
			err = errAppUnknown
		}
		if err != nil {
			return permission{}, err
		}
		p.name, p.appID = app.Name, &app.ID
	} else {
		p.name = oauth.Assistant(p.redirect)
		if p.name == "" || !oauth.ValidClient(p.name, p.client) {
			// The page does not show the address, because administrators are the ones who need it.
			slog.InfoContext(r.Context(), "assistant refused", "path", r.URL.Path, "error", errAppUnknown.code, "client", p.client[:min(len(p.client), 500)], "redirect", p.redirect[:min(len(p.redirect), 500)])
			return permission{}, errAppUnknown
		}
		if !slices.Contains(site.Assistants, p.name) {
			return permission{}, errAssistantOff
		}
	}
	p.write = site.AssistantsWrite && auth.Can(u, auth.EditCourses) && oauth.Writes(in.Get("scope"))
	method, resource := in.Get("code_challenge_method"), in.Get("resource")
	switch {
	case in.Get("response_type") != "code":
		p.problem = "unsupported_response_type"
	case p.challenge == "" && p.appID == nil, p.challenge != "" && (method != "S256" || !oauth.ValidChallenge(p.challenge)):
		p.problem = "invalid_request"
	case resource != "" && !oauth.Same(resource, site.mcp()):
		p.problem = "invalid_target"
	}
	return p, nil
}

// askPermission tells the page who asks for what. If redirect is not empty, the request is wrong
// and the browser should go there right away.
func (s *server) askPermission(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.readPermission(r, u, r.URL.RawQuery)
	if err != nil {
		return err
	}
	out := struct {
		Assistant string `json:"assistant"`
		// Host receives the answer.
		Host     string `json:"host"`
		Write    bool   `json:"write"`
		Redirect string `json:"redirect"`
		Name     string `json:"name"`
		Email    string `json:"email"`
	}{Assistant: p.name, Write: p.write, Name: u.Name, Email: u.Email}
	if to, err := url.Parse(p.redirect); err == nil {
		out.Host = to.Host
	}
	if p.problem != "" {
		out.Redirect = p.answer(url.Values{"error": {p.problem}})
	}
	return reply(w, http.StatusOK, out)
}

// givePermission saves what the person decided. The browser then goes to the address in the answer.
func (s *server) givePermission(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		// Query is the one with which the assistant opened the page.
		Query string
		Allow bool
		Write bool
	}](r)
	if err != nil {
		return err
	}
	p, err := s.readPermission(r, u, in.Query)
	if err != nil {
		return err
	}
	if p.problem == "" && !in.Allow {
		p.problem = "access_denied"
	}
	if p.problem != "" {
		return reply(w, http.StatusOK, map[string]string{"redirect": p.answer(url.Values{"error": {p.problem}})})
	}
	c := store.ConnectParams{UserID: u.ID, AppID: p.appID, MayWrite: p.write && in.Write, ClientID: p.client, RedirectUri: p.redirect, Challenge: p.challenge}
	if p.appID == nil {
		c.Assistant = &p.name
	}
	code, hash := auth.NewToken()
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err := q.Connect(r.Context(), c)
		if err != nil {
			return err
		}
		if err := q.AddToken(r.Context(), store.AddTokenParams{TokenHash: hash, ConnectionID: id, Kind: "code", ExpiresAt: time.Now().Add(oauth.CodeLife)}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "assistant.connected", p.name, details{"write": c.MayWrite})
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]string{"redirect": p.answer(url.Values{"code": {code}})})
}

// credentials returns the ID and the secret of a client. Gemini sends them in the header even
// though it has no secret.
func credentials(r *http.Request) (id, secret string) {
	id, secret, ok := r.BasicAuth()
	if !ok {
		return r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	// They are encoded twice, see section 2.3.1 of RFC 6749.
	if plain, err := url.QueryUnescape(id); err == nil {
		id = plain
	}
	return id, secret
}

// issueTokens gives an assistant new tokens, at first for a code and later for a refresh token.
func (s *server) issueTokens(w http.ResponseWriter, r *http.Request, _ store.User) error {
	site, err := s.assistantSite(r)
	if err != nil {
		return err
	}
	if err := r.ParseForm(); err != nil {
		return refuse(w, r, http.StatusBadRequest, "invalid_request", "The body is not a form.")
	}
	form := r.PostForm
	kind, token := "code", form.Get("code")
	switch form.Get("grant_type") {
	case "authorization_code":
	case "refresh_token":
		kind, token = "refresh", form.Get("refresh_token")
	default:
		return refuse(w, r, http.StatusBadRequest, "unsupported_grant_type", "The grant type is neither authorization_code nor refresh_token.")
	}
	if resource := form.Get("resource"); resource != "" && !oauth.Same(resource, site.mcp()) {
		return refuse(w, r, http.StatusBadRequest, "invalid_target", "The only resource here is "+site.mcp()+".")
	}
	out := struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
	}{TokenType: "Bearer", ExpiresIn: int(oauth.AccessLife.Seconds())}
	var code, why string
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		c, err := q.LockToken(r.Context(), store.LockTokenParams{TokenHash: auth.HashToken(token), Kind: kind, BranchID: site.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			code, why = "invalid_grant", "The "+kind+" is unknown or has expired, or the person has disconnected the assistant."
			return nil
		}
		if err != nil {
			return err
		}
		if code, why = refusal(r, site, kind, c); code != "" {
			return nil
		}
		if c.UsedAt != nil && (kind == "code" || time.Since(*c.UsedAt) > oauth.Grace) {
			code, why = "invalid_grant", "The "+kind+" was used before. The connection has ended, in case somebody has stolen it."
			return q.DeleteConnection(r.Context(), c.ID)
		}
		out.RefreshToken, out.Scope = token, oauth.Scope(c.MayWrite && site.AssistantsWrite)
		add := func(kind string, life time.Duration) (string, error) {
			token, hash := auth.NewToken()
			return token, q.AddToken(r.Context(), store.AddTokenParams{TokenHash: hash, ConnectionID: c.ID, Kind: kind, ExpiresAt: time.Now().Add(life)})
		}
		if out.AccessToken, err = add("access", oauth.AccessLife); err != nil {
			return err
		}
		old := auth.HashToken(token)
		if kind == "refresh" && (c.Assistant == nil || !oauth.Rotates(*c.Assistant)) {
			err = q.ExtendToken(r.Context(), store.ExtendTokenParams{TokenHash: old, ExpiresAt: time.Now().Add(oauth.RefreshLife)})
		} else if out.RefreshToken, err = add("refresh", oauth.RefreshLife); err == nil {
			err = q.UseToken(r.Context(), old)
		}
		if err != nil {
			return err
		}
		return q.TouchConnection(r.Context(), c.ID)
	})
	if err != nil {
		return err
	}
	switch code {
	case "":
		return reply(w, http.StatusOK, out)
	case "invalid_client":
		w.Header().Set("WWW-Authenticate", `Basic realm="Open LMS"`)
		return refuse(w, r, http.StatusUnauthorized, code, why)
	}
	return refuse(w, r, http.StatusBadRequest, code, why)
}

// refusal says why an assistant cannot have tokens although its code or refresh token is good. Both
// texts are empty if it can.
func refusal(r *http.Request, site assistantSite, kind string, c store.LockTokenRow) (code, why string) {
	id, secret := credentials(r)
	verifier, redirect := r.PostForm.Get("code_verifier"), r.PostForm.Get("redirect_uri")
	switch {
	case id != c.ClientID, c.AppID != nil && subtle.ConstantTimeCompare(auth.HashToken(secret), c.SecretHash) != 1:
		return "invalid_client", "The client ID or the secret is wrong."
	case c.Assistant != nil && !slices.Contains(site.Assistants, *c.Assistant):
		return "invalid_grant", "The administrators have turned off this assistant."
	case kind == "refresh":
		return "", ""
	case c.Challenge != "" && !oauth.Proves(verifier, c.Challenge), c.Challenge == "" && verifier != "":
		return "invalid_grant", "The code verifier does not belong to this code."
	case redirect != c.RedirectUri && (redirect != "" || c.Challenge == ""):
		return "invalid_grant", "The redirect URI is not the one from the request for permission."
	}
	return "", ""
}

// revokeToken ends a connection when the person removes Open LMS from the assistant (RFC 7009).
func (s *server) revokeToken(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if err := r.ParseForm(); err != nil {
		return refuse(w, r, http.StatusBadRequest, "invalid_request", "The body is not a form.")
	}
	err := s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		c, err := q.RevokeToken(r.Context(), auth.HashToken(r.PostForm.Get("token")))
		if errors.Is(err, pgx.ErrNoRows) {
			// The assistant wanted it to be gone, and it is.
			return nil
		}
		if err != nil {
			return err
		}
		person := store.User{ID: c.ID, BranchID: c.BranchID, Name: c.Name}
		return logEvent(r.Context(), q, person, "assistant.disconnected", c.Assistant, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusOK)
	return nil
}
