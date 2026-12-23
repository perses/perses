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

package config

// Experimental contains the features that are not stable yet. Behavior and config may change in the future.
type Experimental struct {
	// EnableNextComponents makes the UI render the `next` (Base UI) components instead of the MUI ones.
	// Defaults to false (MUI components) when omitted.
	EnableNextComponents bool `json:"enable_next_components,omitempty" yaml:"enable_next_components,omitempty"`
}
