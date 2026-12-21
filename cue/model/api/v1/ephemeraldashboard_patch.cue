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

import "github.com/perses/spec/cue/dashboard"

#EphemeralDashboard: kind!: =~"(?i)^EphemeralDashboard$"

// The pinned dashboard schema omits annotations. Remove this when the dependency includes perses/spec#150.
#EphemeralDashboardSpec: annotations?: null | [...dashboard.#AnnotationSpec]
