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
	"fmt"
	"slices"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/ast/astutil"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/token"
	"cuelang.org/go/mod/modfile"
	"github.com/sirupsen/logrus"
)

// Helper function to cast ast.Node into ast.Expr
// Needed because ast.Node does not have to strictly implement ast.Expr interface
func astNodeToAstExpr(node ast.Node) (ast.Expr, error) {
	var result ast.Expr
	switch n := node.(type) {
	case ast.Expr:
		result = n
	// handling *ast.File
	case *ast.File:
		// elts is the list of ast.File declarations needed to construct the new ast.Expr
		// name mirrors the ast.StructLit field it is used by
		var elts []ast.Decl
		for _, declr := range n.Decls {
			switch declr.(type) {
			case *ast.Package, *ast.ImportDecl:
				continue
			default:
				elts = append(elts, declr)
			}
		}
		result = &ast.StructLit{Elts: elts}
	default:
		return result, fmt.Errorf("unexpected ast.Node type %T", node)
	}
	return result, nil
}

func ValueToASTExpr(v cue.Value) (ast.Expr, error) {
	node := v.Syntax(
		cue.InlineImports(true),
		cue.All(),
		cue.Definitions(true),
	)

	expr, err := astNodeToAstExpr(node)
	if err != nil {
		return nil, fmt.Errorf("could not cast AST node to AST expr: %w", err)
	}
	return expr, nil
}

// SchemaLanguageVersion is the CUE language version of the schemas served by Perses. The plugin schemas written for an
// older version are upgraded to it with UpgradeInstance before they are composed.
//
// It is the first version of the minor version of the CUE library, not the version of the library: the served schemas
// declare it with a @version attribute, which CUE rejects when it is more recent than its own version. CUE changes the
// language only in its minor versions, so a patch release of the library doesn't change it, and the served schemas can
// be validated with any CUE of this minor version or more recent.
const SchemaLanguageVersion = "v0.18.0"

// LegacyLanguageVersion is the language version of the plugin schemas that don't declare one, and of the schemas served
// by the servers before Perses declared their language version. Without a language version, CUE would evaluate them
// for its own version: from v0.18.0, the strict embedding rejects the fields declared next to an embedded definition,
// like `query` in `{#Selector, query: string}`.
const LegacyLanguageVersion = "v0.17.1"

// Marshal exports the value as the CUE source of a schema served by Perses.
// The source declares SchemaLanguageVersion, so that it is evaluated the same way whatever the version of CUE used.
func Marshal(v cue.Value) ([]byte, error) {
	v, err := atSchemaLanguageVersion(v)
	if err != nil {
		return nil, err
	}
	// generate expr
	node := v.Syntax(
		cue.InlineImports(true),
		cue.All(),
		cue.Hidden(false),
	)

	// postprocess node to remove comments that break the file
	postprocessSchemaASTNode(node)
	// format CUE expr
	data, err := format.Node(node, format.Simplify())
	if err != nil {
		return nil, fmt.Errorf("could not format CUE value: %w", err)
	}
	return append(fmt.Appendf(nil, "@version(%q)\n\n", SchemaLanguageVersion), data...), nil
}

// atSchemaLanguageVersion returns v as a value of an instance declaring SchemaLanguageVersion.
// The syntax of a value is exported for the language version of its instance, and for the latest one supported by the
// CUE library when it has none, like a value composed from several schemas. The latest version can be more recent than
// the version declared by Marshal, and write a syntax that this version rejects.
func atSchemaLanguageVersion(v cue.Value) (cue.Value, error) {
	inst := build.NewContext().NewInstance("", nil)
	inst.ModuleFile = &modfile.File{Language: &modfile.Language{Version: SchemaLanguageVersion}}
	if err := inst.AddSyntax(&ast.File{Decls: []ast.Decl{&ast.Field{Label: ast.NewIdent("value"), Value: ast.NewStruct()}}}); err != nil {
		return cue.Value{}, fmt.Errorf("could not create the schema instance: %w", err)
	}
	root := cuecontext.New().BuildInstance(inst)
	if root.Err() != nil {
		return cue.Value{}, fmt.Errorf("could not build the schema instance: %w", root.Err())
	}
	// the result of Unify has the parent of its receiver, which links it to the instance
	return root.LookupPath(cue.MakePath(cue.Str("value"))).Unify(v), nil
}

func postprocessSchemaASTNode(n ast.Node) {
	astutil.Apply(n, removeExplicitErrorComments, nil)
}

