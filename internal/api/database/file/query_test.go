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
	"github.com/perses/perses/internal/api/interface/v1/folder"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	"github.com/perses/perses/internal/api/interface/v1/project"
	"github.com/stretchr/testify/assert"
)

func TestBuildQuery(t *testing.T) {
	testSuite := []struct {
		title              string
		query              databaseModel.Query
		expectedPath       string
		expectedNamePrefix string
	}{
		{
			title: "dashboardQuery",
			query: &dashboard.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPath:       filepath.Join("dashboards", "perses"),
			expectedNamePrefix: "meta",
		},
		{
			title: "dashboardQuery with empty project",
			query: &dashboard.Query{
				NamePrefix: "meta",
			},
			expectedPath:       "dashboards",
			expectedNamePrefix: "meta",
		},
		{
			title: "datasourceQuery",
			query: &datasource.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPath:       filepath.Join("datasources", "perses"),
			expectedNamePrefix: "meta",
		},
		{
			title: "folderQuery",
			query: &folder.Query{
				NamePrefix: "meta",
				Project:    "perses",
			},
			expectedPath:       filepath.Join("folders", "perses"),
			expectedNamePrefix: "meta",
		},
		{
			title: "globalDatasourceQuery",
			query: &globaldatasource.Query{
				NamePrefix: "meta",
			},
			expectedPath:       "globaldatasources",
			expectedNamePrefix: "meta",
		},
		{
			title: "projectQuery",
			query: &project.Query{
				NamePrefix: "meta",
			},
			expectedPath:       "projects",
			expectedNamePrefix: "meta",
		},
	}

	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			d := &DAO{Folder: ""}
			result, prefix, _, err := d.buildQuery(test.query)
			assert.NoError(t, err)
			assert.Equal(t, test.expectedPath, result)
			assert.Equal(t, test.expectedNamePrefix, prefix)
		})
	}
}

func TestBuildQueryKeepsDatabaseFolderCase(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Perses")
	query := &dashboard.Query{NamePrefix: "Meta", Project: "MyProject"}

	d := &DAO{Folder: folder}
	result, prefix, _, err := d.buildQuery(query)
	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(folder, "dashboards", "myproject"), result)
	assert.Equal(t, "meta", prefix)

	d = &DAO{Folder: folder, CaseSensitive: true}
	result, prefix, _, err = d.buildQuery(query)
	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(folder, "dashboards", "MyProject"), result)
	assert.Equal(t, "Meta", prefix)
}
