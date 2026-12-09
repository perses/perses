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

package grafana

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInheritPanelDatasource(t *testing.T) {
	const promDatasource = `{"type": "prometheus", "uid": "$datasource"}`
	tests := []struct {
		title           string
		panelDatasource string
		targets         []string
		expectedTargets []string
	}{
		{
			title:           "target without datasource uses the datasource of the panel",
			panelDatasource: promDatasource,
			targets:         []string{`{"expr": "up", "refId": "A"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up", "refId": "A"}`},
		},
		{
			title:           "target with a null datasource uses the datasource of the panel",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": null, "expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up"}`},
		},
		{
			title:           "target with a datasource without UID uses the datasource of the panel",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": {"type": "prometheus"}, "expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up"}`},
		},
		{
			title:           "target with a datasource with a null UID uses the datasource of the panel",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": {"type": "prometheus", "uid": null}, "expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up"}`},
		},
		{
			// Unlike the schema migration 36 of Grafana, which keeps such a datasource.
			title:           "target with a datasource with an empty UID uses the datasource of the panel",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": {"type": "prometheus", "uid": ""}, "expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up"}`},
		},
		{
			title:           "target with a datasource with a UID that is not a string keeps it",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": {"type": "prometheus", "uid": 1}, "expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"type": "prometheus", "uid": 1}, "expr": "up"}`},
		},
		{
			title:           "target of an expression keeps its datasource",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": {"type": "__expr__", "uid": "__expr__"}, "expression": "$A * 2", "refId": "B", "type": "math"}`},
			expectedTargets: []string{`{"datasource": {"type": "__expr__", "uid": "__expr__"}, "expression": "$A * 2", "refId": "B", "type": "math"}`},
		},
		{
			title:           "target with its own datasource keeps it",
			panelDatasource: promDatasource,
			targets: []string{
				`{"datasource": {"type": "loki", "uid": "logs"}, "expr": "{job=\"api\"}"}`,
				`{"expr": "up"}`,
			},
			expectedTargets: []string{
				`{"datasource": {"type": "loki", "uid": "logs"}, "expr": "{job=\"api\"}"}`,
				`{"datasource": {"type": "prometheus", "uid": "$datasource"}, "expr": "up"}`,
			},
		},
		{
			title:           "target with the name of a datasource keeps it",
			panelDatasource: promDatasource,
			targets:         []string{`{"datasource": "Prometheus", "expr": "up"}`},
			expectedTargets: []string{`{"datasource": "Prometheus", "expr": "up"}`},
		},
		{
			title:           "target that is not an object is left as is",
			panelDatasource: promDatasource,
			targets:         []string{`"up"`},
			expectedTargets: []string{`"up"`},
		},
		{
			title:           "panel without datasource",
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel with a null datasource",
			panelDatasource: `null`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel mixing datasources",
			panelDatasource: `{"type": "datasource", "uid": "-- Mixed --"}`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel with the name of a datasource",
			panelDatasource: `"Prometheus"`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel with a datasource without UID",
			panelDatasource: `{"type": "prometheus"}`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel with a datasource with a UID that is not a string",
			panelDatasource: `{"type": "prometheus", "uid": 1}`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"expr": "up"}`},
		},
		{
			title:           "panel with a datasource variable without type",
			panelDatasource: `{"uid": "${ds}"}`,
			targets:         []string{`{"expr": "up"}`},
			expectedTargets: []string{`{"datasource": {"uid": "${ds}"}, "expr": "up"}`},
		},
	}
	for _, test := range tests {
		t.Run(test.title, func(t *testing.T) {
			var panelDatasource json.RawMessage
			if len(test.panelDatasource) > 0 {
				panelDatasource = json.RawMessage(test.panelDatasource)
			}
			targets := make([]json.RawMessage, 0, len(test.targets))
			for _, target := range test.targets {
				targets = append(targets, json.RawMessage(target))
			}
			require.NoError(t, inheritPanelDatasource(targets, panelDatasource))
			require.Len(t, targets, len(test.expectedTargets))
			for i, expected := range test.expectedTargets {
				assert.JSONEq(t, expected, string(targets[i]))
			}
		})
	}
}
