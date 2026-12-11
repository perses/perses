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

package httpproxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/impl/proxy/proxytest"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	secretModel "github.com/perses/perses/pkg/model/api/v1/secret"
	"github.com/perses/spec/go/common"
	datasourceHTTP "github.com/perses/spec/go/datasource/proxy/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	sigV4TestRegion  = "eu-west-3"
	sigV4TestService = "monitoring"
	sigV4TestBody    = `{"Namespace":"AWS/EC2"}`
)

// sigV4Datasource is a fake datasource recording the requests it receives.
type sigV4Datasource struct {
	*httptest.Server
	mutex    sync.Mutex
	requests []*http.Request
	bodies   [][]byte
}

func newSigV4Datasource(t *testing.T) *sigV4Datasource {
	t.Helper()
	d := &sigV4Datasource{}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			// require.* must not be called from this goroutine: the failure is reported by the test through the status.
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// The request must not be kept after the handler returns: it is cloned.
		d.mutex.Lock()
		d.requests = append(d.requests, r.Clone(context.Background()))
		d.bodies = append(d.bodies, body)
		d.mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *sigV4Datasource) count() int {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return len(d.requests)
}

// last returns the last request received and its body.
func (d *sigV4Datasource) last(t *testing.T) (*http.Request, []byte) {
	t.Helper()
	d.mutex.Lock()
	defer d.mutex.Unlock()
	require.NotEmpty(t, d.requests)
	return d.requests[len(d.requests)-1], d.bodies[len(d.bodies)-1]
}

func newSigV4Proxy(t *testing.T, d *sigV4Datasource, sigv4 *secretModel.SigV4) *Proxy {
	t.Helper()
	setAWSIsolatedEnv(t)
	return &Proxy{
		Config:      &datasourceHTTP.Config{URL: common.MustParseURL(d.URL)},
		Path:        "/",
		Secret:      &v1.SecretSpec{SigV4: sigv4},
		Guard:       proxytest.NewLoopbackGuard(t),
		ProxyConfig: benchProxyConfig,
	}
}

func staticSigV4() *secretModel.SigV4 {
	return &secretModel.SigV4{
		Region:      sigV4TestRegion,
		ServiceName: sigV4TestService,
		AccessKey:   "AKIDSTATIC",
		SecretKey:   "static-secret",
	}
}

func serveSigV4(h *Proxy, body string, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, error) {
	req := httptest.NewRequest(http.MethodPost, "http://perses.example.com/proxy/globaldatasources/aws/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "GraniteServiceVersion20100801.ListMetrics")
	for _, m := range mutate {
		m(req)
	}
	rec := httptest.NewRecorder()
	err := h.Serve(echo.New().NewContext(req, rec))
	return rec, err
}

func TestHTTPProxy_serve_sigV4(t *testing.T) {
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())

	rec, err := serveSigV4(h, sigV4TestBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)

	got, body := d.last(t)
	assert.Equal(t, sigV4TestBody, string(body))
	assert.Contains(t, got.Header.Get("Authorization"), "Credential=AKIDSTATIC/")
	assert.Equal(t, "application/x-amz-json-1.0", got.Header.Get("Content-Type"))
	proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSTATIC", SecretAccessKey: "static-secret"}, sigV4TestService, sigV4TestRegion)
}

func TestHTTPProxy_serve_sigV4Tracing(t *testing.T) {
	useTestTracing(t)
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())
	h.EnableTracing = true

	rec, err := serveSigV4(h, sigV4TestBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)

	got, body := d.last(t)
	assert.NotEmpty(t, got.Header.Get("traceparent"))
	// The tracing wraps the signature: the trace header is signed.
	assert.Contains(t, signedHeadersOf(t, got), "traceparent")
	proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSTATIC", SecretAccessKey: "static-secret"}, sigV4TestService, sigV4TestRegion)
}

func TestHTTPProxy_serve_sigV4ReplacesCallerAuthorization(t *testing.T) {
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())
	h.ForwardCallerAuthorization = true

	rec, err := serveSigV4(h, sigV4TestBody, func(r *http.Request) { r.Header.Set("Authorization", "Bearer caller") })
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)

	got, _ := d.last(t)
	require.Len(t, got.Header.Values("Authorization"), 1)
	assert.True(t, strings.HasPrefix(got.Header.Get("Authorization"), "AWS4-HMAC-SHA256"))
	assert.NotContains(t, got.Header.Get("Authorization"), "caller")
}

