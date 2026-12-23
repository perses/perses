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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	"github.com/perses/perses/internal/api/crypto"
	apiinterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/user"
	"github.com/perses/perses/internal/api/route"
	"github.com/perses/perses/internal/api/utils"
	clientConfig "github.com/perses/perses/pkg/client/config"
	"github.com/perses/perses/pkg/model/api"
	"github.com/perses/perses/pkg/model/api/config"
	"github.com/sirupsen/logrus"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"
)

const (
	xForwardedProto = "X-Forwarded-Proto"
	xForwardedHost  = "X-Forwarded-Host"
	// redirectQueryParam is a query param key used to retrieve the original path that
	// a user desired before being redirected to the login page.
	// It is used in native, external and delegated authentication flows.
	redirectQueryParam = "rd"
	// redirectURLQueryParam is a query param key used to send to external provider the
	// callback URL that will serve to retrieve the token.
	// It is used only in external authentication flows.
	redirectURIQueryParam = "redirect_uri"
	// stateSeparator is the separator used to separate the state and the redirect path in the oauth2 flow's state.
	// It is used only in external authentication flows (oauth2 and oidc)
	stateSeparator = "--"
)

func getRootURL(r *http.Request, apiPrefix string) url.URL {
	u := url.URL{}

	// Get the host trying first the X-Forwarded-Host header, otherwise take it from request
	u.Host = r.Header.Get(xForwardedHost)
	if u.Host == "" {
		u.Host = r.Host
	}

	// Get the scheme trying first the X-Forwarded-Proto header, otherwise take it from request
	u.Scheme = r.Header.Get(xForwardedProto)
	if u.Scheme == "" {
		u.Scheme = "http"
		if r.TLS != nil {
			u.Scheme = "https"
		}
	}
	u.Path = apiPrefix
	return u
}

func getRedirectURI(r *http.Request, authKind, slugID, apiPrefix string) string {
	rd := getRootURL(r, apiPrefix)
	rd.Path += fmt.Sprintf("%s/%s/%s/%s/%s", utils.APIPrefix, utils.PathAuthProviders, authKind, slugID, utils.PathCallback)
	return rd.String()
}

// newHTTPClient is a simple http client builder designed to be used for the queries to external authentication providers.
func newHTTPClient(httpConfig config.HTTP) (*http.Client, error) {
	roundTripper, err := clientConfig.NewRoundTripper(time.Duration(httpConfig.Timeout), httpConfig.TLSConfig)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   time.Duration(httpConfig.Timeout),
		Transport: roundTripper,
	}, nil
}

type authEndpoint interface {
	route.Endpoint
	GetAuthKind() string
	GetSlugID() string
	GetExtraProviderLogoutHandler() echo.HandlerFunc
	// RefreshOIDCToken refreshes the upstream OIDC/OAuth token using the refresh token stored in the cookies,
	// and updates the cookies accordingly.
	// It returns the new access token, or an empty string if the token has not been refreshed.
	RefreshOIDCToken(ctx *echo.Context) string
}

type endpoint struct {
	endpoints        []authEndpoint
	jwt              crypto.JWT
	tokenManagement  tokenManagement
	authz            authorization.Authorization
	isAuthnEnable    bool
	isDelegatedAuthn bool
	apiPrefix        string
}

func New(dao user.DAO, jwt crypto.JWT, authz authorization.Authorization, providers config.AuthenticationProviders, isAuthnEnable bool, apiPrefix string) (route.Endpoint, crypto.TokenRefresher, error) {
	ep := &endpoint{
		jwt:             jwt,
		tokenManagement: tokenManagement{jwt: jwt},
		authz:           authz,
		isAuthnEnable:   isAuthnEnable,
		// Currently only k8s is a delegated authentication provider
		isDelegatedAuthn: providers.KubernetesProvider.Enable,
		apiPrefix:        apiPrefix,
	}

	// Register the native provider if enabled
	if providers.EnableNative {
		ep.endpoints = append(ep.endpoints, newNativeEndpoint(dao, jwt))
	}

	// Register the OIDC providers if any
	for _, provider := range providers.OIDC {
		oidcEp, err := newOIDCEndpoint(provider, jwt, dao, authz, apiPrefix)
		if err != nil {
			return nil, nil, err
		}
		ep.endpoints = append(ep.endpoints, oidcEp)
	}

	// Register the OAuth providers if any
	for _, provider := range providers.OAuth {
		oauthEp, err := newOAuthEndpoint(provider, jwt, dao, authz, apiPrefix)
		if err != nil {
			return nil, nil, err
		}
		ep.endpoints = append(ep.endpoints, oauthEp)
	}
	return ep, ep.getTokenRefresher(), nil
}

