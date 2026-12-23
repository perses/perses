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

package dashboard

import (
	"fmt"
	"time"

	"github.com/perses/perses/go-sdk/annotation"
	"github.com/perses/perses/go-sdk/datasource"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/perses/go-sdk/tab"
	"github.com/perses/perses/go-sdk/variable"
	variablegroup "github.com/perses/perses/go-sdk/variable-group"
	"github.com/perses/spec/go/common"
	"github.com/perses/spec/go/dashboard"
	datasourceSpec "github.com/perses/spec/go/datasource"
)

// buildCollapsedSpec is building a grid layout collapse spec respecting the same default value as Cue SDK
func buildCollapsedSpec(isCollapsed *bool) *dashboard.GridLayoutCollapse {
	if isCollapsed == nil {
		return nil // to have consistent default with Cue SDK
	}
	return &dashboard.GridLayoutCollapse{Open: !*isCollapsed}
}

type GridItem struct {
	X, Y, W, H int
}

func Name(name string) Option {
	return func(builder *Builder) error {
		if err := common.ValidateID(name); err != nil {
			if builder.Dashboard.Spec.Display == nil {
				builder.Dashboard.Spec.Display = &common.Display{}
			}
			builder.Dashboard.Spec.Display.Name = name
		} else {
			builder.Dashboard.Metadata.Name = name
		}
		return nil
	}
}

func Description(description string) Option {
	return func(builder *Builder) error {
		if err := common.ValidateDescription(description); err != nil {
			if builder.Dashboard.Spec.Display == nil {
				builder.Dashboard.Spec.Display = &common.Display{}
			}
			builder.Dashboard.Spec.Display.Description = description
		}
		return nil
	}
}

func ProjectName(name string) Option {
	return func(builder *Builder) error {
		builder.Dashboard.Metadata.Project = name
		return nil
	}
}

func RefreshIntervalAsString(duration string) Option {
	return func(builder *Builder) error {
		if _, err := common.ParseDuration(duration); err != nil {
			return fmt.Errorf("invalid refresh interval %q: %w", duration, err)
		}
		builder.Dashboard.Spec.RefreshInterval = common.DurationString(duration)
		return nil
	}
}

func RefreshInterval(seconds time.Duration) Option {
	return func(builder *Builder) error {
		builder.Dashboard.Spec.RefreshInterval = common.DurationString(common.Duration(seconds).String())
		return nil
	}
}

func DurationAsString(duration string) Option {
	return func(builder *Builder) error {
		if _, err := common.ParseDuration(duration); err != nil {
			return fmt.Errorf("invalid duration %q: %w", duration, err)
		}
		builder.Dashboard.Spec.Duration = common.DurationString(duration)
		return nil
	}
}

func Duration(seconds time.Duration) Option {
	return func(builder *Builder) error {
		builder.Dashboard.Spec.Duration = common.DurationString(common.Duration(seconds).String())
		return nil
	}
}

// Timezone sets Spec.Timezone on the dashboard.
//
// Accepted values:
//   - "" (empty): leave unset so lower-priority defaults apply
//   - "local": use the browser's local timezone
//   - any IANA timezone name (e.g. "UTC", "Europe/Paris", "America/New_York")
//
// When set, this value takes precedence over user preference, server default, and browser local
// in the timezone resolution hierarchy. See docs/concepts/timezone.md.
func Timezone(tz string) Option {
	return func(builder *Builder) error {
		if err := validateDashboardTimezone(tz); err != nil {
			return err
		}
		builder.Dashboard.Spec.Timezone = tz
		return nil
	}
}

