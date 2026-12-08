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
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/mod/modfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestASTNodeToASTExprASTExpr(t *testing.T) {
	// A plain ast.Expr (e.g. *ast.StructLit) must be returned as-is.
	s := &ast.StructLit{}
	expr, err := astNodeToAstExpr(s)
	require.NoError(t, err)
	assert.Equal(t, s, expr)
}

func TestASTNodeToASTExprASTFile(t *testing.T) {
	// An *ast.File returned by value.Syntax() must be unwrapped into a StructLit,
	// dropping any package/import declarations.
	ctx := cuecontext.New()
	v := ctx.CompileString(`a: 1`)
	node := v.Syntax(
		cue.InlineImports(true),
		cue.All(),
		cue.Hidden(false),
	)
	expr, err := astNodeToAstExpr(node)
	require.NoError(t, err)
	assert.NotNil(t, expr)
	// The resulting expression must be a StructLit (no package wrapper).
	_, ok := expr.(*ast.StructLit)
	assert.True(t, ok, "expected *ast.StructLit, got %T", expr)
}

func TestASTNodeToASTExprUnknownType(t *testing.T) {
	// An unrecognised ast.Node type must return an error containing the type name.
	type unknownNode struct{ ast.Node }
	_, err := astNodeToAstExpr(unknownNode{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected ast.Node type")
}

func TestCueValueToHTTPDataValidValue(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(`#Spec: { kind: string }`)
	require.NoError(t, v.Err())

	data, err := Marshal(v)
	require.NoError(t, err)
	assert.NotEmpty(t, data)
	assert.Contains(t, string(data), "kind")
}

func TestMarshalDeclaresSchemaLanguageVersion(t *testing.T) {
	// `b` is declared next to #A, opened with `...`, and the alias of #C is in the postfix form: the syntax of the
	// language v0.18.0, which Marshal must keep.
	f, err := parser.ParseFile("schema.cue", "#A: {a: string}\n#B: {#A..., b: string}\n#C: [string]~(Name,_): {name: Name}\n", parser.Version(SchemaLanguageVersion))
	require.NoError(t, err)
	ctx := cuecontext.New()
	v := ctx.BuildFile(f)
	require.NoError(t, v.Err())

	data, err := Marshal(v)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(data), `@version("v0.18.0")`+"\n"), "unexpected schema:\n%s", data)
	assertSchemaOfTestSource(t, ctx, data)
}

func TestUpgradeExpr(t *testing.T) {
	// `b` is declared next to the embedded definition #A, which the strict embedding of the language v0.18.0 rejects,
	// and the alias of #C is in the prefix form, which this version rejects.
	const legacySource = "#A: {a: string}\n#B: {#A, b: string}\n#C: [Name=string]: {name: Name}\n"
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
			source:  "#A: {a: string}\n#B: {#A..., b: string}\n#C: [string]~(Name,_): {name: Name}\n",
			version: SchemaLanguageVersion,
		},
	}
	for _, test := range testSuites {
		t.Run(test.title, func(t *testing.T) {
			ctx := cuecontext.New()
			expr := exportTestSource(t, ctx, test.source, test.version)
			upgraded, err := UpgradeExpr(expr, test.version)
			require.NoError(t, err)
			v := ctx.BuildExpr(upgraded)
			require.NoError(t, v.Err())
			data, err := Marshal(v)
			require.NoError(t, err)
			assertSchemaOfTestSource(t, ctx, data)
		})
	}
}

// TestUpgradeExprIsRequired checks the reason of UpgradeExpr: exporting a schema for a more recent language version
// keeps the syntax of its version, which has another meaning in the more recent one. Here the strict embedding of the
// served schema rejects `b`, declared next to the embedded definition #A.
func TestUpgradeExprIsRequired(t *testing.T) {
	ctx := cuecontext.New()
	data, err := Marshal(buildTestSource(t, ctx, "#A: {a: string}\n#B: {#A, b: string}\n", LegacyLanguageVersion))
	require.NoError(t, err)
	assert.ErrorContains(t, ctx.CompileBytes(data).Err(), "#B.b: field not allowed")
}

func TestUpgradeExprKeepsBuiltinPackages(t *testing.T) {
	ctx := cuecontext.New()
	expr := exportTestSource(t, ctx, "import \"strings\"\n#A: {a: string & strings.MinRunes(2)}\n", LegacyLanguageVersion)
	upgraded, err := UpgradeExpr(expr, LegacyLanguageVersion)
	require.NoError(t, err)
	v := ctx.BuildExpr(upgraded)
	require.NoError(t, v.Err())
	a := v.LookupPath(cue.ParsePath("#A"))
	assert.NoError(t, a.Unify(ctx.CompileString(`{a: "ab"}`)).Validate(cue.Concrete(true)))
	assert.Error(t, a.Unify(ctx.CompileString(`{a: "a"}`)).Validate(cue.Concrete(true)))
}

func TestUpgradeExprRejectsMoreRecentLanguageVersion(t *testing.T) {
	_, err := UpgradeExpr(ast.NewStruct(), "v0.99.0")
	assert.EqualError(t, err, "the CUE language version v0.99.0 is more recent than the version of the served schemas "+SchemaLanguageVersion)
}

// buildTestSource builds the source, written for the language version `version`, like the schema of a plugin.
func buildTestSource(t *testing.T, ctx *cue.Context, source string, version string) cue.Value {
	t.Helper()
	f, err := parser.ParseFile("schema.cue", source, parser.Version(version))
	require.NoError(t, err)
	// the schema of a plugin is an instance of its CUE module, which declares its language version
	inst := build.NewContext().NewInstance("", nil)
	inst.ModuleFile = &modfile.File{Language: &modfile.Language{Version: version}}
	require.NoError(t, inst.AddSyntax(f))
	v := ctx.BuildInstance(inst)
	require.NoError(t, v.Err())
	return v
}

