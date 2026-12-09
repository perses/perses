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
	"encoding/json"
	"fmt"
	"strings"

	"github.com/huandu/go-sqlbuilder"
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
	modelAPI "github.com/perses/perses/pkg/model/api"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
)

func generateProjectResourceInsertQuery(tableName string, id string, rowJSONDoc []byte, metadata *modelV1.ProjectMetadata) (string, []any) {
	return sqlbuilder.NewInsertBuilder().
		InsertInto(tableName).
		Cols(colID, colName, colProject, colDoc).
		Values(id, metadata.Name, metadata.Project, rowJSONDoc).
		Build()
}

func generateResourceInsertQuery(tableName string, id string, rowJSONDoc []byte, metadata *modelV1.Metadata) (string, []any) {
	return sqlbuilder.NewInsertBuilder().
		InsertInto(tableName).
		Cols(colID, colName, colDoc).
		Values(id, metadata.Name, rowJSONDoc).
		Build()
}

func (d *DAO) generateInsertQuery(entity modelAPI.Entity) (string, []any, error) {
	id, tableName, idErr := d.getIDAndTableName(modelV1.Kind(entity.GetKind()), entity.GetMetadata())
	if idErr != nil {
		return "", nil, idErr
	}
	rowJSONDoc, unmarshalErr := json.Marshal(entity)
	if unmarshalErr != nil {
		return "", nil, unmarshalErr
	}
	var sql string
	var args []any
	switch m := entity.GetMetadata().(type) {
	case *modelV1.ProjectMetadata:
		sql, args = generateProjectResourceInsertQuery(tableName, id, rowJSONDoc, m)
	case *modelV1.Metadata:
		sql, args = generateResourceInsertQuery(tableName, id, rowJSONDoc, m)
	}
	return sql, args, nil
}

func (d *DAO) generateUpdateQuery(entity modelAPI.Entity) (string, []any, error) {
	id, tableName, idErr := d.getIDAndTableName(modelV1.Kind(entity.GetKind()), entity.GetMetadata())
	if idErr != nil {
		return "", nil, idErr
	}
	rowJSONDoc, unmarshalErr := json.Marshal(entity)
	if unmarshalErr != nil {
		return "", nil, unmarshalErr
	}
	builder := sqlbuilder.NewUpdateBuilder().Update(tableName)
	builder.Where(builder.Equal(colID, id))
	builder.Set(builder.Assign(colDoc, rowJSONDoc))
	sql, args := builder.Build()
	return sql, args, nil
}

// escapeLikePattern escapes the LIKE metacharacters ('%' and '_') and the
// escape character itself ('\') in s so they are matched literally. This keeps
// the SQL backend's name-prefix filter consistent with the file backend, which
// uses a literal strings.HasPrefix. MySQL uses '\' as the default LIKE escape
// character, so no explicit ESCAPE clause is required.
func escapeLikePattern(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}

// projectValues returns the projects as the arguments of an IN condition, lowercased if the database is case-insensitive.
func (d *DAO) projectValues(projects []string) []any {
	values := make([]any, 0, len(projects))
	for _, p := range projects {
		if !d.CaseSensitive {
			p = strings.ToLower(p)
		}
		values = append(values, p)
	}
	return values
}

func (d *DAO) generateSelectQuery(tableName string, project string, projects []string, name string) (string, []any) {
	p := project
	n := name
	if !d.CaseSensitive {
		p = strings.ToLower(p)
		n = strings.ToLower(n)
	}
	queryBuilder := sqlbuilder.NewSelectBuilder().
		Select(colDoc).
		From(tableName)
	if len(n) > 0 {
		queryBuilder.Where(queryBuilder.Like(colName, fmt.Sprintf("%s%%", escapeLikePattern(n))))
	}
	if len(p) > 0 {
		queryBuilder.Where(queryBuilder.Equal(colProject, p))
	}
	// A nil list doesn't restrict the query, while an empty list matches nothing ("0 = 1").
	if projects != nil {
		queryBuilder.Where(queryBuilder.In(colProject, d.projectValues(projects)...))
	}
	return queryBuilder.Build()
}

