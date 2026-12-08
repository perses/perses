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

package databasesql

import (
	"testing"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/interface/v1/dashboard"
	"github.com/perses/perses/internal/api/interface/v1/datasource"
	"github.com/perses/perses/internal/api/interface/v1/ephemeraldashboard"
	"github.com/perses/perses/internal/api/interface/v1/folder"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	"github.com/perses/perses/internal/api/interface/v1/globalrole"
	"github.com/perses/perses/internal/api/interface/v1/globalrolebinding"
	"github.com/perses/perses/internal/api/interface/v1/globalsecret"
	"github.com/perses/perses/internal/api/interface/v1/globalvariable"
	"github.com/perses/perses/internal/api/interface/v1/project"
	"github.com/perses/perses/internal/api/interface/v1/role"
	"github.com/perses/perses/internal/api/interface/v1/rolebinding"
	"github.com/perses/perses/internal/api/interface/v1/secret"
	"github.com/perses/perses/internal/api/interface/v1/user"
	"github.com/perses/perses/internal/api/interface/v1/variable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateProjectResourceSelectQuery(t *testing.T) {
	testSuite := []struct {
		title    string
		project  string
		projects []string
		name     string
		sqlQuery string
		sqlArgs  []any
	}{
		{
			title:    "no project with a prefix name",
			project:  "",
			name:     "test",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ?",
			sqlArgs:  []any{"test%"},
		},
		{
			title:    "with a prefix name",
			project:  "",
			name:     "test",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ?",
			sqlArgs:  []any{"test%"},
		},
		{
			title:    "a project with a prefix name",
			project:  "foo",
			name:     "bar",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ? AND project = ?",
			sqlArgs:  []any{"bar%", "foo"},
		},
		{
			title:    "a prefix name with an underscore is escaped",
			project:  "",
			name:     "foo_bar",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ?",
			sqlArgs:  []any{`foo\_bar%`},
		},
		{
			title:    "a prefix name with a percent sign is escaped",
			project:  "",
			name:     "100%",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ?",
			sqlArgs:  []any{`100\%%`},
		},
		{
			title:    "a prefix name with a backslash is escaped",
			project:  "",
			name:     `foo\bar`,
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ?",
			sqlArgs:  []any{`foo\\bar%`},
		},
		{
			title:    "empty query",
			project:  "",
			name:     "",
			sqlQuery: "SELECT doc FROM perses.dashboard",
		},
		{
			title:    "several projects",
			projects: []string{"foo", "bar"},
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE project IN (?, ?)",
			sqlArgs:  []any{"foo", "bar"},
		},
		{
			title:    "several projects with a prefix name",
			projects: []string{"foo", "bar"},
			name:     "test",
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE name LIKE ? AND project IN (?, ?)",
			sqlArgs:  []any{"test%", "foo", "bar"},
		},
		{
			title:    "several projects are lowercased as the database is case-insensitive",
			projects: []string{"Foo", "BAR"},
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE project IN (?, ?)",
			sqlArgs:  []any{"foo", "bar"},
		},
		{
			title:    "a project restricted by several projects",
			project:  "foo",
			projects: []string{"foo", "bar"},
			sqlQuery: "SELECT doc FROM perses.dashboard WHERE project = ? AND project IN (?, ?)",
			sqlArgs:  []any{"foo", "foo", "bar"},
		},
	}

	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			d := &DAO{}
			sqlQuery, args := d.generateSelectQuery("perses.dashboard", test.project, test.projects, test.name)
			assert.Equal(t, test.sqlQuery, sqlQuery)
			assert.Equal(t, test.sqlArgs, args)
		})
	}
}

func TestGenerateProjectResourceDeleteQuery(t *testing.T) {
	testSuite := []struct {
		title         string
		caseSensitive bool
		project       string
		projects      []string
		name          string
		sqlQuery      string
		sqlArgs       []any
	}{
		{
			title:    "a project",
			project:  "foo",
			sqlQuery: "DELETE FROM perses.dashboard WHERE project = ?",
			sqlArgs:  []any{"foo"},
		},
		{
			title:    "several projects with a prefix name",
			projects: []string{"foo", "bar"},
			name:     "test",
			sqlQuery: "DELETE FROM perses.dashboard WHERE name LIKE ? AND project IN (?, ?)",
			sqlArgs:  []any{"test%", "foo", "bar"},
		},
		{
			title:         "several projects are kept as is as the database is case-sensitive",
			caseSensitive: true,
			projects:      []string{"Foo", "bar"},
			sqlQuery:      "DELETE FROM perses.dashboard WHERE project IN (?, ?)",
			sqlArgs:       []any{"Foo", "bar"},
		},
	}

	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			d := &DAO{CaseSensitive: test.caseSensitive}
			sqlQuery, args := d.generateDeleteQuery("perses.dashboard", test.project, test.projects, test.name)
			assert.Equal(t, test.sqlQuery, sqlQuery)
			assert.Equal(t, test.sqlArgs, args)
		})
	}
}

