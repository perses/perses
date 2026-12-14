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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	databaseModel "github.com/perses/perses/internal/api/database/model"
	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/globalrolebinding"
	"github.com/perses/perses/internal/api/interface/v1/rolebinding"
	"github.com/perses/perses/internal/api/interface/v1/user"
	"github.com/perses/perses/internal/api/utils"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
)

func rb(subjects ...v1.Subject) *v1.RoleBinding {
	return &v1.RoleBinding{Spec: v1.RoleBindingSpec{Subjects: subjects}}
}

func grb(subjects ...v1.Subject) *v1.GlobalRoleBinding {
	return &v1.GlobalRoleBinding{Spec: v1.RoleBindingSpec{Subjects: subjects}}
}

func userSubject(name string) v1.Subject {
	return v1.Subject{Kind: v1.KindUser, Name: name}
}

func TestIsUserBound(t *testing.T) {
	tests := []struct {
		name string
		user string
		rbs  []*v1.RoleBinding
		grbs []*v1.GlobalRoleBinding
		want bool
	}{
		{name: "no bindings", user: "future", want: false},
		{name: "user subject of a RoleBinding", user: "future", rbs: []*v1.RoleBinding{rb(userSubject("future"))}, want: true},
		{name: "user subject of a GlobalRoleBinding", user: "future", grbs: []*v1.GlobalRoleBinding{grb(userSubject("future"))}, want: true},
		{name: "user is not the first subject", user: "future", rbs: []*v1.RoleBinding{rb(userSubject("alice"), userSubject("future"))}, want: true},
		{name: "name differs by case", user: "future", grbs: []*v1.GlobalRoleBinding{grb(userSubject("Future"))}, want: true},
		{name: "subject of another kind", user: "future", rbs: []*v1.RoleBinding{rb(v1.Subject{Kind: v1.Kind("Group"), Name: "future"})}, want: false},
		{name: "wildcard subject", user: "anyone", grbs: []*v1.GlobalRoleBinding{grb(userSubject("*"))}, want: false},
		{name: "prefix of a bound name", user: "fut", rbs: []*v1.RoleBinding{rb(userSubject("future"))}, want: false},
		{name: "bound to someone else", user: "future", rbs: []*v1.RoleBinding{rb(userSubject("alice"))}, grbs: []*v1.GlobalRoleBinding{grb(userSubject("alice"))}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, isUserBound(test.user, test.rbs, test.grbs))
		})
	}
}

func newBenchBindings(n int) ([]*v1.RoleBinding, []*v1.GlobalRoleBinding) {
	rbs := make([]*v1.RoleBinding, 0, n/2)
	grbs := make([]*v1.GlobalRoleBinding, 0, n-n/2)
	subjects := func(i int) []v1.Subject {
		s := make([]v1.Subject, 0, 5)
		for j := range 5 {
			s = append(s, userSubject(fmt.Sprintf("user-%d-%d", i, j)))
		}
		return s
	}
	for i := range n {
		if i%2 == 0 {
			rbs = append(rbs, rb(subjects(i)...))
		} else {
			grbs = append(grbs, grb(subjects(i)...))
		}
	}
	return rbs, grbs
}

func BenchmarkIsUserBound(b *testing.B) {
	for _, n := range []int{300, 3000} {
		b.Run(fmt.Sprintf("bindings=%d", n), func(b *testing.B) {
			rbs, grbs := newBenchBindings(n)
			b.ReportAllocs()
			for b.Loop() {
				if isUserBound("nobody", rbs, grbs) {
					b.Fatal("unexpected match")
				}
			}
		})
	}
}

type stubUserDAO struct {
	user.DAO
	createErr error
	created   bool
}

func (d *stubUserDAO) Create(_ *v1.User) error {
	d.created = true
	return d.createErr
}

type stubRoleBindingDAO struct {
	rolebinding.DAO
	list   []*v1.RoleBinding
	err    error
	listed bool
}

