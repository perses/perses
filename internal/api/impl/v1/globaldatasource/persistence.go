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

package globaldatasource

import (
	"encoding/json"
	"fmt"
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	v1 "github.com/perses/perses/pkg/model/api/v1"
)

const discoveryLastSeenPath = "source.discovery.last_seen"

type dao struct {
	globaldatasource.DAO
	client databaseModel.DAO
	kind   v1.Kind
}

func NewDAO(persesDAO databaseModel.DAO) globaldatasource.DAO {
	return &dao{
		client: persesDAO,
		kind:   v1.KindGlobalDatasource,
	}
}

func (d *dao) Create(entity *v1.GlobalDatasource) error {
	return d.client.Create(entity)
}

func (d *dao) Update(entity *v1.GlobalDatasource) error {
	return d.client.Upsert(entity)
}

func (d *dao) Delete(name string) error {
	return d.client.Delete(d.kind, v1.NewMetadata(name))
}

// DeleteForDiscoveryIf deletes name only if the stored discovery last_seen still
// equals expectedLastSeen, matched as the exact stored string. A zero value is
// rejected (omitempty: absent from the document, and never deleted by callers).
func (d *dao) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	if expectedLastSeen.IsZero() {
		return fmt.Errorf("refusing to conditionally delete %q on a zero last_seen", name)
	}
	marshalled, err := json.Marshal(expectedLastSeen)
	if err != nil {
		return err
	}
	// Strip the surrounding JSON string quotes so the value matches the unquoted
	// form both backends compare against (SQL JSON_UNQUOTE / gjson String()).
	expected := string(marshalled[1 : len(marshalled)-1])
	return d.client.DeleteIfJSONFieldEquals(d.kind, v1.NewMetadata(name), discoveryLastSeenPath, expected)
}

func (d *dao) Get(name string) (*v1.GlobalDatasource, error) {
	entity := &v1.GlobalDatasource{}
	return entity, d.client.Get(d.kind, v1.NewMetadata(name), entity)
}

func (d *dao) List(q *globaldatasource.Query) ([]*v1.GlobalDatasource, error) {
	var result []*v1.GlobalDatasource
	err := d.client.Query(q, &result)
	return result, err
}
