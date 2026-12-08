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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/interface/v1/dashboard"
	"github.com/perses/perses/internal/api/interface/v1/project"
	"github.com/perses/perses/pkg/model/api/config"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func removeAllFiles(t *testing.T) {
	if err := os.RemoveAll("./test"); err != nil {
		t.Fatal(err)
	}
}

func newDAO() *DAO {
	return &DAO{
		Folder:    "./test",
		Extension: config.JSONExtension,
	}
}

func TestDAO_Create(t *testing.T) {
	d := newDAO()
	projectEntity := &modelV1.Project{
		Kind: modelV1.KindProject,
		Metadata: modelV1.Metadata{
			Name: "perses",
		},
	}
	assert.NoError(t, d.Create(projectEntity))
	assert.True(t, databaseModel.IsKeyConflict(d.Create(projectEntity)))
	removeAllFiles(t)
}

func TestDAO_Upsert(t *testing.T) {
	d := newDAO()
	projectEntity := &modelV1.Project{
		Kind: modelV1.KindProject,
		Metadata: modelV1.Metadata{
			Name: "perses",
		},
	}
	assert.NoError(t, d.Upsert(projectEntity))
	assert.NoError(t, d.Upsert(projectEntity))
	removeAllFiles(t)
}

func TestWriteFileAtomically(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "project.json")
	oldData := []byte(`{"value":"old"}`)
	newData := []byte(`{"value":"new"}`)

	assert.NoError(t, os.WriteFile(filePath, oldData, 0600))
	assert.NoError(t, writeFileAtomically(filePath, newData))

	data, err := os.ReadFile(filePath) //nolint:gosec // filePath is inside t.TempDir
	assert.NoError(t, err)
	assert.Equal(t, newData, data)

	entries, err := os.ReadDir(dir)
	assert.NoError(t, err)
	assert.Len(t, entries, 1)
	assert.Equal(t, "project.json", entries[0].Name())
}

func TestWriteFileAtomicallyConcurrentReads(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "project.json")
	payloadA := []byte(`{"value":"` + strings.Repeat("a", 128*1024) + `"}`)
	payloadB := []byte(`{"value":"` + strings.Repeat("b", 128*1024) + `"}`)

	assert.NoError(t, writeFileAtomically(filePath, payloadA))

	writerDone := make(chan error, 1)
	go func() {
		for i := 0; i < 200; i++ {
			payload := payloadA
			if i%2 == 0 {
				payload = payloadB
			}
			if err := writeFileAtomically(filePath, payload); err != nil {
				writerDone <- err
				return
			}
		}
		writerDone <- nil
	}()

	for {
		select {
		case err := <-writerDone:
			assert.NoError(t, err)
			return
		default:
			data, err := readFile(filePath)
			if !assert.NoError(t, err) {
				continue
			}
			assert.True(t, json.Valid(data), "reader observed invalid JSON")
			assert.True(t, bytes.Equal(data, payloadA) || bytes.Equal(data, payloadB), "reader observed a partial write")
		}
	}
}

func TestDAO_Get(t *testing.T) {
	d := newDAO()
	projectEntity := &modelV1.Project{
		Kind: modelV1.KindProject,
		Metadata: modelV1.Metadata{
			Name: "perses",
		},
	}
	assert.NoError(t, d.Create(projectEntity))
	result := &modelV1.Project{}
	assert.NoError(t, d.Get(modelV1.KindProject, projectEntity.GetMetadata(), result))
	assert.Equal(t, projectEntity.Metadata.Name, result.Metadata.Name)
	removeAllFiles(t)
}

func TestDAO_Query(t *testing.T) {
	d := newDAO()
	projectEntity := &modelV1.Project{
		Kind: modelV1.KindProject,
		Metadata: modelV1.Metadata{
			Name: "perses",
		},
	}
	assert.NoError(t, d.Create(projectEntity))
	var result []modelV1.Project
	var result2 []*modelV1.Project
	assert.NoError(t, d.Query(&project.Query{}, &result))
	assert.NoError(t, d.Query(&project.Query{}, &result2))
	assert.Equal(t, projectEntity.Metadata.Name, result[0].Metadata.Name)
	assert.Equal(t, projectEntity.Metadata.Name, result2[0].Metadata.Name)
	removeAllFiles(t)
}

