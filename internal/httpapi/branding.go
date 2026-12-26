package httpapi

import (
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
)

// The logo's address contains its file id, so browsers fetch a new logo right away.
func brandingView(name, color string, logo *uuid.UUID) map[string]any {
	v := map[string]any{"name": name, "color": color, "logo": nil}
	if logo != nil {
		v["logo"] = "/api/branding/logo?v=" + logo.String()
	}
	return v
}

func (s *server) getBranding(w http.ResponseWriter, r *http.Request, _ store.User) error {
	b, err := s.q.MainBranding(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, brandingView(b.DisplayName, b.Color, b.LogoID))
}

// getLogo is public, because the sign-in page shows it.
func (s *server) getLogo(w http.ResponseWriter, r *http.Request, _ store.User) error {
	f, err := s.q.MainLogo(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	return s.storage.Serve(w, r, f)
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// readable reports whether white text on the color has the contrast that WCAG asks for.
func readable(color string) bool {
	luminance := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		n, err := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return false
		}
		c := float64(n) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		luminance += weight * c
	}
	return 1.05/(luminance+0.05) >= 4.5
}

func (s *server) setBranding(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		Name, Color string
		// LogoID is a new logo. Without it, the logo stays unless RemoveLogo is set.
		LogoID     *uuid.UUID `json:"logo_id"`
		RemoveLogo bool       `json:"remove_logo"`
	}](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	color := strings.ToLower(in.Color)
	if !hexColor.MatchString(color) || !readable(color) {
		return errBadColor
	}
	var logo *uuid.UUID
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		switch {
		case in.LogoID != nil:
			f, err := q.FileInBranch(r.Context(), store.FileInBranchParams{ID: *in.LogoID, BranchID: u.BranchID})
			if err != nil {
				return err
			}
			if !f.Ready || !strings.HasPrefix(f.ContentType, "image/") || f.ContentType == "image/svg+xml" {
				return errBadFile
			}
			logo = &f.ID
		case !in.RemoveLogo:
			b, err := q.Branding(r.Context(), u.BranchID)
			if err != nil {
				return err
			}
			logo = b.LogoID
		}
		if err := q.SetBranding(r.Context(), store.SetBrandingParams{ID: u.BranchID, DisplayName: name, Color: color, LogoID: logo}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "branding.changed", name, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, brandingView(name, color, logo))
}
