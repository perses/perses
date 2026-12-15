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
	"maps"
	"os"
	"path/filepath"
	"slices"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/token"

	apiCue "github.com/perses/perses/internal/api/cue"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/spec/go/common"
	"github.com/perses/spec/go/dashboard"
	specPlugin "github.com/perses/spec/go/plugin"
	"github.com/sirupsen/logrus"
)

const (
	dashboardDefinitionName = "#Dashboard"
)

var (
	// cue Selectors
	// definitions
	dashboardDefSelector = cue.Def("#Dashboard")
	// hidden
	metadataHidSelector         = cue.Hid("_Metadata_0", "_")
	annotationsSpecHidSelector  = cue.Hid("_AnnotationSpec_0", "_")
	querySpecHidSelector        = cue.Hid("_QuerySpec_0", "_")
	datasourceSpecHidSelector   = cue.Hid("_Spec_1", "_")
	panelSpecHidSelector        = cue.Hid("_PanelSpec_0", "_")
	variableSpecHidSelector     = cue.Hid("_Variable_0", "_")
	layoutHidSelector           = cue.Hid("_Layout_0", "_")
	projMetadataHidSelector     = cue.Hid("_ProjectMetadata_0", "_")
	projMetadataWrapHidSelector = cue.Hid("_ProjectMetadataWrapper_0", "_")
	listSpecHidSelector         = cue.Hid("_ListSpec_0", "_")
	listVariableSpecSelector    = cue.Hid("_ListVariableSpec_0", "_")
	textSpecHidSelector         = cue.Hid("_TextSpec_0", "_")
	textVariableSpecSelector    = cue.Hid("_TextVariableSpec_0", "_")
	// string
	pluginSelector = cue.Str("plugin")
	specSelector   = cue.Str("spec")
)

var dashboardCueValidationOptions = []cue.Option{
	cue.InlineImports(true),
	cue.Attributes(true),
	cue.Definitions(true),
	cue.Hidden(false),
}

var (
	serverManagedMetadataStructs = []string{metadataHidSelector.String(), projMetadataHidSelector.String()}
	serverManagedMetadataFields  = []string{"createdAt", "updatedAt", "version"}

	listVariableSpecStructs            = []string{listSpecHidSelector.String(), listVariableSpecSelector.String()}
	listVariableSpecDefaultFalseFields = []string{"allowAllValue", "allowMultiple"}
)

func dashboardToCue(ctx *cue.Context) (cue.Value, error) {
	// load dashboard
	encoded := ctx.EncodeType(v1.Dashboard{})
	if encoded.Err() != nil {
		return cue.Value{}, fmt.Errorf("encoding %s: %w", dashboardDefinitionName, encoded.Err())
	}

	encoded, err := apiCue.RemoveEmptyStringField(ctx, encoded)
	if err != nil {
		return cue.Value{}, fmt.Errorf("failed to remove empty fields from dashboard schema: %w", err)
	}

	// createdAt, updatedAt and version are set by the server: user-provided dashboards don't need them
	encoded, _, err = apiCue.MakeFieldsOptional(ctx, encoded, serverManagedMetadataStructs, serverManagedMetadataFields)
	if err != nil {
		return cue.Value{}, fmt.Errorf("failed to make server-managed metadata fields optional in dashboard schema: %w", err)
	}

	// grab _Metadata_0 and _ProjectMetadataWrapper_0 before wrapping the schema in #Dashboard:
	// values selected from within a definition are closed, so two of them can't be unified into one struct.
	metadata := encoded.LookupPath(cue.MakePath(metadataHidSelector))
	if metadata.Err() != nil {
		return cue.Value{}, fmt.Errorf("could not lookup Metadata schema: %w", metadata.Err())
	}
	projMetadataWrapper := encoded.LookupPath(cue.MakePath(projMetadataWrapHidSelector))
	if projMetadataWrapper.Err() != nil {
		return cue.Value{}, fmt.Errorf("could not lookup ProjectMetadataWrapper schema: %w", projMetadataWrapper.Err())
	}

	// injecting the _Metadata_0 and _ProjectMetadataWrapper_0 directly into _ProjectMetadata_0
	// this is done to avoid the inline union issue during `cue vet`
	encoded = encoded.FillPath(cue.MakePath(projMetadataHidSelector), metadata)
	encoded = encoded.FillPath(cue.MakePath(projMetadataHidSelector), projMetadataWrapper)

	expr, err := apiCue.ValueToASTExpr(encoded)
	if err != nil {
		return cue.Value{}, fmt.Errorf("could not cast CUE value to AST expr: %w", err)
	}

	// only doing this so that the entire CUE will be wrapped in a #Dashboard definition
	decls := &ast.Field{
		Label: ast.NewIdent(dashboardDefinitionName),
		Value: expr,
	}

	final := ctx.BuildExpr(&ast.StructLit{Elts: []ast.Decl{decls}})
	if final.Err() != nil {
		return cue.Value{}, fmt.Errorf("building schema value: %w", final.Err())
	}

	// fill the missing LayoutSpec
	// for now the only option is GridLayoutSpec
	gridLayoutSpec := ctx.EncodeType(dashboard.GridLayoutSpec{})
	if err := gridLayoutSpec.Err(); err != nil {
		return cue.Value{}, fmt.Errorf("could not build grid layout spec schema: %w", err)
	}
	final = final.FillPath(cue.MakePath(dashboardDefSelector, layoutHidSelector), layoutExpr)

	if validateErr := final.Validate(dashboardCueValidationOptions...); validateErr != nil {
		// retrieve the full error detail to provide better insights to the end user:
		ex, errOs := os.Executable()
		if errOs != nil {
			logrus.WithError(errOs).Error("Error retrieving exec path to build CUE error detail")
		}
		fullErrStr := errors.Details(validateErr, &errors.Config{Cwd: filepath.Dir(ex)})
		logrus.Debug(fullErrStr)

		return cue.Value{}, fmt.Errorf("failed to validate dashboard schema: %s", fullErrStr)
	}
	return final, nil
}

