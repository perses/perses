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
	"fmt"
	"strings"

	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/globalrolebinding"
	"github.com/perses/perses/internal/api/interface/v1/rolebinding"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/sirupsen/logrus"
)

// errNameNotAvailable is returned (as a 409) when an anonymous sign-up asks for a name that is already used by a user
// or by a role binding. Both cases return the same error, so the caller cannot tell them apart.
var errNameNotAvailable = fmt.Errorf("%w: the user name is not available", apiInterface.ConflictError)

// checkNameAvailable refuses a name that a RoleBinding or a GlobalRoleBinding gives roles to.
// Otherwise, the anonymous sign-up of that name would grant these roles to the caller.
func (s *service) checkNameAvailable(name string) error {
	// An empty query lists the bindings of every project.
	roleBindings, err := s.roleBindingDAO.List(&rolebinding.Query{})
	if err != nil {
		logrus.WithError(err).Error("unable to list the role bindings during a sign-up")
		return apiInterface.InternalError
	}
	globalRoleBindings, err := s.globalRoleBindingDAO.List(&globalrolebinding.Query{})
	if err != nil {
		logrus.WithError(err).Error("unable to list the global role bindings during a sign-up")
		return apiInterface.InternalError
	}
	if isUserBound(name, roleBindings, globalRoleBindings) {
		logrus.Debugf("sign-up of %q refused: a role binding names this user", name)
		return errNameNotAvailable
	}
	return nil
}

// isUserBound returns true when the given name is a User subject of at least one RoleBinding or GlobalRoleBinding.
// The names are compared ignoring the case, as a defense in depth: the database lowercases the name after this check
// when it isn't case sensitive, and its collation can ignore the case.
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