func TestHTTPProxy_serve_sigV4DefaultCredentials(t *testing.T) {
	for _, roleARN := range []string{"", "arn:aws:iam::123456789012:role/perses"} {
		t.Run("denied by default roleArn="+roleARN, func(t *testing.T) {
			d := newSigV4Datasource(t)
			sigv4 := &secretModel.SigV4{Region: sigV4TestRegion, ServiceName: sigV4TestService, RoleARN: roleARN}
			h := newSigV4Proxy(t, d, sigv4)

			_, err := serveSigV4(h, sigV4TestBody)
			proxytest.RequireHTTPError(t, err, http.StatusForbidden)
			assert.Contains(t, err.Error(), "allow_default_credentials")
			assert.Zero(t, d.count())
		})
	}

	t.Run("allowed", func(t *testing.T) {
		d := newSigV4Datasource(t)
		h := newSigV4Proxy(t, d, &secretModel.SigV4{Region: sigV4TestRegion, ServiceName: sigV4TestService})
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDSERVER")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "server-secret")
		h.ProxyConfig.SigV4.AllowDefaultCredentials = true

		rec, err := serveSigV4(h, sigV4TestBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, rec.Code)
		got, body := d.last(t)
		assert.Contains(t, got.Header.Get("Authorization"), "Credential=AKIDSERVER/")
		proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSERVER", SecretAccessKey: "server-secret"}, sigV4TestService, sigV4TestRegion)
	})
}

func TestHTTPProxy_serve_sigV4BodyTooLarge(t *testing.T) {
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())
	h.ProxyConfig.SigV4.MaxBodyBytes = 16

	_, err := serveSigV4(h, strings.Repeat("a", 17))
	proxytest.RequireHTTPError(t, err, http.StatusRequestEntityTooLarge)
	assert.Contains(t, err.Error(), "datasource.proxy.http.sigv4.max_body_bytes")
	assert.Contains(t, err.Error(), "16")
	assert.Zero(t, d.count())

	// A body of exactly the limit is accepted.
	rec, err := serveSigV4(h, strings.Repeat("a", 16))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, d.count())
}

func TestHTTPProxy_serve_sigV4BodyTooLargeWithoutContentLength(t *testing.T) {
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())
	h.ProxyConfig.SigV4.MaxBodyBytes = 16

	_, err := serveSigV4(h, "", func(r *http.Request) {
		r.Body = io.NopCloser(bytes.NewReader([]byte(strings.Repeat("a", 17))))
		r.ContentLength = -1
	})
	proxytest.RequireHTTPError(t, err, http.StatusRequestEntityTooLarge)
	assert.Zero(t, d.count())
}

func TestHTTPProxy_serve_sigV4CredentialsError(t *testing.T) {
	sts, calls := newSTSServer(t, http.StatusForbidden)
	d := newSigV4Datasource(t)
	sigv4 := staticSigV4()
	sigv4.RoleARN = "arn:aws:iam::123456789012:role/perses"
	h := newSigV4Proxy(t, d, sigv4)
	t.Setenv("AWS_ENDPOINT_URL_STS", sts.URL)

	_, err := serveSigV4(h, sigV4TestBody)
	proxytest.RequireHTTPError(t, err, http.StatusBadGateway)
	assert.Contains(t, err.Error(), "the AWS credentials of the datasource could not be retrieved")
	assert.NotContains(t, err.Error(), "static-secret")
	assert.Equal(t, int32(1), calls.Load())
	assert.Zero(t, d.count())
}

func TestHTTPProxy_serve_sigV4SecretKeyFileError(t *testing.T) {
	d := newSigV4Datasource(t)
	sigv4 := staticSigV4()
	sigv4.SecretKey = ""
	sigv4.SecretKeyFile = filepath.Join(t.TempDir(), "missing")
	h := newSigV4Proxy(t, d, sigv4)

	_, err := serveSigV4(h, sigV4TestBody)
	proxytest.RequireHTTPError(t, err, http.StatusBadGateway)
	assert.Zero(t, d.count())
}

func TestHTTPProxy_serve_sigV4SharesCredentials(t *testing.T) {
	sts, calls := newSTSServer(t, http.StatusOK)
	d := newSigV4Datasource(t)
	cache := NewAWSCredentialsCache()
	transports := NewTransportCache()
	defer closeCachedTransports(transports)
	sigv4 := staticSigV4()
	sigv4.RoleARN = "arn:aws:iam::123456789012:role/perses"

	for _, transportKey := range []string{"global/aws", ""} {
		h := newSigV4Proxy(t, d, sigv4)
		// newSigV4Proxy isolates the environment, so the endpoint is set after it.
		t.Setenv("AWS_ENDPOINT_URL_STS", sts.URL)
		h.AWSCredentials = cache
		h.CredentialsKey = "global/aws-secret"
		h.Transports = transports
		h.TransportKey = transportKey
		for range 3 {
			rec, err := serveSigV4(h, sigV4TestBody)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, rec.Code)
		}
	}
	assert.Equal(t, int32(1), calls.Load())
	got, body := d.last(t)
	proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "ASIAASSUMED", SecretAccessKey: "assumedsecret", SessionToken: "assumedtoken"}, sigV4TestService, sigV4TestRegion)
}

