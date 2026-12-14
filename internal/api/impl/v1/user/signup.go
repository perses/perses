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

package user

import (
	"strings"

	v1 "github.com/perses/perses/pkg/model/api/v1"
)

// isUserBound returns true when the given name is a User subject of at least one RoleBinding or GlobalRoleBinding.
// The names are compared ignoring the case, because the native login puts the login as typed by the user in the token.
func isUserBound(name string, roleBindings []*v1.RoleBinding, globalRoleBindings []*v1.GlobalRoleBinding) bool {
	for _, rb := range roleBindings {
		if hasUserSubject(name, rb.Spec.Subjects) {
			return true
		}
	}
	for _, grb := range globalRoleBindings {
		if hasUserSubject(name, grb.Spec.Subjects) {
			return true
		}
	}
	return false
}

func hasUserSubject(name string, subjects []v1.Subject) bool {
	for _, subject := range subjects {
		if subject.Kind == v1.KindUser && strings.EqualFold(subject.Name, name) {
			return true
		}
	}
	return false
}
