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
	"fmt"
	"reflect"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/parser"
	apiCue "github.com/perses/perses/internal/api/cue"
	"github.com/perses/spec/go/dashboard"
	specPlugin "github.com/perses/spec/go/plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDashboardToCue(t *testing.T) {
	ctx := cuecontext.New()
	result, err := dashboardToCue(ctx)
	require.NoError(t, err)

	dashDef := result.LookupPath(cue.MakePath(cue.Def("#Dashboard")))
	assert.True(t, dashDef.Exists(), "expected #Dashboard definition in the result")

	assert.NoError(t, result.Validate(dashboardCueValidationOptions...))
}

func TestTabSchemaTypesMatchSpec(t *testing.T) {
	jsonFields := func(typ reflect.Type) []string {
		var fields []string
		for field := range typ.Fields() {
			fields = append(fields, field.Tag.Get("json"))
		}
		return fields
	}
	assert.Equal(t, jsonFields(reflect.TypeFor[dashboard.TabLayoutSpec]()), jsonFields(reflect.TypeFor[tabLayoutSpecSchema]()))
	assert.Equal(t, jsonFields(reflect.TypeFor[dashboard.TabItem]()), jsonFields(reflect.TypeFor[tabItemSchema]()))
}

func TestDashboardToCueServerManagedMetadataIsOptional(t *testing.T) {
	dash, err := dashboardToCue(cuecontext.New())
	require.NoError(t, err)
	for _, sel := range []cue.Selector{metadataHidSelector, projMetadataHidSelector} {
		for _, field := range serverManagedMetadataFields {
			assert.True(t, dash.LookupPath(cue.MakePath(dashboardDefSelector, sel, cue.Str(field).Optional())).Exists(), "%s.%s should exist", sel, field)
			assert.False(t, dash.LookupPath(cue.MakePath(dashboardDefSelector, sel, cue.Str(field))).Exists(), "%s.%s should be optional", sel, field)
		}
	}
}

func TestGenerateDashboardCueValueWithNoPluginKinds(t *testing.T) {
	ctx := cuecontext.New()
	// No plugins injected: the base dashboard schema must still be returned intact.
	result, err := generateDashboardCueValue(ctx, map[specPlugin.Kind]schemaDisjunction{})
	require.NoError(t, err)

	dashDef := result.LookupPath(cue.MakePath(cue.Def("#Dashboard")))
	assert.True(t, dashDef.Exists(), "expected #Dashboard definition even with no plugins")
}

func TestGenerateDashboardCueValueWithAllPluginKinds(t *testing.T) {
	ctx := cuecontext.New()
	makePlugin := func(kind string) schemaDisjunction {
		expr, err := parser.ParseExpr("plugin", `{kind: "`+kind+`", spec: {}}`)
		require.NoError(t, err)
		return schemaDisjunction{expr: expr}
	}

	plugins := map[specPlugin.Kind]schemaDisjunction{
		specPlugin.KindPanel:      makePlugin("TestPanel"),
		specPlugin.KindDatasource: makePlugin("TestDatasource"),
		specPlugin.KindQuery:      makePlugin("TestQuery"),
		specPlugin.KindVariable:   makePlugin("TestVariable"),
	}

	result, err := generateDashboardCueValue(ctx, plugins)
	require.NoError(t, err)

	vals := make(map[string]cue.Value)

	vals["dashboard definition"] = result.LookupPath(cue.MakePath(cue.Def("#Dashboard")))
	vals["panel plugin value"] = result.LookupPath(cue.MakePath(cue.Def("#Dashboard"), cue.Hid("_PanelSpec_0", "_"), cue.Str("plugin")))
	vals["datasource plugin value"] = result.LookupPath(cue.MakePath(cue.Def("#Dashboard"), cue.Hid("_Spec_1", "_"), cue.Str("plugin")))
	vals["query plugin value"] = result.LookupPath(cue.MakePath(cue.Def("#Dashboard"), cue.Hid("_QuerySpec_0", "_"), cue.Str("plugin")))
	vals["variable plugin value"] = result.LookupPath(cue.MakePath(cue.Def("#Dashboard"), cue.Hid("_Variable_0", "_")))

	for name, value := range vals {
		assert.True(t, value.Exists(), fmt.Sprintf("%s should exist", name))            // check if value exists
		assert.False(t, value.IsNull(), fmt.Sprintf("%s should contain a value", name)) // check if it is not null
		assert.False(t, value.Equals(ctx.CompileString(`_Plugin_0`)))                   // check if it is more than just the default `_Plugin_0`
	}
}

