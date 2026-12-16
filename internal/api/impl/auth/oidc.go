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
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/securecookie"
	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	"github.com/perses/perses/internal/api/crypto"
	apiinterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/user"
	"github.com/perses/perses/internal/api/route"
	"github.com/perses/perses/internal/api/utils"
	"github.com/perses/perses/pkg/model/api"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/sirupsen/logrus"
	"github.com/zitadel/oidc/v3/pkg/client"
	"github.com/zitadel/oidc/v3/pkg/client/rp"
	httphelper "github.com/zitadel/oidc/v3/pkg/http"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"
)

// oidcUserInfo implements externalUserInfo for the OIDC providers
type oidcUserInfo struct {
	externalUserInfoProfile
	Subject string `json:"sub,omitempty"`
	// issuer is not supposed to be taken from json, but instead it must be set right before the db sync.
	issuer string
	// loginProperty is not supposed to be taken from json, but instead it must be set right before the db sync.
	loginProperty config.LoginProperty
}

// GetSubject implements [rp.SubjectGetter]
func (u *oidcUserInfo) GetSubject() string {
	return u.Subject
}

// getProfileProperty returns the value of the given userinfo property already extracted into
// externalUserInfoProfile. If the property is unknown or empty, it falls back to the first part
// of the email.
func (u *oidcUserInfo) getProfileProperty(name config.LoginProperty) string {
	switch name {
	case config.LoginPropertyName:
		return u.Name
	case config.LoginPropertyGivenName:
		return u.GivenName
	case config.LoginPropertyFamilyName:
		return u.FamilyName
	case config.LoginPropertyMiddleName:
		return u.MiddleName
	case config.LoginPropertyNickname:
		return u.Nickname
	case config.LoginPropertyPreferredUsername:
		return u.PreferredUsername
	case config.LoginPropertyEmail:
		return buildLoginFromEmail(u.Email)
	default:
		return buildLoginFromEmail(u.Email)
	}
}

// GetLogin implements [externalUserInfo]
// If no custom login property is configured, or it is set to "email", the first part of the email
// is used. If a custom login property is configured and present in the userinfo response, it is
// used as-is. In any case, it falls back to the subject if the resulting value is empty.
func (u *oidcUserInfo) GetLogin() string {
	login := u.getProfileProperty(u.loginProperty)
	if len(login) > 0 {
		return login
	}
	return u.Subject
}

// GetProfile implements [externalUserInfo]
func (u *oidcUserInfo) GetProfile() externalUserInfoProfile {
	return u.externalUserInfoProfile
}

// GetProviderContext implements [externalUserInfo]
func (u *oidcUserInfo) GetProviderContext() v1.OAuthProvider {
	return v1.OAuthProvider{
		Issuer:  u.issuer,
		Email:   u.Email,
		Subject: u.Subject,
	}
}

type RelyingPartyWithTokenEndpoint struct {
	rp.RelyingParty
}

func (r RelyingPartyWithTokenEndpoint) TokenEndpoint() string {
	return r.OAuthConfig().Endpoint.TokenURL
}

