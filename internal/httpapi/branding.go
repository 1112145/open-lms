package httpapi

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-lms/internal/db/store"
)

// getBranding also tells the sign-in page how people can sign in and create an account.
func (s *server) getBranding(w http.ResponseWriter, r *http.Request, _ store.User) error {
	b, err := s.siteBranding(r)
	if err != nil {
		return err
	}
	v := map[string]any{"scorm": s.cfg.SCORMURL != "", "cmi5": b.Slug == "main" && s.cfg.Catapult.URL != "", "lti": b.Slug == "main" && s.cfg.LTI.Key != nil, "ai": s.cfg.AIURL != "" && b.Slug == s.cfg.AIBranch, "branch": b.Slug, "name": b.DisplayName, "color": b.Color, "domain": b.Domain, "logo": nil, "signup": nil, "assistants": nil}
	providers := []string{}
	for _, p := range s.sso {
		providers = append(providers, p.ID)
	}
	v["sso"] = providers
	if b.LogoID != nil {
		// The address contains the file id, so browsers fetch a new logo right away.
		v["logo"] = "/api/branding/logo?v=" + b.LogoID.String()
	}
	if b.SignupOpen {
		v["signup"] = map[string]any{"domains": b.SignupDomains}
	}
	if b.AssistantsOpen {
		v["assistants"] = map[string]any{"names": b.Assistants, "url": s.siteAddress(r, b.Domain) + "/mcp"}
	}
	return reply(w, http.StatusOK, v)
}

// getLogo is public, because the sign-in page shows it.
func (s *server) getLogo(w http.ResponseWriter, r *http.Request, _ store.User) error {
	branch, err := s.q.BranchForHost(r.Context(), requestHost(r))
	if err != nil {
		return err
	}
	f, err := s.q.SiteLogo(r.Context(), branch)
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

// domainName matches a host name in lower case, with a port if the site needs one.
var domainName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[1-9][0-9]{0,4})?$`)

func (s *server) setBranding(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		Name, Color string
		// Domain is empty to go back to the address in BASE_URL. Without it, the domain stays.
		Domain *string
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
	var domain string
	var logo *uuid.UUID
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		before, err := q.Branding(r.Context(), u.BranchID)
		if err != nil {
			return err
		}
		domain = before.Domain
		if in.Domain != nil {
			domain = strings.ToLower(strings.TrimSpace(*in.Domain))
		}
		if domain != "" && (!ValidBranchDomain(domain) || s.cfg.SCORMHost(domain)) {
			return errBadDomain
		}
		if domain != before.Domain {
			// A branch administrator cannot claim an alias of another branch.
			main, err := q.MainBranchID(r.Context())
			if err != nil {
				return err
			}
			if main != u.BranchID {
				return errBadDomain
			}
		}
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
			logo = before.LogoID
		}
		after := store.SetBrandingParams{ID: u.BranchID, DisplayName: name, Color: color, LogoID: logo, Domain: domain}
		if err := q.SetBranding(r.Context(), after); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.ConstraintName == "branches_domain" {
				return errBadDomain
			}
			return err
		}
		return logEvent(r.Context(), q, u, "branding.changed", name, brandingChanges(before, after))
	})
	if err != nil {
		return err
	}
	return s.getBranding(w, r, u)
}

// brandingChanges lists the new values of what changed.
func brandingChanges(before store.BrandingRow, after store.SetBrandingParams) details {
	d := details{}
	if before.DisplayName != after.DisplayName {
		d["before"] = before.DisplayName
	}
	if before.Color != after.Color {
		d["color"] = after.Color
	}
	if before.Domain != after.Domain {
		d["domain"] = after.Domain
	}
	if !equal(before.LogoID, after.LogoID) {
		d["logo"] = after.LogoID != nil
	}
	return d
}

// ValidBranchDomain is also used by the server operator when provisioning a branch.
func ValidBranchDomain(domain string) bool {
	return len(domain) <= 253 && domainName.MatchString(domain)
}

func requestHost(r *http.Request) string { return strings.ToLower(r.Host) }

func (s *server) siteBranding(r *http.Request) (store.SiteBrandingRow, error) {
	id, err := s.q.BranchForHost(r.Context(), requestHost(r))
	if err != nil {
		return store.SiteBrandingRow{}, err
	}
	return s.q.SiteBranding(r.Context(), id)
}