// createDashboardInProjects creates a dashboard in each of the given projects.
func createDashboardInProjects(t *testing.T, d *DAO, projects ...string) {
	t.Helper()
	for _, projectName := range projects {
		require.NoError(t, d.Create(&modelV1.Dashboard{
			Kind: modelV1.KindDashboard,
			Metadata: modelV1.ProjectMetadata{
				Metadata:               modelV1.Metadata{Name: "dashboard"},
				ProjectMetadataWrapper: modelV1.ProjectMetadataWrapper{Project: projectName},
			},
		}))
	}
}

// projectsOfDashboards returns the project of each dashboard of the rows.
func projectsOfDashboards(t *testing.T, rows []json.RawMessage) []string {
	t.Helper()
	var projects []string
	for _, row := range rows {
		var dashboardRow modelV1.Dashboard
		require.NoError(t, json.Unmarshal(row, &dashboardRow))
		projects = append(projects, dashboardRow.Metadata.Project)
	}
	return projects
}

func TestDAO_QueryAndDeleteSeveralProjects(t *testing.T) {
	d := newDAO()
	t.Cleanup(func() { removeAllFiles(t) })
	createDashboardInProjects(t, d, "p1", "p2", "p3")
	query := &dashboard.Query{}
	// The projects that don't exist are ignored, and a project listed twice is read once.
	query.RestrictToProjects([]string{"p1", "p3", "unknown", "P1"})

	var result []json.RawMessage
	require.NoError(t, d.Query(query, &result))
	assert.ElementsMatch(t, []string{"p1", "p3"}, projectsOfDashboards(t, result))

	require.NoError(t, d.DeleteByQuery(query))
	result = nil
	require.NoError(t, d.Query(&dashboard.Query{}, &result))
	assert.ElementsMatch(t, []string{"p2"}, projectsOfDashboards(t, result))
}

// TestDAO_QueryAndDeleteNoProject checks that a query restricted to an empty list of projects matches no resource:
// it must never read or delete the resources of every project.
func TestDAO_QueryAndDeleteNoProject(t *testing.T) {
	d := newDAO()
	t.Cleanup(func() { removeAllFiles(t) })
	createDashboardInProjects(t, d, "p1", "p2")
	query := &dashboard.Query{}
	query.RestrictToProjects(nil)

	var result []json.RawMessage
	require.NoError(t, d.Query(query, &result))
	assert.Empty(t, result)

	require.NoError(t, d.DeleteByQuery(query))
	result = nil
	require.NoError(t, d.Query(&dashboard.Query{}, &result))
	assert.ElementsMatch(t, []string{"p1", "p2"}, projectsOfDashboards(t, result))
}

func TestDAO_Delete(t *testing.T) {
	d := newDAO()
	projectEntity := &modelV1.Project{
		Kind: modelV1.KindProject,
		Metadata: modelV1.Metadata{
			Name: "perses",
		},
	}
	assert.NoError(t, d.Create(projectEntity))
	assert.NoError(t, d.Delete(modelV1.KindProject, projectEntity.GetMetadata()))
	result := &modelV1.Project{}
	assert.True(t, databaseModel.IsKeyNotFound(d.Get(modelV1.KindProject, projectEntity.GetMetadata(), result)))
	removeAllFiles(t)
}

// maliciousIDs is a list of names that attempt to escape the DAO folder or to
// otherwise manipulate the resulting file path.
var maliciousIDs = []string{
	"..",
	".",
	"../secret",
	"../../etc/passwd",
	"..%2F..%2Fetc%2Fpasswd",
	"foo/../../secret",
	"foo/bar",
	"/etc/passwd",
	"..\\..\\windows\\system32",
	"foo\\bar",
	"secret\x00",
}

// assertNoFileOutsideFolder walks the given folder and its parent and fails if an unexpected file was created.
// A canary file is created in the parent folder before the test to make sure we detect any overwrite as well.
func createCanary(t *testing.T, parent string) (string, []byte) {
	canaryPath := filepath.Join(parent, "secret."+string(config.JSONExtension))
	content := []byte(`{"canary": true}`)
	if err := os.WriteFile(canaryPath, content, 0600); err != nil {
		t.Fatal(err)
	}
	return canaryPath, content
}