func newRelyingParty(provider config.OIDCProvider, override *config.OAuthOverride) (*RelyingPartyWithTokenEndpoint, error) {
	issuer := provider.Issuer.String()
	redirectURI := ""
	if !provider.RedirectURI.IsNilOrEmpty() {
		redirectURI = provider.RedirectURI.String()
	}

	// As the cookie is used only at login time, we don't need a persistent value here.
	// The OIDC library will use it this way:
	// - Right before calling the /authorize provider's endpoint, it set "state" in a cookie and the "PKCE code challenge" in another
	// - Then it redirects to /authorize provider's endpoint that redirects back to our /callback endpoint
	// - Before calling the /token, the OIDC library will then take the "state" and "PKCE code challenge"
	//   from cookie to use them before deleting the cookies.
	key := securecookie.GenerateRandomKey(16)
	cookieHandler := httphelper.NewCookieHandler(key, key)
	options := []rp.Option{
		rp.WithVerifierOpts(rp.WithIssuedAtOffset(5 * time.Second)),
		rp.WithCookieHandler(cookieHandler),
	}
	if !provider.DisablePKCE {
		options = append(options, rp.WithPKCE(cookieHandler))
	}
	if !provider.DiscoveryURL.IsNilOrEmpty() {
		options = append(options, rp.WithCustomDiscoveryUrl(provider.DiscoveryURL.String()))
	}

	httpClient, err := newHTTPClient(provider.HTTP)
	if err != nil {
		return nil, err
	}
	options = append(options, rp.WithHTTPClient(httpClient))

	clientID := provider.ClientID
	clientSecret := provider.ClientSecret
	scopes := provider.Scopes
	if override != nil {
		if len(override.ClientID) > 0 {
			clientID = override.ClientID
		}
		if len(override.ClientSecret) > 0 {
			clientSecret = override.ClientSecret
		}
		if len(override.Scopes) > 0 {
			scopes = override.Scopes
		}
	}
	relyingParty, err := rp.NewRelyingPartyOIDC(
		context.Background(),
		issuer, string(clientID), string(clientSecret),
		redirectURI, scopes, options...,
	)
	if err != nil {
		return nil, err
	}
	return &RelyingPartyWithTokenEndpoint{relyingParty}, nil
}

type oIDCEndpoint struct {
	relyingParty           *RelyingPartyWithTokenEndpoint
	deviceCodeRelyingParty *RelyingPartyWithTokenEndpoint
	clientCredRelyingParty *RelyingPartyWithTokenEndpoint
	jwt                    crypto.JWT
	tokenManagement        tokenManagement
	slugID                 string
	urlParams              map[string]string
	issuer                 string
	customLoginProperty    config.LoginProperty
	svc                    service
	claimConfigs           []config.ProviderClaimConfig
	extraLogoutHandler     echo.HandlerFunc
	apiPrefix              string
}

func newOIDCExtraLogoutHandler(provider config.OIDCProvider, rp *RelyingPartyWithTokenEndpoint, apiPrefix string) (echo.HandlerFunc, error) {
	if !provider.Logout.Enabled {
		return nil, nil
	}
	pEndSessionURL, err := url.Parse(rp.GetEndSessionEndpoint())
	if err != nil {
		logrus.WithError(err).Error("Failed to parse end session endpoint")
		return nil, err
	}

	// Determine which parameter name to use for the logout redirect URI
	// Default to standard OIDC "post_logout_redirect_uri" if not specified
	logoutRedirectParam := "post_logout_redirect_uri"
	if provider.Logout.LogoutRedirectParamName != "" {
		logoutRedirectParam = provider.Logout.LogoutRedirectParamName
	}

	return func(ctx *echo.Context) error {
		endSessionURL := *pEndSessionURL
		queryParams := endSessionURL.Query()
		rd := getRootURL(ctx.Request(), apiPrefix)
		queryParams.Add(logoutRedirectParam, rd.String())
		queryParams.Add("client_id", rp.OAuthConfig().ClientID)
		endSessionURL.RawQuery = queryParams.Encode()
		return ctx.Redirect(302, endSessionURL.String())
	}, nil
}

func newOIDCEndpoint(provider config.OIDCProvider, jwt crypto.JWT, dao user.DAO, authz authorization.Authorization, apiPrefix string) (authEndpoint, error) {
	relyingParty, err := newRelyingParty(provider, nil)
	if err != nil {
		return nil, err
	}
	deviceCodeRelyingParty := relyingParty
	if provider.DeviceCode != nil {
		deviceCodeRelyingParty, err = newRelyingParty(provider, provider.DeviceCode)
		if err != nil {
			return nil, err
		}
	}
	clientCredRelyingParty := relyingParty
	if provider.ClientCredentials != nil {
		clientCredRelyingParty, err = newRelyingParty(provider, provider.ClientCredentials)
		if err != nil {
			return nil, err
		}
	}

	extraLogoutHandler, err := newOIDCExtraLogoutHandler(provider, relyingParty, apiPrefix)
	if err != nil {
		return nil, err
	}

	return &oIDCEndpoint{
		relyingParty:           relyingParty,
		deviceCodeRelyingParty: deviceCodeRelyingParty,
		clientCredRelyingParty: clientCredRelyingParty,
		jwt:                    jwt,
		tokenManagement:        tokenManagement{jwt: jwt},
		slugID:                 provider.SlugID,
		urlParams:              provider.URLParams,
		issuer:                 provider.Issuer.String(),
		customLoginProperty:    provider.CustomLoginProperty,
		svc:                    service{dao: dao, authz: authz},
		claimConfigs:           provider.Claims,
		extraLogoutHandler:     extraLogoutHandler,
		apiPrefix:              apiPrefix,
	}, nil
}

