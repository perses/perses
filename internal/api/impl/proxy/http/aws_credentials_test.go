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
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	calls atomic.Int32
	err   error
}

func (p *fakeProvider) Retrieve(context.Context) (aws.Credentials, error) {
	p.calls.Add(1)
	if p.err != nil {
		return aws.Credentials{}, p.err
	}
	return aws.Credentials{AccessKeyID: "AKID"}, nil
}

// stsServer is a fake AWS STS endpoint. Point the SDK to it with t.Setenv("AWS_ENDPOINT_URL_STS", srv.URL).
type stsServer struct {
	*httptest.Server
	calls atomic.Int32
	mutex sync.Mutex
	forms []map[string]string
}

// Form returns the form values of the i-th request received.
func (s *stsServer) Form(i int) map[string]string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.forms[i]
}

// newSTSServer starts a fake STS server. With status 200, it answers a valid AssumeRoleResponse with credentials
// expiring in one hour (access key ASIAASSUMED). With status 403, it answers an AccessDenied error.
// It returns the server and the counter of the requests it received.
func newSTSServer(t *testing.T, status int) (*stsServer, *atomic.Int32) {
	t.Helper()
	s := &stsServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		s.mutex.Lock()
		s.forms = append(s.forms, form)
		s.mutex.Unlock()
		s.calls.Add(1)
		w.Header().Set("Content-Type", "text/xml")
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = fmt.Fprint(w, `<ErrorResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><Error><Type>Sender</Type><Code>AccessDenied</Code><Message>not allowed</Message></Error><RequestId>req-1</RequestId></ErrorResponse>`)
			return
		}
		_, _ = fmt.Fprintf(w, `<AssumeRoleResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleResult><AssumedRoleUser><AssumedRoleId>AROAEXAMPLE:session</AssumedRoleId><Arn>arn:aws:sts::123456789012:assumed-role/role/session</Arn></AssumedRoleUser><Credentials><AccessKeyId>ASIAASSUMED</AccessKeyId><SecretAccessKey>assumedsecret</SecretAccessKey><SessionToken>assumedtoken</SessionToken><Expiration>%s</Expiration></Credentials></AssumeRoleResult><ResponseMetadata><RequestId>req-1</RequestId></ResponseMetadata></AssumeRoleResponse>`,
			time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	}))
	t.Cleanup(s.Close)
	return s, &s.calls
}

// setAWSIsolatedEnv makes the AWS SDK ignore the environment of the host: every AWS_* variable is unset
// (restored when the test ends), and the metadata service and the shared files are disabled.
// The variables a test needs must be set after calling it.
func setAWSIsolatedEnv(t testing.TB) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "AWS_") {
			// t.Setenv registers the restoration of the original value, then the variable is really unset.
			t.Setenv(k, "")
			require.NoError(t, os.Unsetenv(k))
		}
	}
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", "/dev/null")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/dev/null")
}

func TestFailureMemo(t *testing.T) {
	newMemo := func(p aws.CredentialsProvider, clock *fakeClock) *failureMemo {
		return &failureMemo{provider: p, retryInterval: 5 * time.Second, timeout: 30 * time.Second, now: clock.now}
	}

	t.Run("error remembered then retried after the interval", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		p := &fakeProvider{err: errors.New("boom")}
		memo := newMemo(p, clock)

		_, err1 := memo.Retrieve(context.Background())
		require.Error(t, err1)
		clock.advance(4 * time.Second)
		_, err2 := memo.Retrieve(context.Background())
		assert.Same(t, err1, err2)
		assert.EqualValues(t, 1, p.calls.Load())

		clock.advance(2 * time.Second)
		_, err3 := memo.Retrieve(context.Background())
		require.Error(t, err3)
		assert.EqualValues(t, 2, p.calls.Load())
	})

	t.Run("success clears the error", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		p := &fakeProvider{err: errors.New("boom")}
		memo := newMemo(p, clock)
		_, err := memo.Retrieve(context.Background())
		require.Error(t, err)

		p.err = nil
		clock.advance(6 * time.Second)
		creds, err := memo.Retrieve(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "AKID", creds.AccessKeyID)

		// the error is forgotten: the next retrievals are not blocked.
		_, err = memo.Retrieve(context.Background())
		require.NoError(t, err)
		assert.EqualValues(t, 3, p.calls.Load())
	})

	t.Run("failure of a cancelled caller is not remembered", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		p := &fakeProvider{err: context.Canceled}
		memo := newMemo(p, clock)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := memo.Retrieve(ctx)
		require.Error(t, err)

		_, err = memo.Retrieve(context.Background())
		require.Error(t, err)
		assert.EqualValues(t, 2, p.calls.Load())
	})

	t.Run("the provider is called with a timeout", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		var hasDeadline bool
		p := aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
			_, hasDeadline = ctx.Deadline()
			return aws.Credentials{}, nil
		})
		_, err := newMemo(p, clock).Retrieve(context.Background())
		require.NoError(t, err)
		assert.True(t, hasDeadline)
	})
}

