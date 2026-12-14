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

package v1

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/perses/perses/pkg/model/api/v1/secret"
	"github.com/stretchr/testify/assert"
)

const (
	basicAuthJSON     = `"basicAuth": {"username": "Magical", "password": "Girl"}`
	authorizationJSON = `"authorization": {"type": "Bearer", "credentials": "token"}`
	oauthJSON         = `"oauth": {"clientID": "id", "clientSecret": "secret", "tokenURL": "https://example.com/token"}`
	sigV4JSON         = `"sigv4": {"region": "us-east-1", "serviceName": "monitoring"}`
)

func TestUnmarshalJSONSecretSpecMutuallyExclusiveAuth(t *testing.T) {
	mutuallyExclusiveErr := fmt.Errorf("basicAuth, authorization, oauth and sigv4 are mutually exclusive, use one of them")

	testSuite := []struct {
		title string
		jason string
		err   error
	}{
		{
			title: "only basicAuth",
			jason: fmt.Sprintf(`{%s}`, basicAuthJSON),
		},
		{
			title: "only authorization",
			jason: fmt.Sprintf(`{%s}`, authorizationJSON),
		},
		{
			title: "only oauth",
			jason: fmt.Sprintf(`{%s}`, oauthJSON),
		},
		{
			title: "only sigv4",
			jason: fmt.Sprintf(`{%s}`, sigV4JSON),
		},
		{
			title: "sigv4 and authorization",
			jason: fmt.Sprintf(`{%s, %s}`, sigV4JSON, authorizationJSON),
			err:   mutuallyExclusiveErr,
		},
		{
			title: "sigv4 and oauth",
			jason: fmt.Sprintf(`{%s, %s}`, sigV4JSON, oauthJSON),
			err:   mutuallyExclusiveErr,
		},
		{
			title: "basicAuth and authorization",
			jason: fmt.Sprintf(`{%s, %s}`, basicAuthJSON, authorizationJSON),
			err:   mutuallyExclusiveErr,
		},
		{
			title: "basicAuth and oauth",
			jason: fmt.Sprintf(`{%s, %s}`, basicAuthJSON, oauthJSON),
			err:   mutuallyExclusiveErr,
		},
		{
			title: "authorization and oauth",
			jason: fmt.Sprintf(`{%s, %s}`, authorizationJSON, oauthJSON),
			err:   mutuallyExclusiveErr,
		},
		{
			title: "basicAuth, authorization and oauth",
			jason: fmt.Sprintf(`{%s, %s, %s}`, basicAuthJSON, authorizationJSON, oauthJSON),
			err:   mutuallyExclusiveErr,
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			result := &SecretSpec{}
			err := json.Unmarshal([]byte(test.jason), result)
			if test.err == nil {
				assert.NoError(t, err)
			} else {
				assert.Equal(t, test.err.Error(), err.Error())
			}
		})
	}
}

func TestSecretSpecFilePaths_sigV4(t *testing.T) {
	spec := &SecretSpec{
		SigV4:     &secret.SigV4{SecretKeyFile: "/a"},
		TLSConfig: &secret.TLSConfig{CAFile: "/b"},
	}
	assert.Equal(t, []string{"/a", "/b"}, spec.FilePaths())
}

func TestUnmarshalJSONSecretSpecAuthorizationCredentials(t *testing.T) {
	emptyCredentialsErr := fmt.Errorf("when using authorization, credentials/credentialsFile cannot be empty")

	testSuite := []struct {
		title string
		jason string
		err   error
	}{
		{
			title: "authorization omitted",
			jason: `{` + basicAuthJSON + `}`,
		},
		{
			title: "empty authorization",
			jason: `{"authorization": {}}`,
			err:   emptyCredentialsErr,
		},
		{
			title: "type-only authorization",
			jason: `{"authorization": {"type": "Bearer"}}`,
			err:   emptyCredentialsErr,
		},
		{
			title: "credentials only",
			jason: `{"authorization": {"credentials": "token"}}`,
		},
		{
			title: "credentialsFile only",
			jason: `{"authorization": {"credentialsFile": "/tmp/token"}}`,
		},
		{
			title: "credentials and credentialsFile",
			jason: `{"authorization": {"credentials": "token", "credentialsFile": "/tmp/token"}}`,
			err:   fmt.Errorf("at most one of authorization credentials & credentialsFile must be configured"),
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			result := &SecretSpec{}
			err := json.Unmarshal([]byte(test.jason), result)
			if test.err == nil {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, test.err.Error())
			}
		})
	}
}

func TestUnmarshalJSONSecretAuthorizationWithoutCredentials(t *testing.T) {
	expectedErr := "when using authorization, credentials/credentialsFile cannot be empty"

	t.Run("Secret", func(t *testing.T) {
		result := &Secret{}
		err := json.Unmarshal([]byte(`{"kind": "Secret", "metadata": {"name": "test", "project": "perses"}, "spec": {"authorization": {"type": "Bearer"}}}`), result)
		assert.EqualError(t, err, expectedErr)
	})

	t.Run("GlobalSecret", func(t *testing.T) {
		result := &GlobalSecret{}
		err := json.Unmarshal([]byte(`{"kind": "GlobalSecret", "metadata": {"name": "test"}, "spec": {"authorization": {"type": "Bearer"}}}`), result)
		assert.EqualError(t, err, expectedErr)
	})
}
