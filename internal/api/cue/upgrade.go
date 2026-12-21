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
	"bytes"
	"fmt"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/mod/modfile"
	"cuelang.org/go/tools/fix"
	"github.com/sirupsen/logrus"
	"golang.org/x/mod/semver"
)

// upgradeLabel is the field holding the expression to parse again in the source given to the parser.
const upgradeLabel = "_upgradedSchema"

// changedMeaningComment starts the comment that fix.File adds where its rewrite changes the meaning of the file.
var changedMeaningComment = []byte("TODO(cue-fix)")

// UpgradeInstance returns a copy of the instance, and of the instances it imports, with their files rewritten for
// SchemaLanguageVersion, the way `cue mod upgrade` does: each file is rewritten from its own language version, with its
// own experiments. The instance itself isn't changed. Building the copy gives the value to export for a served schema.
//
// Exporting the instance for SchemaLanguageVersion isn't enough: the export keeps the syntax of the files, whose
// meaning can change in this version, and inlines the imported instances, which can be written for other versions.
func UpgradeInstance(inst *build.Instance) (*build.Instance, error) {
	return NewInstanceUpgrader().Upgrade(inst)
}

// InstanceUpgrader upgrades instances like UpgradeInstance. It upgrades once an instance imported by several of them,
// like a package shared by the plugins, and gives the same copy to each of them.
type InstanceUpgrader struct {
	upgraded map[*build.Instance]*build.Instance
}

func NewInstanceUpgrader() *InstanceUpgrader {
	return &InstanceUpgrader{upgraded: map[*build.Instance]*build.Instance{}}
}

// Upgrade returns the upgraded copy of the instance, like UpgradeInstance.
func (u *InstanceUpgrader) Upgrade(inst *build.Instance) (*build.Instance, error) {
	if upgraded, ok := u.upgraded[inst]; ok {
		return upgraded, nil
	}
	upgraded := *inst
	upgraded.Files = make([]*ast.File, 0, len(inst.Files))
	for _, f := range inst.Files {
		uf, err := upgradeFile(f)
		if err != nil {
			return nil, err
		}
		upgraded.Files = append(upgraded.Files, uf)
	}
	upgraded.Imports = make([]*build.Instance, 0, len(inst.Imports))
	for _, imp := range inst.Imports {
		ui, err := u.Upgrade(imp)
		if err != nil {
			return nil, err
		}
		upgraded.Imports = append(upgraded.Imports, ui)
	}
	// the syntax of a value is exported for the language version of the module of its instance
	if inst.ModuleFile != nil {
		moduleFile := *inst.ModuleFile
		moduleFile.Language = &modfile.Language{Version: SchemaLanguageVersion}
		upgraded.ModuleFile = &moduleFile
	}
	// The plugins without a CUE module have no module file to set the version their copy is exported for.
	// SetTargetLanguageVersion is documented by CUE as an internal API that may change without notice: check it when
	// upgrading CUE. Without it, the tests of plugin/schema for the plugins without a CUE module fail.
	upgraded.SetTargetLanguageVersion(SchemaLanguageVersion)
	u.upgraded[inst] = &upgraded
	return &upgraded, nil
}