func TestAWSCredentialsCache_get(t *testing.T) {
	hashOf := func(secret string) [32]byte {
		return hashAWSCredentialsSettings(awsCredentialsSettings{Region: "us-east-1", AccessKey: "AKID", SecretKey: secret})
	}
	builder := func(calls *atomic.Int32) func() (aws.CredentialsProvider, error) {
		return func() (aws.CredentialsProvider, error) {
			calls.Add(1)
			return &fakeProvider{}, nil
		}
	}

	t.Run("same key and hash reuse the provider", func(t *testing.T) {
		c := NewAWSCredentialsCache()
		var calls atomic.Int32
		p1, err := c.get("global/a", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		p2, err := c.get("global/a", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		assert.Same(t, p1, p2)
		assert.EqualValues(t, 1, calls.Load())
	})

	t.Run("concurrent cold gets return the same provider", func(t *testing.T) {
		c := NewAWSCredentialsCache()
		var calls atomic.Int32
		const n = 50
		results := make([]aws.CredentialsProvider, n)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				p, err := c.get("global/a", hashOf("s"), builder(&calls))
				assert.NoError(t, err)
				results[i] = p
			}()
		}
		close(start)
		wg.Wait()
		for _, p := range results {
			assert.Same(t, results[0], p)
		}
		assert.Len(t, c.entries, 1)
	})

	t.Run("a new hash replaces the entry", func(t *testing.T) {
		c := NewAWSCredentialsCache()
		var calls atomic.Int32
		p1, err := c.get("global/a", hashOf("old"), builder(&calls))
		require.NoError(t, err)
		p2, err := c.get("global/a", hashOf("new"), builder(&calls))
		require.NoError(t, err)
		assert.NotSame(t, p1, p2)
		assert.Len(t, c.entries, 1)
		// the rotated secret is used on the very next request.
		p3, err := c.get("global/a", hashOf("new"), builder(&calls))
		require.NoError(t, err)
		assert.Same(t, p2, p3)
		assert.EqualValues(t, 2, calls.Load())
	})

	t.Run("build errors are not cached", func(t *testing.T) {
		c := NewAWSCredentialsCache()
		_, err := c.get("global/a", hashOf("s"), func() (aws.CredentialsProvider, error) { return nil, errors.New("boom") })
		require.Error(t, err)
		assert.Empty(t, c.entries)
		var calls atomic.Int32
		_, err = c.get("global/a", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		assert.EqualValues(t, 1, calls.Load())
	})

	t.Run("idle entries are swept", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		c := NewAWSCredentialsCache()
		c.now = clock.now
		var calls atomic.Int32
		_, err := c.get("global/a", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		clock.advance(awsCredentialsIdleLifetime + time.Second)
		_, err = c.get("global/b", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		assert.Len(t, c.entries, 1)
		assert.Contains(t, c.entries, "global/b")
	})

	t.Run("used entries are kept", func(t *testing.T) {
		clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		c := NewAWSCredentialsCache()
		c.now = clock.now
		var calls atomic.Int32
		for range 3 {
			_, err := c.get("global/a", hashOf("s"), builder(&calls))
			require.NoError(t, err)
			clock.advance(40 * time.Minute)
		}
		_, err := c.get("global/b", hashOf("s"), builder(&calls))
		require.NoError(t, err)
		assert.Len(t, c.entries, 2)
		assert.EqualValues(t, 2, calls.Load())
	})
}

func TestNewAWSCredentialsProvider_static(t *testing.T) {
	setAWSIsolatedEnv(t)
	p, err := newAWSCredentialsProvider(context.Background(), awsCredentialsSettings{Region: "us-east-1", AccessKey: "AKIDEXAMPLE", SecretKey: "secret"}, nil)
	require.NoError(t, err)
	creds, err := p.Retrieve(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "AKIDEXAMPLE", creds.AccessKeyID)
	assert.Equal(t, "secret", creds.SecretAccessKey)
}

func TestNewAWSCredentialsProvider_staticIgnoresServerAWSConfig(t *testing.T) {
	setAWSIsolatedEnv(t)
	// Each of them makes config.LoadDefaultConfig fail: a static key must not depend on the AWS config of the server.
	t.Setenv("AWS_PROFILE", "does-not-exist")
	t.Setenv("AWS_CA_BUNDLE", "/nonexistent/ca.pem")
	t.Setenv("AWS_DEFAULTS_MODE", "bogus")
	p, err := newAWSCredentialsProvider(context.Background(), awsCredentialsSettings{Region: "us-east-1", AccessKey: "AKIDEXAMPLE", SecretKey: "secret"}, nil)
	require.NoError(t, err)
	creds, err := p.Retrieve(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "AKIDEXAMPLE", creds.AccessKeyID)
	assert.Equal(t, "secret", creds.SecretAccessKey)
}

func TestNewAWSCredentialsProvider_defaultChain(t *testing.T) {
	setAWSIsolatedEnv(t)
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDSERVER")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "serversecret")
	p, err := newAWSCredentialsProvider(context.Background(), awsCredentialsSettings{Region: "us-east-1"}, nil)
	require.NoError(t, err)
	creds, err := p.Retrieve(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "AKIDSERVER", creds.AccessKeyID)
}

func TestNewAWSCredentialsProvider_assumeRole(t *testing.T) {
	setAWSIsolatedEnv(t)
	settings := awsCredentialsSettings{
		Region:     "us-east-1",
		AccessKey:  "AKIDEXAMPLE",
		SecretKey:  "secret",
		RoleARN:    "arn:aws:iam::123456789012:role/target",
		ExternalID: "ext-42",
	}

	t.Run("the role is assumed once", func(t *testing.T) {
		server, calls := newSTSServer(t, http.StatusOK)
		t.Setenv("AWS_ENDPOINT_URL_STS", server.URL)
		p, err := newAWSCredentialsProvider(context.Background(), settings, nil)
		require.NoError(t, err)
		for range 10 {
			creds, err := p.Retrieve(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "ASIAASSUMED", creds.AccessKeyID)
			assert.Equal(t, "assumedtoken", creds.SessionToken)
		}
		assert.EqualValues(t, 1, calls.Load())
		form := server.Form(0)
		assert.Equal(t, settings.RoleARN, form["RoleArn"])
		assert.Equal(t, settings.ExternalID, form["ExternalId"])
	})

	t.Run("the failure is remembered", func(t *testing.T) {
		server, calls := newSTSServer(t, http.StatusForbidden)
		t.Setenv("AWS_ENDPOINT_URL_STS", server.URL)
		p, err := newAWSCredentialsProvider(context.Background(), settings, nil)
		require.NoError(t, err)
		_, err = p.Retrieve(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "AccessDenied")
		_, err = p.Retrieve(context.Background())
		require.Error(t, err)
		assert.EqualValues(t, 1, calls.Load())
	})
}

func TestNewAWSCredentialsProvider_defaultChainExpiryWindow(t *testing.T) {
	setAWSIsolatedEnv(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/xml")
		// The credentials expire in 10 s: always inside the expiry window (15 to 30 s with the jitter) once retrieved.
		_, _ = fmt.Fprintf(w, `<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleWithWebIdentityResult><Credentials><AccessKeyId>ASIAWEBID</AccessKeyId><SecretAccessKey>websecret</SecretAccessKey><SessionToken>webtoken</SessionToken><Expiration>%s</Expiration></Credentials></AssumeRoleWithWebIdentityResult><ResponseMetadata><RequestId>req-1</RequestId></ResponseMetadata></AssumeRoleWithWebIdentityResponse>`,
			time.Now().Add(10*time.Second).UTC().Format(time.RFC3339))
	}))
	t.Cleanup(server.Close)
	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("token"), 0o600))
	t.Setenv("AWS_WEB_IDENTITY_TOKEN_FILE", tokenFile)
	t.Setenv("AWS_ROLE_ARN", "arn:aws:iam::123456789012:role/web")
	t.Setenv("AWS_ENDPOINT_URL_STS", server.URL)

	p, err := newAWSCredentialsProvider(context.Background(), awsCredentialsSettings{Region: "us-east-1"}, nil)
	require.NoError(t, err)
	creds, err := p.Retrieve(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "ASIAWEBID", creds.AccessKeyID)
	_, err = p.Retrieve(context.Background())
	require.NoError(t, err)
	assert.EqualValues(t, 2, calls.Load())
}

