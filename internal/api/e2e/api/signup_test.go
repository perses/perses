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

//go:build integration

package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gavv/httpexpect/v2"
	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/dependency"
	e2eframework "github.com/perses/perses/internal/api/e2e/framework"
	"github.com/perses/perses/internal/api/utils"
	modelAPI "github.com/perses/perses/pkg/model/api"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
)

const signUpRefusedMessage = "document already exists: the user name is not available"

func signUp(expect *httpexpect.Expect, usr *modelV1.User) *httpexpect.Response {
	return expect.POST(fmt.Sprintf("%s/%s", utils.APIV1Prefix, utils.PathUser)).
		WithJSON(usr).
		Expect()
}

// assertSignUpRefused checks the sign-up got the 409 and, when the user didn't exist before, that nothing was stored.
func assertSignUpRefused(t *testing.T, resp *httpexpect.Response, manager dependency.Manager, name string, existedBefore bool) {
	resp.Status(http.StatusConflict).
		JSON().Object().Value("message").String().IsEqual(signUpRefusedMessage)
	if existedBefore {
		return
	}
	_, err := manager.Persistence().GetUser().Get(name)
	assert.True(t, databaseModel.IsKeyNotFound(err), "the user %q must not be created, got %v", name, err)
}

func bindUser[T *modelV1.RoleBinding | *modelV1.GlobalRoleBinding](binding T, userName string) T {
	subjects := []modelV1.Subject{{Kind: modelV1.KindUser, Name: userName}}
	switch b := any(binding).(type) {
	case *modelV1.RoleBinding:
		b.Spec.Subjects = subjects
	case *modelV1.GlobalRoleBinding:
		b.Spec.Subjects = subjects
	}
	return binding
}

func TestSignUpRefusesBoundNames(t *testing.T) {
	e2eframework.WithServerAuthConfig(t, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager, token string) []modelAPI.Entity {
		project := e2eframework.NewProject("signup")
		futureBinding := bindUser(e2eframework.NewRoleBinding("signup", "future"), "future")
		globalBinding := bindUser(e2eframework.NewGlobalRoleBinding("future-admin"), "future-admin")
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), project, futureBinding, globalBinding)

		t.Run("free name", func(t *testing.T) {
			signUp(expect, e2eframework.NewUser("free", "password")).Status(http.StatusOK)
		})
		t.Run("name bound in a RoleBinding", func(t *testing.T) {
			assertSignUpRefused(t, signUp(expect, e2eframework.NewUser("future", "password")), manager, "future", false)
		})
		t.Run("name bound in a GlobalRoleBinding", func(t *testing.T) {
			assertSignUpRefused(t, signUp(expect, e2eframework.NewUser("future-admin", "password")), manager, "future-admin", false)
		})
		t.Run("bound name with another case", func(t *testing.T) {
			assertSignUpRefused(t, signUp(expect, e2eframework.NewUser("Future", "password")), manager, "Future", false)
		})
		t.Run("bound name with oauthProviders", func(t *testing.T) {
			usr := e2eframework.NewUser("future", "")
			usr.Spec.NativeProvider = modelV1.NativeProvider{}
			usr.Spec.OauthProviders = []modelV1.OAuthProvider{{Issuer: "https://issuer.example.com", Email: "future@example.com"}}
			assertSignUpRefused(t, signUp(expect, usr), manager, "future", false)
		})
		t.Run("authenticated caller", func(t *testing.T) {
			resp := expect.POST(fmt.Sprintf("%s/%s", utils.APIV1Prefix, utils.PathUser)).
				WithHeader(e2eframework.CreateAuthorizationHeader(token)).
				WithJSON(e2eframework.NewUser("future", "password")).
				Expect()
			assertSignUpRefused(t, resp, manager, "future", false)
		})
		t.Run("existing user", func(t *testing.T) {
			signUp(expect, e2eframework.NewUser("taken", "password")).Status(http.StatusOK)
			assertSignUpRefused(t, signUp(expect, e2eframework.NewUser("taken", "password")), manager, "taken", true)
		})
		t.Run("name free again once its binding is deleted", func(t *testing.T) {
			assert.NoError(t, manager.Persistence().GetRoleBinding().Delete("signup", "future"))
			signUp(expect, e2eframework.NewUser("future", "password")).Status(http.StatusOK)
		})
		// the RoleBinding "future" was deleted by the last subtest.
		return []modelAPI.Entity{
			project,
			globalBinding,
			e2eframework.NewUser("free", "password"),
			e2eframework.NewUser("taken", "password"),
			e2eframework.NewUser("future", "password"),
		}
	})
}

func TestSignUpRefusesDeletedUserName(t *testing.T) {
	e2eframework.WithServerConfig(t, e2eframework.DefaultAuthConfig(), func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		signUp(expect, e2eframework.NewUser("eve", "password")).Status(http.StatusOK)
		binding := bindUser(e2eframework.NewGlobalRoleBinding("eve"), "eve")
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), binding)
		assert.NoError(t, manager.Persistence().GetUser().Delete("eve"))

		assertSignUpRefused(t, signUp(expect, e2eframework.NewUser("eve", "password")), manager, "eve", false)
		return []modelAPI.Entity{binding}
	})
}

func TestSignUpIgnoresWildcardSubject(t *testing.T) {
	e2eframework.WithServerConfig(t, e2eframework.DefaultAuthConfig(), func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		binding := bindUser(e2eframework.NewGlobalRoleBinding("everyone"), modelV1.WildcardUser)
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), binding)

		signUp(expect, e2eframework.NewUser("anyone", "password")).Status(http.StatusOK)
		return []modelAPI.Entity{binding, e2eframework.NewUser("anyone", "password")}
	})
}

func TestSignUpWithoutAuthIgnoresBindings(t *testing.T) {
	e2eframework.WithServer(t, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		project := e2eframework.NewProject("signup")
		binding := bindUser(e2eframework.NewRoleBinding("signup", "future"), "future")
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), project, binding)

		signUp(expect, e2eframework.NewUser("future", "password")).Status(http.StatusOK)
		return []modelAPI.Entity{project, binding, e2eframework.NewUser("future", "password")}
	})
}
