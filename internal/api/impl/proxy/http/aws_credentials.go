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
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/endpointcreds"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"golang.org/x/sync/singleflight"
)

const (
	// awsCredentialsIdleLifetime is how long an entry that is not used is kept.
	// It is long enough not to rebuild the providers of the secrets that are used regularly (the credentials of an assumed role
	// are refreshed by the provider itself, 15 minutes by default), and releases the rotated keys.
	awsCredentialsIdleLifetime = time.Hour
	// awsCredentialsSweepInterval is the minimum delay between two removals of the idle entries.
	awsCredentialsSweepInterval = time.Minute
	// awsCredentialsRetryInterval is the minimum delay between two retrievals of the credentials after a failure.
	awsCredentialsRetryInterval = 5 * time.Second
	// awsCredentialsRetrievalTimeout bounds a retrieval. It is required because aws.CredentialsCache
	// strips the cancellation and the deadline of the caller from the context given to the provider.
	// It is also the timeout of each request of the AWS SDK to the credential sources (see NewAWSCredentialsCache):
	// the SDK keeps the credentials of the default chain in its own aws.CredentialsCache, so without it a request that
	// never gets an answer would run forever, and the next retrievals would wait for it.
	awsCredentialsRetrievalTimeout = 30 * time.Second
	// awsCredentialsExpiryWindow is how long before its expiration a credential is refreshed.
	awsCredentialsExpiryWindow = 30 * time.Second
	// awsCredentialsExpiryWindowJitter spreads the refreshes in the expiry window.
	awsCredentialsExpiryWindowJitter = 0.5
)

// awsCredentialsSettings gathers the fields that determine the AWS credentials.
// A cached provider is only reused if it has been built from the same settings.
// The service name is not part of it: it only affects the signature.
type awsCredentialsSettings struct {
	Region     string
	AccessKey  string
	SecretKey  string
	RoleARN    string
	ExternalID string
}

// hashAWSCredentialsSettings hashes the settings. Each field is prefixed by its length, so two different settings
// never produce the same input (e.g. {"ab", ""} and {"a", "b"}). Only the hash is kept for comparison.
func hashAWSCredentialsSettings(settings awsCredentialsSettings) [sha256.Size]byte {
	h := sha256.New()
	for _, field := range []string{settings.Region, settings.AccessKey, settings.SecretKey, settings.RoleARN, settings.ExternalID} {
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(field)))
		h.Write(length[:])
		h.Write([]byte(field))
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

