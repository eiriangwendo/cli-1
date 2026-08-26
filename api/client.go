package api

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// TokenSource provides dynamic retrieval and updating of auth tokens.
type TokenSource interface {
	Token() (string, error)
	SetToken(token string)
}

// StaticTokenSource implements TokenSource with thread-safe token storage.
ttype StaticTokenSource struct {
	mu    sync.RWMutex
	token string
}

func NewStaticTokenSource(token string) *StaticTokenSource {
	return &StaticTokenSource{token: token}
}

func (s *StaticTokenSource) Token() (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mu.token, nil
}

func (s *StaticTokenSource) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// AuthRoundTripper injects authorization headers dynamically and handles SSO/redirect scoping.
type AuthRoundTripper struct {
	TokenSource TokenSource
	Base        http.RoundTripper
	Host        string
	OnSSO       func(res *http.Response) (string, error)
}

func (a *AuthRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := a.Base
	if base == nil {
		base = http.DefaultTransport
	}

	reqCopy := req.Clone(req.Context())

	if a.shouldAuthorize(reqCopy.URL) && a.TokenSource != nil {
		token, err := a.TokenSource.Token()
		if err == nil && token != "" {
			if strings.HasPrefix(token, "ghp_") || strings.HasPrefix(token, "gho_") || strings.HasPrefix(token, "ghu_") || strings.HasPrefix(token, "ghs_") || strings.HasPrefix(token, "ghr_") || !strings.Contains(token, " ") {
				reqCopy.Header.Set("Authorization", "token "+token)
			} else {
				reqCopy.Header.Set("Authorization", token)
			}
		}
	}

	resp, err := base.RoundTrip(reqCopy)
	if err != nil {
		return nil, err
	}

	// Handle SSO challenge (401/403 with X-GitHub-SSO or SAML enforcement header)
	if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && resp.Header.Get("X-GitHub-SSO") != "" && a.OnSSO != nil {
		newToken, ssoErr := a.OnSSO(resp)
		if ssoErr == nil && newToken != "" && a.TokenSource != nil {
			a.TokenSource.SetToken(newToken)
			// Retry original request with refreshed token
			retryReq := req.Clone(req.Context())
			if strings.HasPrefix(newToken, "ghp_") || !strings.Contains(newToken, " ") {
				retryReq.Header.Set("Authorization", "token "+newToken)
			} else {
				retryReq.Header.Set("Authorization", newToken)
			}
			return base.RoundTrip(retryReq)
		}
	}

	return resp, nil
}

func (a *AuthRoundTripper) shouldAuthorize(targetURL *url.URL) bool {
	if targetURL == nil {
		return false
	}
	if a.Host == "" {
		return true
	}
	targetHost := targetURL.Host
	if strings.Contains(targetHost, ":") {
		targetHost = strings.Split(targetHost, ":")[0]
	}
	baseHost := a.Host
	if strings.Contains(baseHost, ":") {
		baseHost = strings.Split(baseHost, ":")[0]
	}
	return strings.EqualFold(targetHost, baseHost) || strings.EqualFold(targetHost, "api."+baseHost)
}

// NewHTTPClient creates an authenticated HTTP client that preserves Authorization across same-host redirects.
func NewHTTPClient(tokenSource TokenSource, host string, onSSO func(res *http.Response) (string, error)) *http.Client {
	rt := &AuthRoundTripper{
		TokenSource: tokenSource,
		Base:        http.DefaultTransport,
		Host:        host,
		OnSSO:       onSSO,
	}

	return &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			// Retain authorization header on same canonical host redirects
			if len(via) > 0 && rt.shouldAuthorize(req.URL) {
				if auth := via[0].Header.Get("Authorization"); auth != "" {
					req.Header.Set("Authorization", auth)
				}
			}
			return nil
		},
	}
}
