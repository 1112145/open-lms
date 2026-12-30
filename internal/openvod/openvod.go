// Package openvod shows videos that are kept in Open VOD. Its player only plays a video for
// somebody with a token, and the tokens are signed here. See
// https://github.com/1112145/open-vod/blob/main/docs/embedding.md.
package openvod

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/1112145/open-lms/internal/config"
)

// Lifetime is how long a token lasts. The page gets a new one while a longer video plays, so
// people who may no longer see a lesson cannot go on watching for much longer than this.
const Lifetime = time.Hour

type Viewer struct {
	// ID tells viewers apart, for example to limit in how many places one of them can watch.
	ID int64
	// Watermark is shown over the video, if the library is set up to do that.
	Watermark string
	// Language is that of the controls, such as vi.
	Language string
}

var videoPath = regexp.MustCompile(`^/embed/[\w.~-]+/([\w-]{1,100})$`)

// Address returns the address of a video without its token, which is what a lesson keeps. It
// reports false for every other page.
func Address(c config.OpenVOD, raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || c.URL == "" || !strings.EqualFold(u.Scheme+"://"+u.Host, c.URL) || !videoPath.MatchString(u.Path) {
		return "", false
	}
	address := c.URL + u.Path
	if start, err := strconv.Atoi(u.Query().Get("start")); err == nil && start > 0 {
		address += "?start=" + strconv.Itoa(start)
	}
	return address, true
}

// NeedsToken reports whether an address was copied from Open VOD as it is, with a gap for the
// token.
func NeedsToken(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Query().Get("token") == "{token}"
}

// Sign returns the address with which one viewer can play a video from now on. It is empty for
// pages that are not videos of Open VOD.
func Sign(c config.OpenVOD, address string, v Viewer, now time.Time) (string, error) {
	address, ok := Address(c, address)
	if !ok {
		return "", nil
	}
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"vid": videoPath.FindStringSubmatch(u.Path)[1],
		"sub": strconv.FormatInt(v.ID, 10),
		// Open VOD refuses longer texts.
		"wm":  strings.ToValidUTF8(v.Watermark[:min(len(v.Watermark), 200)], ""),
		"exp": now.Add(Lifetime).Unix(),
	})
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: []byte(c.Secret)},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", c.KeyID))
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(claims)
	if err != nil {
		return "", err
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("token", token)
	q.Set("lang", v.Language)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
