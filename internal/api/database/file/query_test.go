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

package databasefile

import (
	"path/filepath"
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
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildQuery(t *testing.T) {
	testSuite := []struct {
		title              string
		query              databaseModel.Query
		expectedPaths      []string
		expectedNamePrefix string
	}{
		{
			title: "dashboardQuery",
			query: &dashboard.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPaths:      []string{filepath.Join("dashboards", "perses")},
			expectedNamePrefix: "meta",
		},
		{
			title: "dashboardQuery with empty project",
			query: &dashboard.Query{
				NamePrefix: "meta",
			},
			expectedPaths:      []string{"dashboards"},
			expectedNamePrefix: "meta",
		},
		{
			title: "datasourceQuery",
			query: &datasource.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPaths:      []string{filepath.Join("datasources", "perses")},
			expectedNamePrefix: "meta",
		},
		{
			title: "folderQuery",
			query: &folder.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPaths:      []string{filepath.Join("folders", "perses")},
			expectedNamePrefix: "meta",
		},
		{
			title: "dashboardQuery with several projects",
			query: &dashboard.Query{
				NamePrefix: "meta",
				Projects:   []string{"perses", "Demo"},
			},
			expectedPaths:      []string{filepath.Join("dashboards", "perses"), filepath.Join("dashboards", "demo")},
			expectedNamePrefix: "meta",
		},
		{
			title: "dashboardQuery with a project among several projects",
			query: &dashboard.Query{
				Project:  "perses",
				Projects: []string{"Perses", "demo"},
			},
			expectedPaths: []string{filepath.Join("dashboards", "perses")},
		},
		{
			title: "dashboardQuery with a project not among several projects",
			query: &dashboard.Query{
				Project:  "perses",
				Projects: []string{"demo"},
			},
			expectedPaths: []string{},
		},
		{
			title: "globalDatasourceQuery",
			query: &globaldatasource.Query{
				NamePrefix: "meta",
			},
			expectedPaths:      []string{"globaldatasources"},
			expectedNamePrefix: "meta",
		},
		{
			title: "projectQuery",
			query: &project.Query{
				NamePrefix: "meta",
			},
			expectedPaths:      []string{"projects"},
			expectedNamePrefix: "meta",
		},
	}

	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			d := &DAO{Folder: ""}
			result, prefix, err := d.buildQuery(test.query)
			assert.NoError(t, err)
			assert.ElementsMatch(t, test.expectedPaths, result)
			assert.Equal(t, test.expectedNamePrefix, prefix)
		})
	}
}

func TestBuildQueryRejectsInvalidProjects(t *testing.T) {
	d := &DAO{Folder: ""}
	_, _, err := d.buildQuery(&dashboard.Query{Projects: []string{"perses", "../secret"}})
	assert.True(t, databaseModel.IsKeyBadRequest(err))
}

// queryOfEveryKind returns a query of every kind, with the kind of resource it reads, and whether the resource is global.
func queryOfEveryKind() []struct {
	name     string
	query    databaseModel.Query
	kind     modelV1.Kind
	isGlobal bool
} {
	return []struct {
		name     string
		query    databaseModel.Query
		kind     modelV1.Kind
		isGlobal bool
	}{
		{name: "dashboard", query: &dashboard.Query{}, kind: modelV1.KindDashboard},
		{name: "datasource", query: &datasource.Query{}, kind: modelV1.KindDatasource},
		{name: "ephemeral dashboard", query: &ephemeraldashboard.Query{}, kind: modelV1.KindEphemeralDashboard},
		{name: "folder", query: &folder.Query{}, kind: modelV1.KindFolder},
		{name: "role", query: &role.Query{}, kind: modelV1.KindRole},
		{name: "role binding", query: &rolebinding.Query{}, kind: modelV1.KindRoleBinding},
		{name: "secret", query: &secret.Query{}, kind: modelV1.KindSecret},
		{name: "variable", query: &variable.Query{}, kind: modelV1.KindVariable},
		{name: "global datasource", query: &globaldatasource.Query{}, kind: modelV1.KindGlobalDatasource, isGlobal: true},
		{name: "global role", query: &globalrole.Query{}, kind: modelV1.KindGlobalRole, isGlobal: true},
		{name: "global role binding", query: &globalrolebinding.Query{}, kind: modelV1.KindGlobalRoleBinding, isGlobal: true},
		{name: "global secret", query: &globalsecret.Query{}, kind: modelV1.KindGlobalSecret, isGlobal: true},
		{name: "global variable", query: &globalvariable.Query{}, kind: modelV1.KindGlobalVariable, isGlobal: true},
		{name: "project", query: &project.Query{}, kind: modelV1.KindProject, isGlobal: true},
		{name: "user", query: &user.Query{}, kind: modelV1.KindUser, isGlobal: true},
	}
}

// TestBuildQueryRestrictedToProjects checks, for every kind, that only the folders of the projects of
// RestrictToProjects are read (and deleted), which the queries of the global resources ignore.
func TestBuildQueryRestrictedToProjects(t *testing.T) {
	for _, test := range queryOfEveryKind() {
		t.Run(test.name, func(t *testing.T) {
			d := &DAO{Folder: ""}
			test.query.RestrictToProjects([]string{"Foo", "bar"})

			result, _, err := d.buildQuery(test.query)
			require.NoError(t, err)
			kindFolder := modelV1.PluralKindMap[test.kind]
			if test.isGlobal {
				assert.Equal(t, []string{kindFolder}, result)
				return
			}
			assert.ElementsMatch(t, []string{filepath.Join(kindFolder, "foo"), filepath.Join(kindFolder, "bar")}, result)
		})
	}
}

// TestBuildQueryRestrictedToNoProject checks, for every kind of project resource, that a query restricted to an empty
// list of projects reads (and deletes) no folder, instead of the folders of every project.
func TestBuildQueryRestrictedToNoProject(t *testing.T) {
	for _, test := range queryOfEveryKind() {
		if test.isGlobal {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			d := &DAO{Folder: ""}
			test.query.RestrictToProjects(nil)

			result, _, err := d.buildQuery(test.query)
			require.NoError(t, err)
			assert.Empty(t, result)
		})
	}
}

// TestBuildQueryRestrictedToDuplicatedProjects checks that a project listed several times is read once: the list of
// the projects is case-insensitive, like the database.
func TestBuildQueryRestrictedToDuplicatedProjects(t *testing.T) {
	d := &DAO{Folder: ""}
	query := &dashboard.Query{}
	query.RestrictToProjects([]string{"p1", "P1", "p2", "p1"})

	result, _, err := d.buildQuery(query)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{filepath.Join("dashboards", "p1"), filepath.Join("dashboards", "p2")}, result)
}
