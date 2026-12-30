// Package content checks what instructors put into lessons.
package content

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

var policy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "hr", "h2", "h3", "h4", "strong", "em", "u", "s", "blockquote", "pre", "code", "ul", "ol", "li")
	p.AllowAttrs("href").OnElements("a")
	p.AllowURLSchemes("https", "http", "mailto")
	p.RequireParseableURLs(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	// Images must be uploaded, so that lessons do not depend on other sites.
	p.AllowAttrs("src").Matching(regexp.MustCompile(`^/api/files/[0-9a-f-]{36}$`)).OnElements("img")
	p.AllowRelativeURLs(true)
	p.AllowAttrs("alt").OnElements("img")
	return p
}()

// CleanHTML removes everything the lesson editor cannot produce, such as scripts.
func CleanHTML(s string) string { return policy.Sanitize(s) }

var youtubeID = regexp.MustCompile(`^[\w-]{6,20}$`)

// frameURL finds the address in the code with which other sites let people embed something.
func frameURL(code string) string {
	tokens := html.NewTokenizer(strings.NewReader(code))
	for tokens.Next() != html.ErrorToken {
		tag := tokens.Token()
		if tag.Data != "iframe" {
			continue
		}
		for _, a := range tag.Attr {
			if a.Key == "src" {
				return a.Val
			}
		}
	}
	return ""
}

// EmbedURL checks an address to show inside a lesson. It also takes the code of an iframe, of
// which only the address is kept. YouTube links are turned into the form that YouTube allows
// inside other pages. The site's own hosts are refused, because an embedded page of our own could
// act for the learner.
func EmbedURL(raw string, own ...string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "<") {
		raw = strings.TrimSpace(frameURL(raw))
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", false
	}
	if slices.ContainsFunc(own, func(host string) bool { return strings.EqualFold(u.Host, host) }) {
		return "", false
	}
	var id string
	switch strings.TrimPrefix(strings.ToLower(u.Host), "www.") {
	case "youtu.be":
		id = strings.TrimPrefix(u.Path, "/")
	case "youtube.com", "m.youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		}
	}
	if youtubeID.MatchString(id) {
		return "https://www.youtube-nocookie.com/embed/" + id, true
	}
	return u.String(), true
}