func (e *oIDCEndpoint) CollectRoutes(g *route.Group) {
	oidcGroup := g.Group(fmt.Sprintf("/%s/%s", utils.AuthnKindOIDC, e.slugID), withOAuthErrorMdw)

	// Add routes for the "Authorization Code" flow
	oidcGroup.GET(fmt.Sprintf("/%s", utils.PathLogin), e.auth, true)
	oidcGroup.GET(fmt.Sprintf("/%s", utils.PathCallback), e.codeExchange, true)

	// Add routes for device code flow and token exchange
	oidcGroup.POST(fmt.Sprintf("/%s", utils.PathDeviceCode), e.deviceCode, true)
	oidcGroup.POST(fmt.Sprintf("/%s", utils.PathToken), e.token, true)
}

func (e *oIDCEndpoint) GetExtraProviderLogoutHandler() echo.HandlerFunc {
	return e.extraLogoutHandler
}

func (e *oIDCEndpoint) GetAuthKind() string {
	return utils.AuthnKindOIDC
}

func (e *oIDCEndpoint) GetSlugID() string {
	return e.slugID
}

// auth is the http handler on Perses side that triggers the "Authorization Code"
// flow to the oauth 2.0 provider.
// It will redirect the user to the provider's "auth" url.
func (e *oIDCEndpoint) auth(ctx *echo.Context) error {
	var opts []rp.URLParamOpt
	for key, val := range e.urlParams {
		opts = append(opts, rp.WithURLParam(key, val))
	}
	// If the Redirect URL is not setup by config, we build it from request
	if e.relyingParty.OAuthConfig().RedirectURL == "" {
		opts = append(opts, rp.WithURLParam(redirectURIQueryParam, getRedirectURI(ctx.Request(), utils.AuthnKindOIDC, e.slugID, e.apiPrefix)))
	}
	codeExchangeHandler := rp.AuthURLHandler(func() string {
		redirectPath := ctx.Request().URL.Query().Get(redirectQueryParam)
		return encodeOAuthState(redirectPath)
	}, e.relyingParty, opts...)
	handler := echo.WrapHandler(codeExchangeHandler)
	return handler(ctx)
}

// codeExchange is the http handler on Perses side that will be called back by
// the oauth 2.0 provider during "Authorization Code" flow.
// This handler will then take in charge:
//   - the generation of the oauth 2.0 provider's access token from the code
//     (calling provider's "token" url)
//   - the retrieval of the user information from the token and also requesting the
//     "user infos" url
//   - save the user in database if it's a new user, or update it with the collected information
//   - ultimately, generate a Perses user session with an access and refresh token
func (e *oIDCEndpoint) codeExchange(ctx *echo.Context) error {
	marshalUserinfo := func(w http.ResponseWriter, r *http.Request, tokens *oidc.Tokens[*oidc.IDTokenClaims], state string, _ rp.RelyingParty, info *oidcUserInfo) {
		redirectURI := decodeOAuthState(state, e.apiPrefix)

		setCookie := func(cookie *http.Cookie) {
			http.SetCookie(w, cookie)
		}

		var rawClaims map[string]any
		if tokens != nil && tokens.IDTokenClaims != nil {
			rawClaims = tokens.IDTokenClaims.Claims
		}
		persistedClaims := extractPersistedClaims(rawClaims, e.claimConfigs)

		var oidcToken *oauth2.Token
		if tokens != nil && tokens.Token != nil {
			oidcToken = tokens.Token
		}

		if _, err := e.performUserSync(info, persistedClaims, setCookie, oidcToken); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeResponse(w, []byte(apiinterface.InternalError.Error()))
			return
		}

		http.Redirect(w, r, redirectURI, http.StatusFound)
	}

	var opts []rp.URLParamOpt
	// If the Redirect URL is not setup by config, we build it from request
	// TODO: Is it really necessary for a token redeem?
	if e.relyingParty.OAuthConfig().RedirectURL == "" {
		opts = append(opts, rp.WithURLParam(redirectURIQueryParam, getRedirectURI(ctx.Request(), utils.AuthnKindOIDC, e.slugID, e.apiPrefix)))
	}
	codeExchangeHandler := rp.CodeExchangeHandler(rp.UserinfoCallback(marshalUserinfo), e.relyingParty, opts...)
	handler := echo.WrapHandler(codeExchangeHandler)
	return handler(ctx)
}

