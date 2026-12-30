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
	"sync"
	"testing"
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/interface/v1/project"
	"github.com/perses/perses/pkg/model/api/config"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	datasourceSpec "github.com/perses/spec/go/datasource"
	"github.com/perses/spec/go/plugin"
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

// expectedLastSeenString marshals t the way the globaldatasource DAO does when
// building the conditional-delete predicate (json.Marshal then strip quotes).
func expectedLastSeenString(t time.Time) string {
	b, _ := json.Marshal(t)
	return string(b[1 : len(b)-1])
}

func TestDAO_DeleteIfJSONFieldEquals(t *testing.T) {
	const path = "source.discovery.last_seen"
	lastSeen := time.Unix(1_700_000_000, 123_456_789).UTC()
	newDatasource := func() *modelV1.GlobalDatasource {
		return &modelV1.GlobalDatasource{
			Kind:     modelV1.KindGlobalDatasource,
			Metadata: modelV1.Metadata{Name: "ds-a1"},
			Spec:     datasourceSpec.Spec{Plugin: plugin.Plugin{Kind: "PrometheusDatasource"}},
			Source: &modelV1.Source{
				Discovery: &modelV1.DiscoverySource{Name: "kube-prod", Type: modelV1.DiscoveryTypeKubernetes, LastSeen: lastSeen},
			},
		}
	}
	meta := modelV1.NewMetadata("ds-a1")

	// Mismatch → no-op, row survives.
	d := newDAO()
	require.NoError(t, d.Create(newDatasource()))
	err := d.DeleteIfJSONFieldEquals(modelV1.KindGlobalDatasource, meta, path, expectedLastSeenString(lastSeen.Add(time.Second)))
	require.True(t, databaseModel.IsKeyNotFound(err), "a mismatched field must report NotFound")
	require.NoError(t, d.Get(modelV1.KindGlobalDatasource, meta, &modelV1.GlobalDatasource{}), "the row must survive a mismatch")

	// Exact match → deletes.
	require.NoError(t, d.DeleteIfJSONFieldEquals(modelV1.KindGlobalDatasource, meta, path, expectedLastSeenString(lastSeen)))
	require.True(t, databaseModel.IsKeyNotFound(d.Get(modelV1.KindGlobalDatasource, meta, &modelV1.GlobalDatasource{})), "the row must be gone after a match")

	// Missing row → NotFound.
	require.True(t, databaseModel.IsKeyNotFound(d.DeleteIfJSONFieldEquals(modelV1.KindGlobalDatasource, meta, path, expectedLastSeenString(lastSeen))))
	removeAllFiles(t)
}

// TestDAO_DeleteIfJSONFieldEquals_ConcurrentUpsert is the regression test for the
// read-compare-remove TOCTOU: a conditional delete expecting the OLD last_seen must
// never destroy a row a concurrent upsert re-stamps with a NEW value. Run under -race.
func TestDAO_DeleteIfJSONFieldEquals_ConcurrentUpsert(t *testing.T) {
	const path = "source.discovery.last_seen"
	oldSeen := time.Unix(1_700_000_000, 0).UTC()
	meta := modelV1.NewMetadata("ds-race")
	datasourceWith := func(lastSeen time.Time) *modelV1.GlobalDatasource {
		return &modelV1.GlobalDatasource{
			Kind:     modelV1.KindGlobalDatasource,
			Metadata: modelV1.Metadata{Name: "ds-race"},
			Spec:     datasourceSpec.Spec{Plugin: plugin.Plugin{Kind: "PrometheusDatasource"}},
			Source: &modelV1.Source{
				Discovery: &modelV1.DiscoverySource{Name: "kube-prod", Type: modelV1.DiscoveryTypeKubernetes, LastSeen: lastSeen},
			},
		}
	}

	for i := 0; i < 200; i++ {
		d := newDAO()
		require.NoError(t, d.Create(datasourceWith(oldSeen)))
		newSeen := oldSeen.Add(time.Duration(i+1) * time.Second)

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		// Delete expecting the OLD value, racing an upsert that writes a NEW value.
		go func() {
			defer wg.Done()
			<-start
			err := d.DeleteIfJSONFieldEquals(modelV1.KindGlobalDatasource, meta, path, expectedLastSeenString(oldSeen))
			if err != nil && !databaseModel.IsKeyNotFound(err) {
				t.Errorf("unexpected delete error: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			<-start
			if err := d.Upsert(datasourceWith(newSeen)); err != nil {
				t.Errorf("unexpected upsert error: %v", err)
			}
		}()
		close(start)
		wg.Wait()

		// Whichever order the lock imposed, the row re-stamped with newSeen must
		// survive: the upsert either ran after the delete removed the old row
		// (recreating it) or before the delete (which then saw the mismatch).
		got := &modelV1.GlobalDatasource{}
		require.NoError(t, d.Get(modelV1.KindGlobalDatasource, meta, got),
			"iteration %d: the upserted row must survive the racing conditional delete", i)
		require.Equal(t, newSeen, got.Source.GetDiscovery().LastSeen,
			"iteration %d: the surviving row must carry the upserted last_seen", i)
		removeAllFiles(t)
	}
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
