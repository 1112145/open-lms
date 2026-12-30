package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/oauth"
)

// visitor is a person for whom an assistant is using the site.
type visitor struct {
	store.AssistantUserRow
	address, host string
}

type visitorKey struct{}

func visitorOf(ctx context.Context) (visitor, bool) {
	v, ok := ctx.Value(visitorKey{}).(visitor)
	return v, ok
}

// assistantServer speaks the Model Context Protocol, by which AI assistants use other systems.
func (s *server) assistantServer() http.Handler {
	tools := s.tools()
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools },
		// The host of a request behind a proxy on the same machine is not localhost.
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true, MaxRequestBodyBytes: 1 << 20})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		v, err := s.visitor(w, r)
		if err != nil {
			fail(w, r, err)
			return
		}
		// The answer is always JSON, also for a client that forgets to say that it reads streams.
		r = r.WithContext(context.WithValue(r.Context(), visitorKey{}, v))
		r.Header.Set("Accept", "application/json, text/event-stream")
		h.ServeHTTP(w, r)
	})
}

// visitor finds the person to whom the access token belongs. Without a good one, the answer tells
// the assistant where to get it.
func (s *server) visitor(w http.ResponseWriter, r *http.Request) (visitor, error) {
	site, err := s.assistantSite(r)
	if err != nil {
		return visitor{}, err
	}
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if strings.EqualFold(scheme, "Bearer") {
		row, err := s.q.AssistantUser(r.Context(), store.AssistantUserParams{TokenHash: auth.HashToken(token), BranchID: site.ID})
		if !errors.Is(err, pgx.ErrNoRows) {
			return visitor{row, site.address, r.Host}, err
		}
	}
	challenge := `Bearer resource_metadata="` + site.address + resourceDocument + `/mcp", scope="` + oauth.Scope(site.AssistantsWrite) + `"`
	if token != "" {
		challenge += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	return visitor{}, errUnauthorized
}

// answer keeps what a route of the API answers to a tool.
type answer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *answer) Header() http.Header         { return a.header }
func (a *answer) WriteHeader(status int)      { a.status = status }
func (a *answer) Write(b []byte) (int, error) { return a.body.Write(b) }

// call uses a route of the API for the person. That way an assistant can do the same as the pages,
// with the same checks and the same entries in the log, and nothing else.
func (s *server) call(ctx context.Context, method, path string, in, out any) error {
	v, _ := visitorOf(ctx)
	var body io.Reader = http.NoBody
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, v.address+path, body)
	if err != nil {
		return err
	}
	r.Host = v.host
	a := &answer{header: http.Header{}, status: http.StatusOK}
	s.api.ServeHTTP(a, r)
	if a.status >= 300 {
		var e struct{ Error string }
		if err := json.Unmarshal(a.body.Bytes(), &e); err != nil {
			return err
		}
		return apiError{a.status, e.Error}
	}
	switch out := out.(type) {
	case nil:
		return nil
	case *[]byte:
		*out = a.body.Bytes()
		return nil
	}
	return json.Unmarshal(a.body.Bytes(), out)
}

// problem is an error that the assistant reads and can explain to the person.
type problem string

func (p problem) Error() string { return string(p) }

// problems has the errors of the API for which there is something useful to say.
var problems = map[string]problem{
	errNotFound.code:     "There is nothing with this ID, or this person may not see it.",
	errForbidden.code:    "This person may not do that in Open LMS.",
	errInvalid.code:      "Open LMS did not accept these values. Compare them with the description of the tool.",
	errLocked.code:       "This lesson opens once the lessons before it are done.",
	errCourseLocked.code: "This course opens once the courses that it requires are completed. get_my_course lists them.",
	errNotPublished.code: "People can only get a published course. Someone has to publish it in Open LMS first.",
	errRateLimited.code:  "These were too many calls. Wait a minute before the next one.",
	errTooLarge.code:     "This is too large for Open LMS.",
}

// explain hides what went wrong inside, which is only in the log of the server.
func explain(ctx context.Context, tool string, err error) error {
	var p problem
	if errors.As(err, &p) {
		return p
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	var e apiError
	if errors.As(err, &e) {
		if p, ok := problems[e.code]; ok {
			return p
		}
		if e.status < 500 {
			return problem("Open LMS refused this: " + strings.ReplaceAll(e.code, "_", " ") + ".")
		}
	}
	slog.ErrorContext(ctx, "tool failed", "tool", tool, "error", err)
	return problem("Something went wrong in Open LMS. Try again later.")
}

// tool describes something that an assistant can do for a person.
type tool struct {
	name, title, about string
	// who can use it. Assistants of other people do not even see it.
	who func(visitor) bool
	// write is true for a tool that changes something, and replaces for one that overwrites it.
	write, replaces bool
	// choices are the only values that a parameter can have.
	choices map[string][]any
}

func (t tool) open(v visitor) bool { return t.who(v) && (v.MayWrite || !t.write) }

func everyone(visitor) bool    { return true }
func managers(v visitor) bool  { return v.HasTeam }
func editors(v visitor) bool   { return auth.Can(v.User, auth.EditCourses) }
func reporters(v visitor) bool { return auth.Can(v.User, auth.ViewReports) }

type toolbox struct {
	mcp   *mcp.Server
	limit *auth.Limiter
	zone  *time.Location
	tools map[string]tool
}

// instructions reach the assistant together with the tools. ChatGPT reads the first 512 characters.
const instructions = `Open LMS is the training site of an organization. The tools show only what the connected person may see. search finds lessons and fetch reads them. list_my_courses has the assigned courses with their due dates. Completing lessons, taking quizzes and handing in work are possible only in Open LMS itself, at the url in each result. New courses and lessons stay drafts until a person has reviewed and published them there.`

func newToolbox(limit *auth.Limiter, zone *time.Location) *toolbox {
	b := &toolbox{limit: limit, zone: zone, tools: map[string]tool{}}
	b.mcp = mcp.NewServer(&mcp.Implementation{Name: "open-lms", Title: "Open LMS", Version: "1"}, &mcp.ServerOptions{
		Instructions: instructions,
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		// Everyone sees other tools, and only until an administrator changes the settings.
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) { c.CacheScope, c.TTLMs = "private", 60_000 },
	})
	b.mcp.AddReceivingMiddleware(b.guard)
	return b
}