func (d *stubRoleBindingDAO) List(_ *rolebinding.Query) ([]*v1.RoleBinding, error) {
	d.listed = true
	return d.list, d.err
}

type stubGlobalRoleBindingDAO struct {
	globalrolebinding.DAO
	list   []*v1.GlobalRoleBinding
	err    error
	listed bool
}

func (d *stubGlobalRoleBindingDAO) List(_ *globalrolebinding.Query) ([]*v1.GlobalRoleBinding, error) {
	d.listed = true
	return d.list, d.err
}

type stubAuthz struct {
	authorization.Authorization
	enabled bool
}

func (a stubAuthz) IsEnabled() bool {
	return a.enabled
}

func (a stubAuthz) RefreshPermissionsAndRoles() error {
	return nil
}

func newContext(anonymous bool) *echo.Context {
	ctx := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/api/v1/users", nil), httptest.NewRecorder())
	ctx.Set(utils.ContextKeyAnonymous, anonymous)
	return ctx
}

func TestServiceCreateSignUp(t *testing.T) {
	bound := []*v1.RoleBinding{rb(userSubject("future"))}
	conflict := &databaseModel.Error{Key: "future", Code: databaseModel.ErrorCodeConflict}
	listErr := errors.New("db down")
	tests := []struct {
		name        string
		authz       bool
		ctx         *echo.Context
		bindings    []*v1.RoleBinding
		listErr     error
		globalBound []*v1.GlobalRoleBinding
		globalErr   error
		createErr   error
		wantErr     error
		wantListed  bool
		wantGlobal  bool
		wantCreated bool
	}{
		{name: "anonymous sign-up, free name", authz: true, ctx: newContext(true), wantListed: true, wantGlobal: true, wantCreated: true},
		{name: "anonymous sign-up, bound name", authz: true, ctx: newContext(true), bindings: bound, wantErr: errNameNotAvailable, wantListed: true, wantGlobal: true},
		{name: "anonymous sign-up, existing user", authz: true, ctx: newContext(true), createErr: conflict, wantErr: errNameNotAvailable, wantListed: true, wantGlobal: true, wantCreated: true},
		{name: "anonymous sign-up, name in a GlobalRoleBinding", authz: true, ctx: newContext(true), globalBound: []*v1.GlobalRoleBinding{grb(userSubject("future"))}, wantErr: errNameNotAvailable, wantListed: true, wantGlobal: true},
		{name: "anonymous sign-up, global listing fails", authz: true, ctx: newContext(true), globalErr: listErr, wantErr: apiInterface.InternalError, wantListed: true, wantGlobal: true},
		{name: "anonymous sign-up, listing fails", authz: true, ctx: newContext(true), listErr: listErr, wantErr: apiInterface.InternalError, wantListed: true},
		{name: "authorization disabled", authz: false, ctx: newContext(true), bindings: bound, wantCreated: true},
		{name: "provisioning (nil context)", authz: true, ctx: nil, bindings: bound, wantCreated: true},
		{name: "authenticated route", authz: true, ctx: newContext(false), bindings: bound, wantCreated: true},
		{name: "existing user outside a sign-up", authz: true, ctx: nil, createErr: conflict, wantErr: conflict, wantCreated: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			userDAO := &stubUserDAO{createErr: test.createErr}
			rbDAO := &stubRoleBindingDAO{list: test.bindings, err: test.listErr}
			grbDAO := &stubGlobalRoleBindingDAO{list: test.globalBound, err: test.globalErr}
			svc := NewService(userDAO, rbDAO, grbDAO, stubAuthz{enabled: test.authz})
			usr := &v1.User{Kind: v1.KindUser, Metadata: *v1.NewMetadata("future")}
			_, err := svc.Create(test.ctx, usr)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			assert.Equal(t, test.wantListed, rbDAO.listed, "role bindings listed")
			assert.Equal(t, test.wantGlobal, grbDAO.listed, "global role bindings listed")
			assert.Equal(t, test.wantCreated, userDAO.created, "Create called")
		})
	}
}
