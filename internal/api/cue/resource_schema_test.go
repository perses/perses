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
		{"project mixed-case kind", "#Project", `{"kind":"pRoJeCt","metadata":{"name":"p"}}`, false},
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
		{"nested mixed-case kinds", "#Folder", `{"kind":"folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"fOlDeR","name":"a","items":[{"kind":"dashboard","name":"d"}]}]}}`, false},
		{"nested dashboard kind with long s", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":[{"kind":"Da\u017fhboard","name":"d","items":[{"kind":"Dashboard","name":"child"}]}]}]}}`, true},
		{"missing item kind", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"name":"a"}]}}`, true},
		{"wrong item kind", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Project","name":"a"}]}}`, true},
		{"missing item name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":""}]}}`, true},
		{"dot folder name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"."}]}}`, true},
		{"dot-dot folder name", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":".."}]}}`, true},
		{"dashboard with children", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":"d","items":[{"kind":"Dashboard","name":"other"}]}]}}`, true},
		{"duplicate sibling folders", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a"},{"kind":"Folder","name":"a"}]}}`, true},
		{"duplicate nested sibling folders", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Folder","name":"a","items":[{"kind":"Folder","name":"b"},{"kind":"Folder","name":"b"}]}]}}`, true},
		{"duplicate dashboards across branches", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":"d"},{"kind":"Folder","name":"a","items":[{"kind":"Dashboard","name":"d"}]}]}}`, true},
		{"duplicate dashboards with mixed-case kinds", "#Folder", `{"kind":"Folder","metadata":{"name":"f","project":"p"},"spec":{"items":[{"kind":"Dashboard","name":"d"},{"kind":"folder","name":"a","items":[{"kind":"dashboard","name":"d"}]}]}}`, true},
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
		{"omitted stats", `{"project":"p","dashboard":"d"}`, false},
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

func TestPatchedDefinitionValidation(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	const (
		roleMetadata = `"metadata":{"name":"r","project":"p"}`
		basicAuth    = `"basicAuth":{"username":"u","password":"p"}`
		user         = `"kind":"User","metadata":{"name":"u"}`
	)
	globalRole := func(permission string) string {
		return `{"kind":"GlobalRole","metadata":{"name":"r"},"spec":{"permissions":[` + permission + `]}}`
	}
	role := func(scopes string) string {
		return `{"kind":"Role",` + roleMetadata + `,"spec":{"permissions":[{"actions":["read"],"scopes":[` + scopes + `]}]}}`
	}
	roleBinding := func(spec string) string {
		return `{"kind":"RoleBinding",` + roleMetadata + `,"spec":` + spec + `}`
	}
	tests := []struct {
		name    string
		def     string
		input   string
		target  any
		wantErr bool
	}{
		{"plugin without path when the schema is disabled", "#PluginInDevelopment", `{"name":"Example","version":"0.1.0","disable_schema":true}`, &v1.PluginInDevelopment{}, false},
		{"plugin without version", "#PluginInDevelopment", `{"name":"Example","disable_schema":true}`, &v1.PluginInDevelopment{}, false},
		{"plugin with path", "#PluginInDevelopment", `{"name":"Example","version":"0.1.0","absolute_path":"/plugins/example"}`, &v1.PluginInDevelopment{}, false},
		{"plugin without path", "#PluginInDevelopment", `{"name":"Example","version":"0.1.0"}`, &v1.PluginInDevelopment{}, true},
		{"plugin without name", "#PluginInDevelopment", `{"name":"","version":"0.1.0","absolute_path":"/plugins/example"}`, &v1.PluginInDevelopment{}, true},

		{"global role", "#GlobalRole", globalRole(`{"actions":["read"],"scopes":["GlobalDatasource","User"]}`), &v1.GlobalRole{}, false},
		{"global role missing kind", "#GlobalRole", `{"metadata":{"name":"r"},"spec":{"permissions":[{"actions":["read"],"scopes":["GlobalDatasource","User"]}]}}`, &v1.GlobalRole{}, true},
		{"global role wrong kind", "#GlobalRole", `{"kind":"Role","metadata":{"name":"r"},"spec":{"permissions":[{"actions":["read"],"scopes":["GlobalDatasource","User"]}]}}`, &v1.GlobalRole{}, true},
		{"permission without action", "#GlobalRole", globalRole(`{"actions":[],"scopes":["Dashboard"]}`), &v1.GlobalRole{}, true},
		{"permission without scope", "#GlobalRole", globalRole(`{"actions":["read"],"scopes":[]}`), &v1.GlobalRole{}, true},
		{"permission with unknown action", "#GlobalRole", globalRole(`{"actions":["reed"],"scopes":["Dashboard"]}`), &v1.GlobalRole{}, true},
		{"permission with unknown scope", "#GlobalRole", globalRole(`{"actions":["read"],"scopes":["Dashbord"]}`), &v1.GlobalRole{}, true},
		{"role with project scopes", "#Role", role(`"Dashboard","Project","*"`), &v1.Role{}, false},
		{"role missing kind", "#Role", `{"metadata":{"name":"r","project":"p"},"spec":{"permissions":[{"actions":["read"],"scopes":["Dashboard"]}]}}`, &v1.Role{}, true},
		{"role wrong kind", "#Role", `{"kind":"GlobalRole",` + roleMetadata + `,"spec":{"permissions":[{"actions":["read"],"scopes":["Dashboard"]}]}}`, &v1.Role{}, true},
		{"role with global scope", "#Role", role(`"GlobalDatasource"`), &v1.Role{}, true},
		{"role with user scope", "#Role", role(`"User"`), &v1.Role{}, true},

		{"role binding", "#RoleBinding", roleBinding(`{"role":"r","subjects":[{"kind":"User","name":"alice"}]}`), &v1.RoleBinding{}, false},
		{"role binding kind with dotted capital I", "#RoleBinding", `{"kind":"RoleB\u0130nding",` + roleMetadata + `,"spec":{"role":"r","subjects":[{"kind":"User","name":"alice"}]}}`, &v1.RoleBinding{}, false},
		{"role binding with mixed-case subject kind", "#RoleBinding", roleBinding(`{"role":"r","subjects":[{"kind":"uSeR","name":"alice"}]}`), &v1.RoleBinding{}, false},
		{"role binding with missing subject kind", "#RoleBinding", roleBinding(`{"role":"r","subjects":[{"name":"alice"}]}`), &v1.RoleBinding{}, true},
		{"role binding missing kind", "#RoleBinding", `{"metadata":{"name":"r","project":"p"},"spec":{"role":"r","subjects":[{"kind":"User","name":"alice"}]}}`, &v1.RoleBinding{}, true},
		{"role binding wrong kind", "#RoleBinding", `{"kind":"GlobalRoleBinding",` + roleMetadata + `,"spec":{"role":"r","subjects":[{"kind":"User","name":"alice"}]}}`, &v1.RoleBinding{}, true},
		{"role binding without role", "#RoleBinding", roleBinding(`{"role":"","subjects":[{"kind":"User","name":"alice"}]}`), &v1.RoleBinding{}, true},
		{"role binding without subject", "#RoleBinding", roleBinding(`{"role":"r","subjects":[]}`), &v1.RoleBinding{}, true},
		{"role binding with wrong subject kind", "#RoleBinding", roleBinding(`{"role":"r","subjects":[{"kind":"Project","name":"alice"}]}`), &v1.RoleBinding{}, true},
		{"role binding with unnamed subject", "#RoleBinding", roleBinding(`{"role":"r","subjects":[{"kind":"User","name":""}]}`), &v1.RoleBinding{}, true},
		{"global role binding missing kind", "#GlobalRoleBinding", `{"metadata":{"name":"r"},"spec":{"role":"r","subjects":[{"kind":"User","name":"alice"}]}}`, &v1.GlobalRoleBinding{}, true},
		{"global role binding wrong kind", "#GlobalRoleBinding", `{"kind":"RoleBinding","metadata":{"name":"r"},"spec":{"role":"r","subjects":[{"kind":"User","name":"alice"}]}}`, &v1.GlobalRoleBinding{}, true},
		{"global role binding without subject", "#GlobalRoleBinding", `{"kind":"GlobalRoleBinding","metadata":{"name":"r"},"spec":{"role":"r","subjects":[]}}`, &v1.GlobalRoleBinding{}, true},

		{"secret with one method and TLS", "#SecretSpec", `{` + basicAuth + `,"tlsConfig":{"insecureSkipVerify":true}}`, &v1.SecretSpec{}, false},
		{"secret with null methods", "#SecretSpec", `{` + basicAuth + `,"authorization":null,"oauth":null}`, &v1.SecretSpec{}, false},
		{"secret with two methods", "#SecretSpec", `{` + basicAuth + `,"authorization":{"credentials":"token"}}`, &v1.SecretSpec{}, true},

		{"user with password", "#User", `{` + user + `,"spec":{"nativeProvider":{"password":"p"},"oauthProviders":[]}}`, &v1.User{}, false},
		{"user with omitted spec", "#User", `{` + user + `}`, &v1.User{}, false},
		{"user with null spec", "#User", `{` + user + `,"spec":null}`, &v1.User{}, false},
		{"user missing kind", "#User", `{"metadata":{"name":"u"},"spec":{"nativeProvider":{"password":"p"}}}`, &v1.User{}, true},
		{"user wrong kind", "#User", `{"kind":"GlobalDatasource","metadata":{"name":"u"},"spec":{"nativeProvider":{"password":"p"}}}`, &v1.User{}, true},
		{"user with password hash", "#User", `{` + user + `,"spec":{"nativeProvider":{"password":"","passwordHash":"h"}}}`, &v1.User{}, false},
		{"user with OAuth provider", "#User", `{` + user + `,"spec":{"nativeProvider":{"password":""},"oauthProviders":[{"issuer":"i","subject":"s"}]}}`, &v1.User{}, false},
		{"user with password and hash", "#User", `{` + user + `,"spec":{"nativeProvider":{"password":"p","passwordHash":"h"}}}`, &v1.User{}, true},
		{"user with password and OAuth provider", "#User", `{` + user + `,"spec":{"nativeProvider":{"password":"p"},"oauthProviders":[{"issuer":"i"}]}}`, &v1.User{}, true},
		{"user with hash and OAuth provider", "#User", `{` + user + `,"spec":{"nativeProvider":{"passwordHash":"h"},"oauthProviders":[{"issuer":"i"}]}}`, &v1.User{}, true},

		{"ephemeral dashboard", "#EphemeralDashboard", `{"kind":"EphemeralDashboard","metadata":{"name":"d","project":"p"},"spec":{"ttl":"1m","panels":{},"layouts":[],"duration":"1h"}}`, &v1.EphemeralDashboard{}, false},
		{"ephemeral dashboard with annotation", "#EphemeralDashboard", `{"kind":"EphemeralDashboard","metadata":{"name":"d","project":"p"},"spec":{"ttl":"1m","panels":{},"layouts":[],"duration":"1h","annotations":[{"display":{"name":"Deploys"},"plugin":{"kind":"TestAnnotation","spec":{}}}]}}`, &v1.EphemeralDashboard{}, false},
		{"partial entity with mixed-case kind", "#PartialEntity", `{"kind":"gLoBaLrOlE","metadata":{"name":"r"}}`, &v1.PartialEntity{}, false},
		{"partial entity kind with long s", "#PartialEntity", `{"kind":"Da\u017fhboard","metadata":{"name":"d"}}`, &v1.PartialEntity{}, true},
		{"partial entity with unknown kind", "#PartialEntity", `{"kind":"GlobalRol","metadata":{"name":"r"}}`, &v1.PartialEntity{}, true},
		{"ephemeral dashboard missing kind", "#EphemeralDashboard", `{"metadata":{"name":"d","project":"p"},"spec":{"ttl":"1m","panels":{},"layouts":[],"duration":"1h"}}`, &v1.EphemeralDashboard{}, true},
		{"ephemeral dashboard wrong kind", "#EphemeralDashboard", `{"kind":"Dashboard","metadata":{"name":"d","project":"p"},"spec":{"ttl":"1m","panels":{},"layouts":[],"duration":"1h"}}`, &v1.EphemeralDashboard{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			def := pkg.LookupPath(cue.ParsePath(tc.def))
			require.NoError(t, def.Err())
			cueErr := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true))
			goErr := json.Unmarshal([]byte(tc.input), tc.target)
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

func TestRolePermissionCasing(t *testing.T) {
	ctx, pkg := loadAPISchema(t)
	for _, tc := range []struct {
		name, input string
	}{
		{"noncanonical action", `{"kind":"GlobalRole","metadata":{"name":"r"},"spec":{"permissions":[{"actions":["READ"],"scopes":["Dashboard"]}]}}`},
		{"noncanonical scope", `{"kind":"GlobalRole","metadata":{"name":"r"},"spec":{"permissions":[{"actions":["read"],"scopes":["dashboard"]}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Go decoding accepts these spellings but native authorization compares them exactly.
			require.NoError(t, json.Unmarshal([]byte(tc.input), &v1.GlobalRole{}))
			def := pkg.LookupPath(cue.ParsePath("#GlobalRole"))
			require.NoError(t, def.Err())
			require.Error(t, def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true)))
		})
	}
}

func TestKindConstantsAreAccepted(t *testing.T) {
	_, pkg := loadAPISchema(t)
	fields, err := pkg.Fields(cue.Definitions(true))
	require.NoError(t, err)
	constants := 0
	for fields.Next() {
		name := fields.Selector().String()
		if !strings.HasPrefix(name, "#Kind") || name == "#Kind" {
			continue
		}
		constants++
		assert.NoError(t, fields.Value().Validate(cue.Concrete(true)), name)
	}
	assert.GreaterOrEqual(t, constants, 15)
}
