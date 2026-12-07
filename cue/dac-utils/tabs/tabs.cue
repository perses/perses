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

// Builds a dashboard organized in tabs, for the `#tabs` parameter of the `dashboard` package.
// Panel keys are "<tab index>_<panel group index>_<panel index>".

package tabs

import (
	"github.com/perses/spec/cue/common"
	"github.com/perses/spec/cue/dashboard"
	panelGroupBuilder "github.com/perses/perses/cue/dac-utils/panelgroup"
)

// expected user inputs
#input: [...{
	#name:     string
	#display?: common.#Display
	#panelGroups: [...panelGroupBuilder]
}]

// first tab when not set
#defaultTab?: string

// intermediary compute
#groups: [for tabIndex, tab in #input {
	[for groupIndex, group in tab.#panelGroups {
		group & {#groupIndex: "\(tabIndex)_\(groupIndex)"}
	}]
}]

#defaultTabIndexes: [for i, tab in #input if #defaultTab != _|_ if tab.#name == #defaultTab {i}]

if #defaultTab != _|_ && len(#defaultTabIndexes) == 0 {
	#defaultTabMustMatchATab: error("#defaultTab \"\(#defaultTab)\" does not match the #name of any tab")
}

// output (the spec requires at least one tab)
if len(#input) > 0 {
	layout: dashboard.#TabsLayout & {
		spec: {
			tabs: [for tabIndex, tab in #input {
				name: tab.#name
				if tab.#display != _|_ {
					display: tab.#display
				}
				layouts: [for group in #groups[tabIndex] {group.layout}]
			}]
			if len(#defaultTabIndexes) > 0 {
				defaultTab: #defaultTabIndexes[0]
			}
		}
	}
}

panels: {for groups in #groups for group in groups {group.panels}}