// newAWSCredentialsProvider builds the credentials provider of the settings. It doesn't retrieve the credentials:
// they are retrieved lazily, and the failures and the refreshes are handled by the returned provider. Loading the AWS
// config can still query the instance metadata service, with AWS_DEFAULTS_MODE=auto.
//   - With an access key and without role ARN, the static key is used as is. The AWS config of the server
//     (AWS_PROFILE, shared config files...) is not loaded, so it cannot make the datasource fail.
//   - Without access key, the default chain of the AWS SDK is used (environment, shared config files, web identity, instance role...).
//   - With a role ARN, the role is assumed with the access key if any, or with the default chain.
//
// httpClient is given to the AWS SDK so the providers can share a connection pool to AWS (the SDK may still clone it
// depending on its settings). Its timeout bounds the requests to the credential sources. It can be nil.
func newAWSCredentialsProvider(ctx context.Context, s awsCredentialsSettings, httpClient aws.HTTPClient) (aws.CredentialsProvider, error) {
	if s.AccessKey != "" && s.RoleARN == "" {
		// Nothing to retrieve, refresh or remember: no need for the AWS config, a cache or a failure memo.
		return credentials.NewStaticCredentialsProvider(s.AccessKey, s.SecretKey, ""), nil
	}
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(s.Region),
		// LoadDefaultConfig wraps the credentials in its own aws.CredentialsCache, whose expiry window is 0 for most sources
		// (web identity, instance role, SSO...). Without this, the outer cache (below) would refresh early, but the inner one
		// would return the same credentials until they really expire. Container credentials keep the larger window of the SDK.
		config.WithCredentialsCacheOptions(func(o *aws.CredentialsCacheOptions) {
			o.ExpiryWindow = max(o.ExpiryWindow, awsCredentialsExpiryWindow)
			if o.ExpiryWindowJitterFrac == 0 {
				o.ExpiryWindowJitterFrac = awsCredentialsExpiryWindowJitter
			}
		}),
	}
	if httpClient != nil {
		opts = append(opts,
			config.WithHTTPClient(httpClient),
			// The other credential sources (STS, the instance metadata service) use the HTTP client of the config, but the
			// container credentials endpoint (ECS, EKS Pod Identity) would use its own client, without timeout.
			config.WithEndpointCredentialOptions(func(o *endpointcreds.Options) { o.HTTPClient = httpClient }),
		)
	}
	if s.AccessKey != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(s.AccessKey, s.SecretKey, "")))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("unable to load the AWS config: %w", err)
	}
	provider := cfg.Credentials
	if s.RoleARN != "" {
		provider = stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), s.RoleARN, func(o *stscreds.AssumeRoleOptions) {
			if s.ExternalID != "" {
				o.ExternalID = aws.String(s.ExternalID)
			}
		})
	}
	return aws.NewCredentialsCache(
		&failureMemo{
			provider:      provider,
			retryInterval: awsCredentialsRetryInterval,
			timeout:       awsCredentialsRetrievalTimeout,
			now:           time.Now,
		},
		func(o *aws.CredentialsCacheOptions) {
			o.ExpiryWindow = awsCredentialsExpiryWindow
			o.ExpiryWindowJitterFrac = awsCredentialsExpiryWindowJitter
		},
	), nil
}

// failureMemo remembers the error of a failed retrieval and returns it, without calling the provider,
// until the retry interval is over. It avoids calling AWS for each request while the credentials cannot be retrieved.
// It also bounds each retrieval with a timeout.
type failureMemo struct {
	provider      aws.CredentialsProvider
	retryInterval time.Duration
	timeout       time.Duration
	// now is overridable for testing purpose.
	now func() time.Time

	mutex   sync.Mutex
	err     error
	retryAt time.Time
}

func (f *failureMemo) Retrieve(ctx context.Context) (aws.Credentials, error) {
	f.mutex.Lock()
	if f.err != nil && f.now().Before(f.retryAt) {
		err := f.err
		f.mutex.Unlock()
		return aws.Credentials{}, err
	}
	f.mutex.Unlock()

	// The provider is called without the lock: the retrieval is a network call.
	retrievalCtx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	creds, err := f.provider.Retrieve(retrievalCtx)

	f.mutex.Lock()
	defer f.mutex.Unlock()
	if err != nil {
		// The cancellation of the caller says nothing about the credentials: it must not fail the other requests.
		// The timeout of the retrieval is not the caller's (ctx is not done then), so it is remembered.
		if ctx.Err() == nil {
			f.err = err
			f.retryAt = f.now().Add(f.retryInterval)
		}
		return aws.Credentials{}, err
	}
	f.err = nil
	return creds, nil
}

type awsCredentialsEntry struct {
	// configHash is the hash of the settings the provider has been built from (see awsCredentialsSettings).
	configHash [sha256.Size]byte
	provider   aws.CredentialsProvider
	lastUsed   time.Time
}

// AWSCredentialsCache keeps one AWS credentials provider per secret, so the credentials are retrieved once
// and refreshed before they expire, instead of being retrieved for every proxied request.
//
// An entry is identified by the identity of the secret. The provider is rebuilt when the settings it has been built from change
// (detected with a hash of the settings), and an entry that is not used for awsCredentialsIdleLifetime is dropped.
type AWSCredentialsCache struct {
	mutex   sync.Mutex
	entries map[string]*awsCredentialsEntry
	// httpClient is given to all the providers so they can share a connection pool to AWS. The AWS SDK clones a BuildableClient
	// in some modes (AWS_CA_BUNDLE set, non-legacy defaults mode, read-timeout rollout): the pool is then not shared.
	httpClient aws.HTTPClient
	// builds shares the build of a provider between the concurrent requests missing the same entry (see get).
	builds    singleflight.Group
	lastSweep time.Time
	// newProvider builds the provider of an entry (newAWSCredentialsProvider). It is overridable for testing purpose.
	newProvider func(ctx context.Context, settings awsCredentialsSettings, httpClient aws.HTTPClient) (aws.CredentialsProvider, error)
	// now is overridable for testing purpose.
	now func() time.Time
}

