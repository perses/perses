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

package secret

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestUnmarshalSigV4(t *testing.T) {
	testSuite := []struct {
		title  string
		jason  string
		errMsg string
	}{
		{title: "region and service only", jason: `{"region":"us-east-1","serviceName":"monitoring"}`},
		{
			title: "static key with role",
			jason: `{"region":"us-east-1","serviceName":"aps","accessKey":"AKID","secretKey":"s","roleArn":"arn:aws:iam::1:role/r","externalId":"x"}`,
		},
		{title: "secretKeyFile", jason: `{"region":"us-east-1","serviceName":"aps","accessKey":"AKID","secretKeyFile":"/a"}`},
		{title: "us-gov region", jason: `{"region":"us-gov-west-1","serviceName":"aps"}`},
		{title: "cn region", jason: `{"region":"cn-north-1","serviceName":"aps"}`},
		{title: "iso region", jason: `{"region":"us-iso-east-1","serviceName":"aps"}`},
		{title: "isob region", jason: `{"region":"us-isob-east-1","serviceName":"aps"}`},
		{title: "isoe region", jason: `{"region":"eu-isoe-west-1","serviceName":"aps"}`},
		{title: "isof region", jason: `{"region":"us-isof-south-1","serviceName":"aps"}`},
		{title: "eusc region", jason: `{"region":"eusc-de-east-1","serviceName":"aps"}`},
		{title: "ap-southeast-7 region", jason: `{"region":"ap-southeast-7","serviceName":"aps"}`},
		{title: "mx-central-1 region", jason: `{"region":"mx-central-1","serviceName":"aps"}`},
		{title: "missing region", jason: `{"serviceName":"aps"}`, errMsg: "region cannot be empty"},
		{title: "host as region", jason: `{"region":"evil.example.com/","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "upper case region", jason: `{"region":"US-EAST-1","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "region with domain", jason: `{"region":"us-east-1.attacker.com","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "region with slash", jason: `{"region":"us-east-1/","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "region with empty segment", jason: `{"region":"us--east-1","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "region without number", jason: `{"region":"us-east","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "availability zone", jason: `{"region":"us-east-1a","serviceName":"aps"}`, errMsg: "doesn't have the format of an AWS region"},
		{title: "missing service", jason: `{"region":"us-east-1"}`, errMsg: "serviceName cannot be empty"},
		{title: "accessKey alone", jason: `{"region":"us-east-1","serviceName":"aps","accessKey":"AKID"}`, errMsg: "configured together"},
		{title: "secretKey alone", jason: `{"region":"us-east-1","serviceName":"aps","secretKey":"s"}`, errMsg: "configured together"},
		{
			title:  "secretKey and secretKeyFile",
			jason:  `{"region":"us-east-1","serviceName":"aps","accessKey":"AKID","secretKey":"s","secretKeyFile":"/a"}`,
			errMsg: "at most one",
		},
		{title: "externalId without roleArn", jason: `{"region":"us-east-1","serviceName":"aps","externalId":"x"}`, errMsg: "only be used with roleArn"},
	}
	decoders := map[string]func([]byte, any) error{
		"json": json.Unmarshal,
		"yaml": yaml.Unmarshal,
	}
	for _, test := range testSuite {
		for name, decode := range decoders {
			t.Run(test.title+"/"+name, func(t *testing.T) {
				result := &SigV4{}
				err := decode([]byte(test.jason), result)
				if test.errMsg == "" {
					assert.NoError(t, err)
				} else {
					require.Error(t, err)
					assert.Contains(t, err.Error(), test.errMsg)
				}
			})
		}
	}
}

func TestSigV4GetSecretKey(t *testing.T) {
	t.Run("inline", func(t *testing.T) {
		s := &SigV4{SecretKey: "inline"}
		key, err := s.GetSecretKey()
		require.NoError(t, err)
		assert.Equal(t, "inline", key)
	})
	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "key")
		require.NoError(t, os.WriteFile(path, []byte("from-file\n"), 0o600))
		s := &SigV4{SecretKeyFile: path}
		key, err := s.GetSecretKey()
		require.NoError(t, err)
		assert.Equal(t, "from-file", key)
	})
	t.Run("missing file", func(t *testing.T) {
		s := &SigV4{SecretKeyFile: filepath.Join(t.TempDir(), "missing")}
		_, err := s.GetSecretKey()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to read sigv4 secretKeyFile")
	})
}

func TestSigV4UsesStaticCredentials(t *testing.T) {
	assert.True(t, (&SigV4{AccessKey: "AKID"}).UsesStaticCredentials())
	assert.False(t, (&SigV4{}).UsesStaticCredentials())
}

func TestNewPublicSigV4(t *testing.T) {
	public := NewPublicSigV4(&SigV4{Region: "us-east-1", ServiceName: "aps", AccessKey: "AKID", SecretKey: "super-secret"})
	data, err := json.Marshal(public) //nolint:gosec // G117: the test checks the secret key is not exposed by the public form
	require.NoError(t, err)
	assert.NotContains(t, string(data), "super-secret")
	assert.Contains(t, string(data), `"accessKey":"AKID"`)
	assert.Nil(t, NewPublicSigV4(nil))
}
