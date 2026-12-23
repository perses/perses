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
	"github.com/perses/perses/go-sdk/link"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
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
		r, err := panelgroup.New(title, options...)
		if err != nil {
			return err
		}

		if r.PanelsWidth < 1 || r.PanelsWidth > 24 {
			return fmt.Errorf("panel group %q: panel width must be between 1 and 24, got %d", r.Title, r.PanelsWidth)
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
			Items:          []dashboard.GridItem{},
			RepeatVariable: r.RepeatVariable,
		}

		gridLayoutSpec.Display.Collapse = buildCollapsedSpec(r.IsCollapsed)
		gridLayoutSpec.Display.Visibility = r.Visibility

		// Same layout as the CUE SDK (cue/dac-utils/panelgroup): panels wrap to a new line
		// after panelsPerLine panels, so a line never exceeds the 24 columns of the grid.
		maxPanelsPerLine := 24 / r.PanelsWidth
		panelsPerLine := maxPanelsPerLine
		if r.PanelsPerLine > 0 {
			panelsPerLine = min(r.PanelsPerLine, maxPanelsPerLine)
		}

		for i := range r.Panels {
			panelRef := fmt.Sprintf("%d_%d", len(builder.Dashboard.Spec.Layouts), i)
			x := (i % panelsPerLine) * r.PanelsWidth
			y := (i / panelsPerLine) * r.PanelsHeight
			gridLayoutSpec.Items = append(gridLayoutSpec.Items, dashboard.GridItem{
				X:      x,
				Y:      y,
				Width:  r.PanelsWidth,
				Height: r.PanelsHeight,
				Content: &common.JSONRef{
					Ref: fmt.Sprintf("#/spec/panels/%s", panelRef),
				},
			})
			builder.Dashboard.Spec.Panels[panelRef] = &r.Panels[i]
		}

		builder.Dashboard.Spec.Layouts = append(builder.Dashboard.Spec.Layouts, dashboard.Layout{
			Kind: "Grid",
			Spec: gridLayoutSpec,
		})

		return nil
	}
}

// AddCustomPanelGroup can be used for creating panel groups with custom grid positions in dashboards.
// It introduces a new API for specifying the exact layout of panels within a group.
func AddCustomPanelGroup(title string, positions []GridItem, options ...panelgroup.Option) Option {
	return func(builder *Builder) error {
		r, err := panelgroup.New(title, options...)
		if err != nil {
			return err
		}

		if len(positions) != len(r.Panels) {
			return fmt.Errorf("number of positions (%d) must match number of panels (%d)", len(positions), len(r.Panels))
		}

		if builder.Dashboard.Spec.Layouts == nil {
			builder.Dashboard.Spec.Layouts = []dashboard.Layout{}
		}

		if builder.Dashboard.Spec.Panels == nil {
			builder.Dashboard.Spec.Panels = make(map[string]*dashboard.Panel)
		}

		layoutIdx := len(builder.Dashboard.Spec.Layouts)
		gridItems := make([]dashboard.GridItem, 0, len(r.Panels))

		for i := range r.Panels {
			panelRef := fmt.Sprintf("%d_%d", layoutIdx, i)
			builder.Dashboard.Spec.Panels[panelRef] = &r.Panels[i]

			gi := positions[i]
			gridItems = append(gridItems, dashboard.GridItem{
				X:      gi.X,
				Y:      gi.Y,
				Width:  gi.W,
				Height: gi.H,
				Content: &common.JSONRef{
					Ref: fmt.Sprintf("#/spec/panels/%s", panelRef),
				},
			})
		}

		gridLayoutSpec := dashboard.GridLayoutSpec{
			Display: &dashboard.GridLayoutDisplay{
				Title: r.Title,
			},
			Items:          gridItems,
			RepeatVariable: r.RepeatVariable,
		}

		gridLayoutSpec.Display.Collapse = buildCollapsedSpec(r.IsCollapsed)
		gridLayoutSpec.Display.Visibility = r.Visibility

		builder.Dashboard.Spec.Layouts = append(builder.Dashboard.Spec.Layouts, dashboard.Layout{
			Kind: "Grid",
			Spec: gridLayoutSpec,
		})

		return nil
	}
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

// AddLink adds a URL link to the dashboard.
func AddLink(url string, options ...link.Option) Option {
	return func(builder *Builder) error {
		l, err := link.New(url, options...)
		if err != nil {
			return err
		}
		builder.Dashboard.Spec.Links = append(builder.Dashboard.Spec.Links, l.Link)
		return nil
	}
}

// AddTagLink adds a menu of dashboards in the current project that carry every tag.
func AddTagLink(name string, tags []string, options ...link.Option) Option {
	return func(builder *Builder) error {
		l, err := link.NewTagMenu(name, tags, options...)
		if err != nil {
			return err
		}
		builder.Dashboard.Spec.Links = append(builder.Dashboard.Spec.Links, l.Link)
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
