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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testSigV4Target      = "GraniteServiceVersion20100801.ListMetrics"
	testSigV4ContentType = "application/x-amz-json-1.0"
	emptyPayloadHash     = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

//nolint:gosec // example credentials of the AWS documentation
var testSigV4Credentials = aws.Credentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}

func staticProvider(creds aws.Credentials) aws.CredentialsProvider {
	return aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return creds, nil })
}

// recordingTransport records the last request it receives, and its body, then answers 200.
type recordingTransport struct {
	calls int
	req   *http.Request
	body  []byte
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.calls++
	r.req = req
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		r.body = body
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}, Request: req}, nil
}

// closeTracker is a request body that records whether it has been closed.
type closeTracker struct {
	io.Reader
	closed atomic.Bool
}

func (c *closeTracker) Close() error {
	c.closed.Store(true)
	return nil
}

func newTestSigV4RoundTripper(next http.RoundTripper, service string) *sigV4RoundTripper {
	return newSigV4RoundTripper(staticProvider(testSigV4Credentials), "eu-west-3", service, 1024, next)
}

func newTestSigV4Request(t *testing.T, method, url, body string) *http.Request {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, url, reader)
	require.NoError(t, err)
	req.Header.Set("Content-Type", testSigV4ContentType)
	req.Header.Set("X-Amz-Target", testSigV4Target)
	return req
}

// requireValidSigV4 verifies the SigV4 signature of a request, whatever its origin: sent by a client
// (absolute URL) or received by an httptest server (the URL has no host, which is in req.Host).
// body is the exact body that has been sent. The headers declared in SignedHeaders are the only ones considered,
// since transports and servers add or remove others (Accept-Encoding, Content-Length, ...).
// The signature is recomputed with the AWS signer at the time of X-Amz-Date, and compared to the Authorization header.
func requireValidSigV4(t *testing.T, req *http.Request, body []byte, creds aws.Credentials, service, region string) {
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

	hash := sha256Hex(body)
	require.NoError(t, v4.NewSigner().SignHTTP(t.Context(), creds, verify, hash, service, region, signingTime))
	require.Equal(t, verify.Header.Get("Authorization"), authorization)
}

func signedHeadersOf(t *testing.T, req *http.Request) []string {
	t.Helper()
	for _, field := range strings.Split(req.Header.Get("Authorization"), ", ") {
		if list, found := strings.CutPrefix(field, "SignedHeaders="); found {
			return strings.Split(list, ";")
		}
	}
	t.Fatalf("no SignedHeaders in %q", req.Header.Get("Authorization"))
	return nil
}

func TestSigV4RoundTripper_signs(t *testing.T) {
	body := `{"Namespace":"AWS/EC2"}`
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "monitoring")
	req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", body)

	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.Equal(t, 1, next.calls)
	sent := next.req
	authorization := sent.Header.Get("Authorization")
	assert.True(t, strings.HasPrefix(authorization, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/"), authorization)
	assert.Contains(t, authorization, "/eu-west-3/monitoring/aws4_request")
	assert.Contains(t, signedHeadersOf(t, sent), "x-amz-target")
	assert.NotEmpty(t, sent.Header.Get("X-Amz-Date"))
	assert.Equal(t, body, string(next.body))
	assert.Equal(t, int64(len(body)), sent.ContentLength)
	assert.Empty(t, sent.TransferEncoding)
	require.NotNil(t, sent.GetBody)
	replay, err := sent.GetBody()
	require.NoError(t, err)
	replayed, err := io.ReadAll(replay)
	require.NoError(t, err)
	assert.Equal(t, body, string(replayed))
	requireValidSigV4(t, sent, []byte(body), testSigV4Credentials, "monitoring", "eu-west-3")

	// the request of the caller is left untouched
	assert.Empty(t, req.Header.Get("Authorization"))
	assert.Empty(t, req.Header.Get("X-Amz-Date"))
}

func TestSigV4RoundTripper_replacesCallerAuthorization(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "monitoring")
	req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "{}")
	req.Header.Set("Authorization", "Bearer caller")

	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Len(t, next.req.Header.Values("Authorization"), 1)
	requireValidSigV4(t, next.req, []byte("{}"), testSigV4Credentials, "monitoring", "eu-west-3")
	assert.Equal(t, "Bearer caller", req.Header.Get("Authorization"))
}

func TestSigV4RoundTripper_query(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "aps")
	rt.region = "us-east-1"
	req := newTestSigV4Request(t, http.MethodGet, "https://aps-workspaces.us-east-1.amazonaws.com/workspaces/ws-1/api/v1/query?query=up&time=1", "")

	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Equal(t, "query=up&time=1", next.req.URL.RawQuery)
	requireValidSigV4(t, next.req, nil, testSigV4Credentials, "aps", "us-east-1")
}

func TestSigV4RoundTripper_bodyLimit(t *testing.T) {
	tests := []struct {
		name          string
		size          int
		contentLength func(size int) int64
		wantErr       bool
	}{
		{name: "known length over the limit", size: 17, contentLength: func(size int) int64 { return int64(size) }, wantErr: true},
		{name: "unknown length over the limit", size: 17, contentLength: func(int) int64 { return -1 }, wantErr: true},
		{name: "known length at the limit", size: 16, contentLength: func(size int) int64 { return int64(size) }},
		{name: "unknown length at the limit", size: 16, contentLength: func(int) int64 { return -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := &recordingTransport{}
			rt := newTestSigV4RoundTripper(next, "monitoring")
			rt.maxBodyBytes = 16
			body := &closeTracker{Reader: bytes.NewReader(bytes.Repeat([]byte("a"), tt.size))}
			req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "")
			req.Body = body
			req.ContentLength = tt.contentLength(tt.size)

			resp, err := rt.RoundTrip(req)
			if resp != nil {
				_ = resp.Body.Close()
			}
			assert.True(t, body.closed.Load(), "the request body must be closed")
			if tt.wantErr {
				var maxErr *http.MaxBytesError
				require.ErrorAs(t, err, &maxErr)
				assert.Equal(t, int64(16), maxErr.Limit)
				assert.Zero(t, next.calls)
				return
			}
			require.NoError(t, err)
			assert.Len(t, next.body, tt.size)
			assert.Equal(t, int64(tt.size), next.req.ContentLength)
		})
	}
}