// deviceCode is the http handler on Perses side that will trigger the "Device Authorization"
// flow to the oauth 2.0 provider.
// It will return the provider's DeviceAuthResponse as is, containing some information for the
// user to login in a browser.
// Then the client will be responsible to poll the /{slug_id}/token Perses endpoint to generate
// a proper Perses session.
func (e *oIDCEndpoint) deviceCode(ctx *echo.Context) error {
	if e.deviceCodeRelyingParty.GetDeviceAuthorizationEndpoint() == "" {
		e.logWithError(errors.New("device code flow is not supported by this provider"))
		return echo.NewHTTPError(http.StatusNotImplemented, "Device code flow is not supported by this provider")
	}

	// Send the device authorization request
	conf := e.deviceCodeRelyingParty.OAuthConfig()
	resp, err := client.CallDeviceAuthorizationEndpoint(ctx.Request().Context(), &oidc.ClientCredentialsRequest{
		Scope:        conf.Scopes,
		ClientID:     conf.ClientID,
		ClientSecret: conf.ClientSecret,
	}, e.deviceCodeRelyingParty, nil)
	if err != nil {
		logrus.WithError(err).Error("Failed to send device authorization request")
		return err
	}

	// Return the device authorization response
	return ctx.JSON(http.StatusOK, resp)
}

// token is the http handler on Perses side that will generate a proper Perses session.
// It is used only in case of device code flow and client credentials flow.
func (e *oIDCEndpoint) token(ctx *echo.Context) error {
	grantType := ctx.FormValue("grant_type")

	var uInfo *oidcUserInfo
	var persistedClaims map[string][]string
	var oidcToken *oauth2.Token
	switch api.GrantType(grantType) {
	case api.GrantTypeDeviceCode:
		deviceCode := ctx.FormValue("device_code")
		resp, err := retrieveDeviceAccessToken(ctx.Request().Context(), e.deviceCodeRelyingParty, deviceCode)
		if err != nil {
			// (We log a warning as the failure means most of the time that the user didn't authorize the app yet)
			e.logWithError(err).Warn("Failed to exchange device code for token")
			return err
		}
		oidcToken = &oauth2.Token{
			AccessToken:  resp.AccessToken,
			RefreshToken: resp.RefreshToken,
			TokenType:    resp.TokenType,
			Expiry:       time.Now().Add(time.Duration(int64(resp.ExpiresIn)) * time.Second), //nolint:gosec // G115: OAuth expires_in values never overflow int64
		}
		idClaims, err := rp.VerifyTokens[*oidc.IDTokenClaims](ctx.Request().Context(), resp.AccessToken, resp.IDToken, e.deviceCodeRelyingParty.IDTokenVerifier())
		if err != nil {
			e.logWithError(err).Error("Failed to verify token")
			return err
		}
		uInfo, err = rp.Userinfo[*oidcUserInfo](ctx.Request().Context(), resp.AccessToken, resp.TokenType, idClaims.GetSubject(), e.deviceCodeRelyingParty)
		if err != nil {
			e.logWithError(err).Error("Failed to request user info")
			return err
		}
		var rawClaims map[string]any
		if idClaims != nil {
			rawClaims = idClaims.Claims
		}
		persistedClaims = extractPersistedClaims(rawClaims, e.claimConfigs)
	case api.GrantTypeClientCredentials:
		// Extract client_id and client_secret from Authorization header
		clientID, clientSecret, ok := ctx.Request().BasicAuth()
		if !ok {
			err := &oauth2.RetrieveError{ErrorCode: string(oidc.InvalidRequest)}
			e.logWithError(err).Error("Invalid or missing Authorization header")
			return err
		}
		token, err := e.retrieveClientCredentialsToken(ctx.Request().Context(), clientID, clientSecret)
		if err != nil {
			e.logWithError(err).Error("Failed to exchange client credentials for token")
			return err
		}
		oidcToken = token
		var accessClaims oidc.AccessTokenClaims
		if _, parseErr := oidc.ParseToken(token.AccessToken, &accessClaims); parseErr != nil {
			e.logWithError(parseErr).Warn("Failed to parse client credentials access token; proceeding without claims")
		} else {
			persistedClaims = extractPersistedClaims(accessClaims.Claims, e.claimConfigs)
		}
		//TODO: Probably not a good idea to use the client id as the subject, but what can we do with client credentials?
		uInfo = &oidcUserInfo{Subject: clientID}
	default:
		return oidc.ErrUnsupportedGrantType()
	}

	resp, err := e.performUserSync(uInfo, persistedClaims, ctx.SetCookie, oidcToken)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, resp)
}

