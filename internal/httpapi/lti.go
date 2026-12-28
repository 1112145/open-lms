package httpapi

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

const claim = "https://purl.imsglobal.org/spec/lti/claim/"

func (s *server) toolKey() jose.JSONWebKey {
	k := jose.JSONWebKey{Key: &s.cfg.LTI.Key.PublicKey, Use: "sig", Algorithm: string(jose.RS256)}
	digest, _ := k.Thumbprint(crypto.SHA256)
	k.KeyID = base64.RawURLEncoding.EncodeToString(digest)
	return k
}

func (s *server) toolKeys(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if s.cfg.LTI.Key == nil {
		return errNotFound
	}
	return reply(w, 200, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{s.toolKey()}})
}

func (s *server) toolLesson(r *http.Request, u store.User, kind string) (int64, myLesson, error) {
	main, err := s.q.MainBranchID(r.Context())
	if err != nil {
		return 0, myLesson{}, err
	}
	if main != u.BranchID {
		return 0, myLesson{}, errNotFound
	}
	id, l, err := openLesson(r, s.q, u.ID)
	if err == nil && l.Kind != kind {
		err = errNotFound
	}
	return id, l, err
}

// Only the operator can choose the tool login, target, and return addresses.
func (s *server) launchLTI(w http.ResponseWriter, r *http.Request, u store.User) error {
	tool := s.cfg.LTI
	if tool.Key == nil {
		return errNotFound
	}
	id, l, err := s.toolLesson(r, u, "lti")
	if err != nil {
		return err
	}
	hint, hash := auth.NewToken()
	if err = s.q.StartLTI(r.Context(), store.StartLTIParams{CourseID: id, LessonID: l.ID, UserID: u.ID, Hint: hash}); err != nil {
		return err
	}
	params := url.Values{"iss": {s.cfg.BaseURL}, "client_id": {tool.Client}, "target_link_uri": {tool.Target}, "login_hint": {hint}, "lti_message_hint": {hint}, "lti_deployment_id": {tool.Deployment}}
	http.Redirect(w, r, tool.Login+"?"+params.Encode(), http.StatusSeeOther)
	return nil
}

var toolPost = template.Must(template.New("tool").Parse(`<!doctype html><meta charset="utf-8">
<title>Open LMS</title><form method="post" action="{{.Redirect}}">
<input type="hidden" name="id_token" value="{{.Token}}">
<input type="hidden" name="state" value="{{.State}}"><button>Continue</button></form>
<script nonce="{{.Nonce}}">document.forms[0].submit()</script>`))

func (s *server) authorizeTool(w http.ResponseWriter, r *http.Request, u store.User) error {
	tool := s.cfg.LTI
	if tool.Key == nil {
		return errNotFound
	}
	q := r.URL.Query()
	hint, state, nonce := q.Get("login_hint"), q.Get("state"), q.Get("nonce")
	if q.Get("client_id") != tool.Client || q.Get("redirect_uri") != tool.Redirect || q.Get("response_type") != "id_token" || q.Get("response_mode") != "form_post" || q.Get("scope") != "openid" || q.Get("prompt") != "none" || state == "" || nonce == "" || len(state) > 4096 || len(nonce) > 512 || len(hint) != 43 || q.Get("lti_message_hint") != hint {
		return errInvalid
	}
	link, err := s.q.ConsumeLTI(r.Context(), store.ConsumeLTIParams{UserID: u.ID, Hint: auth.HashToken(hint)})
	if err != nil {
		return err
	}
	lessonID := strconv.FormatInt(link.LessonID, 10)
	r.SetPathValue("id", strconv.FormatInt(link.CourseID, 10))
	r.SetPathValue("lesson", lessonID)
	_, lesson, err := s.toolLesson(r, u, "lti")
	if err != nil {
		return err
	}
	now := time.Now()
	payload, err := json.Marshal(map[string]any{
		"iss": s.cfg.BaseURL, "aud": tool.Client, "sub": strconv.FormatInt(u.ID, 10),
		"iat": now.Unix(), "exp": now.Add(3 * time.Minute).Unix(), "nonce": nonce,
		claim + "message_type": "LtiResourceLinkRequest", claim + "version": "1.3.0",
		claim + "deployment_id": tool.Deployment, claim + "target_link_uri": tool.Target,
		claim + "resource_link": map[string]string{"id": lessonID, "title": lesson.Title},
		claim + "roles":         []string{"http://purl.imsglobal.org/vocab/lis/v2/membership#Learner"},
	})
	if err != nil {
		return err
	}
	opts := (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", s.toolKey().KeyID)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: tool.Key}, opts)
	if err != nil {
		return err
	}
	sig, err := signer.Sign(payload)
	if err != nil {
		return err
	}
	token, err := sig.CompactSerialize()
	if err != nil {
		return err
	}
	pageNonce, _ := auth.NewToken()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action "+tool.Redirect+"; script-src 'nonce-"+pageNonce+"'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	return toolPost.Execute(w, struct{ Redirect, Token, State, Nonce string }{tool.Redirect, token, state, pageNonce})
}
