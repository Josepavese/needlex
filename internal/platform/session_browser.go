package platform

import (
	"net/url"
	"strings"
)

// BrowserCookies returns the session cookies that apply to rawURL for CDP
// Network.setCookies. It seeds the requested origin and, only when the session
// explicitly names them, the render cookie origins. Seeding the whole profile
// would expose unrelated cookies to arbitrary subresources and redirect
// targets. Host-only cookies are matched exactly; domain cookies use browser
// suffix matching.
func (s *Session) BrowserCookies(rawURL string) []map[string]any {
	if s == nil || strings.TrimSpace(rawURL) == "" {
		return nil
	}
	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || target.Hostname() == "" {
		return nil
	}
	origins := make([]*url.URL, 0, 1+len(s.renderOrigins))
	origins = append(origins, target)
	origins = append(origins, s.renderOrigins...)
	type cookieKey struct {
		name, domain, path string
		hostOnly           bool
	}
	seen := make(map[cookieKey]bool, len(s.cookies))
	out := make([]map[string]any, 0, len(s.cookies))
	for i := len(s.cookies) - 1; i >= 0; i-- {
		cookie := s.cookies[i]
		origin := firstCookieOrigin(cookie, origins)
		if origin == nil {
			continue
		}
		domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cookie.Domain), "."))
		path := sessionCookiePath(cookie.Path)
		key := cookieKey{name: cookie.Name, domain: domain, path: path, hostOnly: cookie.HostOnly}
		if seen[key] {
			continue
		}
		seen[key] = true
		scheme := origin.Scheme
		if cookie.Secure {
			scheme = "https"
		}
		value := map[string]any{
			"name": cookie.Name, "value": cookie.Value, "path": path,
			"secure": cookie.Secure, "httpOnly": cookie.HTTPOnly,
		}
		if cookie.HostOnly {
			value["url"] = (&url.URL{Scheme: scheme, Host: origin.Host, Path: path}).String()
		} else {
			value["domain"] = cookie.Domain
		}
		if cookie.Expires.IsZero() {
			value["expires"] = -1
		} else {
			value["expires"] = float64(cookie.Expires.Unix())
		}
		if sameSite := cdpSameSite(cookie.SameSite); sameSite != "" {
			value["sameSite"] = sameSite
		}
		out = append(out, value)
	}
	return out
}

func firstCookieOrigin(cookie SessionCookie, origins []*url.URL) *url.URL {
	for _, origin := range origins {
		if origin == nil {
			continue
		}
		if cookieAppliesToHost(cookie, strings.ToLower(origin.Hostname())) {
			return origin
		}
	}
	return nil
}

func cookieAppliesToHost(cookie SessionCookie, host string) bool {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cookie.Domain), "."))
	matchHost := strings.TrimPrefix(domain, ".")
	if matchHost == "" || host == "" {
		return false
	}
	if cookie.HostOnly {
		return matchHost == host
	}
	return matchHost == host || strings.HasSuffix(host, "."+matchHost)
}

func cdpSameSite(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "lax":
		return "Lax"
	case "strict":
		return "Strict"
	case "none":
		return "None"
	default:
		return ""
	}
}
