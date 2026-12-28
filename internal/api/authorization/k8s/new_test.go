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

package k8s

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/perses/perses/pkg/model/api/config"
	"github.com/stretchr/testify/assert"
)

// The CA data below is valid base64 but not a PEM certificate, so the kubeconfig loads but the client cannot be built.
const kubeconfigWithInvalidCA = `apiVersion: v1
kind: Config
clusters:
- name: test
  cluster:
    server: https://127.0.0.1:6443
    certificate-authority-data: bm90IGEgY2VydGlmaWNhdGU=
contexts:
- name: test
  context:
    cluster: test
    user: test
current-context: test
users:
- name: test
  user:
    token: test
`

func TestNewReturnsErrorWhenKubernetesClientCannotBeCreated(t *testing.T) {
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	assert.NoError(t, os.WriteFile(kubeconfig, []byte(kubeconfigWithInvalidCA), 0o600))

	conf := config.Config{}
	conf.Security.Authorization.Provider.Kubernetes = config.KubernetesAuthorizationProvider{
		Enable:     true,
		Kubeconfig: kubeconfig,
		QPS:        500,
		Burst:      1000,
	}

	authz, err := New(conf)
	assert.Error(t, err)
	assert.Nil(t, authz)
}