func TestHashAWSCredentialsSettings(t *testing.T) {
	base := awsCredentialsSettings{Region: "us-east-1", AccessKey: "a", SecretKey: "b", RoleARN: "c", ExternalID: "d"}
	h := hashAWSCredentialsSettings(base)
	assert.Equal(t, h, hashAWSCredentialsSettings(base))
	for _, mutate := range []func(*awsCredentialsSettings){
		func(s *awsCredentialsSettings) { s.Region = "eu-west-1" },
		func(s *awsCredentialsSettings) { s.AccessKey = "x" },
		func(s *awsCredentialsSettings) { s.SecretKey = "x" },
		func(s *awsCredentialsSettings) { s.RoleARN = "x" },
		func(s *awsCredentialsSettings) { s.ExternalID = "x" },
	} {
		s := base
		mutate(&s)
		assert.NotEqual(t, h, hashAWSCredentialsSettings(s))
	}
	// the boundary between two fields is part of the hash.
	assert.NotEqual(t,
		hashAWSCredentialsSettings(awsCredentialsSettings{AccessKey: "ab", SecretKey: ""}),
		hashAWSCredentialsSettings(awsCredentialsSettings{AccessKey: "a", SecretKey: "b"}))
	assert.NotEqual(t,
		hashAWSCredentialsSettings(awsCredentialsSettings{RoleARN: "ab"}),
		hashAWSCredentialsSettings(awsCredentialsSettings{ExternalID: "ab"}))
}
