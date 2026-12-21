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
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadAPISchema(t *testing.T) (*cue.Context, cue.Value) {
	t.Helper()
	dir, err := filepath.Abs("../../../cue")
	require.NoError(t, err)
	instances := load.Instances([]string{"./model/api/v1"}, &load.Config{Dir: dir})
	require.Len(t, instances, 1)
	require.NoError(t, instances[0].Err)

	ctx := cuecontext.New()
	pkg := ctx.BuildInstance(instances[0])
	require.NoError(t, pkg.Err())
	return ctx, pkg
}

func TestDatasourceDefinitions(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	for _, tc := range []struct {
		name    string
		def     string
		input   string
		wantErr bool
	}{
		{"project datasource", "#Datasource", `{kind: "Datasource", metadata: {name: "ds", project: "p"}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, false},
		{"project datasource with server metadata", "#Datasource", `{kind: "Datasource", metadata: {name: "ds", project: "p", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-02T00:00:00Z", version: 3}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, false},
		{"project required", "#Datasource", `{kind: "Datasource", metadata: {name: "ds"}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, true},
		{"global datasource", "#GlobalDatasource", `{kind: "GlobalDatasource", metadata: {name: "ds"}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, false},
		{"invalid timestamp", "#GlobalDatasource", `{kind: "GlobalDatasource", metadata: {name: "ds", createdAt: "not-a-time"}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, true},
		{"wrong kind", "#GlobalDatasource", `{kind: "Datasource", metadata: {name: "ds"}, spec: {default: false, plugin: {kind: "Test", spec: {}}}}`, true},
		{"dashboard", "#Dashboard", `{kind: "Dashboard", metadata: {name: "d", project: "p"}, spec: {panels: {}, layouts: [], duration: "1h"}}`, false},
		{"dashboard wrong kind", "#Dashboard", `{kind: "Datasource", metadata: {name: "d", project: "p"}, spec: {panels: {}, layouts: [], duration: "1h"}}`, true},
		{"dashboard invalid spec", "#Dashboard", `{kind: "Dashboard", metadata: {name: "d", project: "p"}, spec: {panels: {}, layouts: [], duration: 12}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath(tc.def))
			require.NoError(t, def.Err())
			err := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true))
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestDatasourceOmittedDefault(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	for _, tc := range []struct {
		kind  string
		input string
	}{
		{"Datasource", `{kind: "Datasource", metadata: {name: "ds", project: "p"}, spec: {plugin: {kind: "Test", spec: {}}}}`},
		{"GlobalDatasource", `{kind: "GlobalDatasource", metadata: {name: "ds"}, spec: {plugin: {kind: "Test", spec: {}}}}`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath("#" + tc.kind))
			require.NoError(t, def.Err())
			value := def.Unify(ctx.CompileString(tc.input))
			require.NoError(t, value.Validate(cue.Concrete(true)))
			isDefault, err := value.LookupPath(cue.ParsePath("spec.default")).Bool()
			require.NoError(t, err)
			assert.False(t, isDefault)
		})
	}
}
