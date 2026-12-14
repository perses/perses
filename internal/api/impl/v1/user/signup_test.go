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
	"testing"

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
