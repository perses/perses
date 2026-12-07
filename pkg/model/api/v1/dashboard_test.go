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

package v1

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/perses/spec/go/common"
	"github.com/perses/spec/go/dashboard"
	"github.com/perses/spec/go/dashboard/variable"
	"github.com/perses/spec/go/plugin"
	"github.com/stretchr/testify/assert"
)

type TimeSeriesSpec struct {
	// TODO: showLegend needs to be removed in favor of new spec
	ShowLegend bool     `json:"showLegend" yaml:"showLegend"`
	Lines      []string `json:"lines" yaml:"lines"`
}

func TestMarshalDashboard(t *testing.T) {
	testSuite := []struct {
		title     string
		dashboard *Dashboard
		result    string
	}{
		{
			title: "simple dashboard",
			dashboard: &Dashboard{
				Kind: KindDashboard,
				Metadata: ProjectMetadata{
					Metadata: Metadata{
						Name: "SimpleDashboard",
					},
					ProjectMetadataWrapper: ProjectMetadataWrapper{
						Project: "perses",
					},
				},
				Spec: dashboard.Spec{
					Variables: nil,
					Panels: map[string]*dashboard.Panel{
						"MyPanel": {
							Kind: "Panel",
							Spec: dashboard.PanelSpec{
								Display: &dashboard.PanelDisplay{
									Name: "simple line chart",
								},
								Plugin: plugin.Plugin{
									Kind: "TimeSeriesChart",
									Spec: TimeSeriesSpec{
										ShowLegend: false,
										Lines:      []string{"up"},
									},
								},
							},
						},
					},
					Layouts: []dashboard.Layout{
						{
							Kind: dashboard.KindGridLayout,
							Spec: &dashboard.GridLayoutSpec{
								Items: []dashboard.GridItem{
									{
										X:      0,
										Y:      0,
										Width:  3,
										Height: 4,
										Content: &common.JSONRef{
											Ref:  "#/spec/panels/MyPanel",
											Path: []string{"spec", "panels", "MyPanel"},
										},
									},
								},
							},
						},
					},
					Duration:        "6h",
					RefreshInterval: "20s",
				},
			},
			result: `{
  "kind": "Dashboard",
  "metadata": {
    "name": "SimpleDashboard",
    "createdAt": "0001-01-01T00:00:00Z",
    "updatedAt": "0001-01-01T00:00:00Z",
    "version": 0,
    "project": "perses"
  },
  "spec": {
    "panels": {
      "MyPanel": {
        "kind": "Panel",
        "spec": {
          "display": {
            "name": "simple line chart"
          },
          "plugin": {
            "kind": "TimeSeriesChart",
            "spec": {
              "showLegend": false,
              "lines": [
                "up"
              ]
            }
          }
        }
      }
    },
    "layouts": [
      {
        "kind": "Grid",
        "spec": {
          "items": [
            {
              "x": 0,
              "y": 0,
              "width": 3,
              "height": 4,
              "content": {
                "$ref": "#/spec/panels/MyPanel"
              }
            }
          ]
        }
      }
    ],
    "duration": "6h",
    "refreshInterval": "20s"
  }
}`,
		},
		{
			title: "simple dashboard with variable",
			dashboard: &Dashboard{
				Kind: KindDashboard,
				Metadata: ProjectMetadata{
					Metadata: Metadata{
						Name: "SimpleDashboard",
					},
					ProjectMetadataWrapper: ProjectMetadataWrapper{
						Project: "perses",
					},
				},
				Spec: dashboard.Spec{
					Variables: []dashboard.Variable{
						{
							Kind: variable.KindList,
							Spec: &dashboard.ListVariableSpec{
								ListSpec: variable.ListSpec{
									Plugin: plugin.Plugin{
										Kind: "PrometheusLabelNamesVariable",
										Spec: map[string]any{
											"matchers": []string{
												"up",
											},
										},
									},
								},
								Name: "labelName",
							},
						},
						{
							Kind: variable.KindList,
							Spec: &dashboard.ListVariableSpec{
								ListSpec: variable.ListSpec{
									Plugin: plugin.Plugin{
										Kind: "PrometheusLabelValuesVariable",
										Spec: map[string]any{
											"labelName": "$labelName",
											"matchers": []string{
												"up",
											},
										},
									},
								},
								Name: "labelValue",
							},
						},
					},
					Panels: map[string]*dashboard.Panel{
						"MyPanel": {
							Kind: "Panel",
							Spec: dashboard.PanelSpec{
								Display: &dashboard.PanelDisplay{
									Name: "simple line chart",
								},
								Plugin: plugin.Plugin{
									Kind: "TimeSeriesChart",
									Spec: TimeSeriesSpec{
										ShowLegend: false,
										Lines:      []string{"up"},
									},
								},
							},
						},
					},
					Layouts: []dashboard.Layout{
						{
							Kind: dashboard.KindGridLayout,
							Spec: &dashboard.GridLayoutSpec{
								Items: []dashboard.GridItem{
									{
										X:      0,
										Y:      0,
										Width:  3,
										Height: 4,
										Content: &common.JSONRef{
											Ref:  "#/spec/panels/MyPanel",
											Path: []string{"spec", "panels", "MyPanel"},
										},
									},
								},
							},
						},
					},
					Duration:        "6h",
					RefreshInterval: "15s",
				},
			},
			result: `{
  "kind": "Dashboard",
  "metadata": {
    "name": "SimpleDashboard",
    "createdAt": "0001-01-01T00:00:00Z",
    "updatedAt": "0001-01-01T00:00:00Z",
    "version": 0,
    "project": "perses"
  },
  "spec": {
    "variables": [
      {
        "kind": "ListVariable",
        "spec": {
          "allowAllValue": false,
          "allowMultiple": false,
          "plugin": {
            "kind": "PrometheusLabelNamesVariable",
            "spec": {
              "matchers": [
                "up"
              ]
            }
          },
          "name": "labelName"
        }
      },
      {
        "kind": "ListVariable",
        "spec": {
          "allowAllValue": false,
          "allowMultiple": false,
          "plugin": {
            "kind": "PrometheusLabelValuesVariable",
            "spec": {
              "labelName": "$labelName",
              "matchers": [
                "up"
              ]
            }
          },
          "name": "labelValue"
        }
      }
    ],
    "panels": {
      "MyPanel": {
        "kind": "Panel",
        "spec": {
          "display": {
            "name": "simple line chart"
          },
          "plugin": {
            "kind": "TimeSeriesChart",
            "spec": {
              "showLegend": false,
              "lines": [
                "up"
              ]
            }
          }
        }
      }
    },
    "layouts": [
      {
        "kind": "Grid",
        "spec": {
          "items": [
            {
              "x": 0,
              "y": 0,
              "width": 3,
              "height": 4,
              "content": {
                "$ref": "#/spec/panels/MyPanel"
              }
            }
          ]
        }
      }
    ],
    "duration": "6h",
    "refreshInterval": "15s"
  }
}`,
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			data, err := json.MarshalIndent(test.dashboard, "", "  ")
			assert.NoError(t, err)
			assert.Equal(t, test.result, string(data))
		})
	}
}