// TestGeneratedDashboardSchemaValidatesDashboards validates dashboards against the schema as it is served by
// /api/v1/schemas/dashboards (exported CUE), the way `cue vet -d '#Dashboard' schema.cue dashboard.json` does.
func TestGeneratedDashboardSchemaValidatesDashboards(t *testing.T) {
	ctx := cuecontext.New()
	panels, err := generateSchemaDisjunction(ctx, []LoadSchema{
		loadSchemaFromTestdata(t, "testdata/schemas/panels/first"),
		loadSchemaFromTestdata(t, "testdata/dashboard_schema/panels/palette"),
		// its spec embeds definitions next to a field, which the strict embedding of the language v0.18.0 rejects.
		// It has no CUE module, so it is loaded with the fallback language version.
		loadSchemaFromTestdata(t, "testdata/schemas/panels/disjunct"),
		// its spec has an alias in the prefix form, which the language v0.18.0 rejects. It has no CUE module either.
		loadSchemaFromTestdata(t, "testdata/dashboard_schema/panels/alias"),
		// its module declares the language v0.18.0, so its syntax must be kept, and composed with the older schemas
		loadSchemaFromTestdata(t, writeOpenChartPlugin(t)),
	})
	require.NoError(t, err)
	variable := loadSchemaFromTestdata(t, "testdata/schemas/variables/first")
	variable.Kind = specPlugin.KindVariable
	variables, err := generateSchemaDisjunction(ctx, []LoadSchema{variable})
	require.NoError(t, err)

	generated, err := generateDashboardCueValue(ctx, map[specPlugin.Kind]schemaDisjunction{
		specPlugin.KindPanel:    panels,
		specPlugin.KindVariable: variables,
	})
	require.NoError(t, err)
	exported, err := apiCue.Marshal(generated)
	require.NoError(t, err)
	schema := ctx.CompileBytes(exported)
	require.NoError(t, schema.Err())
	dashboardDef := schema.LookupPath(cue.MakePath(cue.Def("#Dashboard")))
	require.NoError(t, dashboardDef.Err())

	// each plugin schema is declared once, as a top-level definition referenced by the dashboard schema
	for _, def := range []string{"#Plugin_Panel_FirstChart", "#Plugin_Panel_PaletteChart", "#Plugin_Panel_DisjunctChart", "#Plugin_Panel_AliasChart", "#Plugin_Panel_OpenChart", "#Plugin_Variable_FirstVariable"} {
		assert.True(t, schema.LookupPath(cue.MakePath(cue.Def(def))).Exists(), "expected definition %s", def)
	}
	for _, kind := range []string{"FirstChart", "PaletteChart", "DisjunctChart", "AliasChart", "OpenChart", "FirstVariable"} {
		assert.Equal(t, 1, strings.Count(string(exported), `kind: "`+kind+`"`), "plugin %s should be declared once", kind)
	}

	const metadata = `"metadata": {"name": "test", "project": "test"}`
	const gridLayout = `{"kind": "Grid", "spec": {"display": {"title": "Group", "collapse": {"open": true}}, "items": [{"x": 0, "y": 0, "width": 12, "height": 6, "content": {"$ref": "#/spec/panels/p"}}]}}`
	const panelsField = `"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "FirstChart", "spec": {"a": "a", "b": {"c": [{"e": "e"}]}}}}}}`
	testSuite := []struct {
		title     string
		dashboard string
		wantErr   bool
		// errContains is checked when set, to make sure the dashboard is rejected for the expected reason
		errContains string
	}{
		{
			title:     "server-managed metadata (createdAt, updatedAt, version) is optional",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"panels": {}, "layouts": [], "duration": "1h"}}`,
		},
		{
			title: "server-managed metadata is accepted",
			dashboard: `{"kind": "Dashboard", "metadata": {"name": "test", "project": "test", "createdAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-01-01T00:00:00Z", "version": 3},
				"spec": {"panels": {}, "layouts": [], "duration": "1h"}}`,
		},
		{
			title:     "project is still required",
			dashboard: `{"kind": "Dashboard", "metadata": {"name": "test"}, "spec": {"panels": {}, "layouts": [], "duration": "1h"}}`,
			wantErr:   true,
		},
		{
			title:       "name is still required",
			dashboard:   `{"kind": "Dashboard", "metadata": {"project": "test"}, "spec": {"panels": {}, "layouts": [], "duration": "1h"}}`,
			wantErr:     true,
			errContains: "#Dashboard.metadata.name: incomplete value",
		},
		{
			title:       "unknown metadata fields are still rejected",
			dashboard:   `{"kind": "Dashboard", "metadata": {"name": "test", "project": "test", "unknown": "x"}, "spec": {"panels": {}, "layouts": [], "duration": "1h"}}`,
			wantErr:     true,
			errContains: "#Dashboard.metadata.unknown: field not allowed",
		},
		{
			title: "variable display without hidden",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"panels": {}, "layouts": [], "duration": "1h", "variables": [
				{"kind": "TextVariable", "spec": {"name": "text", "value": "v", "display": {"name": "Text"}}},
				{"kind": "ListVariable", "spec": {"name": "list", "allowAllValue": false, "allowMultiple": false, "display": {"name": "List"}, "plugin": {"kind": "FirstVariable", "spec": {"a": "a", "b": "b"}}}}
			]}}`,
		},
		{
			title: "list variable without allowAllValue and allowMultiple",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"panels": {}, "layouts": [], "duration": "1h", "variables": [
				{"kind": "ListVariable", "spec": {"name": "list", "plugin": {"kind": "FirstVariable", "spec": {"a": "a", "b": "b"}}}}
			]}}`,
		},
		{
			title: "list variable with allowAllValue and allowMultiple enabled",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"panels": {}, "layouts": [], "duration": "1h", "variables": [
				{"kind": "ListVariable", "spec": {"name": "list", "allowAllValue": true, "allowMultiple": true, "plugin": {"kind": "FirstVariable", "spec": {"a": "a", "b": "b"}}}}
			]}}`,
		},
		{
			title: "list variable with a non-boolean allowMultiple",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"panels": {}, "layouts": [], "duration": "1h", "variables": [
				{"kind": "ListVariable", "spec": {"name": "list", "allowMultiple": "yes", "plugin": {"kind": "FirstVariable", "spec": {"a": "a", "b": "b"}}}}
			]}}`,
			wantErr: true,
		},
		{
			title: "panel plugin with a definition-based palette, palette not set",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "PaletteChart", "spec": {}}}}}}}`,
		},
		{
			title: "panel plugin with a valid categorical palette",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "PaletteChart", "spec": {"visual": {"palette": {"mode": "categorical", "name": "tableau10"}}}}}}}}}`,
		},
		{
			title: "panel plugin with an invalid palette name",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "PaletteChart", "spec": {"visual": {"palette": {"mode": "categorical", "name": "unknown"}}}}}}}}}`,
			wantErr: true,
		},
		{
			title: "panel plugin with a palette name in auto mode",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "PaletteChart", "spec": {"visual": {"palette": {"mode": "auto", "name": "tableau10"}}}}}}}}}`,
			wantErr: true,
		},
		{
			title: "panel plugin with an unknown field",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "PaletteChart", "spec": {"unknown": true}}}}}}}`,
			wantErr: true,
		},
		{
			title: "other panel plugin without definitions",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "FirstChart", "spec": {"a": "a", "b": {"c": [{"e": "e"}]}}}}}}}}`,
		},
		{
			title: "panel plugin with a field next to embedded definitions",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "DisjunctChart", "spec": {"a": "a", "c": "c"}}}}}}}`,
		},
		{
			title: "panel plugin with embedded definitions and an unknown field",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "DisjunctChart", "spec": {"a": "a", "c": "c", "unknown": true}}}}}}}`,
			wantErr: true,
		},
		{
			title: "panel plugin with a pattern alias",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "AliasChart", "spec": {"thresholds": {"warn": {"name": "warn", "value": 1}}}}}}}}}`,
		},
		{
			title: "panel plugin of the language v0.18.0 with a field next to an opened definition",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "OpenChart", "spec": {"a": "a", "c": "c", "thresholds": {"warn": {"name": "warn", "value": 1}}}}}}}}}`,
		},
		{
			title: "panel plugin of the language v0.18.0 with an unknown field",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "OpenChart", "spec": {"a": "a", "c": "c", "unknown": true}}}}}}}`,
			wantErr: true,
		},
		{
			title: "panel plugin of the language v0.18.0 with a value not matching its pattern alias",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "OpenChart", "spec": {"a": "a", "c": "c", "thresholds": {"warn": {"name": "crit", "value": 1}}}}}}}}}`,
			wantErr: true,
		},
		{
			title: "panel plugin with a value not matching its pattern alias",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {"layouts": [], "duration": "1h",
				"panels": {"p": {"kind": "Panel", "spec": {"display": {"name": "p"}, "plugin": {"kind": "AliasChart", "spec": {"thresholds": {"warn": {"name": "crit", "value": 1}}}}}}}}}`,
			wantErr: true,
		},
		{
			title:     "grid layout",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {` + panelsField + `, "duration": "1h", "layouts": [` + gridLayout + `]}}`,
		},
		{
			title: "tabs layout",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {` + panelsField + `, "duration": "1h", "layouts": [
				{"kind": "Tabs", "spec": {"defaultTab": "empty", "tabs": [
					{"name": "overview", "display": {"name": "Overview", "description": "Main view"}, "layouts": [` + gridLayout + `]},
					{"name": "empty", "layouts": []}
				]}}
			]}}`,
		},
		{
			title: "tabs layout nested in a tab",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {` + panelsField + `, "duration": "1h", "layouts": [
				{"kind": "Tabs", "spec": {"tabs": [
					{"name": "outer", "layouts": [{"kind": "Tabs", "spec": {"tabs": [{"name": "inner", "layouts": [` + gridLayout + `]}]}}]}
				]}}
			]}}`,
			wantErr: true,
		},
		{
			title: "tab without name",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {` + panelsField + `, "duration": "1h", "layouts": [
				{"kind": "Tabs", "spec": {"tabs": [{"layouts": [` + gridLayout + `]}]}}
			]}}`,
			wantErr: true,
		},
		{
			title:     "unknown layout kind",
			dashboard: `{"kind": "Dashboard", ` + metadata + `, "spec": {` + panelsField + `, "duration": "1h", "layouts": [{"kind": "Unknown", "spec": {"items": []}}]}}`,
			wantErr:   true,
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			dashboard := ctx.CompileString(test.dashboard)
			require.NoError(t, dashboard.Err())
			err := dashboardDef.Unify(dashboard).Validate(cue.Concrete(true))
			if test.wantErr {
				assert.Error(t, err)
				if test.errContains != "" {
					assert.ErrorContains(t, err, test.errContains)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// writeOpenChartPlugin writes the schema of a plugin whose CUE module declares the language version v0.18.0, and
// returns its directory. It is written by the test because the CUE CLI used to check the format of the CUE files
// doesn't support this version yet.
func writeOpenChartPlugin(t *testing.T) string {
	t.Helper()
	return writeTestFiles(t, map[string]string{
		"cue.mod/module.cue": "module: \"github.com/perses/perses/testdata/open@v0\"\nlanguage: version: \"v0.18.0\"\n",
		// written like `cue mod upgrade` migrates a plugin: the definition is opened with `...` to declare fields next
		// to it, __closeAll keeps the struct closed like the embedding did before, and the alias is in the postfix form.
		"panel.cue": `package model

kind: "OpenChart"
spec: close(__closeAll({
	#base...
	c: string
	thresholds?: [string]~(Name,_): {
		name:  Name
		value: number
	}
}))

#base: a: string
`,
	})
}
