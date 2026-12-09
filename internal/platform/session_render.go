package platform

import (
	"fmt"
	"net/url"
	"strings"
)

const maxRenderCredentialOrigins = 16

func renderCookieOrigins(raw []string) ([]*url.URL, error) {
	return renderCredentialOrigins(raw, "cookie")
}

func renderHeaderOrigins(raw []string) ([]*url.URL, error) {
	return renderCredentialOrigins(raw, "header")
}

// renderCredentialOrigins normalizes the explicit origins whose cookies or
// headers a rendered page may receive. Only exact http(s) origins are accepted:
// a wildcard or a path would turn a narrow opt-in into a broad credential export.
func renderCredentialOrigins(raw []string, kind string) ([]*url.URL, error) {
	out := make([]*url.URL, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		origin, err := canonicalOrigin(value)
		if err != nil {
			return nil, fmt.Errorf("render %s origin %q: %w", kind, value, err)
		}
		parsed, err := url.Parse(origin)
		if err != nil {
			return nil, fmt.Errorf("render %s origin %q: %w", kind, value, err)
		}
		if strings.Contains(parsed.Hostname(), "*") {
			return nil, fmt.Errorf("render %s origin %q must name an exact host", kind, value)
		}
		if _, duplicate := seen[origin]; duplicate {
			continue
		}
		seen[origin] = struct{}{}
		out = append(out, parsed)
		if len(out) > maxRenderCredentialOrigins {
			return nil, fmt.Errorf("at most %d render %s origins are allowed", maxRenderCredentialOrigins, kind)
		}
	}
	return out, nil
}

// HasRenderCookieOrigins reports whether this session explicitly seeds a
// sibling origin into rendered pages. HTTP-only surfaces can use it to reject
// the option instead of silently ignoring it.
func (s *Session) HasRenderCookieOrigins() bool {
	return s != nil && len(s.renderOrigins) > 0
}

// HasRenderHeaderOrigins reports whether this session explicitly applies
// sibling-origin header rules during rendering.
func (s *Session) HasRenderHeaderOrigins() bool {
	return s != nil && len(s.renderHeaderOrigins) > 0
}

// HeadersForRender applies header rules only to the target origin and to
// explicitly opted-in render origins. A sibling rule that is present in the
// session but not declared here is ignored by the browser renderer.
func (s *Session) HeadersForRender(rawURL, targetURL string) map[string]string {
	if s == nil {
		return nil
	}
	requestOrigin, err := originForRawURL(rawURL)
	if err != nil {
		return nil
	}
	targetOrigin, _ := originForRawURL(targetURL)
	if requestOrigin != targetOrigin && !s.hasRenderHeaderOrigin(requestOrigin) {
		return nil
	}
	return s.headersForOrigin(requestOrigin)
}

func (s *Session) hasRenderHeaderOrigin(origin string) bool {
	for _, declared := range s.renderHeaderOrigins {
		if declared.String() == origin {
			return true
		}
	}
	return false
}

func (s *Session) hasHeaderForOrigin(origin string) bool {
	for _, rule := range s.rules {
		if rule.origin == origin {
			return true
		}
	}
	return false
}

func (s *Session) headersForOrigin(origin string) map[string]string {
	out := make(map[string]string)
	for _, rule := range s.rules {
		if rule.origin == origin {
			out[rule.name] = rule.value
		}
	}
	return out
}

func originForRawURL(rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", err
	}
	return originFromURL(parsed)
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