// RemoveEmptyStringField removes any struct field whose label is the empty string literal "".
// This is a workaround to mitigate issues with cue vet.
func RemoveEmptyStringField(ctx *cue.Context, val cue.Value) (cue.Value, error) {
	node := val.Syntax()

	ast.Walk(node, func(n ast.Node) bool {
		if st, ok := n.(*ast.StructLit); ok {
			var newDecls []ast.Decl
			for _, decl := range st.Elts {
				if f, ok := decl.(*ast.Field); ok {
					if lit, ok := f.Label.(*ast.BasicLit); ok && lit.Value == `""` {
						continue
					}
				}
				newDecls = append(newDecls, decl)
			}
			st.Elts = newDecls
		}
		return true
	}, nil)

	expr, err := astNodeToAstExpr(node)
	if err != nil {
		return cue.Value{}, fmt.Errorf("unexpected AST node type %T: %w", node, err)
	}
	return ctx.BuildExpr(expr), nil
}

// MakeFieldsOptional marks the given fields as optional (`field?:`) in every struct
// whose field label is one of structLabels (e.g. "_Metadata_0").
// It returns the number of fields made optional.
func MakeFieldsOptional(ctx *cue.Context, val cue.Value, structLabels []string, fields []string) (cue.Value, int, error) {
	return updateFields(ctx, val, structLabels, fields, func(f *ast.Field) {
		f.Constraint = token.OPTION
	})
}

// SetFieldsDefault adds a default value to the given fields (`field: <type> | *<defaultValue>`) in every struct
// whose field label is one of structLabels (e.g. "_ListSpec_0"), so that the fields can be omitted.
// It returns the number of fields updated.
func SetFieldsDefault(ctx *cue.Context, val cue.Value, structLabels []string, fields []string, defaultValue ast.Expr) (cue.Value, int, error) {
	return updateFields(ctx, val, structLabels, fields, func(f *ast.Field) {
		f.Value = ast.NewBinExpr(token.OR, f.Value, &ast.UnaryExpr{Op: token.MUL, X: defaultValue})
	})
}

// updateFields applies update to the given fields in every struct whose field label is one of structLabels.
// It returns the number of fields updated.
func updateFields(ctx *cue.Context, val cue.Value, structLabels []string, fields []string, update func(f *ast.Field)) (cue.Value, int, error) {
	node := val.Syntax()
	changed := 0

	ast.Walk(node, func(n ast.Node) bool {
		parent, ok := n.(*ast.Field)
		if !ok {
			return true
		}
		if name, _, err := ast.LabelName(parent.Label); err != nil || !slices.Contains(structLabels, name) {
			return true
		}
		st, ok := parent.Value.(*ast.StructLit)
		if !ok {
			return true
		}
		for _, decl := range st.Elts {
			if f, ok := decl.(*ast.Field); ok {
				if name, _, err := ast.LabelName(f.Label); err == nil && slices.Contains(fields, name) {
					update(f)
					changed++
				}
			}
		}
		return true
	}, nil)

	expr, err := astNodeToAstExpr(node)
	if err != nil {
		return cue.Value{}, 0, fmt.Errorf("unexpected AST node type %T: %w", node, err)
	}
	return ctx.BuildExpr(expr), changed, nil
}

// RenameDefinition renames all AST identifiers matching oldName to newName within value.
func RenameDefinition(ctx *cue.Context, value cue.Value, oldName, newName string) cue.Value {
	node := value.Syntax(
		cue.InlineImports(true),
		cue.All(),
		cue.Hidden(false),
	)

	ast.Walk(node, func(n ast.Node) bool {
		if x, ok := n.(*ast.Ident); ok && x.Name == oldName {
			x.Name = newName
		}
		return true
	}, nil)

	expr, err := astNodeToAstExpr(node)
	if err != nil {
		logrus.WithError(err).Error("unable to rename CUE definition")
		return value
	}
	return ctx.BuildExpr(expr)
}

// removes the "// explicit error (_|_ literal) in source" along with any new lines / whitespaces left after the cleanup
func removeExplicitErrorComments(c astutil.Cursor) bool {
	node := c.Node()
	groups := ast.Comments(node)
	filtered := groups[:0]
	for _, cg := range groups {
		newList := cg.List[:0]
		for _, c := range cg.List {
			if c.Text != "// explicit error (_|_ literal) in source" {
				newList = append(newList, c)
			}
		}
		cg.List = newList
		// Only keep the group if it still has comments
		if len(cg.List) > 0 {
			filtered = append(filtered, cg)
		}
	}
	ast.SetComments(node, filtered)
	return true
}
