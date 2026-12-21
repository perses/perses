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

import "strings"

#FolderItem: {
	kind!: #KindDashboard | #KindFolder
	name:  strings.MinRunes(1)
	// Redeclared from the generated file: CUE references are lexical, so the
	// fields used below must be declared in this struct.
	items?: null | [...#FolderItem]
	if kind == #KindFolder {
		name: !~"^\\.\\.?$"
	}
	if kind == #KindDashboard {
		items?: null | []
	}
	_items: [
		if (*items | null) != null {items},
		[],
	][0]
	_subfolders:       [for item in _items if item.kind == #KindFolder {item.name}]
	_uniqueSubfolders: len({for name in _subfolders {"\(name)": true}}) & len(_subfolders)
	// Collect dashboard names recursively for the folder-wide uniqueness check.
	_dashboards: [
		if kind == #KindDashboard {name},
		for item in _items for dashboard in item._dashboards {dashboard},
	]
}

#Folder: {
	kind!: #KindFolder
	spec:  *#FolderSpec | null
	_items: [
		if (*spec.items | null) != null {spec.items},
		[],
	][0]
	_subfolders:       [for item in _items if item.kind == #KindFolder {item.name}]
	_uniqueSubfolders: len({for name in _subfolders {"\(name)": true}}) & len(_subfolders)
	_dashboards:       [for item in _items for dashboard in item._dashboards {dashboard}]
	_uniqueDashboards: len({for name in _dashboards {"\(name)": true}}) & len(_dashboards)
}
