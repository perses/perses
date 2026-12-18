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

package schema

import (
	"path/filepath"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NB: most of the nominal cases are already covered in schema_test.go
func TestLoadModelSchema(t *testing.T) {
	testSuite := []struct {
		desc        string
		schemaPath  string
		wantErr     bool
		expectedErr string
	}{
		{
			desc:        "invalid panel schema - missing kind",
			schemaPath:  "testdata/schemas/panels/no_kind/",
			wantErr:     true,
			expectedErr: "required `kind` field is missing",
		},
		{
			desc:        "invalid panel schema - invalid kind",
			schemaPath:  "testdata/schemas/panels/invalid_kind/",
			wantErr:     true,
			expectedErr: "`kind` is not a string",
		},
		{
			desc:        "invalid variable schema - missing spec",
			schemaPath:  "testdata/schemas/variables/no_spec/",
			wantErr:     true,
			expectedErr: "required `spec` field is missing",
		},
		{
			desc:        "invalid variable schema - invalid spec",
			schemaPath:  "testdata/schemas/variables/invalid_spec/",
			wantErr:     true,
			expectedErr: "`spec` is of wrong type",
		},
		{
			desc:        "invalid query schema - invalid spec",
			schemaPath:  "testdata/schemas/queries/invalid_spec/",
			wantErr:     true,
			expectedErr: "`spec` is of wrong type",
		},
		{
			desc:       "valid panel schema that uses disjunction at the spec's root",
			schemaPath: "testdata/schemas/panels/disjunct/",
			wantErr:    false,
		},
	}

	for _, test := range testSuite {
		t.Run(test.desc, func(t *testing.T) {
			_, _, err := LoadModelSchema(test.schemaPath)
			if test.wantErr {
				assert.Error(t, err)
				assert.ErrorContains(t, err, test.expectedErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestLoadModelSchemaDatasourceSelector(t *testing.T) {
	dir := writeTestFiles(t, map[string]string{
		"cue.mod/module.cue": "module: \"example.com/selector@v0\"\nlanguage: version: \"v0.18.0\"\n",
		"datasource/selector.cue": `package datasource

	#selector: =~"^\\$[a-zA-Z]+$" | close({
		kind!: "ExampleDatasource"
		name?: string
	})
	`,
		"query/query.cue": `package model

	import ds "example.com/selector/datasource"

	kind: "ExampleQuery"
	spec: close(__closeAll({
		datasource?: ds.#selector
		query: string
	}))
	`,
	})
	_, instance, err := LoadModelSchema(filepath.Join(dir, "query"))
	require.NoError(t, err)
	ctx := cuecontext.New()
	model := ctx.BuildInstance(instance)
	require.NoError(t, model.Err())

	for _, tc := range []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"named", `{"kind":"ExampleQuery","spec":{"query":"up","datasource":{"kind":"ExampleDatasource","name":"ds"}}}`, false},
		{"variable", `{"kind":"ExampleQuery","spec":{"query":"up","datasource":"$source"}}`, false},
		{"wrong kind", `{"kind":"ExampleQuery","spec":{"query":"up","datasource":{"kind":"OtherDatasource"}}}`, true},
		{"missing kind", `{"kind":"ExampleQuery","spec":{"query":"up","datasource":{"name":"ds"}}}`, true},
		{"unknown field", `{"kind":"ExampleQuery","spec":{"query":"up","datasource":{"kind":"ExampleDatasource","unknown":true}}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := model.Unify(ctx.CompileString(tc.input)).Validate(CueValidationOptions...)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
