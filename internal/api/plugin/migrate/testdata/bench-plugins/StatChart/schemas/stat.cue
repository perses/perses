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

package model

import (
	"github.com/perses/shared/cue/common"
)

kind: "StatChart"
spec: close({
	calculation:  common.#calculation
	metricLabel?: common.#metricLabel
	format?:      common.#format
	thresholds?:  common.#thresholds
	sparkline?: close({
		color?: string
		width?: number
	})
	valueFontSize?:  number
	legendFontSize?: number
	colorMode?:      *"value" | "background_solid" | "none"
	legendMode?:     *"auto" | "on" | "off"
	orientation?:    *"auto" | "horizontal" | "vertical"
	seriesColumns?:  >=1 & <=12
	mappings?:       [...common.#mappings]
})