func TestDAO_PathTraversal_Metadata(t *testing.T) {
	parent := t.TempDir()
	d := &DAO{
		Folder:    filepath.Join(parent, "db"),
		Extension: config.JSONExtension,
	}
	canaryPath, canaryContent := createCanary(t, parent)

	for _, id := range maliciousIDs {
		t.Run(id, func(t *testing.T) {
			entity := &modelV1.Project{
				Kind: modelV1.KindProject,
				Metadata: modelV1.Metadata{
					Name: id,
				},
			}
			// every write / read / delete operation must be rejected before touching the filesystem
			assert.True(t, databaseModel.IsKeyBadRequest(d.Create(entity)), "Create should reject %q", id)
			assert.True(t, databaseModel.IsKeyBadRequest(d.Upsert(entity)), "Upsert should reject %q", id)
			assert.True(t, databaseModel.IsKeyBadRequest(d.Get(modelV1.KindProject, entity.GetMetadata(), &modelV1.Project{})), "Get should reject %q", id)
			assert.True(t, databaseModel.IsKeyBadRequest(d.Delete(modelV1.KindProject, entity.GetMetadata())), "Delete should reject %q", id)

			// the DAO folder must not even have been created
			_, err := os.Stat(d.Folder)
			assert.True(t, os.IsNotExist(err), "DAO folder should not exist after rejected operations for %q", id)
			// the canary outside the DAO folder must be untouched
			content, err := os.ReadFile(canaryPath) //nolint: gosec // this is a test for path traversal, so we need to read a file outside the DAO folder
			assert.NoError(t, err, "canary file must still exist for %q", id)
			assert.Equal(t, canaryContent, content, "canary file must not be modified for %q", id)
		})
	}
}

func TestDAO_PathTraversal_ProjectMetadata(t *testing.T) {
	parent := t.TempDir()
	d := &DAO{
		Folder:    filepath.Join(parent, "db"),
		Extension: config.JSONExtension,
	}
	canaryPath, canaryContent := createCanary(t, parent)

	for _, id := range maliciousIDs {
		// the traversal can be attempted through the project field as well as the name field
		testCases := []struct {
			title    string
			metadata modelV1.ProjectMetadata
		}{
			{
				title:    "name/" + id,
				metadata: modelV1.ProjectMetadata{Metadata: modelV1.Metadata{Name: id}, ProjectMetadataWrapper: modelV1.ProjectMetadataWrapper{Project: "perses"}},
			},
			{
				title:    "project/" + id,
				metadata: modelV1.ProjectMetadata{Metadata: modelV1.Metadata{Name: "dashboard"}, ProjectMetadataWrapper: modelV1.ProjectMetadataWrapper{Project: id}},
			},
		}
		for _, tc := range testCases {
			t.Run(tc.title, func(t *testing.T) {
				entity := &modelV1.Dashboard{
					Kind:     modelV1.KindDashboard,
					Metadata: tc.metadata,
				}
				assert.True(t, databaseModel.IsKeyBadRequest(d.Create(entity)), "Create should reject %q", tc.title)
				assert.True(t, databaseModel.IsKeyBadRequest(d.Upsert(entity)), "Upsert should reject %q", tc.title)
				assert.True(t, databaseModel.IsKeyBadRequest(d.Get(modelV1.KindDashboard, entity.GetMetadata(), &modelV1.Dashboard{})), "Get should reject %q", tc.title)
				assert.True(t, databaseModel.IsKeyBadRequest(d.Delete(modelV1.KindDashboard, entity.GetMetadata())), "Delete should reject %q", tc.title)

				_, err := os.Stat(d.Folder)
				assert.True(t, os.IsNotExist(err), "DAO folder should not exist after rejected operations for %q", tc.title)
				content, err := os.ReadFile(canaryPath) //nolint: gosec // this is a test for path traversal, so we need to read a file outside the DAO folder
				assert.NoError(t, err, "canary file must still exist for %q", tc.title)
				assert.Equal(t, canaryContent, content, "canary file must not be modified for %q", tc.title)
			})
		}
	}
}

func TestDAO_PathTraversal_BuildPathStaysInFolder(t *testing.T) {
	d := newDAO()
	// A valid ID must always produce a path located inside the DAO folder.
	key, err := generateID(modelV1.KindProject, &modelV1.Metadata{Name: "perses"})
	assert.NoError(t, err)
	absFolder, err := filepath.Abs(d.Folder)
	assert.NoError(t, err)
	absPath, err := filepath.Abs(d.buildPath(key))
	assert.NoError(t, err)
	assert.True(t, strings.HasPrefix(absPath, absFolder+string(filepath.Separator)), "path %q must be inside %q", absPath, absFolder)
}
