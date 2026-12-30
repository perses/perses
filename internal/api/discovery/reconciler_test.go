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

package discovery

import (
	"context"
	"fmt"
	"testing"
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/discovery/service"
	apiInterface "github.com/perses/perses/internal/api/interface"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	datasourceSpec "github.com/perses/spec/go/datasource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// fakeService is a minimal in-memory service.DiscoveryBackend for the reconciler.
// orphanReconciler only calls List and DeleteForDiscoveryIf; the remaining methods
// satisfy the interface but are never invoked by the reconciler.
type fakeService struct {
	store   map[string]*v1.GlobalDatasource
	deletes []string
}

var _ service.DiscoveryBackend = &fakeService{}

func newFakeService(initial ...*v1.GlobalDatasource) *fakeService {
	store := make(map[string]*v1.GlobalDatasource)
	for _, ds := range initial {
		store[ds.Metadata.Name] = ds
	}
	return &fakeService{store: store}
}

func (f *fakeService) List(discoveryName string) ([]*v1.GlobalDatasource, error) {
	var out []*v1.GlobalDatasource
	for _, ds := range f.store {
		disc := ds.Source.GetDiscovery()
		if discoveryName == "" || (disc != nil && disc.Name == discoveryName) {
			out = append(out, ds)
		}
	}
	return out, nil
}

func (f *fakeService) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	f.deletes = append(f.deletes, name)
	ds, ok := f.store[name]
	if !ok {
		return &databaseModel.Error{Code: databaseModel.ErrorCodeNotFound, Key: name}
	}
	disc := ds.Source.GetDiscovery()
	if disc == nil || !disc.LastSeen.Equal(expectedLastSeen) {
		// Condition miss: the row was adopted/refreshed since it was listed.
		return &databaseModel.Error{Code: databaseModel.ErrorCodeNotFound, Key: name}
	}
	delete(f.store, name)
	return nil
}

func (f *fakeService) Get(p apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return nil, fmt.Errorf("not implemented")
}
func (f *fakeService) CreateForDiscovery(_ *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	return nil, fmt.Errorf("not implemented")
}
func (f *fakeService) UpdateForDiscovery(_ *v1.GlobalDatasource, _ apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return nil, fmt.Errorf("not implemented")
}

func ownedAt(name, discoveryName string, lastSeen time.Time) *v1.GlobalDatasource {
	return &v1.GlobalDatasource{
		Kind:     v1.KindGlobalDatasource,
		Metadata: v1.Metadata{Name: name},
		Source: &v1.Source{
			Discovery: &v1.DiscoverySource{Name: discoveryName, Type: v1.DiscoveryTypeKubernetes, LastSeen: lastSeen},
		},
		Spec: datasourceSpec.Spec{},
	}
}

func nilSource(name string) *v1.GlobalDatasource {
	return &v1.GlobalDatasource{Kind: v1.KindGlobalDatasource, Metadata: v1.Metadata{Name: name}, Spec: datasourceSpec.Spec{}}
}

// #11 — The reconciler deletes an orphan (owner not in the active set) once past
// grace, keeps a zero-lastSeen orphan, keeps an orphan still within grace, and
// never touches a live-owned or a nil-source datasource.
func TestOrphanReconciler_Execute(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	grace := 10 * time.Minute

	fake := newFakeService(
		// owner "gone" is NOT in the active set.
		ownedAt("ds-orphan-stale", "gone", now.Add(-2*grace)), // past grace → delete
		ownedAt("ds-orphan-fresh", "gone", now.Add(-grace/2)), // within grace → keep
		ownedAt("ds-orphan-zero", "gone", time.Time{}),        // zero lastSeen → keep
		// owner "live" IS in the active set → reconciler leaves it to the ApplyService.
		ownedAt("ds-live", "live", now.Add(-2*grace)),
		// no discovery source → never touched.
		nilSource("ds-manual"),
	)
	active := map[string]struct{}{"live": {}}
	// Construct the reconciler one grace period before now so its startup floor
	// (startedAt + grace) has elapsed by the time Execute runs at now. The stored
	// lastSeen offsets are relative to now, so their staleness verdicts are
	// unchanged.
	clock := &fakeClock{now: now.Add(-(grace + time.Second))}
	r := newOrphanReconciler(fake, active, grace, clock)
	clock.now = now

	require.NoError(t, r.Execute(context.Background(), func() {}))

	assert.Equal(t, []string{"ds-orphan-stale"}, fake.deletes, "only the stale orphan past grace is deleted")
	assert.NotContains(t, fake.store, "ds-orphan-stale")
	assert.Contains(t, fake.store, "ds-orphan-fresh", "orphan within grace kept")
	assert.Contains(t, fake.store, "ds-orphan-zero", "zero-lastSeen orphan kept")
	assert.Contains(t, fake.store, "ds-live", "live-owned datasource untouched")
	assert.Contains(t, fake.store, "ds-manual", "nil-source datasource untouched")
}

