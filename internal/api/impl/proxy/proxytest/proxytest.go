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

// Package proxytest provides utilities shared by the tests of the datasource proxies.
// It must only be imported by tests.
package proxytest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/labstack/echo/v5"
	apiinterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/netguard"
	"github.com/perses/perses/pkg/model/api/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NewLoopbackGuard returns a guard allowing the loopback interface, as the test servers are listening on it.
func NewLoopbackGuard(t testing.TB) *netguard.Guard {
	t.Helper()
	cfg := config.DatasourceProxyConfig{AllowedNetworks: []string{"127.0.0.0/8", "::1/128"}}
	require.NoError(t, cfg.Verify())
	return netguard.New(cfg)
}

// NewDefaultGuard returns a guard applying the default policy (e.g. the loopback interface is denied).
func NewDefaultGuard(t testing.TB) *netguard.Guard {
	t.Helper()
	cfg := config.DatasourceProxyConfig{}
	require.NoError(t, cfg.Verify())
	return netguard.New(cfg)
}

// RequireHTTPError verifies the HTTP status code the error is translated to by the error middleware.
func RequireHTTPError(t testing.TB, err error, code int) {
	t.Helper()
	require.Error(t, err)
	var httpErr *echo.HTTPError
	require.True(t, errors.As(apiinterface.HandleError(err), &httpErr), "expected an error translated to an echo.HTTPError, got %T: %v", err, err)
	assert.Equal(t, code, httpErr.Code)
}

// RequireValidSigV4 verifies the SigV4 signature of a request, whatever its origin: sent by a client
// (absolute URL) or received by an httptest server (the URL has no host, which is in req.Host).
// body is the exact body that has been sent. The headers declared in SignedHeaders are the only ones considered,
// since transports and servers add or remove others (Accept-Encoding, Content-Length, ...).
// The signature is recomputed with the AWS signer at the time of X-Amz-Date, and compared to the Authorization header.
func RequireValidSigV4(t testing.TB, req *http.Request, body []byte, creds aws.Credentials, service, region string) {
	t.Helper()
	authorization := req.Header.Get("Authorization")
	require.NotEmpty(t, authorization, "the request is not signed")

	signedHeaders := map[string]bool{}
	for _, field := range strings.Split(authorization, ", ") {
		if list, found := strings.CutPrefix(field, "SignedHeaders="); found {
			for _, name := range strings.Split(list, ";") {
				signedHeaders[name] = true
			}
		}
	}
	require.NotEmpty(t, signedHeaders, "no SignedHeaders in %q", authorization)

	signingTime, err := time.Parse("20060102T150405Z", req.Header.Get("X-Amz-Date"))
	require.NoError(t, err)

	verify := req.Clone(t.Context())
	verify.Body = nil
	verify.Header = http.Header{}
	for name, values := range req.Header {
		if signedHeaders[strings.ToLower(name)] {
			verify.Header[name] = append([]string(nil), values...)
		}
	}
	verify.Header.Del("Authorization")
	verify.Header.Del("X-Amz-Date")
	// The token carried by the request must be the one of the credentials: present with a session token, absent without.
	require.Equal(t, creds.SessionToken, req.Header.Get("X-Amz-Security-Token"))
	verify.Header.Del("X-Amz-Security-Token") // set again by the signer when the credentials have a session token
	if verify.URL.Host == "" {
		verify.URL.Host = req.Host
	}
	if verify.URL.Scheme == "" {
		verify.URL.Scheme = "https"
	}
	verify.Host = req.Host

	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	require.NoError(t, v4.NewSigner().SignHTTP(t.Context(), creds, verify, hash, service, region, signingTime))
	require.Equal(t, verify.Header.Get("Authorization"), authorization)
}
