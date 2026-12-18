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
	"strings"
	"testing"

	"cuelang.org/go/cue"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGeneratedResourceValidation(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	tests := []struct {
		name    string
		def     string
		input   string
		wantErr bool
	}{
		{"project", "#Project", `{"kind":"Project","metadata":{"name":"p"}}`, false},
		{"project null spec", "#Project", `{"kind":"Project","metadata":{"name":"p"},"spec":null}`, false},
		{"project null server metadata", "#Project", `{"kind":"Project","metadata":{"name":"p","createdAt":null,"updatedAt":null,"version":null,"tags":null}}`, false},
		{"project missing kind", "#Project", `{"metadata":{"name":"p"}}`, true},
		{"project wrong kind", "#Project", `{"kind":"Folder","metadata":{"name":"p"}}`, true},
		{"project invalid metadata name", "#Project", `{"kind":"Project","metadata":{"name":"bad..name"}}`, true},
		{"project dot-prefixed metadata name", "#Project", `{"kind":"Project","metadata":{"name":".bad"}}`, true},
		{"project whitespace tag", "#Project", `{"kind":"Project","metadata":{"name":"p","tags":[" bad"]}}`, true},
		{"project long tag", "#Project", `{"kind":"Project","metadata":{"name":"p","tags":["` + strings.Repeat("x", 51) + `"]}}`, true},
		{"project too many distinct tags", "#Project", `{"kind":"Project","metadata":{"name":"p","tags":["a","b","c","d","e","f","g","h","i","j","k","l","m","n","o","p","q","r","s","t","u"]}}`, true},
		{"project duplicate tags", "#Project", `{"kind":"Project","metadata":{"name":"p","tags":[` + strings.Repeat(`"same",`, 20) + `"same"]}}`, false},
		{"project special-character tags", "#Project", `{"kind":"Project","metadata":{"name":"p","tags":["#tag","_tag",".","$tag"]}}`, false},
		{"empty folder", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{}}`, false},
		{"folder whitespace tag", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p","tags":[" bad"]},"spec":{}}`, true},
		{"folder without spec", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"}}`, false},
		{"folder null spec", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":null}`, false},
		{"folder null items", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":null}}`, false},
		{"nested null items", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":null}]}}`, false},
		{"folder missing kind", "#Folder", `{"metadata":{"name":"f","project":"p"},"spec":{}}`, true},
		{"folder wrong kind", "#Folder", `{"kind":"Project","metadata":{"name":"f","project":"p"},"spec":{}}`, true},
		{"nested folder", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":[{"kind":"Dashboard","name":"d"}]},{"kind":"Dashboard","name":"other"}]}}`, false},
		{"missing item kind", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"name":"a"}]}}`, true},
		{"wrong item kind", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Project","name":"a"}]}}`, true},
		{"missing item name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":""}]}}`, true},
		{"dot folder name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"."}]}}`, true},
		{"dot-dot folder name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":".."}]}}`, true},
		{"dashboard with children", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":"d","items":[{"kind":"Dashboard","name":"other"}]}]}}`, true},
		{"duplicate sibling folders", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a"},{"kind":"Folder","name":"a"}]}}`, true},
		{"duplicate nested sibling folders", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":[{"kind":"Folder","name":"b"},{"kind":"Folder","name":"b"}]}]}}`, true},
		{"duplicate dashboards across branches", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":"d"},{"kind":"Folder","name":"a","items":[{"kind":"Dashboard","name":"d"}]}]}}`, true},
		{"same folder in different branches", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":[{"kind":"Folder","name":"same"}]},{"kind":"Folder","name":"b","items":[{"kind":"Folder","name":"same"}]}]}}`, false},
		{"folder and dashboard sharing a name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"same"},{"kind":"Dashboard","name":"same"}]}}`, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath(tc.def))
			require.NoError(t, def.Err())
			cueErr := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true))
			var target any
			if tc.def == "#Project" {
				target = &v1.Project{}
			} else {
				target = &v1.Folder{}
			}
			goErr := json.Unmarshal([]byte(tc.input), target)
			if tc.wantErr {
				assert.Error(t, goErr, "Go validation")
				assert.Error(t, cueErr, "CUE validation")
			} else {
				assert.NoError(t, goErr, "Go validation")
				assert.NoError(t, cueErr, "CUE validation")
			}
		})
	}
}

func TestPublicMetadataTags(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	tests := []struct {
		name    string
		tags    string
		wantErr bool
	}{
		{"strings", `["first","second"]`, false},
		{"null", `null`, false},
		{"invalid element", `[42]`, true},
		{"invalid type", `{}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"name":"p","createdAt":null,"updatedAt":null,"version":null,"tags":` + tc.tags + `}`
			def := pkg.LookupPath(cue.ParsePath("#PublicMetadata"))
			require.NoError(t, def.Err())
			cueErr := def.Unify(ctx.CompileString(input)).Validate(cue.Concrete(true))
			var metadata v1.PublicMetadata
			goErr := json.Unmarshal([]byte(input), &metadata)
			if tc.wantErr {
				assert.Error(t, goErr, "Go validation")
				assert.Error(t, cueErr, "CUE validation")
			} else {
				assert.NoError(t, goErr, "Go validation")
				assert.NoError(t, cueErr, "CUE validation")
			}
		})
	}
}

func TestViewValidation(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid", `{"project":"p","dashboard":"d","render_time":1.7,"render_errors":2}`, false},
		{"empty project", `{"project":"","dashboard":"d","render_time":1.7,"render_errors":2}`, true},
		{"empty dashboard", `{"project":"p","dashboard":"","render_time":1.7,"render_errors":2}`, true},
		{"negative render time", `{"project":"p","dashboard":"d","render_time":-1,"render_errors":2}`, true},
		{"negative render errors", `{"project":"p","dashboard":"d","render_time":1.7,"render_errors":-1}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath("#View"))
			require.NoError(t, def.Err())
			cueErr := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true))
			goErr := json.Unmarshal([]byte(tc.input), &v1.View{})
			if tc.wantErr {
				assert.Error(t, goErr, "Go validation")
				assert.Error(t, cueErr, "CUE validation")
			} else {
				assert.NoError(t, goErr, "Go validation")
				assert.NoError(t, cueErr, "CUE validation")
			}
		})
	}
}