// upgradeFile returns the file rewritten for SchemaLanguageVersion. The file itself isn't changed.
func upgradeFile(f *ast.File) (*ast.File, error) {
	version := f.Pos().LanguageVersion()
	if version == "" {
		version = LegacyLanguageVersion
	}
	if semver.Compare(version, SchemaLanguageVersion) >= 0 {
		// CUE changes the language only in its minor versions: a file of a patch version of SchemaLanguageVersion, like
		// the v0.18.1 written by `cue mod init` with CUE v0.18.1, is written for SchemaLanguageVersion. A pre-release of
		// SchemaLanguageVersion is older than it and is rewritten below.
		if semver.MajorMinor(version) != semver.MajorMinor(SchemaLanguageVersion) {
			return nil, fmt.Errorf("%s: the CUE language version %s is more recent than the version of the served schemas %s", f.Filename, version, SchemaLanguageVersion)
		}
		return f, nil
	}
	src, err := format.Node(f)
	if err != nil {
		return nil, fmt.Errorf("%s: could not format the file to upgrade: %w", f.Filename, err)
	}
	// fix.File changes the file it is given: it is given a copy, parsed again for the version of the file
	fixed, err := parser.ParseFile(f.Filename, src, parser.Version(version), parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%s: could not parse the file to upgrade: %w", f.Filename, err)
	}
	upgradedSrc, err := fixFile(fixed, version)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Filename, err)
	}
	if bytes.Count(upgradedSrc, changedMeaningComment) > bytes.Count(src, changedMeaningComment) {
		logrus.Debugf("%s: the rewrite for the CUE language version %s changed the meaning of the file, where `cue mod upgrade` adds a %s comment: its served schema can differ from the validation of the server", f.Filename, SchemaLanguageVersion, changedMeaningComment)
	}
	upgraded, err := parser.ParseFile(f.Filename, upgradedSrc, parser.Version(SchemaLanguageVersion), parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%s: could not parse the upgraded file: %w", f.Filename, err)
	}
	return upgraded, nil
}

// fixFile rewrites the file, written for the language version `version`, for SchemaLanguageVersion and formats it.
func fixFile(f *ast.File, version string) (result []byte, err error) {
	// fix.File panics when it can't rewrite the file
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("could not upgrade the file from the CUE language version %s: %v", version, r)
		}
	}()
	fixed := fix.File(f, fix.UpgradeVersion(SchemaLanguageVersion))
	removeVersionAttribute(fixed)
	result, err = format.Node(fixed)
	if err != nil {
		return nil, fmt.Errorf("could not format the upgraded file: %w", err)
	}
	return result, nil
}

// ParseExpr parses again for SchemaLanguageVersion the expression exported from an upgraded instance. The semantics of
// a CUE node depend on the language version of the file it was parsed from, and the nodes created by the export, like
// `__closeAll`, have none: without it, they couldn't be composed with the other schemas.
func ParseExpr(expr ast.Expr) (ast.Expr, error) {
	src, err := format.Node(&ast.File{Decls: append(builtinImports(expr), &ast.Field{Label: ast.NewIdent(upgradeLabel), Value: expr})})
	if err != nil {
		return nil, fmt.Errorf("could not format the schema: %w", err)
	}
	f, err := parser.ParseFile("schema.cue", src, parser.Version(SchemaLanguageVersion), parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("could not parse the schema: %w", err)
	}
	for _, decl := range f.Decls {
		if field, ok := decl.(*ast.Field); ok {
			if name, _, _ := ast.LabelName(field.Label); name == upgradeLabel {
				return field.Value, nil
			}
		}
	}
	return nil, fmt.Errorf("could not find the parsed schema")
}

// builtinImports returns the imports of the builtin packages referenced by expr.
// An exported expression references them through identifiers bound to their import, which its source must declare
// under the name of each identifier: the files of an instance can import the same package under different names. The
// export gives a different name to each package, even when the files bind the same name to different packages.
func builtinImports(expr ast.Expr) []ast.Decl {
	var imports []ast.Decl
	imported := map[string]bool{}
	ast.Walk(expr, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if spec, ok := id.Node.(*ast.ImportSpec); ok && !imported[id.Name] {
				imported[id.Name] = true
				imports = append(imports, &ast.ImportDecl{Specs: []*ast.ImportSpec{{Name: ast.NewIdent(id.Name), Path: spec.Path}}})
			}
		}
		return true
	}, nil)
	return imports
}

// removeVersionAttribute removes the @version attribute of the file, which fix.File keeps: it would override the
// version the upgraded file is parsed for, and reject the syntax that the rewrites introduce.
func removeVersionAttribute(f *ast.File) {
	decls := f.Decls[:0]
	for _, decl := range f.Decls {
		if attr, ok := decl.(*ast.Attribute); ok {
			if key, _ := attr.Split(); key == "version" {
				continue
			}
		}
		decls = append(decls, decl)
	}
	f.Decls = decls
}