// performUserSync performs user synchronization and generates access and refresh tokens.
func (e *oIDCEndpoint) performUserSync(userInfo *oidcUserInfo, persistedClaims map[string][]string, setCookie func(cookie *http.Cookie), oidcToken *oauth2.Token) (*oauth2.Token, error) {
	// We don´t forget to set the issuer and the login property before making any sync in the database.
	userInfo.issuer = e.issuer
	userInfo.loginProperty = e.customLoginProperty

	usr, err := e.svc.syncUser(userInfo)
	if err != nil {
		e.logWithError(err).Error("Failed to sync user in database.")
		return nil, &oidc.Error{ErrorType: oidc.InvalidRequest, Description: err.Error()}
	}

	// Generate and save access and refresh tokens
	username := usr.GetMetadata().GetName()
	providerInfo := crypto.ProviderInfo{
		ProviderKind: utils.AuthnKindOIDC,
		ProviderID:   e.slugID,
	}
	accessToken, err := e.tokenManagement.accessToken(username, providerInfo, persistedClaims, setCookie)
	if err != nil {
		e.logWithError(err).Error("Failed to generate and save access token.")
		return nil, err
	}
	refreshToken, err := e.tokenManagement.refreshToken(username, providerInfo, persistedClaims, setCookie)
	if err != nil {
		e.logWithError(err).Error("Failed to generate and save refresh token.")
		return nil, err
	}

	// Store the upstream OIDC token and refresh token for oauthPassThrough datasource proxy support
	if oidcToken != nil && oidcToken.AccessToken != "" {
		oidcCookie := e.tokenManagement.jwt.CreateOIDCTokenCookie(oidcToken)
		setCookie(oidcCookie)
		if oidcToken.RefreshToken != "" {
			oidcRefreshCookie := e.tokenManagement.jwt.CreateOIDCRefreshTokenCookie(oidcToken.RefreshToken)
			setCookie(oidcRefreshCookie)
		}
	}

	return &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    oidc.BearerToken,
		ExpiresIn:    e.jwt.GetExpiresIn(),
	}, nil
}