// The startup floor suppresses orphan deletion until the process has been up at
// least one grace period, even when a persisted lastSeen already puts the row
// past lastSeen + grace. This is the rename-after-long-downtime guard: the
// renamed discovery's first adopt tick must get a chance to reclaim the row
// before any orphan delete fires.
func TestOrphanReconciler_StartupFloorSuppressesDeletion(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	grace := 10 * time.Minute
	// Orphan already far past lastSeen + grace — deletable on staleness alone.
	fake := newFakeService(ownedAt("ds-orphan", "gone", now.Add(-100*grace)))
	clock := &fakeClock{now: now}
	r := newOrphanReconciler(fake, map[string]struct{}{}, grace, clock)

	// First run, still within the startup floor (startedAt == now): no delete.
	require.NoError(t, r.Execute(context.Background(), func() {}))
	assert.Empty(t, fake.deletes, "no deletion within the startup grace window")
	assert.Contains(t, fake.store, "ds-orphan", "orphan kept during startup grace")

	// A run exactly at the floor boundary is still suppressed (<=).
	clock.now = now.Add(grace)
	require.NoError(t, r.Execute(context.Background(), func() {}))
	assert.Empty(t, fake.deletes, "deletion still suppressed at exactly startedAt + grace")

	// Once past the floor, the stale orphan is deleted.
	clock.now = now.Add(grace + time.Second)
	require.NoError(t, r.Execute(context.Background(), func() {}))
	assert.Equal(t, []string{"ds-orphan"}, fake.deletes, "orphan deleted once past the startup floor")
}

// A racing replica that already deleted the orphan makes DeleteForDiscoveryIf
// return NotFound; the reconciler must swallow it (no error).
func TestOrphanReconciler_ToleratesNotFound(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	grace := 10 * time.Minute
	fake := newFakeService(ownedAt("ds-orphan", "gone", now.Add(-2*grace)))
	racing := &notFoundService{fakeService: fake}
	clock := &fakeClock{now: now.Add(-(grace + time.Second))}
	r := newOrphanReconciler(racing, map[string]struct{}{}, grace, clock)
	clock.now = now // past the startup floor
	require.NoError(t, r.Execute(context.Background(), func() {}))
}

type notFoundService struct {
	*fakeService
}

func (f *notFoundService) DeleteForDiscoveryIf(name string, _ time.Time) error {
	return &databaseModel.Error{Code: databaseModel.ErrorCodeNotFound, Key: name}
}

func TestOrphanReconciler_StopsOnCanceledContext(t *testing.T) {
	fake := newFakeService(ownedAt("ds-orphan", "gone", time.Unix(1, 0)))
	r := newOrphanReconciler(fake, map[string]struct{}{}, time.Minute, &fakeClock{now: time.Unix(1_700_000_000, 0)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, r.Execute(ctx, func() {}), context.Canceled)
	assert.Empty(t, fake.deletes)
}

// cancelOnDeleteService cancels the provided context the first time
// DeleteForDiscoveryIf is called, simulating a shutdown that lands mid-loop after
// the initial List. It records every delete so the test can assert the loop
// stopped rather than draining all orphans.
type cancelOnDeleteService struct {
	*fakeService
	cancel context.CancelFunc
}

func (f *cancelOnDeleteService) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	err := f.fakeService.DeleteForDiscoveryIf(name, expectedLastSeen)
	f.cancel()
	return err
}

// Cancellation that lands after the initial List, between deletions, must stop
// the loop: exactly one orphan is deleted even though several are past grace.
func TestOrphanReconciler_StopsMidLoopOnCancel(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	grace := time.Minute
	fake := newFakeService(
		ownedAt("ds-orphan-1", "gone", now.Add(-2*grace)),
		ownedAt("ds-orphan-2", "gone", now.Add(-2*grace)),
		ownedAt("ds-orphan-3", "gone", now.Add(-2*grace)),
	)
	ctx, cancel := context.WithCancel(context.Background())
	svc := &cancelOnDeleteService{fakeService: fake, cancel: cancel}
	clock := &fakeClock{now: now.Add(-(grace + time.Second))}
	r := newOrphanReconciler(svc, map[string]struct{}{}, grace, clock)
	clock.now = now // past the startup floor

	require.ErrorIs(t, r.Execute(ctx, func() {}), context.Canceled)
	assert.Len(t, fake.deletes, 1, "the loop must stop after the first delete once cancelled")
}