// tabLayoutSpecSchema and tabItemSchema mirror dashboard.TabLayoutSpec and dashboard.TabItem for the schema generation.
// EncodeType encodes a type implementing json.Marshaler as `_`, and dashboard.TabItem does, so the tabs would
// not be validated. Layouts is a []dashboard.Layout to be restricted to grids like before.
type tabLayoutSpecSchema struct {
	Tabs       []tabItemSchema `json:"tabs"`
	DefaultTab *string         `json:"defaultTab,omitempty"`
}

type tabItemSchema struct {
	Name    string             `json:"name"`
	Display *common.Display    `json:"display,omitempty"`
	Layouts []dashboard.Layout `json:"layouts"`
}

// layoutToCueExpr binds each layout kind to its spec, as the Go Layout type declares the spec as `any`.
func layoutToCueExpr(ctx *cue.Context) (ast.Expr, error) {
	gridLayoutSpec := ctx.EncodeType(dashboard.GridLayoutSpec{})
	if err := gridLayoutSpec.Err(); err != nil {
		return nil, fmt.Errorf("could not build grid layout spec schema: %w", err)
	}
	gridLayout := ctx.CompileString(fmt.Sprintf("{kind: %q}", dashboard.KindGridLayout)).FillPath(cue.MakePath(specSelector), gridLayoutSpec)
	if err := gridLayout.Err(); err != nil {
		return nil, fmt.Errorf("could not build grid layout schema: %w", err)
	}

	tabLayoutSpec := ctx.EncodeType(tabLayoutSpecSchema{})
	if err := tabLayoutSpec.Err(); err != nil {
		return nil, fmt.Errorf("could not build tabs layout spec schema: %w", err)
	}
	tabLayoutSpec = tabLayoutSpec.FillPath(cue.MakePath(layoutHidSelector), gridLayout)
	tabsLayout := ctx.CompileString(fmt.Sprintf("{kind: %q}", dashboard.KindTabLayout)).FillPath(cue.MakePath(specSelector), tabLayoutSpec)
	if err := tabsLayout.Err(); err != nil {
		return nil, fmt.Errorf("could not build tabs layout schema: %w", err)
	}

	gridLayoutExpr, err := apiCue.ValueToASTExpr(gridLayout)
	if err != nil {
		return nil, fmt.Errorf("could not process grid layout schema: %w", err)
	}
	tabsLayoutExpr, err := apiCue.ValueToASTExpr(tabsLayout)
	if err != nil {
		return nil, fmt.Errorf("could not process tabs layout schema: %w", err)
	}
	return &ast.BinaryExpr{Op: token.OR, X: gridLayoutExpr, Y: tabsLayoutExpr}, nil
}

