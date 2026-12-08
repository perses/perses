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

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/tools/fix"
	"golang.org/x/mod/semver"
)

// upgradeLabel is the field holding the expression to upgrade in the source given to the parser.
const upgradeLabel = "_upgradedSchema"

// InstanceLanguageVersion returns the language version of the files of the instance: the version of its CUE module,
// the @version attribute of a file outside a module, or the fallback version given to the loader.
// It returns LegacyLanguageVersion when the files don't carry any.
func InstanceLanguageVersion(inst *build.Instance) (string, error) {
	version := ""
	for _, f := range inst.Files {
		v := f.Pos().LanguageVersion()
		if v == "" {
			continue
		}
		if version != "" && v != version {
			return "", fmt.Errorf("the files of %q declare different CUE language versions: %s and %s", inst.Dir, version, v)
		}
		version = v
	}
	if version == "" {
		return LegacyLanguageVersion, nil
	}
	return version, nil
}

// UpgradeExpr rewrites expr, exported from a schema written for the CUE language version `version`, for
// SchemaLanguageVersion. It applies the rewrites of `cue mod upgrade`, like adding `...` to the definitions embedded
// next to other fields, which the strict embedding of the language v0.18.0 would otherwise close.
//
// The exported syntax keeps the meaning of the language version it is written for: exporting a schema for a more recent
// version doesn't rewrite it. And the semantics of a CUE node depend on the language version of the file it was parsed
// from, not on the one of the instance it is built in. The result is then always parsed for SchemaLanguageVersion, even
// when expr is already written for it, so it can be composed with the other upgraded schemas.
func UpgradeExpr(expr ast.Expr, version string) (ast.Expr, error) {
	if semver.Compare(version, SchemaLanguageVersion) > 0 {
		return nil, fmt.Errorf("the CUE language version %s is more recent than the version of the served schemas %s", version, SchemaLanguageVersion)
	}
	src, err := format.Node(&ast.File{Decls: append(builtinImports(expr), &ast.Field{Label: ast.NewIdent(upgradeLabel), Value: expr})})
	if err != nil {
		return nil, fmt.Errorf("could not format the schema to upgrade: %w", err)
	}
	if version != SchemaLanguageVersion {
		if src, err = fixSource(src, version); err != nil {
			return nil, err
		}
	}
	f, err := parser.ParseFile("schema.cue", src, parser.Version(SchemaLanguageVersion), parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("could not parse the upgraded schema: %w", err)
	}
	for _, decl := range f.Decls {
		if field, ok := decl.(*ast.Field); ok {
			if name, _, _ := ast.LabelName(field.Label); name == upgradeLabel {
				return field.Value, nil
			}
		}
	}
	return nil, fmt.Errorf("could not find the upgraded schema")
}

// builtinImports returns the imports of the builtin packages referenced by expr.
// An exported expression references them through identifiers bound to their import, which its source must declare.
func builtinImports(expr ast.Expr) []ast.Decl {
	var imports []ast.Decl
	imported := map[string]bool{}
	ast.Walk(expr, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if spec, ok := id.Node.(*ast.ImportSpec); ok && !imported[spec.Path.Value] {
				imported[spec.Path.Value] = true
				imports = append(imports, &ast.ImportDecl{Specs: []*ast.ImportSpec{{Name: spec.Name, Path: spec.Path}}})
			}
		}
		return true
	}, nil)
	return imports
}

// fixSource rewrites src, written for the language version `version`, for SchemaLanguageVersion.
func fixSource(src []byte, version string) (result []byte, err error) {
	f, err := parser.ParseFile("schema.cue", src, parser.Version(version), parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("could not parse the schema to upgrade: %w", err)
	}
	// fix.File panics when it can't rewrite the file
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("could not upgrade the schema from the CUE language version %s: %v", version, r)
		}
	}()
	result, err = format.Node(fix.File(f, fix.UpgradeVersion(SchemaLanguageVersion)))
	if err != nil {
		return nil, fmt.Errorf("could not format the upgraded schema: %w", err)
	}
	return result, nil
}
