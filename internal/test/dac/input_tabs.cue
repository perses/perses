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

package tabstest

import (
	dashboardBuilder "github.com/perses/perses/cue/dac-utils/dashboard"
	panelGroupBuilder "github.com/perses/perses/cue/dac-utils/panelgroup"
	tabsBuilder "github.com/perses/perses/cue/dac-utils/tabs"
)

#markdownPanel: {
	#title: string
	kind:   "Panel"
	spec: {
		display: name: #title
		plugin: {kind: "Markdown", spec: text: #title}
	}
}

dashboardBuilder & {
	#name:    "tabs"
	#project: "perses"
	#tabs: tabsBuilder & {
		#defaultTab: "details"
		#input: [
			{
				#name: "overview"
				#display: name: "Overview"
				#panelGroups: [
					panelGroupBuilder & {
						#title:  "CPU"
						#cols:   2
						#panels: [#markdownPanel & {#title: "cpu"}, #markdownPanel & {#title: "memory"}]
					},
					panelGroupBuilder & {
						#title:  "Empty"
						#cols:   1
						#panels: []
					},
				]
			},
			{
				#name: "details"
				#panelGroups: [
					panelGroupBuilder & {
						#title:       "Disk"
						#cols:        1
						#isCollapsed: true
						#panels:      [#markdownPanel & {#title: "disk"}]
					},
				]
			},
		]
	}
}