func generateDashboardCueValue(ctx *cue.Context, plugins map[specPlugin.Kind]schemaDisjunction) (cue.Value, error) {
	dashSpec, err := dashboardToCue(ctx)
	if err != nil {
		return cue.Value{}, fmt.Errorf("unable to load dashboard schema: %w", err)
	}

	// The plugin disjunctions are set in #Dashboard through a patch compiled from the AST, rather than with
	// FillPath: the references of the disjunctions to the plugin definitions (e.g. `#Plugin_Panel_X.spec`) are then
	// kept as references in the exported schema, instead of being replaced by the plugin schemas.
	// declare the plugin definitions at the root, next to #Dashboard, so that the plugin disjunctions can reference them
	var definitions []ast.Decl
	for _, kind := range slices.Sorted(maps.Keys(plugins)) {
		definitions = append(definitions, plugins[kind].definitions...)
	}
	var dashboardFields []ast.Decl
	// The hidden labels compiled by BuildExpr belong to the anonymous package "_", like the hidden selectors.
	setPlugins := func(structSelector cue.Selector, field cue.Selector, expr ast.Expr) {
		dashboardFields = append(dashboardFields, &ast.Field{
			Label: ast.NewIdent(structSelector.String()),
			Value: &ast.StructLit{Elts: []ast.Decl{&ast.Field{Label: ast.NewIdent(field.String()), Value: expr}}},
		})
	}

	// unify with panel plugins
	if panels, ok := plugins[specPlugin.KindPanel]; ok {
		setPlugins(panelSpecHidSelector, pluginSelector, panels.expr)
	}

	// unify with datasource plugins
	if datasources, ok := plugins[specPlugin.KindDatasource]; ok {
		setPlugins(datasourceSpecHidSelector, pluginSelector, datasources.expr)
	}

	// unify with query plugins
	if queries, ok := plugins[specPlugin.KindQuery]; ok {
		setPlugins(querySpecHidSelector, pluginSelector, queries.expr)
	}

	// unify with annotation plugins
	if annotations, ok := plugins[specPlugin.KindAnnotation]; ok {
		setPlugins(annotationsSpecHidSelector, pluginSelector, annotations.expr)
	}

	if variables, ok := plugins[specPlugin.KindVariable]; ok {
		// load TextVariableSpec and ListVariableSpec
		textVarSpec := ctx.EncodeType(dashboard.TextVariableSpec{})
		if textVarSpec.Err() != nil {
			return cue.Value{}, fmt.Errorf("could not encode TextVariableSpec: %w", textVarSpec.Err())
		}

		// rename _Display_0 to _Display_TextSpec_0 to avoid name collision
		// resulting in the `incomplete value` during cue vet
		textVarSpec = apiCue.RenameDefinition(ctx, textVarSpec, "_Display_0", "_Display_TextSpec_0")

		listVarSpec := ctx.EncodeType(dashboard.ListVariableSpec{})
		if listVarSpec.Err() != nil {
			return cue.Value{}, fmt.Errorf("could not encode ListVariableSpec: %w", listVarSpec.Err())
		}

		// rename _Display_0 to _Display_ListSpec_0 to avoid name collision
		// resulting in the `incomplete value` during cue vet
		listVarSpec = apiCue.RenameDefinition(ctx, listVarSpec, "_Display_0", "_Display_ListSpec_0")

		// grab _ListSpec_0 and inject it into _ListVariableSpec_0
		// this is done to avoid the incomplete value error during cue vet
		// cue vet has trouble working with embedded fields
		listSpec := listVarSpec.LookupPath(cue.MakePath(listSpecHidSelector))
		if listSpec.Err() != nil {
			return cue.Value{}, fmt.Errorf("could not lookup ListSpec schema: %w", listSpec.Err())
		}

		listVarSpec = listVarSpec.FillPath(cue.MakePath(listVariableSpecSelector), listSpec)
		listVarSpec, err = apiCue.RemoveEmptyStringField(ctx, listVarSpec)
		if err != nil {
			return cue.Value{}, fmt.Errorf("failed to remove empty fields from ListVariable schema: %w", err)
		}

		// allowAllValue and allowMultiple are plain bools in Go: when omitted, Perses reads them as false
		listVarSpec, _, err = apiCue.SetFieldsDefault(ctx, listVarSpec, listVariableSpecStructs, listVariableSpecDefaultFalseFields, ast.NewBool(false))
		if err != nil {
			return cue.Value{}, fmt.Errorf("failed to set default values in ListVariable schema: %w", err)
		}

		// grab _TextSpec_0 and inject it into _TextVariableSpec_0
		// this is done to avoid the incomplete value error during cue vet
		// cue vet has trouble working with embedded fields
		textSpec := textVarSpec.LookupPath(cue.MakePath(textSpecHidSelector))
		if textSpec.Err() != nil {
			return cue.Value{}, fmt.Errorf("could not lookup TextSpec schema: %w", textSpec.Err())
		}

		textVarSpec = textVarSpec.FillPath(cue.MakePath(textVariableSpecSelector), textSpec)
		textVarSpec, err = apiCue.RemoveEmptyStringField(ctx, textVarSpec)
		if err != nil {
			return cue.Value{}, fmt.Errorf("failed to remove empty fields from TextVariable schema: %w", err)
		}

		textVarSpecExpr, err := apiCue.ValueToASTExpr(textVarSpec)
		if err != nil {
			return cue.Value{}, fmt.Errorf("could not process text variable spec schema: %w", err)
		}
		listVarSpecExpr, err := apiCue.ValueToASTExpr(listVarSpec)
		if err != nil {
			return cue.Value{}, fmt.Errorf("could not process list variable spec schema: %w", err)
		}

		// plugins only present in ListVariable.
		// They are added to the AST because the disjunction references the plugin definitions declared at the root.
		if err := setStructField(listVarSpecExpr, listVariableSpecSelector.String(), pluginSelector.String(), variables.expr); err != nil {
			return cue.Value{}, fmt.Errorf("could not add variable plugins to list variable spec schema: %w", err)
		}

		completeVarSpecExpr := &ast.BinaryExpr{
			Op: token.OR,
			X:  textVarSpecExpr,
			Y:  listVarSpecExpr,
		}

		// unify the variable spec with the dashboard schema
		setPlugins(variableSpecHidSelector, specSelector, completeVarSpecExpr)
	}

	result := dashSpec
	// #Dashboard comes first, so that it is still exported before the plugin definitions.
	var patch []ast.Decl
	if len(dashboardFields) > 0 {
		patch = append(patch, &ast.Field{Label: ast.NewIdent(dashboardDefinitionName), Value: &ast.StructLit{Elts: dashboardFields}})
	}
	patch = append(patch, definitions...)
	if len(patch) > 0 {
		pluginPatch := ctx.BuildExpr(&ast.StructLit{Elts: patch})
		if err := pluginPatch.Err(); err != nil {
			return cue.Value{}, fmt.Errorf("could not build plugin schemas: %w", err)
		}
		result = result.Unify(pluginPatch)
	}

	if err := result.Err(); err != nil {
		return cue.Value{}, fmt.Errorf("could not build dashboard schema with plugins: %w", err)
	}
	return result, nil
}

// setStructField sets `field: value` in the struct declared by the field `structLabel` of the struct expr,
// replacing the value of the field if it already exists.
func setStructField(expr ast.Expr, structLabel string, field string, value ast.Expr) error {
	st, ok := expr.(*ast.StructLit)
	if !ok {
		return fmt.Errorf("unexpected AST expr type %T", expr)
	}
	for _, decl := range st.Elts {
		f, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		if name, _, err := ast.LabelName(f.Label); err != nil || name != structLabel {
			continue
		}
		target, ok := f.Value.(*ast.StructLit)
		if !ok {
			return fmt.Errorf("unexpected AST expr type %T for %s", f.Value, structLabel)
		}
		for _, elt := range target.Elts {
			if existing, ok := elt.(*ast.Field); ok {
				if name, _, err := ast.LabelName(existing.Label); err == nil && name == field {
					existing.Value = value
					return nil
				}
			}
		}
		target.Elts = append(target.Elts, &ast.Field{Label: ast.NewIdent(field), Value: value})
		return nil
	}
	return fmt.Errorf("%s not found", structLabel)
}