// A secret key file rotated in place is used by the very next request: the settings are computed for each request.
func TestHTTPProxy_serve_sigV4RotatedSecretKeyFile(t *testing.T) {
	d := newSigV4Datasource(t)
	file := filepath.Join(t.TempDir(), "secret-key")
	require.NoError(t, os.WriteFile(file, []byte("first-secret\n"), 0o600))
	sigv4 := staticSigV4()
	sigv4.SecretKey = ""
	sigv4.SecretKeyFile = file
	h := newSigV4Proxy(t, d, sigv4)
	h.AWSCredentials = NewAWSCredentialsCache()
	h.CredentialsKey = "global/aws-secret"

	for _, secretKey := range []string{"first-secret", "second-secret"} {
		require.NoError(t, os.WriteFile(file, []byte(secretKey+"\n"), 0o600))
		rec, err := serveSigV4(h, sigV4TestBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, rec.Code)
		got, body := d.last(t)
		proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSTATIC", SecretAccessKey: secretKey}, sigV4TestService, sigV4TestRegion)
	}
}

func TestSigV4MaxBodyBytes(t *testing.T) {
	assert.Equal(t, config.DefaultSigV4MaxBodyBytes, effectiveSigV4MaxBodyBytes(0))
	assert.Equal(t, config.DefaultSigV4MaxBodyBytes, effectiveSigV4MaxBodyBytes(-1))
	assert.Equal(t, int64(16), effectiveSigV4MaxBodyBytes(16))
}

// TestHTTPProxy_serve_sigV4ChecksTheSentPath verifies that the allowed endpoints are checked against the path that is
// sent: the SigV4 signature normalizes the path (dot segments, duplicate slashes).
func TestHTTPProxy_serve_sigV4ChecksTheSentPath(t *testing.T) {
	allowPublic := []datasourceHTTP.AllowedEndpoint{{EndpointPattern: common.MustNewRegexp(`^/public/.*$`), Method: http.MethodPost}}

	t.Run("a path leaving an allowed endpoint is refused", func(t *testing.T) {
		d := newSigV4Datasource(t)
		h := newSigV4Proxy(t, d, staticSigV4())
		h.Config.AllowedEndpoints = allowPublic
		h.Path = "/public/../admin"
		_, err := serveSigV4(h, sigV4TestBody)
		proxytest.RequireHTTPError(t, err, http.StatusForbidden)
		assert.Zero(t, d.count())
	})

	t.Run("a path staying in an allowed endpoint is sent normalized", func(t *testing.T) {
		d := newSigV4Datasource(t)
		h := newSigV4Proxy(t, d, staticSigV4())
		h.Config.AllowedEndpoints = allowPublic
		h.Path = "/public/a/..//b"
		rec, err := serveSigV4(h, sigV4TestBody)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, rec.Code)
		got, _ := d.last(t)
		assert.Equal(t, "/public/b", got.URL.Path)
	})
}

// TestHTTPProxy_serve_sigV4StaysUnderTheDatasourcePath verifies that the dot segments of the request cannot remove
// segments of the path of the datasource URL, to reach another resource (e.g. another workspace) with its credentials.
func TestHTTPProxy_serve_sigV4StaysUnderTheDatasourcePath(t *testing.T) {
	d := newSigV4Datasource(t)
	h := newSigV4Proxy(t, d, staticSigV4())
	h.Config.URL = common.MustParseURL(d.URL + "/workspaces/ws-1")
	h.Path = "/../ws-2/api/v1/query"
	rec, err := serveSigV4(h, sigV4TestBody)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)
	got, body := d.last(t)
	assert.Equal(t, "/workspaces/ws-1/ws-2/api/v1/query", got.URL.Path)
	proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSTATIC", SecretAccessKey: "static-secret"}, sigV4TestService, sigV4TestRegion)
}

// TestHTTPProxy_serve_sigV4WithoutForwardedFor verifies the signature when the header policy of the datasource drops
// X-Forwarded-For: the header is then left empty so ReverseProxy doesn't add it, and it must not be signed as it is not sent.
func TestHTTPProxy_serve_sigV4WithoutForwardedFor(t *testing.T) {
	for name, configure := range map[string]func(c *datasourceHTTP.Config){
		"dropped":     func(c *datasourceHTTP.Config) { c.DropHeaders = []string{"X-Forwarded-For"} },
		"not allowed": func(c *datasourceHTTP.Config) { c.AllowHeaders = []string{"Content-Type", "X-Amz-Target"} },
	} {
		t.Run(name, func(t *testing.T) {
			d := newSigV4Datasource(t)
			h := newSigV4Proxy(t, d, staticSigV4())
			configure(h.Config)
			rec, err := serveSigV4(h, sigV4TestBody)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, rec.Code)
			got, body := d.last(t)
			assert.Empty(t, got.Header.Values("X-Forwarded-For"))
			proxytest.RequireValidSigV4(t, got, body, aws.Credentials{AccessKeyID: "AKIDSTATIC", SecretAccessKey: "static-secret"}, sigV4TestService, sigV4TestRegion)
		})
	}
}
