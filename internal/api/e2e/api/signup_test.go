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
	"path/filepath"
	"testing"

	"github.com/gavv/httpexpect/v2"
	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/dependency"
	e2eframework "github.com/perses/perses/internal/api/e2e/framework"
	"github.com/perses/perses/internal/api/provisioning"
	"github.com/perses/perses/internal/api/utils"
	modelAPI "github.com/perses/perses/pkg/model/api"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/perses/pkg/model/api/v1/secret"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			require.NoError(t, manager.Persistence().GetRoleBinding().Delete("signup", "future"))
			signUp(expect, e2eframework.NewUser("future", "password")).Status(http.StatusOK)
		})
		// The RoleBinding "future" goes with the project. Only the users that exist are cleaned up, so that the cleanup
		// still works when a subtest fails or isn't selected.
		entities := []modelAPI.Entity{project, globalBinding}
		for _, name := range []string{"free", "taken", "future"} {
			if _, err := manager.Persistence().GetUser().Get(name); err == nil {
				entities = append(entities, e2eframework.NewUser(name, "password"))
			}
		}
		return entities
	})
}

func TestSignUpRefusesDeletedUserName(t *testing.T) {
	e2eframework.WithServerConfig(t, e2eframework.DefaultAuthConfig(), func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		signUp(expect, e2eframework.NewUser("eve", "password")).Status(http.StatusOK)
		binding := bindUser(e2eframework.NewGlobalRoleBinding("eve"), "eve")
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), binding)
		require.NoError(t, manager.Persistence().GetUser().Delete("eve"))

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

// TestSignUpUnavailableWithoutNativeProvider checks no account can be created when the native provider is disabled.
func TestSignUpUnavailableWithoutNativeProvider(t *testing.T) {
	providerServer, providerConfig := e2eframework.NewOIDCProviderTestServer(t, nil)
	defer providerServer.Close()

	conf := e2eframework.DefaultAuthConfig()
	conf.Security.Authentication.Providers.EnableNative = false
	conf.Security.Authentication.Providers.OIDC = append(conf.Security.Authentication.Providers.OIDC, providerConfig)
	conf.Security.EncryptionKey = secret.Hidden("=tW$56zytgB&3jN2E%7-+qrGZE?v6LCc")
	require.NoError(t, conf.Security.Verify())
	require.True(t, conf.Security.Authentication.DisableSignUp)

	e2eframework.WithServerConfig(t, conf, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		// The sign-up route isn't registered, and echo answers 405 as GET /api/v1/users exists.
		signUp(expect, e2eframework.NewUser("squatter", "password")).Status(http.StatusMethodNotAllowed)
		_, err := manager.Persistence().GetUser().Get("squatter")
		assert.True(t, databaseModel.IsKeyNotFound(err), "the user must not be created, got %v", err)
		return nil
	})
}

// TestOIDCLoginGetsRoleBoundInAdvance checks a binding created before the first login still applies to the OIDC user.
func TestOIDCLoginGetsRoleBoundInAdvance(t *testing.T) {
	providerServer, providerConfig := e2eframework.NewOIDCProviderTestServer(t, nil)
	defer providerServer.Close()

	conf := e2eframework.DefaultAuthConfig()
	conf.Security.Authentication.Providers.OIDC = append(conf.Security.Authentication.Providers.OIDC, providerConfig)

	e2eframework.WithServerConfig(t, conf, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		globalRole := e2eframework.NewGlobalRole("admin")
		binding := bindUser(e2eframework.NewGlobalRoleBinding("oidc-admin"), "john.doeOIDC")
		binding.Spec.Role = "admin"
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), globalRole, binding)

		token := oidcDeviceCodeLogin(expect, providerConfig.SlugID)

		created := e2eframework.NewGlobalRole("created-by-oidc")
		expect.POST(fmt.Sprintf("%s/%s", utils.APIV1Prefix, utils.PathGlobalRole)).
			WithJSON(created).
			WithHeader(e2eframework.CreateAuthorizationHeader(token)).
			Expect().
			Status(http.StatusOK)

		return []modelAPI.Entity{
			e2eframework.NewUser("john.doeOIDC", ""),
			globalRole,
			binding,
			created,
		}
	})
}

// TestProvisioningCreatesUserNamedByBinding checks provisioning still creates a user named by a provisioned binding.
func TestProvisioningCreatesUserNamedByBinding(t *testing.T) {
	e2eframework.WithServerConfig(t, e2eframework.DefaultAuthConfig(), func(_ *httptest.Server, _ *httpexpect.Expect, manager dependency.Manager) []modelAPI.Entity {
		binding := bindUser(e2eframework.NewGlobalRoleBinding("provisioned"), "provisioned")
		user := e2eframework.NewUser("provisioned", "password")

		dir := t.TempDir()
		// the file names make the binding read before the user.
		writeEntityToFile(t, filepath.Join(dir, "a_binding.json"), binding)
		writeEntityToFile(t, filepath.Join(dir, "z_user.json"), user)

		task, _ := provisioning.New(manager.Service(), []string{dir}, true)
		require.NoError(t, task.Execute(t.Context(), func() {}))

		_, err := manager.Persistence().GetGlobalRoleBinding().Get("provisioned")
		require.NoError(t, err, "the binding must be provisioned")
		_, err = manager.Persistence().GetUser().Get("provisioned")
		assert.NoError(t, err, "the provisioned user must be created")
		return []modelAPI.Entity{binding, user}
	})
}