func TestUnmarshallDashboard(t *testing.T) {
	jsonDashboard := `{
  "kind": "Dashboard",
  "metadata": {
    "name": "SimpleDashboard",
    "createdAt": "0001-01-01T00:00:00Z",
    "updatedAt": "0001-01-01T00:00:00Z",
    "project": "perses"
  },
  "spec": {
    "variables": [
      {
        "kind": "ListVariable",
        "spec": {
          "name": "labelName",
          "plugin": {
            "kind": "PrometheusLabelNamesVariable",
            "spec": {
              "matchers": [
                "up"
              ]
            }
          }
        }
      },
      {
        "kind": "ListVariable",
        "spec": {
          "name": "labelValue",
          "plugin": {
            "kind": "PrometheusLabelValuesVariable",
            "spec": {
              "labelName": "$labelName",
              "matchers": [
                "up"
              ]
            }
          }
        }
      }
    ],
    "panels": {
      "MyPanel": {
        "kind": "Panel",
        "spec": {
          "display": {
            "name": "simple line chart"
          },
          "plugin": {
            "kind": "TimeSeriesChart",
            "spec": {
              "showLegend": false,
              "lines": [
                "up"
              ]
            }
          }
        }
      }
    },
    "layouts": [
      {
        "kind": "Grid",
        "spec": {
          "items": [
            {
              "x": 0,
              "y": 0,
              "width": 3,
              "height": 4,
              "content": {
                "$ref": "#/spec/panels/MyPanel"
              }
            }
          ]
        }
      }
    ],
    "duration": "6h",
    "refreshInterval": "30s"
  }
}`
	panel := &dashboard.Panel{
		Kind: "Panel",
		Spec: dashboard.PanelSpec{
			Display: &dashboard.PanelDisplay{
				Name: "simple line chart",
			},
			Plugin: plugin.Plugin{
				Kind: "TimeSeriesChart",
				Spec: map[string]any{
					"lines": []any{
						"up",
					},
					"showLegend": false,
				},
			},
		},
	}
	expected := &Dashboard{
		Kind: KindDashboard,
		Metadata: ProjectMetadata{
			Metadata: Metadata{
				Name: "SimpleDashboard",
			},
			ProjectMetadataWrapper: ProjectMetadataWrapper{
				Project: "perses",
			},
		},
		Spec: dashboard.Spec{
			Variables: []dashboard.Variable{
				{
					Kind: variable.KindList,
					Spec: &dashboard.ListVariableSpec{
						ListSpec: variable.ListSpec{
							Plugin: plugin.Plugin{
								Kind: "PrometheusLabelNamesVariable",
								Spec: map[string]any{
									"matchers": []any{
										"up",
									},
								},
							},
						},
						Name: "labelName",
					},
				},
				{
					Kind: variable.KindList,
					Spec: &dashboard.ListVariableSpec{
						ListSpec: variable.ListSpec{
							Plugin: plugin.Plugin{
								Kind: "PrometheusLabelValuesVariable",
								Spec: map[string]any{
									"labelName": "$labelName",
									"matchers": []any{
										"up",
									},
								},
							},
						},
						Name: "labelValue",
					},
				},
			},
			Panels: map[string]*dashboard.Panel{"MyPanel": panel},
			Layouts: []dashboard.Layout{
				{
					Kind: dashboard.KindGridLayout,
					Spec: &dashboard.GridLayoutSpec{
						Items: []dashboard.GridItem{
							{
								X:      0,
								Y:      0,
								Width:  3,
								Height: 4,
								Content: &common.JSONRef{
									Ref:    "#/spec/panels/MyPanel",
									Path:   []string{"spec", "panels", "MyPanel"},
									Object: panel,
								},
							},
						},
					},
				},
			},
			Duration:        "6h",
			RefreshInterval: "30s",
		},
	}
	result := &Dashboard{}
	err := json.Unmarshal([]byte(jsonDashboard), result)
	assert.NoError(t, err)
	assert.Equal(t, expected, result)
}

