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

package dashboard_test

import (
	"encoding/json"
	"testing"

	"github.com/perses/perses/go-sdk/dashboard"
	"github.com/perses/perses/go-sdk/panel"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/perses/go-sdk/tab"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/spec/go/common"
	dashboardSpec "github.com/perses/spec/go/dashboard"
	"github.com/perses/spec/go/plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tabsSpec(t *testing.T, builder dashboard.Builder) dashboardSpec.TabLayoutSpec {
	t.Helper()
	require.Len(t, builder.Dashboard.Spec.Layouts, 1)
	layout := builder.Dashboard.Spec.Layouts[0]
	require.Equal(t, dashboardSpec.KindTabLayout, layout.Kind)
	spec, ok := layout.Spec.(dashboardSpec.TabLayoutSpec)
	require.True(t, ok)
	return spec
}

func gridSpec(t *testing.T, layout dashboardSpec.Layout) dashboardSpec.GridLayoutSpec {
	t.Helper()
	require.Equal(t, dashboardSpec.KindGridLayout, layout.Kind)
	spec, ok := layout.Spec.(dashboardSpec.GridLayoutSpec)
	require.True(t, ok)
	return spec
}

func tabGridSpec(t *testing.T, layout dashboardSpec.GridLayout) dashboardSpec.GridLayoutSpec {
	t.Helper()
	require.Equal(t, dashboardSpec.KindGridLayout, layout.Kind)
	return layout.Spec
}

func TestAddTab(t *testing.T) {
	t.Parallel()

	builder, err := dashboard.New("tabs",
		dashboard.AddTab("overview",
			tab.DisplayName("Overview"),
			tab.Description("The main metrics"),
			tab.AddPanelGroup("CPU", panelgroup.AddPanel("cpu usage")),
			tab.AddPanelGroup("Memory"),
		),
		dashboard.AddTab("details",
			tab.AddPanelGroup("Disk", panelgroup.AddPanel("disk usage")),
		),
	)
	require.NoError(t, err)

	spec := tabsSpec(t, builder)
	require.Len(t, spec.Tabs, 2)
	assert.Nil(t, spec.DefaultTab)

	overview := spec.Tabs[0]
	assert.Equal(t, "overview", overview.Name)
	assert.Equal(t, &common.Display{Name: "Overview", Description: "The main metrics"}, overview.Display)
	require.Len(t, overview.Layouts, 2)
	assert.Equal(t, "CPU", tabGridSpec(t, overview.Layouts[0]).Display.Title)
	assert.Equal(t, "Memory", tabGridSpec(t, overview.Layouts[1]).Display.Title)

	details := spec.Tabs[1]
	assert.Equal(t, "details", details.Name)
	assert.Nil(t, details.Display)
	require.Len(t, details.Layouts, 1)
	assert.Equal(t, "Disk", tabGridSpec(t, details.Layouts[0]).Display.Title)
}

func TestAddTabPanelKeysAreUniqueAcrossTabs(t *testing.T) {
	t.Parallel()

	builder, err := dashboard.New("tabs",
		dashboard.AddTab("a", tab.AddPanelGroup("Group", panelgroup.AddPanel("first"))),
		dashboard.AddTab("b", tab.AddPanelGroup("Group", panelgroup.AddPanel("second"))),
	)
	require.NoError(t, err)

	spec := tabsSpec(t, builder)
	firstItem := tabGridSpec(t, spec.Tabs[0].Layouts[0]).Items[0]
	secondItem := tabGridSpec(t, spec.Tabs[1].Layouts[0]).Items[0]
	assert.Equal(t, "#/spec/panels/0_0_0", firstItem.Content.Ref)
	assert.Equal(t, "#/spec/panels/1_0_0", secondItem.Content.Ref)
	require.Len(t, builder.Dashboard.Spec.Panels, 2)
	assert.Equal(t, "first", builder.Dashboard.Spec.Panels["0_0_0"].Spec.Display.Name)
	assert.Equal(t, "second", builder.Dashboard.Spec.Panels["1_0_0"].Spec.Display.Name)
}

func TestAddTabCustomPanelGroup(t *testing.T) {
	t.Parallel()

	builder, err := dashboard.New("tabs",
		dashboard.AddTab("a", tab.AddCustomPanelGroup("Custom",
			[]tab.GridItem{{X: 0, Y: 0, W: 24, H: 4}, {X: 0, Y: 4, W: 6, H: 3}},
			panelgroup.AddPanel("wide"), panelgroup.AddPanel("small"),
		)),
	)
	require.NoError(t, err)

	items := tabGridSpec(t, tabsSpec(t, builder).Tabs[0].Layouts[0]).Items
	require.Len(t, items, 2)
	assert.Equal(t, []int{0, 0, 24, 4}, []int{items[0].X, items[0].Y, items[0].Width, items[0].Height})
	assert.Equal(t, []int{0, 4, 6, 3}, []int{items[1].X, items[1].Y, items[1].Width, items[1].Height})
	assert.Equal(t, "#/spec/panels/0_0_1", items[1].Content.Ref)

	_, err = dashboard.New("tabs",
		dashboard.AddTab("a", tab.AddCustomPanelGroup("Custom", []tab.GridItem{}, panelgroup.AddPanel("p"))),
	)
	assert.ErrorContains(t, err, "number of positions (0) must match number of panels (1)")
}