// queryOfEveryKind returns a query of every kind, with the table it reads, and whether the resource is global.
func queryOfEveryKind() []struct {
	name     string
	query    databaseModel.Query
	table    string
	isGlobal bool
} {
	return []struct {
		name     string
		query    databaseModel.Query
		table    string
		isGlobal bool
	}{
		{name: "dashboard", query: &dashboard.Query{}, table: tableDashboard},
		{name: "datasource", query: &datasource.Query{}, table: tableDatasource},
		{name: "ephemeral dashboard", query: &ephemeraldashboard.Query{}, table: tableEphemeralDashboard},
		{name: "folder", query: &folder.Query{}, table: tableFolder},
		{name: "role", query: &role.Query{}, table: tableRole},
		{name: "role binding", query: &rolebinding.Query{}, table: tableRoleBinding},
		{name: "secret", query: &secret.Query{}, table: tableSecret},
		{name: "variable", query: &variable.Query{}, table: tableVariable},
		{name: "global datasource", query: &globaldatasource.Query{}, table: tableGlobalDatasource, isGlobal: true},
		{name: "global role", query: &globalrole.Query{}, table: tableGlobalRole, isGlobal: true},
		{name: "global role binding", query: &globalrolebinding.Query{}, table: tableGlobalRoleBinding, isGlobal: true},
		{name: "global secret", query: &globalsecret.Query{}, table: tableGlobalSecret, isGlobal: true},
		{name: "global variable", query: &globalvariable.Query{}, table: tableGlobalVariable, isGlobal: true},
		{name: "project", query: &project.Query{}, table: tableProject, isGlobal: true},
		{name: "user", query: &user.Query{}, table: tableUser, isGlobal: true},
	}
}

// TestBuildQueryRestrictedToProjects checks, for every kind, that the select and the delete queries are restricted to
// the projects of RestrictToProjects, which the queries of the global resources ignore.
func TestBuildQueryRestrictedToProjects(t *testing.T) {
	for _, test := range queryOfEveryKind() {
		t.Run(test.name, func(t *testing.T) {
			d := &DAO{SchemaName: "perses"}
			test.query.RestrictToProjects([]string{"Foo", "bar"})
			builders := []struct {
				name      string
				build     func(databaseModel.Query) (string, []any, error)
				statement string
			}{
				{name: "select", build: d.buildQuery, statement: "SELECT doc FROM perses." + test.table},
				{name: "delete", build: d.buildDeleteQuery, statement: "DELETE FROM perses." + test.table},
			}
			for _, builder := range builders {
				t.Run(builder.name, func(t *testing.T) {
					sqlQuery, args, err := builder.build(test.query)
					require.NoError(t, err)
					if test.isGlobal {
						assert.Equal(t, builder.statement, sqlQuery)
						assert.Empty(t, args)
						return
					}
					assert.Equal(t, builder.statement+" WHERE project IN (?, ?)", sqlQuery)
					assert.Equal(t, []any{"foo", "bar"}, args)
				})
			}
		})
	}
}

// TestBuildQueryRestrictedToNoProject checks, for every kind of project resource, that the select and the delete
// queries restricted to an empty list of projects match no resource, instead of the resources of every project.
func TestBuildQueryRestrictedToNoProject(t *testing.T) {
	for _, test := range queryOfEveryKind() {
		if test.isGlobal {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			d := &DAO{SchemaName: "perses"}
			test.query.RestrictToProjects(nil)

			sqlQuery, args, err := d.buildQuery(test.query)
			require.NoError(t, err)
			assert.Equal(t, "SELECT doc FROM perses."+test.table+" WHERE 0 = 1", sqlQuery)
			assert.Empty(t, args)

			sqlQuery, args, err = d.buildDeleteQuery(test.query)
			require.NoError(t, err)
			assert.Equal(t, "DELETE FROM perses."+test.table+" WHERE 0 = 1", sqlQuery)
			assert.Empty(t, args)
		})
	}
}
