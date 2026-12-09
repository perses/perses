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
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
	"cuelang.org/go/mod/modfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The test sources declare #B, with `b` declared next to the embedded definition #A, and #C, with a pattern alias.
const (
	// legacySource is written for the language versions before v0.18.0: the strict embedding of v0.18.0 rejects `b`,
	// and v0.18.0 rejects the prefix form of the alias.
	legacySource = "#A: {a: string}\n#B: {#A, b: string}\n#C: [Name=string]: {name: Name}\n"
	// schemaSource is written for SchemaLanguageVersion: #A is opened with `...`, and the alias is in the postfix form.
	schemaSource = "#A: {a: string}\n#B: {#A..., b: string}\n#C: [string]~(Name,_): {name: Name}\n"
)

func TestUpgradeInstance(t *testing.T) {
	testSuites := []struct {
		title   string
		source  string
		version string
	}{
		{
			title:   "schema of the language version of the plugins without a CUE module",
			source:  legacySource,
			version: LegacyLanguageVersion,
		},
		{
			title:   "schema of an older language version",
			source:  legacySource,
			version: "v0.16.1",
		},
		{
			title:   "schema of the language version of the served schemas",
			source:  schemaSource,
			version: SchemaLanguageVersion,
		},
		{
			title:   "schema declaring an older language version with the @version attribute",
			source:  "@version(\"v0.17.1\")\n" + legacySource,
			version: LegacyLanguageVersion,
		},
		{
			title:   "schema of an older language version using the experiment of the strict embedding",
			source:  "@experiment(explicitopen)\n#A: {a: string}\n#B: {#A..., b: string}\n#C: [Name=string]: {name: Name}\n",
			version: LegacyLanguageVersion,
		},
	}
	for _, test := range testSuites {
		t.Run(test.title, func(t *testing.T) {
			inst := testInstance(t, "example.com/test", test.version, test.source, nil)
			assertSchemaOfTestSource(t, servedSchema(t, inst))
		})
	}
}

// TestUpgradeInstanceImports checks that each imported instance is upgraded from its own language version: the export
// of an instance inlines the instances it imports.
func TestUpgradeInstanceImports(t *testing.T) {
	testSuites := []struct {
		title         string
		version       string
		importVersion string
		importSource  string
	}{
		{
			title:         "schema of the served language version importing a schema of an older version",
			version:       SchemaLanguageVersion,
			importVersion: "v0.16.1",
			importSource:  legacySource,
		},
		{
			title:         "schema of an older language version importing a schema of the served version",
			version:       LegacyLanguageVersion,
			importVersion: SchemaLanguageVersion,
			importSource:  schemaSource,
		},
	}
	for _, test := range testSuites {
		t.Run(test.title, func(t *testing.T) {
			dep := testInstance(t, "example.com/dep", test.importVersion, "package dep\n\n"+test.importSource, nil)
			// #S references #B in a closed struct, like the plugins reference the definitions of perses/shared
			inst := testInstance(t, "example.com/test", test.version, "import \"example.com/dep\"\n\n#B: dep.#B\n#C: dep.#C\n#S: close({s?: dep.#B})\n", map[string]*build.Instance{"example.com/dep": dep})
			schema := servedSchema(t, inst)
			assertSchemaOfTestSource(t, schema)
			s := schema.LookupPath(cue.ParsePath("#S"))
			assert.NoError(t, s.Unify(cuecontext.New().CompileString(`{s: {a: "a", b: "b"}}`)).Validate(cue.Concrete(true)))
			assert.Error(t, s.Unify(cuecontext.New().CompileString(`{s: {a: "a", b: "b", c: "c"}}`)).Validate(cue.Concrete(true)))
		})
	}
}

func TestInstanceUpgraderUpgradesSharedImportsOnce(t *testing.T) {
	dep := testInstance(t, "example.com/dep", LegacyLanguageVersion, "package dep\n\n"+legacySource, nil)
	imports := map[string]*build.Instance{"example.com/dep": dep}
	first := testInstance(t, "example.com/first", LegacyLanguageVersion, "import \"example.com/dep\"\n\n#B: dep.#B\n", imports)
	second := testInstance(t, "example.com/second", LegacyLanguageVersion, "import \"example.com/dep\"\n\n#C: dep.#C\n", imports)
	upgrader := NewInstanceUpgrader()
	upgradedFirst, err := upgrader.Upgrade(first)
	require.NoError(t, err)
	upgradedSecond, err := upgrader.Upgrade(second)
	require.NoError(t, err)
	require.Len(t, upgradedFirst.Imports, 1)
	require.Len(t, upgradedSecond.Imports, 1)
	assert.Same(t, upgradedFirst.Imports[0], upgradedSecond.Imports[0])
	assert.NotSame(t, dep, upgradedFirst.Imports[0])
}

