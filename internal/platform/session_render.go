package platform

import (
	"fmt"
	"net/url"
	"strings"
)

const maxRenderCookieOrigins = 16

// renderCookieOrigins normalizes the explicit origins whose cookies a rendered
// page may receive. Only exact http(s) origins are accepted: a wildcard or a
// path would turn a narrow opt-in into a broad cookie export.
func renderCookieOrigins(raw []string) ([]*url.URL, error) {
	out := make([]*url.URL, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		origin, err := canonicalOrigin(value)
		if err != nil {
			return nil, fmt.Errorf("render cookie origin %q: %w", value, err)
		}
		parsed, err := url.Parse(origin)
		if err != nil {
			return nil, fmt.Errorf("render cookie origin %q: %w", value, err)
		}
		if strings.Contains(parsed.Hostname(), "*") {
			return nil, fmt.Errorf("render cookie origin %q must name an exact host", value)
		}
		if _, duplicate := seen[origin]; duplicate {
			continue
		}
		seen[origin] = struct{}{}
		out = append(out, parsed)
		if len(out) > maxRenderCookieOrigins {
			return nil, fmt.Errorf("at most %d render cookie origins are allowed", maxRenderCookieOrigins)
		}
	}
	return out, nil
}

func (s *Session) hasCookieForHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if s == nil || host == "" {
		return false
	}
	for _, cookie := range s.cookies {
		if cookieAppliesToHost(cookie, host) {
			return true
		}
	}
	return false
}
