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

	"github.com/stretchr/testify/assert"
)

func TestUnmarshalFolderError(t *testing.T) {
	testSuite := []struct {
		title string
		jason string
		err   error
	}{
		{
			title: "multiple dashboard references",
			jason: `

{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Dashboard",
        "name": "myDashboard"
      },
      {
        "kind": "Folder",
        "name": "Test",
        "items": [
          {
            "kind": "Dashboard",
            "name": "myDashboard"
          }
        ]
      }
    ]
  }
}
`,
			err: fmt.Errorf("dashboard \"myDashboard\" is referenced multiple times in the folder \"test\""),
		},
		{
			title: "dashboard item with empty name",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Dashboard",
        "name": ""
      }
    ]
  }
}
`,
			err: fmt.Errorf("name is required"),
		},
		{
			title: "folder item with empty name",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": ""
      }
    ]
  }
}
`,
			err: fmt.Errorf("name is required"),
		},
		{
			title: "dashboard cannot have a list of sub-items",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Dashboard",
        "name": "myDashboard",
        "items": [
          {
            "kind": "Dashboard",
            "name": "myDashboard"
          }
        ]
      }
    ]
  }
}
`,
			err: fmt.Errorf("when kind is equal to \"Dashboard\", then items must be empty"),
		},
		{
			title: "sibling sub-folders with the same name at the root level",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "mySubFolder"
      },
      {
        "kind": "Dashboard",
        "name": "myDashboard"
      },
      {
        "kind": "Folder",
        "name": "mySubFolder"
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder \"mySubFolder\" is defined multiple times at the root of the folder \"test\""),
		},
		{
			title: "sibling sub-folders with the same name in a nested sub-folder",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "parent",
        "items": [
          {
            "kind": "Folder",
            "name": "child",
            "items": [
              {
                "kind": "Dashboard",
                "name": "dash1"
              }
            ]
          },
          {
            "kind": "Folder",
            "name": "child",
            "items": [
              {
                "kind": "Dashboard",
                "name": "dash2"
              }
            ]
          }
        ]
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder \"child\" is defined multiple times under \"parent\" in the folder \"test\""),
		},
		{
			title: "sibling sub-folders with the same name under parents sharing a name",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "a",
        "items": [
          {
            "kind": "Folder",
            "name": "x"
          }
        ]
      },
      {
        "kind": "Folder",
        "name": "b",
        "items": [
          {
            "kind": "Folder",
            "name": "x",
            "items": [
              {
                "kind": "Folder",
                "name": "dup"
              },
              {
                "kind": "Folder",
                "name": "dup"
              }
            ]
          }
        ]
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder \"dup\" is defined multiple times under \"b/x\" in the folder \"test\""),
		},
		{
			title: "sub-folder named dot",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "."
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder name \".\" is not allowed"),
		},
		{
			title: "sub-folder named double dot",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": ".."
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder name \"..\" is not allowed"),
		},
		{
			title: "nested sub-folder named double dot",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "parent",
        "items": [
          {
            "kind": "Folder",
            "name": ".."
          }
        ]
      }
    ]
  }
}
`,
			err: fmt.Errorf("sub-folder name \"..\" is not allowed"),
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			result := Folder{}
			assert.Equal(t, test.err, json.Unmarshal([]byte(test.jason), &result))
		})
	}
}

func TestUnmarshalFolderSuccess(t *testing.T) {
	testSuite := []struct {
		title    string
		jason    string
		expected Folder
	}{
		{
			title: "empty folder is allowed",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {}
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec:     FolderSpec{},
			},
		},
		{
			title: "folder with empty sub-folder is allowed",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "emptySubFolder"
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Items: []FolderItem{
						{Kind: KindFolder, Name: "emptySubFolder"},
					},
				},
			},
		},
		{
			title: "folder with display.name is unmarshalled correctly",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "display": {
      "name": "My Pretty Folder"
    },
    "items": [
      {
        "kind": "Dashboard",
        "name": "myDashboard"
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Display: &FolderDisplay{Name: "My Pretty Folder"},
					Items: []FolderItem{
						{Kind: KindDashboard, Name: "myDashboard"},
					},
				},
			},
		},
		{
			title: "folder with display.name and nested sub-folder",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "display": {
      "name": "Top Level"
    },
    "items": [
      {
        "kind": "Folder",
        "name": "child",
        "items": [
          {
            "kind": "Dashboard",
            "name": "dash1"
          }
        ]
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Display: &FolderDisplay{Name: "Top Level"},
					Items: []FolderItem{
						{
							Kind: KindFolder,
							Name: "child",
							Items: []FolderItem{
								{Kind: KindDashboard, Name: "dash1"},
							},
						},
					},
				},
			},
		},
		{
			title: "sub-folders with the same name under different parents are allowed",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "common"
      },
      {
        "kind": "Folder",
        "name": "a",
        "items": [
          {
            "kind": "Folder",
            "name": "common"
          },
          {
            "kind": "Dashboard",
            "name": "dash1"
          }
        ]
      },
      {
        "kind": "Folder",
        "name": "b",
        "items": [
          {
            "kind": "Folder",
            "name": "common"
          }
        ]
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Items: []FolderItem{
						{Kind: KindFolder, Name: "common"},
						{
							Kind: KindFolder,
							Name: "a",
							Items: []FolderItem{
								{Kind: KindFolder, Name: "common"},
								{Kind: KindDashboard, Name: "dash1"},
							},
						},
						{
							Kind: KindFolder,
							Name: "b",
							Items: []FolderItem{
								{Kind: KindFolder, Name: "common"},
							},
						},
					},
				},
			},
		},
		{
			title: "sub-folder and dashboard with the same name at the same level are allowed, in any order",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Folder",
        "name": "overview"
      },
      {
        "kind": "Dashboard",
        "name": "overview"
      },
      {
        "kind": "Dashboard",
        "name": "nodes"
      },
      {
        "kind": "Folder",
        "name": "nodes"
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Items: []FolderItem{
						{Kind: KindFolder, Name: "overview"},
						{Kind: KindDashboard, Name: "overview"},
						{Kind: KindDashboard, Name: "nodes"},
						{Kind: KindFolder, Name: "nodes"},
					},
				},
			},
		},
		{
			title: "folder without display.name has nil display",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Dashboard",
        "name": "myDashboard"
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Items: []FolderItem{
						{Kind: KindDashboard, Name: "myDashboard"},
					},
				},
			},
		},
		{
			title: "dot segments are allowed in dashboard names and in longer sub-folder names",
			jason: `
{
  "kind": "Folder",
  "metadata": {
    "name": "test",
    "project": "perses"
  },
  "spec": {
    "items": [
      {
        "kind": "Dashboard",
        "name": ".."
      },
      {
        "kind": "Folder",
        "name": "...",
        "items": [
          {
            "kind": "Folder",
            "name": "v1.2"
          }
        ]
      }
    ]
  }
}
`,
			expected: Folder{
				Kind:     KindFolder,
				Metadata: ProjectMetadata{Metadata: Metadata{Name: "test"}, ProjectMetadataWrapper: ProjectMetadataWrapper{Project: "perses"}},
				Spec: FolderSpec{
					Items: []FolderItem{
						{Kind: KindDashboard, Name: ".."},
						{Kind: KindFolder, Name: "...", Items: []FolderItem{{Kind: KindFolder, Name: "v1.2"}}},
					},
				},
			},
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			result := Folder{}
			assert.NoError(t, json.Unmarshal([]byte(test.jason), &result))
			assert.Equal(t, test.expected, result)
		})
	}
}