func (e *endpoint) CollectRoutes(g *route.Group) {
	if !e.isAuthnEnable {
		return
	}
	providersGroup := g.Group(fmt.Sprintf("/%s", utils.PathAuthProviders))
	for _, ep := range e.endpoints {
		ep.CollectRoutes(providersGroup)
	}
	if !e.isDelegatedAuthn {
		g.POST(fmt.Sprintf("/%s/%s", utils.PathAuth, utils.PathRefresh), e.refresh, true)
		g.GET(fmt.Sprintf("/%s/%s", utils.PathAuth, utils.PathLogout), e.logout, false)
	}
}

func (e *endpoint) refresh(ctx *echo.Context) error {
	// First, let's try to get the refresh token from the Cookie
	var refreshToken string
	refreshTokenCookie, err := ctx.Cookie(crypto.CookieKeyRefreshToken)
	if errors.Is(err, http.ErrNoCookie) {
		// In that case, let's decode the body if exists
		body := &api.RefreshRequest{}
		if bindErr := ctx.Bind(body); bindErr != nil {
			return apiinterface.HandleBadRequestError(bindErr.Error())
		}
		refreshToken = body.RefreshToken
	} else {
		refreshToken = refreshTokenCookie.Value
	}
	if len(refreshToken) == 0 {
		return apiinterface.HandleBadRequestError("no refresh token has been found")
	}
	claims, err := e.jwt.ValidateRefreshToken(refreshToken)
	if err != nil {
		return apiinterface.HandleBadRequestError(err.Error())
	}
	accessToken, err := e.tokenManagement.accessToken(claims.Subject, claims.ProviderInfo, claims.PersistedClaims, ctx.SetCookie)
	if err != nil {
		return err
	}

	// Refresh the OIDC token if the provider supports it
	for _, ep := range e.endpoints {
		if ep.GetAuthKind() == claims.ProviderKind && ep.GetSlugID() == claims.ProviderID {
			ep.RefreshOIDCToken(ctx)
			break
		}
	}

	return ctx.JSON(http.StatusOK, oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    oidc.BearerToken,
		ExpiresIn:    e.jwt.GetExpiresIn(),
	})
}

func (e *endpoint) logout(ctx *echo.Context) error {
	jwtHeaderPayloadCookie, signatureCookie := e.jwt.DeleteAccessTokenCookie()
	ctx.SetCookie(e.jwt.DeleteRefreshTokenCookie())
	ctx.SetCookie(e.jwt.DeleteOIDCTokenCookie())
	ctx.SetCookie(e.jwt.DeleteOIDCRefreshTokenCookie())
	ctx.SetCookie(jwtHeaderPayloadCookie)
	ctx.SetCookie(signatureCookie)

	providerInfo, err := e.authz.GetProviderInfo(ctx)
	if err != nil {
		logrus.WithError(err).Error("error while retrieving provider info from session")
		return apiinterface.InternalError
	}

	for _, ep := range e.endpoints {
		if ep.GetAuthKind() == providerInfo.ProviderKind && ep.GetSlugID() == providerInfo.ProviderID {
			if logoutHandler := ep.GetExtraProviderLogoutHandler(); logoutHandler != nil {
				return logoutHandler(ctx)
			}
		}
	}

	prefix := "/"
	if len(e.apiPrefix) > 0 {
		prefix = e.apiPrefix
	}
	return ctx.Redirect(302, prefix)
}

// getTokenRefresher returns a TokenRefresher that can be used by the proxy endpoint
// to refresh the upstream OIDC/OAuth token when it expires before the Perses session token.
func (e *endpoint) getTokenRefresher() crypto.TokenRefresher {
	return func(ctx *echo.Context) string {
		refreshTokenCookie, err := ctx.Cookie(crypto.CookieKeyRefreshToken)
		if err != nil || refreshTokenCookie.Value == "" {
			return ""
		}
		claims, err := e.jwt.ValidateRefreshToken(refreshTokenCookie.Value)
		if err != nil {
			return ""
		}
		for _, ep := range e.endpoints {
			if ep.GetAuthKind() == claims.ProviderKind && ep.GetSlugID() == claims.ProviderID {
				return ep.RefreshOIDCToken(ctx)
			}
		}
		return ""
	}
}

