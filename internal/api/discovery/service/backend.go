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

package service

import (
	"time"

	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	v1 "github.com/perses/perses/pkg/model/api/v1"
)

// DiscoveryBackend is the minimal service contract required by the discovery
// subsystem (orphanReconciler and ApplyService): just the List/Get/create/
// update/delete calls those two need, not the full HTTP-layer
// globaldatasource.Service surface.
//
// Narrowing to this interface keeps the globaldatasource import contained to
// this single file (via the adapter below); nothing else in the discovery
// subsystem references globaldatasource after it is wired in discovery.go.
type DiscoveryBackend interface {
	// List returns all resources owned by the given discovery configuration.
	// An empty discoveryName returns all resources regardless of ownership.
	List(discoveryName string) ([]*v1.GlobalDatasource, error)
	// Get returns a single resource by name.
	Get(parameters apiInterface.Parameters) (*v1.GlobalDatasource, error)
	// CreateForDiscovery persists a new resource, preserving the caller-stamped Source.
	CreateForDiscovery(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error)
	// UpdateForDiscovery updates a resource, preserving the caller-stamped Source.
	UpdateForDiscovery(entity *v1.GlobalDatasource, parameters apiInterface.Parameters) (*v1.GlobalDatasource, error)
	// DeleteForDiscoveryIf removes a resource owned by a discovery cycle, but only
	// if its stored source.discovery.last_seen still equals expectedLastSeen.
	DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error
}

// globaldatasourceBackend adapts globaldatasource.Service to DiscoveryBackend.
type globaldatasourceBackend struct {
	svc globaldatasource.Service
}

// NewGlobalDatasourceBackend wraps a globaldatasource.Service as a DiscoveryBackend.
func NewGlobalDatasourceBackend(svc globaldatasource.Service) DiscoveryBackend {
	return &globaldatasourceBackend{svc: svc}
}

func (b *globaldatasourceBackend) List(discoveryName string) ([]*v1.GlobalDatasource, error) {
	return b.svc.List(&globaldatasource.Query{DiscoveryName: discoveryName})
}

func (b *globaldatasourceBackend) Get(p apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return b.svc.Get(p)
}

func (b *globaldatasourceBackend) CreateForDiscovery(e *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	return b.svc.CreateForDiscovery(e)
}

func (b *globaldatasourceBackend) UpdateForDiscovery(e *v1.GlobalDatasource, p apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return b.svc.UpdateForDiscovery(e, p)
}

func (b *globaldatasourceBackend) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	return b.svc.DeleteForDiscoveryIf(name, expectedLastSeen)
}
