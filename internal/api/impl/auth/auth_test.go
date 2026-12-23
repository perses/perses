// Copyright The Perses Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestGetRedirectURI_WithAPIPrefix(t *testing.T) {
	cases := []struct {
		title     string
		apiPrefix string
		want      string
	}{
		{"empty prefix", "", "http://localhost:8080/api/auth/providers/oidc/azure/callback"},
		{"perses", "perses", "http://localhost:8080/perses/api/auth/providers/oidc/azure/callback"},
		{"/perses", "/perses", "http://localhost:8080/perses/api/auth/providers/oidc/azure/callback"},
		// Double slashes are not removed, but it's ok as the apiPrefix supposed to be used as is.
		{"perses/", "perses/", "http://localhost:8080/perses//api/auth/providers/oidc/azure/callback"},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			got := getRedirectURI(&http.Request{
				URL: &url.URL{
					Scheme: "http",
				},
				Host: "localhost:8080",
			}, utils.AuthnKindOIDC, "azure", tc.apiPrefix)
			assert.Equal(t, tc.want, got)
		})
	}
}

// Test for encodeOAuthState: ensures the state is correctly formatted and contains the redirect path.
func TestEncodeOAuthState(t *testing.T) {
	redirect := "/dashboard"
	state := encodeOAuthState(redirect)
	assert.Contains(t, state, "--/dashboard")
	assert.Len(t, state, 16+2+10)
}

// oauthCallbackURL is the URL of a callback endpoint, used to test the redirect at the end of the login.
var oauthCallbackURL = &url.URL{Scheme: "https", Host: "perses.example.com", Path: "/perses/api/auth/providers/oidc/keycloak/callback"}

// oauthCallbackRedirects are the redirects done at the end of the login: by the OIDC callback with net/http, and by
// the OAuth callback with echo. Each returns the Location header sent to the browser.
var oauthCallbackRedirects = []struct {
	name     string
	redirect func(t *testing.T, redirectPath string) string
}{
	{
		name: "OIDC callback (net/http)",
		redirect: func(_ *testing.T, redirectPath string) string {
			rec := httptest.NewRecorder()
			http.Redirect(rec, httptest.NewRequest(http.MethodGet, oauthCallbackURL.String(), nil), redirectPath, http.StatusFound)
			return rec.Header().Get("Location")
		},
	},
	{
		name: "OAuth callback (echo)",
		redirect: func(t *testing.T, redirectPath string) string {
			t.Helper()
			rec := httptest.NewRecorder()
			ctx := echo.New().NewContext(httptest.NewRequest(http.MethodGet, oauthCallbackURL.String(), nil), rec)
			require.NoError(t, ctx.Redirect(http.StatusFound, redirectPath))
			return rec.Header().Get("Location")
		},
	},
}

