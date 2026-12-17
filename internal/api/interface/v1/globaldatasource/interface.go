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
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	apiInterface "github.com/perses/perses/internal/api/interface"
	v1 "github.com/perses/perses/pkg/model/api/v1"
)

type Query struct {
	databaseModel.Query
	// NamePrefix is a prefix of the GlobalDatasource.metadata.name that is used to filter the list of the GlobalDatasource.
	// NamePrefix can be empty in case you want to return the full list of GlobalDatasource available.
	NamePrefix string `query:"name"`
	// Kind is the type of the datasource.
	Kind string `query:"kind"`
	// Default will filter the list of datasource and return only the default datasource, whatever the kind of the datasource is.
	Default *bool `query:"default"`
	// DiscoveryName filters by the name of the discovery configuration (source.discovery.name).
	DiscoveryName string `query:"discovery_name"`
	// DiscoveryType filters by the type of the discovery configuration (source.discovery.type).
	DiscoveryType v1.DiscoveryType `query:"discovery_type"`
}

func (q *Query) GetMetadataOnlyQueryParam() bool {
	return false
}

func (q *Query) IsRawQueryAllowed() bool {
	return false
}

func (q *Query) IsRawMetadataQueryAllowed() bool {
	return false
}

func (q *Query) GetProjectQueryParam() string {
	return ""
}

func (q *Query) SetProjectQueryParam(_ string) {
}

// MatchDiscovery reports whether ds matches the discovery filters in q.
// Returns true when neither DiscoveryName nor DiscoveryType is set.
func (q *Query) MatchDiscovery(ds *v1.GlobalDatasource) bool {
	if q.DiscoveryName == "" && q.DiscoveryType == "" {
		return true
	}
	disc := ds.Source.GetDiscovery()
	if q.DiscoveryName != "" && (disc == nil || disc.Name != q.DiscoveryName) {
		return false
	}
	if q.DiscoveryType != "" && (disc == nil || disc.Type != q.DiscoveryType) {
		return false
	}
	return true
}

type DAO interface {
	Create(entity *v1.GlobalDatasource) error
	Update(entity *v1.GlobalDatasource) error
	Delete(name string) error
	// DeleteForDiscoveryIf deletes the GlobalDatasource only if its stored
	// source.discovery.last_seen still equals expectedLastSeen (the listed
	// snapshot); a concurrent adopt/refresh bumps it, so the delete becomes a no-op.
	DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error
	Get(name string) (*v1.GlobalDatasource, error)
	List(q *Query) ([]*v1.GlobalDatasource, error)
}

type Service interface {
	apiInterface.Service[*v1.GlobalDatasource, *v1.GlobalDatasource, *Query]
	// CreateForDiscovery persists a new GlobalDatasource from a discovery cycle.
	// Unlike Create, it preserves the Source field set by the caller.
	CreateForDiscovery(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error)
	// UpdateForDiscovery updates an existing GlobalDatasource from a discovery cycle.
	// Unlike Update, it preserves the Source field set by the caller rather than
	// copying it from the stored entity.
	UpdateForDiscovery(entity *v1.GlobalDatasource, parameters apiInterface.Parameters) (*v1.GlobalDatasource, error)
	// DeleteForDiscoveryIf removes a GlobalDatasource created by a discovery cycle
	// only if its stored source.discovery.last_seen still equals expectedLastSeen,
	// bypassing the (nil) *echo.Context used by the HTTP Delete path.
	DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error
}