// exportTestSource exports the source, written for the language version `version`, like a plugin schema is exported
// before being composed with the other ones.
func exportTestSource(t *testing.T, ctx *cue.Context, source string, version string) ast.Expr {
	t.Helper()
	expr, err := ValueToASTExpr(buildTestSource(t, ctx, source, version))
	require.NoError(t, err)
	return expr
}

// assertSchemaOfTestSource checks the served schema of the test sources, compiled like `cue vet` does.
func assertSchemaOfTestSource(t *testing.T, ctx *cue.Context, data []byte) {
	t.Helper()
	schema := ctx.CompileBytes(data)
	require.NoError(t, schema.Err(), "unexpected schema:\n%s", data)
	b := schema.LookupPath(cue.ParsePath("#B"))
	assert.NoError(t, b.Unify(ctx.CompileString(`{a: "a", b: "b"}`)).Validate(cue.Concrete(true)))
	assert.Error(t, b.Unify(ctx.CompileString(`{a: "a", b: "b", c: "c"}`)).Validate(cue.Concrete(true)))
	c := schema.LookupPath(cue.ParsePath("#C"))
	if c.Exists() {
		assert.NoError(t, c.Unify(ctx.CompileString(`{x: name: "x"}`)).Validate(cue.Concrete(true)))
		assert.Error(t, c.Unify(ctx.CompileString(`{x: name: "y"}`)).Validate(cue.Concrete(true)))
	}
}

func TestCueValueToHTTPDataRemoveExplicitErrorComment(t *testing.T) {
	// Build a CUE value that contains a bottom literal (_|_).
	// Its Syntax() output will include the comment
	// "// explicit error (_|_ literal) in source" — verify it is stripped.
	ctx := cuecontext.New()
	v := ctx.CompileString(`x: _|_`)

	data, err := Marshal(v)
	require.NoError(t, err)
	assert.False(t,
		strings.Contains(string(data), "// explicit error (_|_ literal) in source"),
		"output must not contain the explicit error comment",
	)
}

func TestRemoveEmptyStringField(t *testing.T) {
	ctx := cuecontext.New()
	// Build a value that has an empty-string field alongside a real field.
	v := ctx.CompileString(`{"": "should be removed", name: "keep"}`)
	require.NoError(t, v.Err())

	result, err := RemoveEmptyStringField(ctx, v)
	require.NoError(t, err)

	data, err := Marshal(result)
	require.NoError(t, err)
	body := string(data)
	assert.NotContains(t, body, `""`)
	assert.Contains(t, body, "name")
}

func TestRenameDefinition(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(`_OldName_0: {x: 1}`)
	require.NoError(t, v.Err())

	result := RenameDefinition(ctx, v, "_OldName_0", "_NewName_0")

	data, err := Marshal(result)
	require.NoError(t, err)
	body := string(data)
	assert.NotContains(t, body, "_OldName_0")
	assert.Contains(t, body, "_NewName_0")
}

func TestMakeFieldsOptional(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(`
#A: {
	_Meta: {
		name:      string
		createdAt: string
		version:   int
	}
	other: {
		createdAt: string
	}
}
`)
	require.NoError(t, v.Err())
	result, changed, err := MakeFieldsOptional(ctx, v, []string{"_Meta"}, []string{"createdAt", "version"})
	require.NoError(t, err)
	require.NoError(t, result.Err())
	assert.Equal(t, 2, changed)

	optionality := func(path cue.Path) map[string]bool {
		fields := map[string]bool{}
		iter, err := result.LookupPath(path).Fields(cue.Optional(true))
		require.NoError(t, err)
		for iter.Next() {
			fields[iter.Selector().Unquoted()] = iter.IsOptional()
		}
		return fields
	}
	assert.Equal(t, map[string]bool{"name": false, "createdAt": true, "version": true},
		optionality(cue.MakePath(cue.Def("#A"), cue.Hid("_Meta", "_"))))
	// fields with the same name outside of the targeted structs are left untouched
	assert.Equal(t, map[string]bool{"createdAt": false}, optionality(cue.MakePath(cue.Def("#A"), cue.Str("other"))))
}

func TestSetFieldsDefault(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(`
#A: {
	_Spec: {
		name:          string
		allowMultiple: bool
	}
	other: {
		allowMultiple: bool
	}
}
`)
	require.NoError(t, v.Err())
	result, changed, err := SetFieldsDefault(ctx, v, []string{"_Spec"}, []string{"allowMultiple"}, ast.NewBool(false))
	require.NoError(t, err)
	require.NoError(t, result.Err())
	assert.Equal(t, 1, changed)

	spec := result.LookupPath(cue.MakePath(cue.Def("#A"), cue.Hid("_Spec", "_"), cue.Str("allowMultiple")))
	def, hasDefault := spec.Default()
	require.True(t, hasDefault)
	isTrue, err := def.Bool()
	require.NoError(t, err)
	assert.False(t, isTrue)
	// the field still only accepts booleans
	assert.Error(t, spec.Unify(ctx.CompileString(`"yes"`)).Err())
	// fields with the same name outside of the targeted structs are left untouched
	_, hasDefault = result.LookupPath(cue.MakePath(cue.Def("#A"), cue.Str("other"), cue.Str("allowMultiple"))).Default()
	assert.False(t, hasDefault)
}
