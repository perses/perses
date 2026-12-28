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

package tab

import (
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
)

type GridItem struct {
	X int
	Y int
	W int
	H int
}

type PanelGroup struct {
	Title   string
	Options []panelgroup.Option
	// nil unless added with AddCustomPanelGroup
	Positions []GridItem
}

type Tab struct {
	Name        string
	DisplayName string
	Description string
	PanelGroups []PanelGroup
}

type Option func(builder *Builder) error

type Builder struct {
	Tab `json:",inline" yaml:",inline"`
}

// New creates a tab builder. The name is the tab identifier used in URLs.
func New(name string, options ...Option) (Builder, error) {
	builder := &Builder{Tab: Tab{Name: name}}
	for _, opt := range options {
		if err := opt(builder); err != nil {
			return *builder, err
		}
	}
	return *builder, nil
}