func validateDashboardTimezone(tz string) error {
	if tz == "" || tz == "local" {
		return nil
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return nil
}

func AddPanelGroup(title string, options ...panelgroup.Option) Option {
	return func(builder *Builder) error {
		if hasTabs(builder) {
			return fmt.Errorf("cannot add panel group %q: the dashboard uses tabs, panel groups must be added inside tabs", title)
		}
		gridSpec, err := buildPanelGroup(builder, title, nil, fmt.Sprintf("%d", len(builder.Dashboard.Spec.Layouts)), options...)
		if err != nil {
			return err
		}
		builder.Dashboard.Spec.Layouts = append(builder.Dashboard.Spec.Layouts, dashboard.Layout{Kind: dashboard.KindGridLayout, Spec: gridSpec})
		return nil
	}
}

// AddCustomPanelGroup can be used for creating panel groups with custom grid positions in dashboards.
// It introduces a new API for specifying the exact layout of panels within a group.
func AddCustomPanelGroup(title string, positions []GridItem, options ...panelgroup.Option) Option {
	return func(builder *Builder) error {
		if hasTabs(builder) {
			return fmt.Errorf("cannot add panel group %q: the dashboard uses tabs, panel groups must be added inside tabs", title)
		}
		if positions == nil {
			positions = []GridItem{}
		}
		gridSpec, err := buildPanelGroup(builder, title, positions, fmt.Sprintf("%d", len(builder.Dashboard.Spec.Layouts)), options...)
		if err != nil {
			return err
		}
		builder.Dashboard.Spec.Layouts = append(builder.Dashboard.Spec.Layouts, dashboard.Layout{Kind: dashboard.KindGridLayout, Spec: gridSpec})
		return nil
	}
}

// AddTab switches the dashboard to the tabs layout, so it can't be combined with AddPanelGroup or AddCustomPanelGroup.
// The name is the tab identifier used in URLs: a valid Perses name, unique within the dashboard.
// Panel keys are "<tab index>_<panel group index>_<panel index>".
func AddTab(name string, options ...tab.Option) Option {
	return func(builder *Builder) error {
		if len(builder.Dashboard.Spec.Layouts) > 0 && !hasTabs(builder) {
			return fmt.Errorf("cannot add tab %q: the dashboard has panel groups, panel groups must be added inside tabs", name)
		}
		if err := common.ValidateID(name); err != nil {
			return fmt.Errorf("invalid tab name %q: %w", name, err)
		}
		t, err := tab.New(name, options...)
		if err != nil {
			return err
		}

		spec := dashboard.TabLayoutSpec{Tabs: []dashboard.TabItem{}}
		if hasTabs(builder) {
			if spec, err = tabsLayoutSpec(builder); err != nil {
				return fmt.Errorf("cannot add tab %q: %w", name, err)
			}
		}
		for _, existing := range spec.Tabs {
			if existing.Name == name {
				return fmt.Errorf("tab %q already exists", name)
			}
		}

		item := dashboard.TabItem{Name: name, Layouts: make([]dashboard.GridLayout, 0, len(t.PanelGroups))}
		if t.DisplayName != "" || t.Description != "" {
			item.Display = &common.Display{Name: t.DisplayName, Description: t.Description}
		}
		tabIndex := len(spec.Tabs)
		for groupIndex, group := range t.PanelGroups {
			var positions []GridItem
			if group.Positions != nil {
				positions = make([]GridItem, 0, len(group.Positions))
				for _, position := range group.Positions {
					positions = append(positions, GridItem{X: position.X, Y: position.Y, W: position.W, H: position.H})
				}
			}
			gridSpec, err := buildPanelGroup(builder, group.Title, positions, fmt.Sprintf("%d_%d", tabIndex, groupIndex), group.Options...)
			if err != nil {
				return fmt.Errorf("tab %q: %w", name, err)
			}
			item.Layouts = append(item.Layouts, dashboard.GridLayout{Kind: dashboard.KindGridLayout, Spec: gridSpec})
		}
		spec.Tabs = append(spec.Tabs, item)
		builder.Dashboard.Spec.Layouts = []dashboard.Layout{{Kind: dashboard.KindTabLayout, Spec: spec}}
		return nil
	}
}

// DefaultTab sets the tab displayed by default (the first tab otherwise). It can be set before or after AddTab.
func DefaultTab(name string) Option {
	return func(builder *Builder) error {
		builder.defaultTabName = name
		return nil
	}
}

func hasTabs(builder *Builder) bool {
	layouts := builder.Dashboard.Spec.Layouts
	return len(layouts) > 0 && layouts[0].Kind == dashboard.KindTabLayout
}

// tabsLayoutSpec accepts both a value (set by this package) and a pointer (decoded from JSON or YAML).
func tabsLayoutSpec(builder *Builder) (dashboard.TabLayoutSpec, error) {
	switch spec := builder.Dashboard.Spec.Layouts[0].Spec.(type) {
	case dashboard.TabLayoutSpec:
		return spec, nil
	case *dashboard.TabLayoutSpec:
		if spec != nil {
			return *spec, nil
		}
	}
	return dashboard.TabLayoutSpec{}, fmt.Errorf("unexpected spec type %T for the Tabs layout", builder.Dashboard.Spec.Layouts[0].Spec)
}

// resolveDefaultTab runs once all the options are applied, as DefaultTab can precede AddTab.
func resolveDefaultTab(builder *Builder) error {
	if builder.defaultTabName == "" {
		return nil
	}
	if hasTabs(builder) {
		spec, err := tabsLayoutSpec(builder)
		if err != nil {
			return fmt.Errorf("cannot set default tab %q: %w", builder.defaultTabName, err)
		}
		for _, item := range spec.Tabs {
			if item.Name == builder.defaultTabName {
				spec.DefaultTab = &item.Name
				builder.Dashboard.Spec.Layouts[0].Spec = spec
				return nil
			}
		}
	}
	return fmt.Errorf("default tab %q does not match any tab", builder.defaultTabName)
}

// buildPanelGroup registers the panels with the keys "<keyPrefix>_<panel index>" and returns the spec of their grid.
func buildPanelGroup(builder *Builder, title string, positions []GridItem, keyPrefix string, options ...panelgroup.Option) (dashboard.GridLayoutSpec, error) {
	r, err := panelgroup.New(title, options...)
	if err != nil {
		return dashboard.GridLayoutSpec{}, err
	}

	if positions == nil && (r.PanelsWidth < 1 || r.PanelsWidth > 24) {
		return dashboard.GridLayoutSpec{}, fmt.Errorf("panel group %q: panel width must be between 1 and 24, got %d", r.Title, r.PanelsWidth)
	}
	if positions != nil && len(positions) != len(r.Panels) {
		return dashboard.GridLayoutSpec{}, fmt.Errorf("number of positions (%d) must match number of panels (%d)", len(positions), len(r.Panels))
	}

	if builder.Dashboard.Spec.Layouts == nil {
		builder.Dashboard.Spec.Layouts = []dashboard.Layout{}
	}
	if builder.Dashboard.Spec.Panels == nil {
		builder.Dashboard.Spec.Panels = make(map[string]*dashboard.Panel)
	}

	gridLayoutSpec := dashboard.GridLayoutSpec{
		Display: &dashboard.GridLayoutDisplay{
			Title: r.Title,
		},
		Items:          make([]dashboard.GridItem, 0, len(r.Panels)),
		RepeatVariable: r.RepeatVariable,
	}
	gridLayoutSpec.Display.Collapse = buildCollapsedSpec(r.IsCollapsed)
	gridLayoutSpec.Display.Visibility = r.Visibility

	// Same layout as the CUE SDK (cue/dac-utils/panelgroup): panels wrap to a new line
	// after panelsPerLine panels, so a line never exceeds the 24 columns of the grid.
	panelsPerLine := 1
	if positions == nil {
		maxPanelsPerLine := 24 / r.PanelsWidth
		panelsPerLine = maxPanelsPerLine
		if r.PanelsPerLine > 0 {
			panelsPerLine = min(r.PanelsPerLine, maxPanelsPerLine)
		}
	}

	for i := range r.Panels {
		panelRef := fmt.Sprintf("%s_%d", keyPrefix, i)
		position := GridItem{
			X: (i % panelsPerLine) * r.PanelsWidth,
			Y: (i / panelsPerLine) * r.PanelsHeight,
			W: r.PanelsWidth,
			H: r.PanelsHeight,
		}
		if positions != nil {
			position = positions[i]
		}
		gridLayoutSpec.Items = append(gridLayoutSpec.Items, dashboard.GridItem{
			X:      position.X,
			Y:      position.Y,
			Width:  position.W,
			Height: position.H,
			Content: &common.JSONRef{
				Ref: fmt.Sprintf("#/spec/panels/%s", panelRef),
			},
		})
		builder.Dashboard.Spec.Panels[panelRef] = &r.Panels[i]
	}

	return gridLayoutSpec, nil
}

func AddDatasource(name string, options ...datasource.Option) Option {
	return func(builder *Builder) error {
		ds, err := datasource.New(name, options...)
		if err != nil {
			return err
		}
		if builder.Dashboard.Spec.Datasources == nil {
			builder.Dashboard.Spec.Datasources = make(map[string]*datasourceSpec.Spec)
		}
		builder.Dashboard.Spec.Datasources[name] = &ds.Spec
		return nil
	}
}

// AddAnnotation adds an annotation to the dashboard.
func AddAnnotation(name string, options ...annotation.Option) Option {
	return func(builder *Builder) error {
		a, err := annotation.New(name, options...)
		if err != nil {
			return err
		}
		builder.Dashboard.Spec.Annotations = append(builder.Dashboard.Spec.Annotations, a.Annotation)
		return nil
	}
}

func AddVariable(name string, options ...variable.Option) Option {
	return func(builder *Builder) error {
		v, err := variable.New(name, options...)
		if err != nil {
			return err
		}

		if spec, ok := v.Variable.Spec.Spec.(dashboard.ListVariableSpec); ok {
			spec.Name = v.Variable.Metadata.Name
			builder.Dashboard.Spec.Variables = append(builder.Dashboard.Spec.Variables, dashboard.Variable{
				Kind: v.Variable.Spec.Kind,
				Spec: &spec,
			})
			return nil
		}

		if spec, ok := v.Variable.Spec.Spec.(dashboard.TextVariableSpec); ok {
			spec.Name = v.Variable.Metadata.Name
			builder.Dashboard.Spec.Variables = append(builder.Dashboard.Spec.Variables, dashboard.Variable{
				Kind: v.Variable.Spec.Kind,
				Spec: &spec,
			})
			return nil
		}
		return fmt.Errorf("unknown variable spec %+v", v.Variable.Spec.Spec)
	}
}

func AddVariableGroup(options ...variablegroup.Option) Option {
	return func(builder *Builder) error {

		g, err := variablegroup.New(options...)
		if err != nil {
			return err
		}

		for _, v := range g.Variables {
			if spec, ok := v.Spec.Spec.(dashboard.ListVariableSpec); ok {
				spec.Name = v.Metadata.Name
				builder.Dashboard.Spec.Variables = append(builder.Dashboard.Spec.Variables, dashboard.Variable{
					Kind: v.Spec.Kind,
					Spec: &spec,
				})
			} else if spec, ok := v.Spec.Spec.(dashboard.TextVariableSpec); ok {
				spec.Name = v.Metadata.Name
				builder.Dashboard.Spec.Variables = append(builder.Dashboard.Spec.Variables, dashboard.Variable{
					Kind: v.Spec.Kind,
					Spec: &spec,
				})
			} else {
				return fmt.Errorf("unknown variable spec %+v", v.Spec.Spec)
			}
		}
		return nil
	}
}
