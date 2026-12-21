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

import "github.com/perses/spec/cue/dashboard/variable"

#Variable: kind: *#KindVariable | =~"(?i)^Var[i\u0130]able$"

#GlobalVariable: kind: *#KindGlobalVariable | =~"(?i)^GlobalVar[i\u0130]able$"

// The content of spec depends on the kind, which Go types cannot express.
#VariableSpec: {
	kind: variable.#KindText
	spec: variable.#TextSpec
} | {
	kind: variable.#KindList
	spec: variable.#ListSpec
}
