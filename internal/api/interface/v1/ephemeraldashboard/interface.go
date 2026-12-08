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

package ephemeraldashboard

import (
	"encoding/json"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/pkg/model/api"
	v1 "github.com/perses/perses/pkg/model/api/v1"
)

type Query struct {
	databaseModel.Query
	// NamePrefix is a prefix of the EphemeralDashboard.metadata.name that is used to filter the EphemeralDashboard list.
	// It can be empty in case you want to return the full list of ephemeral dashboards available.
	NamePrefix string `query:"name"`
	// Project is the exact name of the project.
	// The value can come from the path of the URL or from the query parameter
	Project string `param:"project" query:"project"`
	// Projects, when not nil, restricts the list to these projects, in addition to Project: an empty list matches no
	// resource. It's set with RestrictToProjects, by the API, to list the resources of all the projects a user has
	// access to at once. The HTTP request can't set it: it has no query or param tag, JSON ignores it, and the API
	// refuses the XML bodies.
	Projects     []string `json:"-"`
	MetadataOnly bool     `query:"metadata_only"`
}

func (q *Query) GetMetadataOnlyQueryParam() bool {
	return q.MetadataOnly
}

func (q *Query) IsRawQueryAllowed() bool {
	return true
}

func (q *Query) IsRawMetadataQueryAllowed() bool {
	return true
}

func (q *Query) GetProjectQueryParam() string {
	return q.Project
}

func (q *Query) SetProjectQueryParam(project string) {
	q.Project = project
}

func (q *Query) RestrictToProjects(projects []string) {
	q.Projects = databaseModel.RestrictedProjects(projects)
}

type DAO interface {
	Create(entity *v1.EphemeralDashboard) error
	Update(entity *v1.EphemeralDashboard) error
	Delete(project string, name string) error
	DeleteAll(project string) error
	Get(project string, name string) (*v1.EphemeralDashboard, error)
	List(q *Query) ([]*v1.EphemeralDashboard, error)
	RawList(q *Query) ([]json.RawMessage, error)
	MetadataList(q *Query) ([]api.Entity, error)
	RawMetadataList(q *Query) ([]json.RawMessage, error)
}

type Service interface {
	apiInterface.Service[*v1.EphemeralDashboard, *v1.EphemeralDashboard, *Query]
	Validate(entity *v1.EphemeralDashboard) error
}
