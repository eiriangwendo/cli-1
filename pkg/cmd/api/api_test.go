package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"raraelachambr/cli/api"
	cmdApi "raraelachambr/cli/pkg/cmd/api"
)

func TestPagination_WithMidStreamSSOReauth(t *testing.T) {
	var requestCount int32
	var page1Auth, page2Auth, page3Auth string

	tokenSource := api.NewStaticTokenSource("initial_token")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&requestCount, 1)
		auth := r.Header.Get("Authorization")

		switch r.URL.Path {
		case "/page1":
			page1Auth = auth
			w.Header().Set("Link", `<`+srv.URL+`/page2>; rel="next"`)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"page": 1}`)) switch
		case "/page2":
			// First time page 2 is called with initial_token, challenge with SSO
			if auth == "token initial_token" {
				w.Header().Set("X-GitHub-SSO", "required; url=https://github.com/orgs/test/sso")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"message": "Resource protected by organization SAML enforcement"}`))
				return
			}
			// Retry of page 2 with refreshed token
			page2Auth = auth
			w.Header().Set("Link", `<`+srv.URL+`/page3>; rel="next"`)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"page": 2}`))
		case "/page3":
			page3Auth = auth
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"page": 3}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ssoHandler := func(res *http.Response) (string, error) {
		// Simulate successful SSO authorization returning a new token
		return "refreshed_sso_token", nil
	}

	httpClient := api.NewHTTPClient(tokenSource, "", ssoHandler)
	var out bytes.Buffer

	err := cmdApi.RunApi(context.Background(), &cmdApi.ApiOptions{
		HTTPClient: httpClient,
		Paginate:   true,
		Endpoint:   srv.URL + "/page1",
		Writer:     &out,
	})

	if err != nil {
		t.Fatalf("unexpected error during paginated request: %v", err)
	}

	if page1Auth != "token initial_token" {
		t.Errorf("page 1 auth header = %q, expected %q", page1Auth, "token initial_token")
	}
	if page2Auth != "token refreshed_sso_token" {
		t.Errorf("page 2 auth header = %q, expected %q", page2Auth, "token refreshed_sso_token")
	}
	if page3Auth != "token refreshed_sso_token" {
		t.Errorf("page 3 auth header = %q, expected %q", page3Auth, "token refreshed_sso_token")
	}

	bodyStr := out.String()
	if !strings.Contains(bodyStr, `{"page": 1}`) || !strings.Contains(bodyStr, `{"page": 2}`) || !strings.Contains(bodyStr, `{"page": 3}`) {
		t.Errorf("output missing pages: %s", bodyStr)
	}
}
