package platform

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestSessionScopesHeadersAndStripsCrossOriginRedirect(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen["destination"] = r.Header.Get("Authorization")
		mu.Unlock()
		_, _ = io.WriteString(w, "ok")
	}))
	defer destination.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen["source"] = r.Header.Get("Authorization")
		mu.Unlock()
		http.Redirect(w, r, destination.URL+"/next", http.StatusFound)
	}))
	defer source.Close()

	sourceURL := mustParseURL(t, source.URL)
	targetURL := mustParseURL(t, source.URL+"/start")
	session, err := NewSession(SessionConfig{Headers: []SessionHeader{{
		Origin: Origin(sourceURL), Name: "Authorization", Value: "Bearer source-secret",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := session.HTTPClient(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Get(targetURL.String())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()

	mu.Lock()
	defer mu.Unlock()
	if seen["source"] != "Bearer source-secret" {
		t.Fatalf("source authorization=%q", seen["source"])
	}
	if seen["destination"] != "" {
		t.Fatalf("authorization leaked cross-origin: %q", seen["destination"])
	}
}

func TestSessionSeedsScopedCookies(t *testing.T) {
	var mu sync.Mutex
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Header.Get("Cookie")
		mu.Unlock()
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	target := mustParseURL(t, server.URL+"/page")
	session, err := NewSession(SessionConfig{Cookies: []SessionCookie{{
		Name: "sid", Value: "cookie-secret", Domain: target.Hostname(), Path: "/",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := session.HTTPClient(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Get(target.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(got, "sid=cookie-secret") {
		t.Fatalf("cookie header=%q", got)
	}
}

func TestSessionHostOnlyCookieDoesNotLeakToSubdomain(t *testing.T) {
	session, err := NewSession(SessionConfig{Cookies: []SessionCookie{{
		Name: "sid", Value: "secret", Domain: "app.example.com", HostOnly: true, Path: "/",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if cookies := session.jar.Cookies(mustParseURL(t, "https://x.app.example.com/")); len(cookies) != 0 {
		t.Fatalf("host-only cookie leaked to subdomain: %+v", cookies)
	}
	if cookies := session.jar.Cookies(mustParseURL(t, "https://app.example.com/")); len(cookies) != 1 {
		t.Fatalf("host-only cookie missing from exact host: %+v", cookies)
	}
	browserCookies := session.BrowserCookies("https://app.example.com/")
	if len(browserCookies) != 1 || browserCookies[0]["url"] == nil || browserCookies[0]["domain"] != nil {
		t.Fatalf("browser cookies=%v", browserCookies)
	}
}

func TestBrowserCookiesStayOnTargetOrigin(t *testing.T) {
	session, err := NewSession(SessionConfig{Cookies: []SessionCookie{
		{Name: "target", Value: "yes", Domain: "a.example.com", HostOnly: true, Path: "/"},
		{Name: "other", Value: "no", Domain: "b.example.com", HostOnly: true, Path: "/"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	cookies := session.BrowserCookies("https://a.example.com/")
	if len(cookies) != 1 || cookies[0]["name"] != "target" {
		t.Fatalf("browser cookies for target=%v", cookies)
	}
}

func TestBrowserCookiesCanSeedExplicitRenderOrigins(t *testing.T) {
	session, err := NewSession(SessionConfig{
		Cookies: []SessionCookie{
			{Name: "target", Value: "yes", Domain: "a.example.com", HostOnly: true, Path: "/"},
			{Name: "hub", Value: "ok", Domain: "hub.example.com", HostOnly: true, Secure: true, Path: "/"},
			{Name: "other", Value: "no", Domain: "b.example.com", HostOnly: true, Path: "/"},
		},
		RenderCookieOrigins: []string{"https://hub.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cookies := session.BrowserCookies("https://a.example.com/")
	names := make(map[string]map[string]any, len(cookies))
	for _, cookie := range cookies {
		names[cookie["name"].(string)] = cookie
	}
	if len(names) != 2 || names["target"] == nil || names["hub"] == nil || names["other"] != nil {
		t.Fatalf("browser cookies=%v", names)
	}
	if raw, _ := names["hub"]["url"].(string); !strings.HasPrefix(raw, "https://hub.example.com/") {
		t.Fatalf("render cookie url=%v", names["hub"]["url"])
	}
}

func TestBrowserCookiesRenderOriginsKeepHostOnlyScope(t *testing.T) {
	if _, err := NewSession(SessionConfig{
		Cookies:             []SessionCookie{{Name: "hub", Value: "ok", Domain: "hub.example.com", HostOnly: true, Path: "/"}},
		RenderCookieOrigins: []string{"https://x.hub.example.com"},
	}); err == nil || !strings.Contains(err.Error(), "has no scoped session cookie") {
		t.Fatalf("host-only render origin error=%v", err)
	}
	session, err := NewSession(SessionConfig{
		Cookies:             []SessionCookie{{Name: "hub", Value: "ok", Domain: ".example.com", HostOnly: false, Path: "/"}},
		RenderCookieOrigins: []string{"https://x.hub.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cookies := session.BrowserCookies("https://a.example.com/")
	if len(cookies) != 1 || cookies[0]["name"] != "hub" || cookies[0]["domain"] != ".example.com" {
		t.Fatalf("browser cookies=%v", cookies)
	}
}

func TestRenderCookieOriginsRefuseUnscopedOrBroadValues(t *testing.T) {
	cases := []struct {
		name    string
		origins []string
		want    string
	}{
		{"relative", []string{"hub.example.com"}, "only scheme"},
		{"wildcard", []string{"https://*.example.com"}, "exact host"},
		{"path", []string{"https://hub.example.com/private"}, "only scheme"},
		{"userinfo", []string{"https://user@hub.example.com"}, "only scheme"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewSession(SessionConfig{
				Cookies:             []SessionCookie{{Name: "target", Value: "yes", Domain: "a.example.com", HostOnly: true, Path: "/"}},
				RenderCookieOrigins: test.origins,
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("NewSession(%v) error=%v, want %q", test.origins, err, test.want)
			}
		})
	}
}

func TestHeadersForRenderAppliesOnlyTargetAndDeclaredOrigins(t *testing.T) {
	session, err := NewSession(SessionConfig{
		Headers: []SessionHeader{
			{Origin: "https://app.example.com", Name: "Authorization", Value: "Bearer target"},
			{Origin: "https://api.example.com", Name: "Authorization", Value: "Bearer sibling"},
			{Origin: "https://other.example.com", Name: "X-Other", Value: "no"},
		},
		RenderHeaderOrigins: []string{"https://api.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	target := "https://app.example.com/dashboard"
	cases := []struct {
		url  string
		want string
	}{
		{"https://app.example.com/dashboard", "Bearer target"},
		{"https://api.example.com/data", "Bearer sibling"},
		{"https://other.example.com/data", ""},
		{"https://sub.api.example.com/data", ""},
	}
	for _, test := range cases {
		rules := session.HeadersForRender(test.url, target)
		if got := rules["Authorization"]; got != test.want {
			t.Fatalf("HeadersForRender(%s)=%q, want %q (all=%v)", test.url, got, test.want, rules)
		}
		if test.want == "" && len(rules) != 0 {
			t.Fatalf("HeadersForRender(%s) leaked headers: %v", test.url, rules)
		}
	}
	if !session.HasRenderHeaderOrigins() {
		t.Fatal("render header origins not reported")
	}
}

func TestHeadersForRenderHidesUndeclaredSiblingRules(t *testing.T) {
	session, err := NewSession(SessionConfig{
		Headers: []SessionHeader{{Origin: "https://api.example.com", Name: "Authorization", Value: "Bearer sibling"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rules := session.HeadersForRender("https://api.example.com/data", "https://app.example.com/"); len(rules) != 0 {
		t.Fatalf("undeclared sibling header leaked: %v", rules)
	}
}

func TestRenderHeaderOriginsRefuseUnscopedOrBroadValues(t *testing.T) {
	cases := []struct {
		name    string
		origins []string
		want    string
	}{
		{"relative", []string{"api.example.com"}, "only scheme"},
		{"wildcard", []string{"https://*.example.com"}, "exact host"},
		{"path", []string{"https://api.example.com/private"}, "only scheme"},
		{"userinfo", []string{"https://user@api.example.com"}, "only scheme"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewSession(SessionConfig{
				Headers:             []SessionHeader{{Origin: "https://app.example.com", Name: "Authorization", Value: "Bearer target"}},
				RenderHeaderOrigins: test.origins,
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("NewSession(%v) error=%v, want %q", test.origins, err, test.want)
			}
		})
	}
}

func TestRenderHeaderOriginsRequireScopedHeader(t *testing.T) {
	_, err := NewSession(SessionConfig{
		Headers:             []SessionHeader{{Origin: "https://app.example.com", Name: "Authorization", Value: "Bearer target"}},
		RenderHeaderOrigins: []string{"https://api.example.com"},
	})
	if err == nil || !strings.Contains(err.Error(), "has no scoped session header") {
		t.Fatalf("missing header error=%v", err)
	}
}

func TestRenderCookieOriginsRequireAScopedCookie(t *testing.T) {
	_, err := NewSession(SessionConfig{
		Cookies:             []SessionCookie{{Name: "target", Value: "yes", Domain: "a.example.com", HostOnly: true, Path: "/"}},
		RenderCookieOrigins: []string{"https://hub.example.com"},
	})
	if err == nil || !strings.Contains(err.Error(), "has no scoped session cookie") {
		t.Fatalf("missing cookie error=%v", err)
	}
}

func TestSessionRejectsPublicSuffixCookie(t *testing.T) {
	if _, err := NewSession(SessionConfig{Cookies: []SessionCookie{{
		Name: "sid", Value: "secret", Domain: "com", Path: "/",
	}}}); err == nil {
		t.Fatal("expected public suffix cookie rejection")
	}
}

type sessionRoundTripper func(*http.Request) (*http.Response, error)

func (f sessionRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestSessionPreservesCustomBaseTransport(t *testing.T) {
	session, err := NewSession(SessionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	base := &http.Client{Transport: sessionRoundTripper(func(*http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
	})}
	client, err := session.HTTPClient(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Get("https://public.test/")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if !called {
		t.Fatal("custom base transport was replaced")
	}
}

func TestSplitURLCredentialsSanitizesAndBuildsBasicAuth(t *testing.T) {
	sanitized, rule, ok := SplitURLCredentials("https://user:pass@example.com/path?q=1#frag")
	if !ok {
		t.Fatal("expected credentials")
	}
	if sanitized != "https://example.com/path?q=1" {
		t.Fatalf("sanitized=%q", sanitized)
	}
	if rule.Origin != "https://example.com" || rule.Name != "Authorization" {
		t.Fatalf("rule=%+v", rule)
	}
	token := strings.TrimPrefix(rule.Value, "Basic ")
	decoded, err := base64.StdEncoding.DecodeString(token)
	if err != nil || string(decoded) != "user:pass" {
		t.Fatalf("decoded=%q err=%v", decoded, err)
	}
}

func TestSessionProxyRequiresUnrestrictedPolicy(t *testing.T) {
	session, err := NewSession(SessionConfig{ProxyURL: "http://127.0.0.1:3128"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.HTTPClient(nil, NewEgress(NetworkPolicyPublic)); err == nil {
		t.Fatal("expected proxy/public-policy conflict")
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	target, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return target
}