// withOAuthErrorMdw applies to the handler a middleware that the error is well managed in oauth2.0 context.
// This will transform any oauth2.0 retrieve token error into a bad request error, as suggested in the specs:
// https://www.rfc-editor.org/rfc/rfc6749#section-5.2
// https://www.rfc-editor.org/rfc/rfc8628#section-3.5
// Otherwise, and only if the error is not an explicit Perses or HTTP error, we send back an opaque InternalError.
func withOAuthErrorMdw(handler echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) error {
		err := handler(ctx)
		if err == nil {
			return nil
		}

		// This error is an oauth error generated by us
		oauthErr := &api.OAuthError{}
		if errors.As(err, &oauthErr) {
			return ctx.JSON(http.StatusBadRequest, oauthErr)
		}
		// This error is the token error that could come from the oauth2 library
		retrieveError := &oauth2.RetrieveError{}
		if errors.As(err, &retrieveError) {
			oauthError := api.OAuthError{
				ErrorCode:        retrieveError.ErrorCode,
				ErrorDescription: retrieveError.ErrorDescription,
			}
			return ctx.JSON(http.StatusBadRequest, oauthError)
		}

		// This error is the oidc error that could come from the oidc library
		oidcError := &oidc.Error{}
		if errors.As(err, &oidcError) {
			oauthError := api.OAuthError{
				ErrorCode:        string(oidcError.ErrorType),
				ErrorDescription: oidcError.Description,
			}
			return ctx.JSON(http.StatusBadRequest, oauthError)
		}

		return err
	}
}

// encodeOAuthState generates a random state to be used in the OAuth flow.
// It should contain a redirect path to be able to redirect the user back to the right page after authentication.
// Note that we don't reuse only the redirectPath because we want a secure enough state to prevent CSRF attacks.
func encodeOAuthState(redirectPath string) string {
	b := make([]byte, 8) // 8 bytes = 16 hexadecimals
	_, _ = rand.Read(b)
	randomPart := hex.EncodeToString(b)
	return fmt.Sprintf("%s%s%s", randomPart, stateSeparator, redirectPath)
}

// decodeOAuthState extracts the redirect path from the state string.
// If the format is invalid, or if the redirect path is missing or isn't a path on the Perses origin,
// it returns the root path of the app (apiPrefix, or "/" when it's empty).
func decodeOAuthState(state, apiPrefix string) string {
	parts := strings.SplitN(state, stateSeparator, 2)
	if len(parts) == 2 && isLocalRedirectPath(parts[1]) {
		return parts[1]
	}
	if len(apiPrefix) > 0 {
		return apiPrefix
	}
	return "/"
}

// isLocalRedirectPath reports whether the redirect path, coming from the `rd` query param of the login endpoint, is a
// path on the Perses origin. Redirecting the user anywhere else once logged in would be an open redirect.
// A browser reads a URL starting with a single "/" as a path on the current origin, unless it holds:
//   - a control character: a browser removes the tabs and the newlines, so "/\t/evil.example" is "//evil.example".
//   - a backslash in the path, which a browser reads as a slash: "/\evil.example" is "//evil.example".
//
// Control characters are refused anywhere, and backslashes anywhere before the first "?", not only right after the
// first slash: net/http.Redirect cleans everything before the first "?", a fragment included. "/./\evil.example"
// becomes "/\evil.example", and "/#/../\t/evil.example" becomes "/\t/evil.example". A backslash after the first "?"
// is kept, as the browsers and net/http.Redirect leave the query as is: a link to a dashboard can hold one in the
// value of a variable.
func isLocalRedirectPath(rd string) bool {
	if !strings.HasPrefix(rd, "/") || strings.HasPrefix(rd, "//") || strings.ContainsFunc(rd, unicode.IsControl) {
		return false
	}
	beforeQuery, _, _ := strings.Cut(rd, "?")
	return !strings.Contains(beforeQuery, `\`)
}
