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

// basicAuth, authorization and oauth are mutually exclusive. tlsConfig can be combined with any of them.
#SecretSpec: {
	// Redeclared from the generated file: CUE references are lexical, so the
	// fields used below must be declared in this struct.
	basicAuth?:     _
	authorization?: _
	oauth?:         _
	_auths: [
		if (*basicAuth | null) != null {"basicAuth"},
		if (*authorization | null) != null {"authorization"},
		if (*oauth | null) != null {"oauth"},
	]
	_authCount: len(_auths) & <=1
}
