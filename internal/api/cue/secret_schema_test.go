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

package cue

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/perses/perses/pkg/model/api/v1/secret"
	"github.com/stretchr/testify/require"
)

func TestGeneratedSecretValidation(t *testing.T) {
	dir, err := filepath.Abs("../../../cue")
	require.NoError(t, err)
	instances := load.Instances([]string{"./model/api/v1/secret"}, &load.Config{Dir: dir})
	require.Len(t, instances, 1)
	require.NoError(t, instances[0].Err)
	ctx := cuecontext.New()
	pkg := ctx.BuildInstance(instances[0])
	require.NoError(t, pkg.Err())

	tests := []struct {
		name, def, input string
		target           any
		valid            bool
	}{
		{"authorization inline", "#Authorization", `{"credentials":"token"}`, &secret.Authorization{}, true},
		{"authorization file", "#Authorization", `{"credentials":"","credentialsFile":"token.txt"}`, &secret.Authorization{}, true},
		{"authorization file with null inline credential", "#Authorization", `{"credentials":null,"credentialsFile":"token.txt"}`, &secret.Authorization{}, true},
		{"authorization inline with null file", "#Authorization", `{"credentials":"token","credentialsFile":null}`, &secret.Authorization{}, true},
		{"authorization with both credentials null", "#Authorization", `{"credentials":null,"credentialsFile":null}`, &secret.Authorization{}, false},
		{"authorization missing", "#Authorization", `{}`, &secret.Authorization{}, false},
		{"authorization both", "#Authorization", `{"credentials":"token","credentialsFile":"token.txt"}`, &secret.Authorization{}, false},
		{"basic inline", "#BasicAuth", `{"username":"user","password":"pass"}`, &secret.BasicAuth{}, true},
		{"basic file", "#BasicAuth", `{"username":"user","passwordFile":"pass.txt"}`, &secret.BasicAuth{}, true},
		{"basic file with null password", "#BasicAuth", `{"username":"user","password":null,"passwordFile":"pass.txt"}`, &secret.BasicAuth{}, true},
		{"basic inline with null file", "#BasicAuth", `{"username":"user","password":"pass","passwordFile":null}`, &secret.BasicAuth{}, true},
		{"basic with both credentials null", "#BasicAuth", `{"username":"user","password":null,"passwordFile":null}`, &secret.BasicAuth{}, false},
		{"basic missing username", "#BasicAuth", `{"username":"","password":"pass"}`, &secret.BasicAuth{}, false},
		{"basic missing password", "#BasicAuth", `{"username":"user"}`, &secret.BasicAuth{}, false},
		{"basic both", "#BasicAuth", `{"username":"user","password":"pass","passwordFile":"pass.txt"}`, &secret.BasicAuth{}, false},
		{"oauth inline", "#OAuth", `{"clientID":"id","clientSecret":"secret","clientSecretFile":"","tokenURL":"https://example.com","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, true},
		{"oauth file", "#OAuth", `{"clientID":"id","clientSecret":"","clientSecretFile":"secret.txt","tokenURL":"https://example.com","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, true},
		{"oauth file with null client secret", "#OAuth", `{"clientID":"id","clientSecret":null,"clientSecretFile":"secret.txt","tokenURL":"https://example.com"}`, &secret.OAuth{}, true},
		{"oauth inline with null secret file", "#OAuth", `{"clientID":"id","clientSecret":"secret","clientSecretFile":null,"tokenURL":"https://example.com"}`, &secret.OAuth{}, true},
		{"oauth with both credentials null", "#OAuth", `{"clientID":"id","clientSecret":null,"clientSecretFile":null,"tokenURL":"https://example.com"}`, &secret.OAuth{}, false},
		{"oauth omitted optional fields", "#OAuth", `{"clientID":"id","clientSecret":"secret","tokenURL":"https://example.com"}`, &secret.OAuth{}, true},
		{"oauth null scopes and endpoint parameters", "#OAuth", `{"clientID":"id","clientSecret":"secret","clientSecretFile":"","tokenURL":"https://example.com","scopes":null,"endpointParams":null,"authStyle":0}`, &secret.OAuth{}, true},
		{"oauth omitted secret", "#OAuth", `{"clientID":"id","tokenURL":"https://example.com"}`, &secret.OAuth{}, false},
		{"oauth missing secret", "#OAuth", `{"clientID":"id","clientSecret":"","clientSecretFile":"","tokenURL":"https://example.com","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, false},
		{"oauth both", "#OAuth", `{"clientID":"id","clientSecret":"secret","clientSecretFile":"secret.txt","tokenURL":"https://example.com","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, false},
		{"oauth missing client ID", "#OAuth", `{"clientID":"","clientSecret":"secret","clientSecretFile":"","tokenURL":"https://example.com","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, false},
		{"oauth missing token URL", "#OAuth", `{"clientID":"id","clientSecret":"secret","clientSecretFile":"","tokenURL":"","scopes":[],"endpointParams":{},"authStyle":0}`, &secret.OAuth{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath(tc.def))
			require.NoError(t, def.Err())
			goErr := json.Unmarshal([]byte(tc.input), tc.target)
			cueErr := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true))
			if tc.valid {
				require.NoError(t, goErr, "Go validation")
				require.NoError(t, cueErr, "CUE validation")
			} else {
				require.Error(t, goErr, "Go validation")
				require.Error(t, cueErr, "CUE validation")
			}
		})
	}
}