func (d *DAO) buildQuery(query databaseModel.Query) (string, []any, error) {
	var sqlQuery string
	var args []any
	switch qt := query.(type) {
	case *dashboard.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableDashboard), qt.Project, qt.Projects, qt.NamePrefix)
	case *datasource.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableDatasource), qt.Project, qt.Projects, qt.NamePrefix)
	case *ephemeraldashboard.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableEphemeralDashboard), qt.Project, qt.Projects, qt.NamePrefix)
	case *folder.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableFolder), qt.Project, qt.Projects, qt.NamePrefix)
	case *globaldatasource.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableGlobalDatasource), "", nil, qt.NamePrefix)
	case *globalrole.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableGlobalRole), "", nil, qt.NamePrefix)
	case *globalrolebinding.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableGlobalRoleBinding), "", nil, qt.NamePrefix)
	case *globalsecret.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableGlobalSecret), "", nil, qt.NamePrefix)
	case *globalvariable.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableGlobalVariable), "", nil, qt.NamePrefix)
	case *project.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableProject), "", nil, qt.NamePrefix)
	case *role.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableRole), qt.Project, qt.Projects, qt.NamePrefix)
	case *rolebinding.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableRoleBinding), qt.Project, qt.Projects, qt.NamePrefix)
	case *secret.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableSecret), qt.Project, qt.Projects, qt.NamePrefix)
	case *user.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableUser), "", nil, qt.NamePrefix)
	case *variable.Query:
		sqlQuery, args = d.generateSelectQuery(d.generateCompleteTableName(tableVariable), qt.Project, qt.Projects, qt.NamePrefix)
	default:
		return "", nil, fmt.Errorf("this type of query '%T' is not managed", qt)
	}
	return sqlQuery, args, nil
}

func (d *DAO) generateDeleteQuery(tableName string, project string, projects []string, name string) (string, []any) {
	p := project
	n := name
	if !d.CaseSensitive {
		p = strings.ToLower(p)
		n = strings.ToLower(n)
	}

	queryBuilder := sqlbuilder.NewDeleteBuilder().
		DeleteFrom(tableName)
	if len(n) > 0 {
		queryBuilder.Where(queryBuilder.Like(colName, fmt.Sprintf("%s%%", escapeLikePattern(n))))
	}
	if len(p) > 0 {
		queryBuilder.Where(queryBuilder.Equal(colProject, p))
	}
	// A nil list doesn't restrict the query, while an empty list matches nothing ("0 = 1").
	if projects != nil {
		queryBuilder.Where(queryBuilder.In(colProject, d.projectValues(projects)...))
	}
	return queryBuilder.Build()
}

func (d *DAO) buildDeleteQuery(query databaseModel.Query) (string, []any, error) {
	var sqlQuery string
	var args []any
	switch qt := query.(type) {
	case *dashboard.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableDashboard), qt.Project, qt.Projects, qt.NamePrefix)
	case *datasource.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableDatasource), qt.Project, qt.Projects, qt.NamePrefix)
	case *ephemeraldashboard.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableEphemeralDashboard), qt.Project, qt.Projects, qt.NamePrefix)
	case *folder.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableFolder), qt.Project, qt.Projects, qt.NamePrefix)
	case *globaldatasource.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableGlobalDatasource), "", nil, qt.NamePrefix)
	case *globalrole.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableGlobalRole), "", nil, qt.NamePrefix)
	case *globalrolebinding.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableGlobalRoleBinding), "", nil, qt.NamePrefix)
	case *globalsecret.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableGlobalSecret), "", nil, qt.NamePrefix)
	case *globalvariable.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableGlobalVariable), "", nil, qt.NamePrefix)
	case *project.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableProject), "", nil, qt.NamePrefix)
	case *role.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableRole), qt.Project, qt.Projects, qt.NamePrefix)
	case *rolebinding.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableRoleBinding), qt.Project, qt.Projects, qt.NamePrefix)
	case *secret.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableSecret), qt.Project, qt.Projects, qt.NamePrefix)
	case *user.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableUser), "", nil, qt.NamePrefix)
	case *variable.Query:
		sqlQuery, args = d.generateDeleteQuery(d.generateCompleteTableName(tableVariable), qt.Project, qt.Projects, qt.NamePrefix)
	default:
		return "", nil, fmt.Errorf("this type of query '%T' is not managed", qt)
	}
	return sqlQuery, args, nil
}