// resolveLocationLikeBrowser approximates how a browser resolves a Location header against the callback URL
// (WHATWG URL Standard): it removes the tabs and newlines, and reads a backslash as a slash before the query and
// the fragment.
func resolveLocationLikeBrowser(t *testing.T, location string) *url.URL {
	t.Helper()
	location = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(location)
	end := strings.IndexAny(location, "?#")
	if end < 0 {
		end = len(location)
	}
	location = strings.ReplaceAll(location[:end], `\`, "/") + location[end:]
	target, err := oauthCallbackURL.Parse(location)
	require.NoError(t, err)
	return target
}

// Test for decodeOAuthState: ensures the redirect path is extracted only when it's a path on the Perses origin,
// and that the root path of the app is returned otherwise, to prevent an open redirect.
// Whatever the state holds, the browser must stay on the Perses origin after the redirect of the callbacks.
func TestDecodeOAuthState(t *testing.T) {
	cases := []struct {
		title     string
		state     string
		apiPrefix string
		want      string
	}{
		{title: "local path", state: "1234567890abcdef--/dashboard", want: "/dashboard"},
		{title: "root path", state: "1234567890abcdef--/", apiPrefix: "/perses", want: "/"},
		{
			title:     "local path with api_prefix, query and fragment",
			state:     "1234567890abcdef--/perses/explore?explorer=Prometheus-PrometheusExplorer&data=%7B%22q%22%3A%22a%5Cb%22%7D#panel",
			apiPrefix: "/perses",
			want:      "/perses/explore?explorer=Prometheus-PrometheusExplorer&data=%7B%22q%22%3A%22a%5Cb%22%7D#panel",
		},
		{title: "invalid format", state: "invalidformat", want: "/"},
		{title: "invalid format with api_prefix", state: "invalidformat", apiPrefix: "/perses", want: "/perses"},
		{title: "missing redirect path", state: "short--", want: "/"},
		{title: "missing redirect path with api_prefix", state: "short--", apiPrefix: "/perses", want: "/perses"},
		{title: "relative path", state: "1234567890abcdef--dashboard", want: "/"},
		{title: "absolute URL", state: "1234567890abcdef--https://evil.example", want: "/"},
		{title: "absolute URL with api_prefix", state: "1234567890abcdef--https://evil.example", apiPrefix: "/perses", want: "/perses"},
		{title: "javascript URL", state: "1234567890abcdef--javascript:alert(1)", want: "/"},
		{title: "protocol-relative URL", state: "1234567890abcdef--//evil.example", want: "/"},
		{title: "backslash after the first slash", state: `1234567890abcdef--/\evil.example`, want: "/"},
		// net/http.Redirect cleans the path: "/./\evil.example" would become "/\evil.example".
		{title: "backslash after a dot segment", state: `1234567890abcdef--/./\evil.example`, want: "/"},
		{title: "backslash after a parent segment", state: `1234567890abcdef--/a/../\evil.example`, want: "/"},
		{title: "backslash in the fragment", state: `1234567890abcdef--/#/../\evil.example`, want: "/"},
		// Browsers remove tabs and newlines from a URL: "/\t/evil.example" would become "//evil.example".
		{title: "tab after the first slash", state: "1234567890abcdef--/\t/evil.example", want: "/"},
		{title: "newline after the first slash", state: "1234567890abcdef--/\n/evil.example", want: "/"},
		// net/http.Redirect cleans the fragment with the path: "/#/../\t/evil.example" would become "/\t/evil.example".
		{title: "tab after a parent segment in the fragment", state: "1234567890abcdef--/#/../\t/evil.example", want: "/"},
		{
			title:     "tab after parent segments in the fragment, with a query",
			state:     "1234567890abcdef--/a#/../../\t/evil.example?x=1",
			apiPrefix: "/perses",
			want:      "/perses",
		},
		{title: "DEL character", state: "1234567890abcdef--/a\x7f/evil.example", want: "/"},
		// A browser keeps a backslash of the query or of the fragment as is, and net/http.Redirect doesn't clean the
		// query: a link to a dashboard with a regex in a variable must still work.
		{
			title:     "backslash in the query",
			state:     `1234567890abcdef--/perses/projects/p/dashboards/d?var-job=a\.b`,
			apiPrefix: "/perses",
			want:      `/perses/projects/p/dashboards/d?var-job=a\.b`,
		},
		{title: "backslash in the fragment after the query", state: `1234567890abcdef--/a?b#c\d`, want: `/a?b#c\d`},
		// net/http.Redirect cleans everything before the first "?", a fragment included.
		{title: "backslash in the fragment before a query", state: `1234567890abcdef--/#/../\evil.example?x=1`, want: "/"},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			redirectPath := decodeOAuthState(tc.state, tc.apiPrefix)
			assert.Equal(t, tc.want, redirectPath)
			want := resolveLocationLikeBrowser(t, tc.want)
			for _, callback := range oauthCallbackRedirects {
				target := resolveLocationLikeBrowser(t, callback.redirect(t, redirectPath))
				assert.Equal(t, oauthCallbackURL.Host, target.Host, "the redirect of the %s leaves the Perses origin", callback.name)
				assert.Equal(t, want.String(), target.String(), "the redirect of the %s doesn't land on %q", callback.name, tc.want)
			}
		})
	}
}

// TestOAuthRetrieveDeviceAccessToken_UsesProviderHTTPClient ensures the device code token
// exchange goes through the provider-scoped http client (which carries the configured TLS
// and timeout) rather than http.DefaultClient. The server is served over TLS with a test
// certificate that only the provider client trusts, so the exchange can only succeed when
// e.httpClient is used.
func TestOAuthRetrieveDeviceAccessToken_UsesProviderHTTPClient(t *testing.T) {
	const deviceCode = "device-code-123"
	var gotGrantType, gotDeviceCode string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, r.ParseForm())
		gotGrantType = r.PostForm.Get("grant_type")
		gotDeviceCode = r.PostForm.Get("device_code")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"an-access-token","token_type":"Bearer"}`))
	}))
	defer srv.Close()

	e := &oAuthEndpoint{
		// srv.Client() trusts the server's test certificate, unlike http.DefaultClient.
		httpClient: srv.Client(),
		deviceCodeConf: oauth2.Config{
			Endpoint: oauth2.Endpoint{TokenURL: srv.URL},
		},
	}

	token, err := e.retrieveDeviceAccessToken(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "an-access-token", token.AccessToken)
	assert.Equal(t, "urn:ietf:params:oauth:grant-type:device_code", gotGrantType)
	assert.Equal(t, deviceCode, gotDeviceCode)
}