// TestUpgradeInstanceKeepsTheInstance checks that the instance is not changed: the server keeps validating the
// resources with it.
func TestUpgradeInstanceKeepsTheInstance(t *testing.T) {
	inst := testInstance(t, "example.com/test", LegacyLanguageVersion, legacySource, nil)
	original, err := format.Node(inst.Files[0])
	require.NoError(t, err)
	_, err = UpgradeInstance(inst)
	require.NoError(t, err)
	current, err := format.Node(inst.Files[0])
	require.NoError(t, err)
	assert.Equal(t, string(original), string(current))
	assert.Equal(t, LegacyLanguageVersion, inst.ModuleFile.Language.Version)
	b := cuecontext.New().BuildInstance(inst).LookupPath(cue.ParsePath("#B"))
	assert.NoError(t, b.Unify(cuecontext.New().CompileString(`{a: "a", b: "b"}`)).Validate(cue.Concrete(true)))
}

func TestUpgradeInstanceRejectsMoreRecentLanguageVersion(t *testing.T) {
	inst := testInstance(t, "example.com/test", "v0.99.0", "#A: string\n", nil)
	_, err := UpgradeInstance(inst)
	assert.ErrorContains(t, err, "the CUE language version v0.99.0 is more recent than the version of the served schemas "+SchemaLanguageVersion)
}

// TestUpgradeIsRequired checks the reason of UpgradeInstance: exporting a schema for a more recent language version
// keeps the syntax of its version, which has another meaning in the more recent one. Here the strict embedding of the
// served schema rejects `b`, declared next to the embedded definition #A.
func TestUpgradeIsRequired(t *testing.T) {
	ctx := cuecontext.New()
	inst := testInstance(t, "example.com/test", LegacyLanguageVersion, "#A: {a: string}\n#B: {#A, b: string}\n", nil)
	data, err := Marshal(ctx.BuildInstance(inst))
	require.NoError(t, err)
	assert.ErrorContains(t, ctx.CompileBytes(data).Err(), "#B.b: field not allowed")
}

func TestParseExprKeepsBuiltinPackages(t *testing.T) {
	inst := testInstance(t, "example.com/test", LegacyLanguageVersion, "import \"strings\"\n\n#A: {a: string & strings.MinRunes(2)}\n", nil)
	upgraded, err := UpgradeInstance(inst)
	require.NoError(t, err)
	ctx := cuecontext.New()
	expr, err := ValueToASTExpr(ctx.BuildInstance(upgraded))
	require.NoError(t, err)
	parsed, err := ParseExpr(expr)
	require.NoError(t, err)
	v := ctx.BuildExpr(parsed)
	require.NoError(t, v.Err())
	a := v.LookupPath(cue.ParsePath("#A"))
	assert.NoError(t, a.Unify(ctx.CompileString(`{a: "ab"}`)).Validate(cue.Concrete(true)))
	assert.Error(t, a.Unify(ctx.CompileString(`{a: "a"}`)).Validate(cue.Concrete(true)))
}

// servedSchema returns the schema served for the instance, compiled like `cue vet` does. It is composed like the
// served schemas compose the plugin schemas.
func servedSchema(t *testing.T, inst *build.Instance) cue.Value {
	t.Helper()
	upgraded, err := UpgradeInstance(inst)
	require.NoError(t, err)
	ctx := cuecontext.New()
	value := ctx.BuildInstance(upgraded)
	require.NoError(t, value.Err())
	expr, err := ValueToASTExpr(value)
	require.NoError(t, err)
	expr, err = ParseExpr(expr)
	require.NoError(t, err)
	composed := ctx.BuildExpr(expr)
	require.NoError(t, composed.Err())
	data, err := Marshal(composed)
	require.NoError(t, err)
	return ctx.CompileBytes(data)
}

// testInstance returns an instance of a CUE module declaring the language version `version`, with one file whose
// imports are resolved with the given instances, like the schema of a plugin.
func testInstance(t *testing.T, dir string, version string, source string, imports map[string]*build.Instance) *build.Instance {
	t.Helper()
	f, err := parser.ParseFile(dir+"/schema.cue", source, parser.Version(version), parser.ParseComments)
	require.NoError(t, err)
	inst := build.NewContext().NewInstance(dir, func(_ token.Pos, path string) *build.Instance {
		return imports[path]
	})
	inst.ModuleFile = &modfile.File{Language: &modfile.Language{Version: version}}
	require.NoError(t, inst.AddSyntax(f))
	require.NoError(t, inst.Complete())
	return inst
}

// assertSchemaOfTestSource checks the served schema of the test sources, compiled like `cue vet` does.
func assertSchemaOfTestSource(t *testing.T, schema cue.Value) {
	t.Helper()
	require.NoError(t, schema.Err())
	ctx := cuecontext.New()
	b := schema.LookupPath(cue.ParsePath("#B"))
	require.True(t, b.Exists())
	assert.NoError(t, b.Unify(ctx.CompileString(`{a: "a", b: "b"}`)).Validate(cue.Concrete(true)))
	assert.Error(t, b.Unify(ctx.CompileString(`{a: "a", b: "b", c: "c"}`)).Validate(cue.Concrete(true)))
	if c := schema.LookupPath(cue.ParsePath("#C")); c.Exists() {
		assert.NoError(t, c.Unify(ctx.CompileString(`{x: name: "x"}`)).Validate(cue.Concrete(true)))
		assert.Error(t, c.Unify(ctx.CompileString(`{x: name: "y"}`)).Validate(cue.Concrete(true)))
	}
}