func TestDefaultTab(t *testing.T) {
	t.Parallel()

	for _, options := range [][]dashboard.Option{
		{dashboard.AddTab("overview"), dashboard.AddTab("details"), dashboard.DefaultTab("details")},
		{dashboard.DefaultTab("details"), dashboard.AddTab("overview"), dashboard.AddTab("details")},
	} {
		builder, err := dashboard.New("tabs", options...)
		require.NoError(t, err)
		assert.Equal(t, new("details"), tabsSpec(t, builder).DefaultTab)
	}

	_, err := dashboard.New("tabs", dashboard.AddTab("overview"), dashboard.DefaultTab("missing"))
	assert.ErrorContains(t, err, `default tab "missing" does not match any tab`)

	_, err = dashboard.New("grid", dashboard.AddPanelGroup("Group"), dashboard.DefaultTab("overview"))
	assert.ErrorContains(t, err, `default tab "overview" does not match any tab`)
}

func TestAddTabErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		title   string
		options []dashboard.Option
		err     string
	}{
		{
			title:   "panel group added before a tab",
			options: []dashboard.Option{dashboard.AddPanelGroup("Group"), dashboard.AddTab("overview")},
			err:     "panel groups must be added inside tabs",
		},
		{
			title:   "panel group added after a tab",
			options: []dashboard.Option{dashboard.AddTab("overview"), dashboard.AddPanelGroup("Group")},
			err:     "panel groups must be added inside tabs",
		},
		{
			title: "custom panel group added after a tab",
			options: []dashboard.Option{
				dashboard.AddTab("overview"),
				dashboard.AddCustomPanelGroup("Group", nil),
			},
			err: "panel groups must be added inside tabs",
		},
		{
			title:   "duplicate tab name",
			options: []dashboard.Option{dashboard.AddTab("overview"), dashboard.AddTab("overview")},
			err:     `tab "overview" already exists`,
		},
		{
			title:   "invalid tab name",
			options: []dashboard.Option{dashboard.AddTab("CPU & Memory")},
			err:     `invalid tab name "CPU & Memory"`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			t.Parallel()
			_, err := dashboard.New("tabs", tc.options...)
			assert.ErrorContains(t, err, tc.err)
		})
	}
}

func TestPanelGroupsWithoutTabsAreUnchanged(t *testing.T) {
	t.Parallel()

	builder, err := dashboard.New("grid",
		dashboard.AddPanelGroup("First", panelgroup.AddPanel("a")),
		dashboard.AddPanelGroup("Second", panelgroup.AddPanel("b")),
	)
	require.NoError(t, err)
	require.Len(t, builder.Dashboard.Spec.Layouts, 2)
	assert.Equal(t, "#/spec/panels/0_0", gridSpec(t, builder.Dashboard.Spec.Layouts[0]).Items[0].Content.Ref)
	assert.Equal(t, "#/spec/panels/1_0", gridSpec(t, builder.Dashboard.Spec.Layouts[1]).Items[0].Content.Ref)
}

func TestTabsDashboardIsValid(t *testing.T) {
	t.Parallel()

	builder, err := dashboard.New("tabs",
		dashboard.AddTab("overview", tab.AddPanelGroup("CPU", panelgroup.AddPanel("cpu",
			panel.Plugin(plugin.Plugin{Kind: "Markdown", Spec: map[string]any{"text": "cpu"}}),
		))),
		dashboard.AddTab("empty"),
		dashboard.DefaultTab("empty"),
	)
	require.NoError(t, err)

	// decoding runs the spec validation
	data, err := json.Marshal(builder.Dashboard)
	require.NoError(t, err)
	var decoded v1.Dashboard
	require.NoError(t, json.Unmarshal(data, &decoded))
	decodedSpec, ok := decoded.Spec.Layouts[0].Spec.(*dashboardSpec.TabLayoutSpec)
	require.True(t, ok)
	assert.Equal(t, []string{"overview", "empty"}, []string{decodedSpec.Tabs[0].Name, decodedSpec.Tabs[1].Name})
	assert.Equal(t, new("empty"), decodedSpec.DefaultTab)
}

// withLayouts mimics a decoded dashboard, whose Tabs layout spec is a pointer.
func withLayouts(layouts ...dashboardSpec.Layout) dashboard.Option {
	return func(builder *dashboard.Builder) error {
		builder.Dashboard.Spec.Layouts = layouts
		return nil
	}
}

func TestAddTabToDecodedTabsLayout(t *testing.T) {
	t.Parallel()

	decoded := dashboardSpec.Layout{Kind: dashboardSpec.KindTabLayout, Spec: &dashboardSpec.TabLayoutSpec{
		Tabs: []dashboardSpec.TabItem{{Name: "overview", Layouts: []dashboardSpec.GridLayout{}}},
	}}
	builder, err := dashboard.New("tabs", withLayouts(decoded), dashboard.AddTab("details"), dashboard.DefaultTab("details"))
	require.NoError(t, err)

	spec := tabsSpec(t, builder)
	assert.Equal(t, []string{"overview", "details"}, []string{spec.Tabs[0].Name, spec.Tabs[1].Name})
	assert.Equal(t, new("details"), spec.DefaultTab)

	_, err = dashboard.New("tabs", withLayouts(decoded), dashboard.AddTab("overview"))
	assert.ErrorContains(t, err, `tab "overview" already exists`)
}

func TestTabsLayoutWithUnexpectedSpec(t *testing.T) {
	t.Parallel()

	invalid := dashboardSpec.Layout{Kind: dashboardSpec.KindTabLayout, Spec: dashboardSpec.GridLayoutSpec{}}
	_, err := dashboard.New("tabs", withLayouts(invalid), dashboard.AddTab("details"))
	assert.ErrorContains(t, err, "unexpected spec type dashboard.GridLayoutSpec for the Tabs layout")

	_, err = dashboard.New("tabs", withLayouts(invalid), dashboard.DefaultTab("details"))
	assert.ErrorContains(t, err, "unexpected spec type dashboard.GridLayoutSpec for the Tabs layout")
}
