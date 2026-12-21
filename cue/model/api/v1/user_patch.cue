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

#User: kind!: #KindUser

// Reproduce the validation done on the Golang side.
#UserSpec: {
	// Redeclared from the generated file: CUE references are lexical, so the
	// fields used by the conditions below must be declared in this struct.
	nativeProvider?: _

	if (*nativeProvider | null) != null {
		nativeProvider: {
			password?:     string
			passwordHash?: string
			// password and passwordHash are mutually exclusive.
			if (*password | "") != "" {
				passwordHash?: ""
			}
		}
		// The native credentials and the OAuth providers are mutually exclusive.
		if (*nativeProvider.password | "") != "" || (*nativeProvider.passwordHash | "") != "" {
			oauthProviders?: null | []
		}
	}
}