// retrieveDeviceAccessToken exchanges the device code for an access token,
// from the OAuth 2.0 provider.
// It duplicates the original implementation of OIDC library to make only one query instead of polling.
func retrieveDeviceAccessToken(ctx context.Context, relyingParty *RelyingPartyWithTokenEndpoint, deviceCode string) (*oidc.AccessTokenResponse, error) {
	// Create a new device access token request
	conf := relyingParty.OAuthConfig()
	req := &client.DeviceAccessTokenRequest{
		DeviceAccessTokenRequest: oidc.DeviceAccessTokenRequest{
			GrantType:  oidc.GrantTypeDeviceCode,
			DeviceCode: deviceCode,
		},
		ClientCredentialsRequest: &oidc.ClientCredentialsRequest{
			Scope:        conf.Scopes,
			ClientID:     conf.ClientID,
			ClientSecret: conf.ClientSecret,
		},
	}

	if signer := relyingParty.Signer(); signer != nil {
		assertion, err := client.SignedJWTProfileAssertion(conf.ClientID, []string{relyingParty.Issuer()}, time.Hour, signer)
		if err != nil {
			return nil, fmt.Errorf("failed to build assertion: %w", err)
		}
		req.ClientAssertion = assertion
		req.ClientAssertionType = oidc.ClientAssertionTypeJWTAssertion
	}

	// Call the device access token endpoint
	return client.CallDeviceAccessTokenEndpointWithAuthFn(ctx, req, relyingParty, nil)
}

// retrieveClientCredentialsToken exchanges the client credentials for an access token,
// from the OAuth 2.0 provider.
func (e *oIDCEndpoint) retrieveClientCredentialsToken(ctx context.Context, clientID string, clientSecret string) (*oauth2.Token, error) {
	// Create a new client credentials request
	req := &oidc.ClientCredentialsRequest{
		GrantType:    oidc.GrantTypeClientCredentials,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scope:        e.clientCredRelyingParty.OAuthConfig().Scopes,
	}

	// Call the token endpoint
	return client.CallTokenEndpoint(ctx, req, e.clientCredRelyingParty)
}

// RefreshOIDCToken refreshes the OIDC token using the stored refresh token and updates the cookies.
// It returns the new access token, or an empty string if no refresh token is available or if the refresh fails (token may have expired).
func (e *oIDCEndpoint) RefreshOIDCToken(ctx *echo.Context) string {
	refreshTokenCookie, err := ctx.Cookie(crypto.CookieKeyOIDCRefreshToken)
	if err != nil {
		// No OIDC refresh token stored, nothing to refresh
		return ""
	}
	refreshToken := refreshTokenCookie.Value
	if refreshToken == "" {
		return ""
	}

	newTokens, err := rp.RefreshTokens[*oidc.IDTokenClaims](ctx.Request().Context(), e.relyingParty, refreshToken, "", "")
	if err != nil {
		e.logWithError(err).Warn("Failed to refresh OIDC token; clearing OIDC cookies")
		ctx.SetCookie(e.tokenManagement.jwt.DeleteOIDCTokenCookie())
		ctx.SetCookie(e.tokenManagement.jwt.DeleteOIDCRefreshTokenCookie())
		return ""
	}

	oidcToken := &oauth2.Token{
		AccessToken:  newTokens.AccessToken,
		RefreshToken: newTokens.RefreshToken,
		TokenType:    newTokens.TokenType,
		Expiry:       newTokens.Expiry,
	}
	ctx.SetCookie(e.tokenManagement.jwt.CreateOIDCTokenCookie(oidcToken))

	// Update refresh token cookie if a new refresh token was issued
	if newTokens.RefreshToken != "" && newTokens.RefreshToken != refreshToken {
		ctx.SetCookie(e.tokenManagement.jwt.CreateOIDCRefreshTokenCookie(newTokens.RefreshToken))
	}
	return newTokens.AccessToken
}

// logWithError is a little logrus helper to log with the provider slugID.
// example usages:
//
//	logWithError(err).Error("Failed to sync user in database.")
//	logWithError(err).Warn("A warning message")
func (e *oIDCEndpoint) logWithError(err error) *logrus.Entry {
	return logrus.WithError(err).WithField("provider", e.slugID)
}

func writeResponse(w http.ResponseWriter, response []byte) {
	if _, err := w.Write(response); err != nil {
		logrus.WithError(err).Error("error writing http response")
	}
}
