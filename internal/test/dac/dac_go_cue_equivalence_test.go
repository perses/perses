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

package migrate

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/perses/perses/go-sdk/dashboard"
	"github.com/perses/perses/go-sdk/panel"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/perses/go-sdk/tab"
	"github.com/perses/spec/go/plugin"
	"github.com/stretchr/testify/require"
)

func markdownPanel(title string) panelgroup.Option {
	return panelgroup.AddPanel(title, panel.Plugin(plugin.Plugin{Kind: "Markdown", Spec: map[string]any{"text": title}}))
}

// The Go side mirrors input_tabs.cue.
func TestTabsGoAndCUESDKsAreEquivalent(t *testing.T) {
	instances := load.Instances([]string{"input_tabs.cue"}, nil)
	require.Len(t, instances, 1)
	require.NoError(t, instances[0].Err)
	value := cuecontext.New().BuildInstance(instances[0])
	require.NoError(t, value.Err())
	cueJSON, err := json.Marshal(value)
	require.NoError(t, err)

	builder, err := dashboard.New("tabs",
		dashboard.ProjectName("perses"),
		dashboard.AddTab("overview",
			tab.DisplayName("Overview"),
			tab.AddPanelGroup("CPU", markdownPanel("cpu"), markdownPanel("memory")),
			tab.AddPanelGroup("Empty"),
		),
		dashboard.AddTab("details",
			tab.AddPanelGroup("Disk", panelgroup.PanelWidth(24), panelgroup.Collapsed(true), markdownPanel("disk")),
		),
		dashboard.DefaultTab("details"),
	)
	require.NoError(t, err)
	goJSON, err := json.Marshal(builder.Dashboard)
	require.NoError(t, err)

	require.JSONEq(t, string(cueJSON), string(goJSON))
}