func TestUnmarshalDashboardError(t *testing.T) {
	testSuite := []struct {
		title string
		jason string
		err   error
	}{
		{
			title: "spec cannot be empty",
			jason: `
{
  "kind": "Dashboard",
  "metadata": {
    "name": "test",
    "project": "perses"
  }
}
`,
			err: fmt.Errorf("spec cannot be empty"),
		},
		{
			title: "missing panel referenced by a grid",
			jason: `
{
  "kind": "Dashboard",
  "metadata": {"name": "test", "project": "perses"},
  "spec": {
    "panels": {},
    "layouts": [
      {
        "kind": "Grid",
        "spec": {"items": [{"x": 0, "y": 0, "width": 6, "height": 6, "content": {"$ref": "#/spec/panels/missing"}}]}
      }
    ]
  }
}
`,
			err: fmt.Errorf("no panel found for ref \"missing\""),
		},
		{
			title: "missing panel referenced by a grid inside a tab",
			jason: `
{
  "kind": "Dashboard",
  "metadata": {"name": "test", "project": "perses"},
  "spec": {
    "panels": {},
    "layouts": [
      {
        "kind": "Tabs",
        "spec": {
          "tabs": [
            {"name": "overview", "layouts": []},
            {
              "name": "details",
              "layouts": [
                {
                  "kind": "Grid",
                  "spec": {"items": [{"x": 0, "y": 0, "width": 6, "height": 6, "content": {"$ref": "#/spec/panels/missing"}}]}
                }
              ]
            }
          ]
        }
      }
    ]
  }
}
`,
			err: fmt.Errorf("no panel found for ref \"missing\""),
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			result := Dashboard{}
			assert.Equal(t, test.err, json.Unmarshal([]byte(test.jason), &result))
		})
	}
}

func TestUnmarshalDashboardSetsReferencesInsideTabs(t *testing.T) {
	jsonDashboard := `
{
  "kind": "Dashboard",
  "metadata": {"name": "test", "project": "perses"},
  "spec": {
    "panels": {
      "MyPanel": {"kind": "Panel", "spec": {"display": {"name": "My Panel"}, "plugin": {"kind": "Markdown", "spec": {"text": "hello"}}}}
    },
    "layouts": [
      {
        "kind": "Tabs",
        "spec": {
          "tabs": [
            {
              "name": "overview",
              "layouts": [
                {
                  "kind": "Grid",
                  "spec": {"items": [{"x": 0, "y": 0, "width": 6, "height": 6, "content": {"$ref": "#/spec/panels/MyPanel"}}]}
                }
              ]
            }
          ]
        }
      }
    ]
  }
}
`
	result := Dashboard{}
	assert.NoError(t, json.Unmarshal([]byte(jsonDashboard), &result))
	tabs, ok := result.Spec.Layouts[0].Spec.(*dashboard.TabLayoutSpec)
	assert.True(t, ok)
	grid, ok := tabs.Tabs[0].Layouts[0].Spec.(*dashboard.GridLayoutSpec)
	assert.True(t, ok)
	assert.Same(t, result.Spec.Panels["MyPanel"], grid.Items[0].Content.Object)
}
