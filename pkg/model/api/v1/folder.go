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
	"strings"

	modelAPI "github.com/perses/perses/pkg/model/api"
)

type FolderDisplay struct {
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// FolderItem is a single node in the folder tree. Kind is either "Dashboard" or "Folder".
// When Kind is "Folder", Items holds the nested children.
type FolderItem struct {
	// Kind can only have two values: `Dashboard` or `Folder`
	Kind Kind `json:"kind" yaml:"kind"`
	// Name is the reference to the dashboard when `Kind` is equal to `Dashboard`.
	// When `Kind` is equal to `Folder`, then it's just the name of the folder.
	Name  string       `json:"name" yaml:"name"`
	Items []FolderItem `json:"items,omitempty" yaml:"items,omitempty"`
}

func (f *FolderItem) UnmarshalJSON(data []byte) error {
	var tmp FolderItem
	type plain FolderItem
	if err := json.Unmarshal(data, (*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*f = tmp
	return nil
}

func (f *FolderItem) UnmarshalYAML(unmarshal func(any) error) error {
	var tmp FolderItem
	type plain FolderItem
	if err := unmarshal((*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*f = tmp
	return nil
}

func (f *FolderItem) validate() error {
	if f.Kind != KindDashboard && f.Kind != KindFolder {
		return fmt.Errorf("kind can only be %q or %q but not %q", KindDashboard, KindFolder, f.Kind)
	}
	if len(f.Name) == 0 {
		return fmt.Errorf("name is required")
	}
	// Browsers normalize the "." and ".." path segments, even when URL-encoded, so a sub-folder with such a name
	// can't be reached through its URL.
	if f.Kind == KindFolder && (f.Name == "." || f.Name == "..") {
		return fmt.Errorf("sub-folder name %q is not allowed", f.Name)
	}
	if f.Kind == KindDashboard && len(f.Items) > 0 {
		return fmt.Errorf("when kind is equal to %q, then items must be empty", KindDashboard)
	}
	return nil
}

type FolderSpec struct {
	Display *FolderDisplay `json:"display,omitempty" yaml:"display,omitempty"`
	Items   []FolderItem   `json:"items,omitempty" yaml:"items,omitempty"`
}

type Folder struct {
	Kind     Kind            `json:"kind" yaml:"kind"`
	Metadata ProjectMetadata `json:"metadata" yaml:"metadata"`
	Spec     FolderSpec      `json:"spec" yaml:"spec"`
}

func (f *Folder) GetMetadata() modelAPI.Metadata {
	return &f.Metadata
}

func (f *Folder) GetKind() string {
	return string(f.Kind)
}

func (f *Folder) GetSpec() any {
	return f.Spec
}

func (f *Folder) UnmarshalJSON(data []byte) error {
	var tmp Folder
	type plain Folder
	if err := json.Unmarshal(data, (*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*f = tmp
	return nil
}

func (f *Folder) UnmarshalYAML(unmarshal func(any) error) error {
	var tmp Folder
	type plain Folder
	if err := unmarshal((*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*f = tmp
	return nil
}

func (f *Folder) validate() error {
	if f.Kind != KindFolder {
		return fmt.Errorf("invalid kind: %q for a Folder type", f.Kind)
	}
	return f.validateItems(f.Spec.Items, make([]string, 0, 16), make(map[string]struct{}))
}

// validateItems walks the folder tree once and verifies two rules:
//
//   - A dashboard is referenced only once in the whole folder. Otherwise, the UI can't tell from which sub-folder the
//     dashboard is coming from: the link is https://perses-dev/project/<your_project>/folders/<folder_name>/<dashboard_name>,
//     and the folder tree can't be put in the URL as its depth is not limited.
//   - Sibling sub-folders have different names. The UI reaches a sub-folder through the path made of the folder names,
//     so two siblings with the same name share a path and one of them can't be reached. The same name can still be used
//     under different parents, and by a sub-folder and a dashboard at the same level.
//
// path holds the names of the sub-folders leading to items, empty at the root of the folder.
func (f *Folder) validateItems(items []FolderItem, path []string, dashboards map[string]struct{}) error {
	subFolders := make(map[string]struct{})
	for _, item := range items {
		if item.Kind == KindDashboard {
			if _, exists := dashboards[item.Name]; exists {
				return fmt.Errorf("dashboard %q is referenced multiple times in the folder %q", item.Name, f.Metadata.Name)
			}
			dashboards[item.Name] = struct{}{}
			continue
		}
		if _, exists := subFolders[item.Name]; exists {
			if len(path) == 0 {
				return fmt.Errorf("sub-folder %q is defined multiple times at the root of the folder %q", item.Name, f.Metadata.Name)
			}
			return fmt.Errorf("sub-folder %q is defined multiple times under %q in the folder %q", item.Name, strings.Join(path, "/"), f.Metadata.Name)
		}
		subFolders[item.Name] = struct{}{}
		if err := f.validateItems(item.Items, append(path, item.Name), dashboards); err != nil {
			return err
		}
	}
	return nil
}
