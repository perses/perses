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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// sigV4UnsignedHeaders are the headers removed from the signature: tracing systems may rewrite them on the way.
// They are restored on the outgoing request after the signature.
var sigV4UnsignedHeaders = []string{"Uber-Trace-Id"}

// credentialsError reports that the AWS credentials could not be retrieved.
type credentialsError struct {
	err error
}

func (e *credentialsError) Error() string {
	return fmt.Sprintf("unable to retrieve the AWS credentials: %v", e.err)
}

func (e *credentialsError) Unwrap() error {
	return e.err
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// sigV4RoundTripper signs the requests with the AWS Signature Version 4 before handing them to next.
// The body is read in memory to compute its hash, which is why it is limited to maxBodyBytes.
type sigV4RoundTripper struct {
	credentials  aws.CredentialsProvider
	region       string
	serviceName  string
	maxBodyBytes int64
	next         http.RoundTripper
	// signer caches the derived signing keys by access key ID, region, service and day, without looking at the secret.
	// It must never be shared between round trippers: two secrets with the same access key ID would share a key.
	signer *v4.Signer
}

func newSigV4RoundTripper(credentials aws.CredentialsProvider, region, serviceName string, maxBodyBytes int64, next http.RoundTripper) *sigV4RoundTripper {
	return &sigV4RoundTripper{
		credentials:  credentials,
		region:       region,
		serviceName:  serviceName,
		maxBodyBytes: maxBodyBytes,
		next:         next,
		signer:       v4.NewSigner(),
	}
}

// RoundTrip never modifies the request of the caller and always closes its body.
// A body larger than maxBodyBytes is refused with an *http.MaxBytesError, and credentials that cannot be
// retrieved with a *credentialsError. In both cases next is not called.
func (rt *sigV4RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	hasBody := req.Body != nil && req.Body != http.NoBody
	if req.Body != nil {
		// Closed on every path: the RoundTripper contract requires it, even on error.
		defer func() { _ = req.Body.Close() }()
	}
	if hasBody {
		if req.ContentLength > rt.maxBodyBytes {
			return nil, &http.MaxBytesError{Limit: rt.maxBodyBytes}
		}
		limit := rt.maxBodyBytes
		if limit < math.MaxInt64 {
			limit++ // read one more byte to detect a body over the limit when its length is unknown
		}
		var err error
		body, err = io.ReadAll(io.LimitReader(req.Body, limit))
		if err != nil {
			return nil, fmt.Errorf("unable to read the request body: %w", err)
		}
		if int64(len(body)) > rt.maxBodyBytes {
			return nil, &http.MaxBytesError{Limit: rt.maxBodyBytes}
		}
	}

	creds, err := rt.credentials.Retrieve(req.Context())
	if err != nil {
		return nil, &credentialsError{err: err}
	}

	signReq := req.Clone(req.Context())
	if hasBody {
		signReq.ContentLength = int64(len(body))
		signReq.TransferEncoding = nil
		if len(body) == 0 {
			signReq.Body = http.NoBody
			signReq.GetBody = func() (io.ReadCloser, error) { return http.NoBody, nil }
		} else {
			signReq.Body = io.NopCloser(bytes.NewReader(body))
			signReq.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		}
	}

	// The signed path and the sent one are the same. The part of the path coming from the request has already been
	// normalized by Serve, before the allowed endpoints are checked: this only normalizes the path of the datasource URL.
	signReq.URL.Path = normalizeSigV4Path(signReq.URL.Path)

	// ReverseProxy leaves X-Forwarded-For without value when the header policy of the datasource drops it, so it doesn't
	// add it again (see filterHeaders). A header without value is not sent, so it must not be signed either.
	for name, values := range signReq.Header {
		if len(values) == 0 {
			delete(signReq.Header, name)
		}
	}
	for _, name := range sigV4UnsignedHeaders {
		signReq.Header.Del(name)
	}
	if err := rt.signer.SignHTTP(req.Context(), creds, signReq, sha256Hex(body), rt.serviceName, rt.region, time.Now().UTC()); err != nil {
		return nil, fmt.Errorf("unable to sign the request: %w", err)
	}
	for _, name := range sigV4UnsignedHeaders {
		if values := req.Header.Values(name); len(values) > 0 {
			signReq.Header[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
		}
	}
	return rt.next.RoundTrip(signReq)
}

// normalizeSigV4Path normalizes a path as AWS documents it for the signature (duplicate slashes and dot segments), like
// prometheus/sigv4 does, without turning an empty path into "." or dropping the trailing slash.
// https://docs.aws.amazon.com/general/latest/gr/sigv4-create-canonical-request.html
func normalizeSigV4Path(p string) string {
	cleaned := path.Clean(p)
	if cleaned == "." {
		return p
	}
	if cleaned != "/" && strings.HasSuffix(p, "/") {
		cleaned += "/"
	}
	return cleaned
}