func TestSigV4RoundTripper_noBody(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "aps")
	req := newTestSigV4Request(t, http.MethodGet, "https://aps-workspaces.eu-west-3.amazonaws.com/api/v1/labels", "")
	require.Nil(t, req.Body)

	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Nil(t, next.req.Body)
	assert.Zero(t, next.req.ContentLength)
	assert.Contains(t, next.req.Header.Get("Authorization"), "Signature=")
	requireValidSigV4(t, next.req, nil, testSigV4Credentials, "aps", "eu-west-3")
	assert.Equal(t, emptyPayloadHash, sha256Hex(nil))
}

func TestSigV4RoundTripper_credentialsError(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "monitoring")
	cause := errors.New("no credentials")
	rt.credentials = aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{}, cause
	})
	body := &closeTracker{Reader: strings.NewReader("{}")}
	req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "")
	req.Body = body
	req.ContentLength = 2

	resp, err := rt.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	var credErr *credentialsError
	require.ErrorAs(t, err, &credErr)
	require.ErrorIs(t, err, cause)
	assert.Equal(t, "unable to retrieve the AWS credentials: no credentials", err.Error())
	assert.Zero(t, next.calls)
	assert.True(t, body.closed.Load(), "the request body must be closed")
}

func TestSigV4RoundTripper_sessionToken(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "monitoring")
	creds := testSigV4Credentials
	creds.SessionToken = "temporary-token"
	rt.credentials = staticProvider(creds)
	req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "{}")

	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Equal(t, "temporary-token", next.req.Header.Get("X-Amz-Security-Token"))
	assert.Contains(t, signedHeadersOf(t, next.req), "x-amz-security-token")
	requireValidSigV4(t, next.req, []byte("{}"), creds, "monitoring", "eu-west-3")
}

func TestSigV4RoundTripper_uberTraceID(t *testing.T) {
	next := &recordingTransport{}
	rt := newTestSigV4RoundTripper(next, "monitoring")
	req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "{}")
	req.Header.Set("Uber-Trace-Id", "abc:def:0:1")

	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Equal(t, "abc:def:0:1", next.req.Header.Get("Uber-Trace-Id"))
	assert.NotContains(t, signedHeadersOf(t, next.req), "uber-trace-id")
	requireValidSigV4(t, next.req, []byte("{}"), testSigV4Credentials, "monitoring", "eu-west-3")
	assert.Equal(t, "abc:def:0:1", req.Header.Get("Uber-Trace-Id"))
}

func TestSigV4RoundTripper_path(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "duplicate slashes and dot segments", in: "/a//b/../c/", want: "/a/c/"},
		{name: "root", in: "/", want: "/"},
		{name: "empty path", in: "", want: ""},
		{name: "no trailing slash", in: "/a//b", want: "/a/b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := &recordingTransport{}
			rt := newTestSigV4RoundTripper(next, "aps")
			req := newTestSigV4Request(t, http.MethodGet, "https://aps.eu-west-3.amazonaws.com/", "")
			req.URL.Path = tt.in

			_, err := rt.RoundTrip(req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, next.req.URL.Path)
			assert.Equal(t, tt.in, req.URL.Path, "the caller's URL must not be modified")
			requireValidSigV4(t, next.req, nil, testSigV4Credentials, "aps", "eu-west-3")
		})
	}
}

// The helper must also verify a request received by a server (no scheme or host in the URL).
func TestRequireValidSigV4_serverSide(t *testing.T) {
	body := `{"Namespace":"AWS/EC2"}`
	var received *http.Request
	var receivedBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r
		receivedBody, _ = io.ReadAll(r.Body)
	}))
	defer server.Close()

	rt := newTestSigV4RoundTripper(http.DefaultTransport, "monitoring")
	req := newTestSigV4Request(t, http.MethodPost, server.URL+"/x//y?a=b", body)
	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.NotNil(t, received)
	requireValidSigV4(t, received, receivedBody, testSigV4Credentials, "monitoring", "eu-west-3")
}

// Two secrets with the same access key ID must not share a signing key (the SDK caches derived keys without the secret).
func TestSigV4RoundTripper_signerNotShared(t *testing.T) {
	other := testSigV4Credentials
	other.SecretAccessKey = "another-secret"
	send := func(creds aws.Credentials) *http.Request {
		next := &recordingTransport{}
		rt := newSigV4RoundTripper(staticProvider(creds), "eu-west-3", "monitoring", 1024, next)
		req := newTestSigV4Request(t, http.MethodPost, "https://monitoring.eu-west-3.amazonaws.com/", "{}")
		_, err := rt.RoundTrip(req)
		require.NoError(t, err)
		return next.req
	}
	first := send(testSigV4Credentials)
	second := send(other)

	requireValidSigV4(t, first, []byte("{}"), testSigV4Credentials, "monitoring", "eu-west-3")
	requireValidSigV4(t, second, []byte("{}"), other, "monitoring", "eu-west-3")
	assert.NotEqual(t, signatureOf(first), signatureOf(second))
}

func signatureOf(req *http.Request) string {
	_, signature, _ := strings.Cut(req.Header.Get("Authorization"), "Signature=")
	return signature
}
