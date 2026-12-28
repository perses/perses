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

// DisplayName sets the tab label (the tab name when not set).
func DisplayName(displayName string) Option {
	return func(builder *Builder) error {
		builder.DisplayName = displayName
		return nil
	}
}

func Description(description string) Option {
	return func(builder *Builder) error {
		builder.Description = description
		return nil
	}
}

// AddPanelGroup works like dashboard.AddPanelGroup.
func AddPanelGroup(title string, options ...panelgroup.Option) Option {
	return func(builder *Builder) error {
		builder.PanelGroups = append(builder.PanelGroups, PanelGroup{Title: title, Options: options})
		return nil
	}
}

// AddCustomPanelGroup works like dashboard.AddCustomPanelGroup.
func AddCustomPanelGroup(title string, positions []GridItem, options ...panelgroup.Option) Option {
	return func(builder *Builder) error {
		if positions == nil {
			positions = []GridItem{}
		}
		builder.PanelGroups = append(builder.PanelGroups, PanelGroup{Title: title, Options: options, Positions: positions})
		return nil
	}
}