// NewAWSCredentialsCache returns an empty AWSCredentialsCache.
// It is meant to be shared by all the proxies for the lifetime of the server.
func NewAWSCredentialsCache() *AWSCredentialsCache {
	return &AWSCredentialsCache{
		entries:     make(map[string]*awsCredentialsEntry),
		httpClient:  awshttp.NewBuildableClient().WithTimeout(awsCredentialsRetrievalTimeout),
		newProvider: newAWSCredentialsProvider,
		now:         time.Now,
	}
}

// get returns the provider cached for the given key if it has been built from the same settings.
// Otherwise, it builds a new one, which replaces the entry of the key. The build errors are not cached.
func (c *AWSCredentialsCache) get(ctx context.Context, key string, settings awsCredentialsSettings) (aws.CredentialsProvider, error) {
	configHash := hashAWSCredentialsSettings(settings)
	if p := c.lookup(key, configHash); p != nil {
		return p, nil
	}
	// The build is in its own function: the closure it shares (see build) costs nothing to the requests finding their entry.
	return c.build(ctx, key, configHash, settings)
}

// build builds the provider of an entry missing from the cache, and stores it.
//
// The concurrent requests missing the same entry share one build: loading the AWS config reads the shared config files
// of the AWS SDK and, with AWS_DEFAULTS_MODE=auto, queries the instance metadata service. The build is done outside the
// lock, so it doesn't block the requests of the other secrets. It doesn't depend on the request that started it, so it
// doesn't fail for the other requests when this one is canceled: awsCredentialsRetrievalTimeout bounds it instead.
func (c *AWSCredentialsCache) build(ctx context.Context, key string, configHash [sha256.Size]byte, settings awsCredentialsSettings) (aws.CredentialsProvider, error) {
	// The hash has a fixed length: the flight key is unambiguous.
	flight := c.builds.DoChan(key+string(configHash[:]), func() (any, error) {
		// A build sharing this flight key may have been stored since the lookup of this request.
		if p := c.lookup(key, configHash); p != nil {
			return p, nil
		}
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), awsCredentialsRetrievalTimeout)
		defer cancel()
		p, err := c.newProvider(buildCtx, settings, c.httpClient)
		if err != nil {
			return nil, err
		}
		return c.store(key, configHash, p), nil
	})
	select {
	case res := <-flight:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(aws.CredentialsProvider), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *AWSCredentialsCache) lookup(key string, configHash [sha256.Size]byte) aws.CredentialsProvider {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	now := c.now()
	c.sweepLocked(now)
	e, ok := c.entries[key]
	if !ok || e.configHash != configHash {
		return nil
	}
	e.lastUsed = now
	return e.provider
}

func (c *AWSCredentialsCache) store(key string, configHash [sha256.Size]byte, p aws.CredentialsProvider) aws.CredentialsProvider {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	now := c.now()
	if e, ok := c.entries[key]; ok && e.configHash == configHash {
		// The stored provider is kept, so only one provider (and one set of calls to AWS) is used for the key.
		e.lastUsed = now
		return e.provider
	}
	c.entries[key] = &awsCredentialsEntry{configHash: configHash, provider: p, lastUsed: now}
	return p
}

// sweepLocked removes the entries that are not used anymore. It must be called with the lock held.
func (c *AWSCredentialsCache) sweepLocked(now time.Time) {
	if now.Sub(c.lastSweep) < awsCredentialsSweepInterval {
		return
	}
	c.lastSweep = now
	for key, e := range c.entries {
		if now.Sub(e.lastUsed) >= awsCredentialsIdleLifetime {
			delete(c.entries, key)
		}
	}
}