// guard shows and runs only the tools that are open to the person. Requests run outside of the
// goroutine that net/http watches, so a panic here would stop the whole server.
func (b *toolbox) guard(next mcp.MethodHandler) mcp.MethodHandler {
	refused := func(why string) (mcp.Result, error) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: why}}}, nil
	}
	return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(ctx, "panic in a tool", "method", method, "error", p, "stack", string(debug.Stack()))
				res, err = nil, errors.New("something went wrong in Open LMS")
			}
		}()
		v, _ := visitorOf(ctx)
		if call, ok := req.(*mcp.CallToolRequest); ok {
			if t, ok := b.tools[call.Params.Name]; ok && !t.open(v) {
				if t.who(v) {
					return refused("This connection may only read. To allow changes, the person disconnects the assistant in Open LMS and connects it again.")
				}
				return refused(string(problems[errForbidden.code]))
			}
			key := strconv.FormatInt(v.User.ID, 10)
			if !b.limit.Allow(key) {
				return refused(string(problems[errRateLimited.code]))
			}
			b.limit.Add(key)
		}
		res, err = next(ctx, method, req)
		if list, ok := res.(*mcp.ListToolsResult); ok {
			list.Tools = slices.DeleteFunc(slices.Clone(list.Tools), func(t *mcp.Tool) bool { return !b.tools[t.Name].open(v) })
		}
		return res, err
	}
}

// add offers a tool. The fields of In become its parameters. What work returns is sent as JSON.
func add[In any](b *toolbox, t tool, work func(ctx context.Context, v visitor, in In) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	simplify(schema)
	for name, values := range t.choices {
		schema.Properties[name].Enum = values
	}
	closed := false
	scope := []string{oauth.Read}
	if t.write {
		scope = []string{oauth.Write}
	}
	var params any = schema
	if len(schema.Properties) == 0 {
		// The library would leave out the empty list, which some assistants require.
		params = map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	}
	m := &mcp.Tool{Name: t.name, Title: t.title, Description: t.about, InputSchema: params,
		Annotations: &mcp.ToolAnnotations{Title: t.title, ReadOnlyHint: !t.write, DestructiveHint: &t.replaces, OpenWorldHint: &closed},
		// ChatGPT looks here for the permission that a tool needs.
		Meta: mcp.Meta{"securitySchemes": []any{map[string]any{"type": "oauth2", "scopes": scope}}}}
	if t.name == profileTool {
		m.Meta["openai/profile"] = true
		text := map[string]any{"type": "string"}
		m.OutputSchema = map[string]any{"type": "object", "properties": map[string]any{"id": text, "name": text, "email": text},
			"required": []string{"id"}, "additionalProperties": false}
	}
	b.tools[t.name] = t
	mcp.AddTool(b.mcp, m, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		v, _ := visitorOf(ctx)
		out, err := work(ctx, v, in)
		if err != nil {
			return nil, nil, explain(ctx, t.name, err)
		}
		// Without escaping, because & and < in a lesson are easier to read as they are.
		var text bytes.Buffer
		e := json.NewEncoder(&text)
		e.SetEscapeHTML(false)
		if err := e.Encode(out); err != nil {
			return nil, nil, explain(ctx, t.name, err)
		}
		found := json.RawMessage(localTimes(bytes.TrimSpace(text.Bytes()), b.zone))
		// The text is for assistants that cannot read structured content, such as Gemini.
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(found)}}}, found, nil
	})
}

// simplify leaves out that a list can be null, which Gemini does not understand.
func simplify(s *jsonschema.Schema) {
	if slices.Contains(s.Types, "array") {
		s.Type, s.Types = "array", nil
	}
	if s.Items != nil {
		simplify(s.Items)
	}
	for _, p := range s.Properties {
		simplify(p)
	}
}

var moment = regexp.MustCompile(`"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z"`)

// localTimes writes times in the time zone of the organization. A course that is due at the end of
// a day would otherwise often seem to be due on another one.
func localTimes(text []byte, zone *time.Location) []byte {
	return moment.ReplaceAllFunc(text, func(m []byte) []byte {
		t, err := time.Parse(`"`+time.RFC3339Nano+`"`, string(m))
		if err != nil {
			return m
		}
		return []byte(t.In(zone).Format(`"` + time.RFC3339 + `"`))
	})
}
