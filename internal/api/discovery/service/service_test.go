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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/perses/common/set"
	"github.com/perses/perses/internal/api/authorization"
	databaseFile "github.com/perses/perses/internal/api/database/file"
	databaseModel "github.com/perses/perses/internal/api/database/model"
	globaldatasourceImpl "github.com/perses/perses/internal/api/impl/v1/globaldatasource"
	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	"github.com/perses/perses/internal/api/netguard"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	datasourceSpec "github.com/perses/spec/go/datasource"
	"github.com/perses/spec/go/plugin"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeClock is a deterministic Clock whose time is advanced explicitly by the
// test, so the grace-period logic is exercised without sleeping.
type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

// fakeGlobalDatasourceService is an in-memory implementation of DiscoveryBackend for testing.
type fakeGlobalDatasourceService struct {
	store map[string]*v1.GlobalDatasource
	// listErr, when set, makes List fail — used to assert the stale sweep folds
	// the error instead of deleting on a partial view.
	listErr error
	// deletes records the names passed to DeleteForDiscoveryIf, in order.
	deletes []string
}

var _ DiscoveryBackend = &fakeGlobalDatasourceService{}

func newFakeService(initial ...*v1.GlobalDatasource) *fakeGlobalDatasourceService {
	store := make(map[string]*v1.GlobalDatasource)
	for _, ds := range initial {
		store[ds.Metadata.Name] = ds
	}
	return &fakeGlobalDatasourceService{store: store}
}

func (f *fakeGlobalDatasourceService) Get(parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	ds, ok := f.store[parameters.Name]
	if !ok {
		return nil, &databaseModel.Error{Code: databaseModel.ErrorCodeNotFound, Key: parameters.Name}
	}
	return ds, nil
}

func (f *fakeGlobalDatasourceService) List(discoveryName string) ([]*v1.GlobalDatasource, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var filtered []*v1.GlobalDatasource
	for _, ds := range f.store {
		disc := ds.Source.GetDiscovery()
		if discoveryName == "" || (disc != nil && disc.Name == discoveryName) {
			filtered = append(filtered, ds)
		}
	}
	return filtered, nil
}

func (f *fakeGlobalDatasourceService) CreateForDiscovery(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	if _, exists := f.store[entity.Metadata.Name]; exists {
		return nil, &databaseModel.Error{Code: databaseModel.ErrorCodeConflict, Key: entity.Metadata.Name}
	}
	f.store[entity.Metadata.Name] = entity
	return entity, nil
}

func (f *fakeGlobalDatasourceService) UpdateForDiscovery(entity *v1.GlobalDatasource, _ apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	f.store[entity.Metadata.Name] = entity
	return entity, nil
}

func (f *fakeGlobalDatasourceService) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	f.deletes = append(f.deletes, name)
	ds, exists := f.store[name]
	if !exists {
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

// helpers

const (
	// refresh is the per-entry refresh interval used across the tests; grace is
	// 2× it, matching the wiring in discovery.New.
	refresh = 30 * time.Second
	grace   = 2 * refresh
)

// newService builds an ApplyService with the given discovery source, grace
// period and active-names set, failing the test on a construction error.
func newService(t *testing.T, svc DiscoveryBackend, src v1.DiscoverySource, clock Clock, activeNames ...string) *ApplyService {
	t.Helper()
	active := make(map[string]struct{}, len(activeNames))
	for _, n := range activeNames {
		active[n] = struct{}{}
	}
	a, err := New(false, svc, src, grace, active, clock)
	require.NoError(t, err)
	return a
}

func kubeSource() v1.DiscoverySource {
	return v1.DiscoverySource{Name: "kube-prod", Type: v1.DiscoveryTypeKubernetes}
}

func makeEntity(name string) *v1.GlobalDatasource {
	return &v1.GlobalDatasource{
		Kind:     v1.KindGlobalDatasource,
		Metadata: v1.Metadata{Name: name},
		Spec:     datasourceSpec.Spec{},
	}
}

// storeEntityAt builds a stored datasource owned by discoveryName whose lastSeen
// is set to the given time (zero time means "adopted but not yet refreshed").
func storeEntityAt(name string, discoveryName string, lastSeen time.Time) *v1.GlobalDatasource {
	return &v1.GlobalDatasource{
		Kind:     v1.KindGlobalDatasource,
		Metadata: v1.Metadata{Name: name},
		Source: &v1.Source{
			Discovery: &v1.DiscoverySource{
				Name:     discoveryName,
				Type:     v1.DiscoveryTypeKubernetes,
				LastSeen: lastSeen,
			},
		},
		Spec: datasourceSpec.Spec{},
	}
}

func storeEntity(name string, discoveryName string) *v1.GlobalDatasource {
	return storeEntityAt(name, discoveryName, time.Time{})
}

// tests

// New must reject an invalid discovery source (empty name).
func TestNew_ValidatesDiscoverySource(t *testing.T) {
	_, err := New(false, newFakeService(), v1.DiscoverySource{Type: v1.DiscoveryTypeKubernetes}, grace, nil, nil)
	require.Error(t, err)
}

// #1 — Stamp LastSeen on create; refresh it on update.
func TestApply_StampsAndRefreshesLastSeen(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	ds := fake.store["ds-a1"]
	require.NotNil(t, ds.Source.GetDiscovery())
	assert.Equal(t, clock.now, ds.Source.Discovery.LastSeen, "lastSeen stamped on create")

	// A later tick with a changed spec refreshes lastSeen.
	clock.advance(grace) // well past recent, so the update path runs
	changed := makeEntity("ds-a1")
	changed.Spec.Default = true
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{changed}))
	assert.Equal(t, clock.now, fake.store["ds-a1"].Source.Discovery.LastSeen, "lastSeen refreshed on update")
}

// #2 — Idempotent re-apply: unchanged spec + recent lastSeen → no write.
func TestApply_IdempotentWhenUnchangedAndRecent(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	first := fake.store["ds-a1"]
	firstSeen := first.Source.Discovery.LastSeen

	// Re-apply the same spec a moment later (still within recent = grace/2).
	clock.advance(refresh / 2)
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	assert.Same(t, first, fake.store["ds-a1"], "no write: the stored pointer must be unchanged")
	assert.Equal(t, firstSeen, fake.store["ds-a1"].Source.Discovery.LastSeen, "lastSeen not bumped on a no-op")
}

// #2b — Unchanged spec but stale lastSeen → the update path runs to refresh it.
func TestApply_RefreshesWhenUnchangedButStale(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	firstSeen := fake.store["ds-a1"].Source.Discovery.LastSeen

	// Past recent (= grace/2 = refresh) but within grace: same spec must still
	// refresh lastSeen so it never rides up to the grace threshold.
	clock.advance(refresh + time.Second)
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	assert.True(t, fake.store["ds-a1"].Source.Discovery.LastSeen.After(firstSeen), "lastSeen refreshed once past recent")
}

// A tag-only change (same spec, recent lastSeen) must NOT be skipped as a no-op:
// discovery-producible tags are mutable metadata and must be written through.
func TestApply_WritesTagOnlyChange(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	tagged := makeEntity("ds-a1")
	tagged.Metadata.Tags = set.New("env:prod")
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{tagged}))
	require.Equal(t, set.New("env:prod"), fake.store["ds-a1"].Metadata.Tags)

	// Re-apply within recent with a changed tag set and an unchanged spec: the
	// no-op skip must not fire, so the new tags are persisted.
	clock.advance(refresh / 2)
	retagged := makeEntity("ds-a1")
	retagged.Metadata.Tags = set.New("env:staging")
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{retagged}))
	assert.Equal(t, set.New("env:staging"), fake.store["ds-a1"].Metadata.Tags, "a tag-only change must be written, not skipped")
}

// A discovery-type switch on a same-named discovery (same spec, same tags,
// recent lastSeen) must NOT be skipped as a no-op: the stored discovery type
// must follow the live owner so discovery_type queries return the right type.
func TestApply_WritesDiscoveryTypeSwitch(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// Stored as kubernetes, last seen a moment ago (recent).
	existing := storeEntityAt("ds-a1", "sd", clock.now.Add(-time.Second))
	fake := newFakeService(existing)
	// A same-named HTTP discovery re-applies the identical spec within recent.
	svc := newService(t, fake, v1.DiscoverySource{Name: "sd", Type: v1.DiscoveryTypeHTTP}, clock, "sd")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	assert.Equal(t, v1.DiscoveryTypeHTTP, fake.store["ds-a1"].Source.Discovery.Type, "a discovery-type switch must be written, not skipped")
}

// #3 — Across many ticks and two replicas, a still-discovered datasource's
// lastSeen never crosses the grace threshold (the no-wrongful-delete invariant).
func TestApply_LastSeenNeverCrossesGraceWhileDiscovered(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	// Two replicas of the same discovery sharing one store.
	replicaA := newService(t, fake, kubeSource(), clock, "kube-prod")
	replicaB := newService(t, fake, kubeSource(), clock, "kube-prod")

	for i := 0; i < 20; i++ {
		// Replica A ticks, then B a little later; the datasource is always produced.
		require.NoError(t, replicaA.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
		clock.advance(refresh / 2)
		require.NoError(t, replicaB.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
		clock.advance(refresh / 2)

		age := clock.now.Sub(fake.store["ds-a1"].Source.Discovery.LastSeen)
		assert.Less(t, age, grace, "a still-discovered datasource must never age past grace")
		assert.NotContains(t, fake.deletes, "ds-a1", "a still-discovered datasource must never be deleted")
	}
}

// #4 — Stale delete after grace, scoped to this discovery; another discovery's
// datasource is never touched by my sweep. (NotFound tolerance is #4b.)
func TestApply_DeletesStaleAfterGraceScopedToOwner(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// ds-stale owned by me, last seen long ago; ds-other owned by another live
	// discovery and must never be touched by my sweep.
	stale := storeEntityAt("ds-stale", "kube-prod", clock.now.Add(-10*grace))
	other := storeEntityAt("ds-other", "kube-staging", clock.now.Add(-10*grace))
	fake := newFakeService(stale, other)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod", "kube-staging")

	// This cycle produces nothing, so ds-stale is not in the seen-set.
	require.NoError(t, svc.Apply(context.Background(), nil))
	assert.NotContains(t, fake.store, "ds-stale", "stale owned datasource deleted after grace")
	assert.Contains(t, fake.store, "ds-other", "another discovery's datasource must not be swept")
	assert.Equal(t, []string{"ds-stale"}, fake.deletes, "only the owned stale datasource is deleted")
}

// #4b — A racing replica deleting the same stale row gets NotFound, which the
// sweep must swallow (no error returned).
func TestApply_StaleDeleteToleratesNotFound(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	stale := storeEntityAt("ds-stale", "kube-prod", clock.now.Add(-10*grace))
	fake := newFakeService(stale)
	// notFoundOnDelete removes the row before DeleteForDiscoveryIf runs, so the
	// delete returns NotFound exactly as a racing replica would observe.
	racing := &notFoundOnDeleteService{fakeGlobalDatasourceService: fake}
	svc := newService(t, racing, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), nil), "NotFound on a racing delete must be ignored")
}

// notFoundOnDeleteService makes DeleteForDiscoveryIf always report NotFound,
// mimicking a replica that lost the delete race.
type notFoundOnDeleteService struct {
	*fakeGlobalDatasourceService
}

func (f *notFoundOnDeleteService) DeleteForDiscoveryIf(name string, _ time.Time) error {
	return &databaseModel.Error{Code: databaseModel.ErrorCodeNotFound, Key: name}
}

// racingRefreshService simulates a concurrent replica that adopts/refreshes the
// row (bumping its last_seen) between the sweep's List and its conditional
// delete. The conditional delete must then observe the mismatch and leave the
// now-live row in place.
type racingRefreshService struct {
	*fakeGlobalDatasourceService
	name    string
	newSeen time.Time
}

func (f *racingRefreshService) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	if name == f.name {
		// Another replica refreshed the row after this replica listed it.
		if ds, ok := f.store[name]; ok {
			ds.Source.Discovery.LastSeen = f.newSeen
		}
	}
	return f.fakeGlobalDatasourceService.DeleteForDiscoveryIf(name, expectedLastSeen)
}

// The conditional delete must not remove a row that another replica refreshed
// after it was listed: the bumped last_seen no longer matches the snapshot, so
// the delete is a tolerated no-op and the live row survives.
func TestApply_ConditionalDeleteSkipsRacingRefresh(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// Stale from this replica's point of view (listed as last seen long ago).
	stale := storeEntityAt("ds-stale", "kube-prod", clock.now.Add(-10*grace))
	fake := newFakeService(stale)
	// Between the list and the delete, replica B refreshes it to "now".
	racing := &racingRefreshService{fakeGlobalDatasourceService: fake, name: "ds-stale", newSeen: clock.now}
	svc := newService(t, racing, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), nil), "a racing refresh must be tolerated, not errored")
	assert.Contains(t, fake.store, "ds-stale", "the row another replica refreshed must survive the conditional delete")
}

// #5 — Missing from the cycle but still within grace → kept.
func TestApply_KeepsWithinGrace(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// Last seen half a grace ago — not yet stale.
	fresh := storeEntityAt("ds-fresh", "kube-prod", clock.now.Add(-grace/2))
	fake := newFakeService(fresh)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), nil))
	assert.Contains(t, fake.store, "ds-fresh", "a datasource within grace must be kept")
}

// #6 — A zero-lastSeen (adopted, not yet refreshed) datasource is never deleted,
// even far past grace.
func TestApply_NeverDeletesZeroLastSeen(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	adopted := storeEntity("ds-adopted", "kube-prod") // zero lastSeen
	fake := newFakeService(adopted)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	// Advance far past any grace; still must not be deleted.
	clock.advance(100 * grace)
	require.NoError(t, svc.Apply(context.Background(), nil))
	assert.Contains(t, fake.store, "ds-adopted", "zero-lastSeen datasource must never be swept")
	assert.Empty(t, fake.deletes)
}

// #7 — No delete when List errors; the error is returned and nothing is removed.
func TestApply_NoDeleteWhenListErrors(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	stale := storeEntityAt("ds-stale", "kube-prod", clock.now.Add(-10*grace))
	fake := newFakeService(stale)
	fake.listErr = errors.New("list failed")
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	err := svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-new")})
	require.ErrorIs(t, err, fake.listErr)
	assert.Empty(t, fake.deletes, "a failed List must not delete anything")
	assert.Contains(t, fake.store, "ds-stale", "stale entry must survive a failed sweep")
}

// #8 — A replica with an older view / losing a create race deletes nothing
// within grace. The losing create returns a conflict; the datasource is updated,
// and because it is still discovered it is never swept.
func TestApply_LosingCreateRaceDeletesNothing(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// Replica B already created ds-a1 a moment ago.
	existing := storeEntityAt("ds-a1", "kube-prod", clock.now.Add(-time.Second))
	fake := newFakeService(existing)
	// Replica A's create loses the race → conflict → Get → owned-by-me → update.
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	assert.Contains(t, fake.store, "ds-a1")
	assert.Empty(t, fake.deletes, "the datasource is still discovered → never deleted")
}

// #9 — Collision with another LIVE owner → warn once, skip; no second warn next tick.
func TestApply_LiveCollisionWarnsOnce(t *testing.T) {
	hook := logrustest.NewLocal(logrus.StandardLogger())
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	stored := storeEntityAt("ds-b1", "kube-staging", clock.now)
	stored.Spec.Default = true
	fake := newFakeService(stored)
	// kube-staging is LIVE (in the active set), so kube-prod must not take over.
	svc := newService(t, fake, kubeSource(), clock, "kube-prod", "kube-staging")

	for range 2 {
		require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-b1")}))
	}

	ds := fake.store["ds-b1"]
	assert.Equal(t, "kube-staging", ds.Source.Discovery.Name, "ownership must not change")
	assert.True(t, ds.Spec.Default, "spec must not change")
	warnings := 0
	for _, entry := range hook.AllEntries() {
		if entry.Level == logrus.WarnLevel {
			warnings++
		}
	}
	assert.Equal(t, 1, warnings, "the collision must be warned exactly once")
}

// #10 — Orphan adopted when a live discovery reclaims its name: the owner is not
// in the active set (defunct/renamed), so Apply adopts via update rather than
// skipping. No delete, no availability gap (the rename case).
func TestApply_AdoptsOrphanFromDefunctDiscovery(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// ds-a1 owned by "kube-old", which is NOT in the active set anymore.
	orphan := storeEntityAt("ds-a1", "kube-old", clock.now.Add(-time.Hour))
	fake := newFakeService(orphan)
	// Only kube-prod is live; it reclaims ds-a1's name.
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")}))
	ds := fake.store["ds-a1"]
	require.NotNil(t, ds.Source.GetDiscovery())
	assert.Equal(t, "kube-prod", ds.Source.Discovery.Name, "orphan must be adopted by the live discovery")
	assert.Equal(t, clock.now, ds.Source.Discovery.LastSeen, "adoption refreshes lastSeen")
	assert.Empty(t, fake.deletes, "adoption is an update, never a delete")
}

// #12 — A failed non-conflict write keeps the name in the seen-set, so a
// pre-existing same-name stale entry is NOT deleted by the sweep in the same cycle.
func TestApply_FailedWriteKeepsNameInSeenSet(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// A stale owned entry already past grace exists for ds-a1.
	stale := storeEntityAt("ds-a1", "kube-prod", clock.now.Add(-10*grace))
	fake := newFakeService(stale)
	// CreateForDiscovery is never reached (ds-a1 exists → conflict → Get → update),
	// so force the UPDATE to fail with a non-conflict error.
	failing := &failingUpdateService{fakeGlobalDatasourceService: fake, name: "ds-a1", err: errors.New("update boom")}
	svc := newService(t, failing, kubeSource(), clock, "kube-prod")

	err := svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1")})
	require.Error(t, err, "the failed update must be returned")
	assert.Empty(t, fake.deletes, "ds-a1 is in the seen-set despite the failed write → must not be swept")
	assert.Contains(t, fake.store, "ds-a1", "the stale entry must survive because it was re-discovered this cycle")
}

type failingUpdateService struct {
	*fakeGlobalDatasourceService
	name string
	err  error
}

func (f *failingUpdateService) UpdateForDiscovery(entity *v1.GlobalDatasource, p apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	if entity.Metadata.Name == f.name {
		return nil, f.err
	}
	return f.fakeGlobalDatasourceService.UpdateForDiscovery(entity, p)
}

// --- carried-over behavioral tests (adapted to the new signature) ---

func TestApply_StampsSourceAndDiscoveryName(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-a1"), makeEntity("ds-a2")}))

	require.Len(t, fake.store, 2)
	for _, name := range []string{"ds-a1", "ds-a2"} {
		ds, ok := fake.store[name]
		require.True(t, ok)
		require.NotNil(t, ds.Source)
		require.NotNil(t, ds.Source.Discovery)
		assert.Equal(t, "kube-prod", ds.Source.Discovery.Name)
		assert.Equal(t, v1.DiscoveryTypeKubernetes, ds.Source.Discovery.Type)
	}
}

func TestApply_UpdatesExistingOwnedDatasource(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	existing := storeEntityAt("ds-a1", "kube-prod", clock.now.Add(-10*grace))
	existing.Spec.Default = false
	fake := newFakeService(existing)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	updated := makeEntity("ds-a1")
	updated.Spec.Default = true
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{updated}))

	ds := fake.store["ds-a1"]
	require.NotNil(t, ds)
	assert.True(t, ds.Spec.Default, "spec should be updated")
	require.NotNil(t, ds.Source.GetDiscovery())
	assert.Equal(t, "kube-prod", ds.Source.Discovery.Name, "source must be stamped after update")
}

func TestApply_AdoptsNilSourceDatasource(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	manual := makeEntity("ds-manual")
	fake := newFakeService(manual)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-manual")}))

	ds := fake.store["ds-manual"]
	require.NotNil(t, ds)
	require.NotNil(t, ds.Source.GetDiscovery(), "nil-source datasource should be adopted")
	assert.Equal(t, "kube-prod", ds.Source.Discovery.Name)
	assert.Equal(t, clock.now, ds.Source.Discovery.LastSeen)
}

func TestApply_DiscoveredDefaultWins(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	existing := storeEntityAt("ds-a1", "kube-prod", clock.now.Add(-10*grace))
	existing.Spec.Default = true
	fake := newFakeService(existing)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	discovered := makeEntity("ds-a1")
	discovered.Spec.Default = false
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{discovered}))

	ds := fake.store["ds-a1"]
	require.NotNil(t, ds)
	assert.False(t, ds.Spec.Default, "discovered value wins; stored Default must not be preserved")
	require.NotNil(t, ds.Source.GetDiscovery())
	assert.Equal(t, "kube-prod", ds.Source.Discovery.Name)
}

func TestApplyService_PreservesDefault(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	entities := []*v1.GlobalDatasource{
		makeEntity("ds-a1"),
		makeEntity("ds-a2"),
		makeEntity("ds-a3"),
	}
	entities[1].Spec.Default = true
	require.NoError(t, svc.Apply(context.Background(), entities))

	for name, wantDefault := range map[string]bool{"ds-a1": false, "ds-a2": true, "ds-a3": false} {
		ds := fake.store[name]
		require.NotNil(t, ds, "datasource %q should have been created", name)
		assert.Equal(t, wantDefault, ds.Spec.Default, "Default must survive Apply unchanged for %q", name)
	}
}

// newRealGlobalDatasourceService wires the real globaldatasource service backed
// by a temporary file-based database, so Apply is exercised end-to-end rather
// than against a fake. Schema validation is skipped (nil schema) to avoid a
// dependency on loaded plugins.
func newRealGlobalDatasourceService(t *testing.T) globaldatasource.Service {
	t.Helper()
	fileDAO := &databaseFile.DAO{
		Folder:    t.TempDir(),
		Extension: config.JSONExtension,
		// CaseSensitive: true avoids a path mismatch on Linux: t.TempDir()
		// includes the mixed-case test name, and CaseSensitive: false would
		// lowercase only the query path, producing a different directory on a
		// case-sensitive filesystem.
		CaseSensitive: true,
	}
	dao := globaldatasourceImpl.NewDAO(fileDAO)
	authz, err := authorization.New(nil, nil, nil, nil, nil, config.Config{})
	require.NoError(t, err)
	guard := netguard.New(config.DatasourceProxyConfig{})
	return globaldatasourceImpl.NewService(config.DatasourceConfig{}, dao, nil, authz, guard)
}

func realEntity(name string) *v1.GlobalDatasource {
	return &v1.GlobalDatasource{
		Kind:     v1.KindGlobalDatasource,
		Metadata: v1.Metadata{Name: name},
		Spec: datasourceSpec.Spec{
			Plugin: plugin.Plugin{Kind: "PrometheusDatasource"},
		},
	}
}

// TestApply_RealService_StampsSource runs Apply against the real service. If
// Apply were to call the public Create (which strips Source) instead of
// CreateForDiscovery, the persisted datasource would lose its discovery stamp
// and this test would fail.
func TestApply_RealService_StampsSource(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	realSvc := newRealGlobalDatasourceService(t)
	svc := newService(t, NewGlobalDatasourceBackend(realSvc), kubeSource(), clock, "kube-prod")

	entity := realEntity("ds-a1")
	entity.Spec.Default = true
	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{entity}))

	got, err := realSvc.Get(apiInterface.Parameters{Name: "ds-a1"})
	require.NoError(t, err)
	assert.True(t, got.Spec.Default)
	require.NotNil(t, got.Source.GetDiscovery(), "Apply must persist the discovery source via CreateForDiscovery")
	assert.Equal(t, "kube-prod", got.Source.Discovery.Name)
	assert.Equal(t, v1.DiscoveryTypeKubernetes, got.Source.Discovery.Type)
}

// TestApply_RealService_SwitchDiscoveryType runs Apply twice against the real
// service: first a kubernetes discovery stamps the datasource, then an http
// discovery of the same name re-applies it. The stored discovery type must
// follow the latest owning discovery.
func TestApply_RealService_SwitchDiscoveryType(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	realSvc := newRealGlobalDatasourceService(t)

	kubeSvc := newService(t, NewGlobalDatasourceBackend(realSvc), v1.DiscoverySource{Name: "sd", Type: v1.DiscoveryTypeKubernetes}, clock, "sd")
	require.NoError(t, kubeSvc.Apply(context.Background(), []*v1.GlobalDatasource{realEntity("ds-a1")}))

	// Advance past recent so the second apply takes the update path.
	clock.advance(grace)
	httpSvc := newService(t, NewGlobalDatasourceBackend(realSvc), v1.DiscoverySource{Name: "sd", Type: v1.DiscoveryTypeHTTP}, clock, "sd")
	require.NoError(t, httpSvc.Apply(context.Background(), []*v1.GlobalDatasource{realEntity("ds-a1")}))

	got, err := realSvc.Get(apiInterface.Parameters{Name: "ds-a1"})
	require.NoError(t, err)
	require.NotNil(t, got.Source.GetDiscovery())
	assert.Equal(t, "sd", got.Source.Discovery.Name)
	assert.Equal(t, v1.DiscoveryTypeHTTP, got.Source.Discovery.Type, "re-apply must update the stored discovery type via UpdateForDiscovery")
}

// TestApply_RealService_ConditionalDeleteRoundTrip exercises the conditional
// delete end-to-end against the real file-backed service. It is the guard for
// the timestamp-string round-trip: DeleteForDiscoveryIf marshals the observed
// time and the backend compares it to the stored last_seen, so a mismatch here
// would silently turn every conditional delete into a no-op. A wrong timestamp
// must NOT delete; the exact stored timestamp MUST delete.
func TestApply_RealService_ConditionalDeleteRoundTrip(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 123_456_789).UTC()}
	realSvc := newRealGlobalDatasourceService(t)
	svc := newService(t, NewGlobalDatasourceBackend(realSvc), kubeSource(), clock, "kube-prod")

	require.NoError(t, svc.Apply(context.Background(), []*v1.GlobalDatasource{realEntity("ds-a1")}))
	stored, err := realSvc.Get(apiInterface.Parameters{Name: "ds-a1"})
	require.NoError(t, err)
	storedSeen := stored.Source.Discovery.LastSeen

	// Wrong timestamp → condition miss → NotFound, row survives.
	err = realSvc.DeleteForDiscoveryIf("ds-a1", storedSeen.Add(time.Second))
	require.Error(t, err)
	require.True(t, databaseModel.IsKeyNotFound(err), "a stale-snapshot delete must report NotFound")
	_, err = realSvc.Get(apiInterface.Parameters{Name: "ds-a1"})
	require.NoError(t, err, "the row must survive a conditional delete with a mismatched timestamp")

	// Exact stored timestamp → match → deletes.
	require.NoError(t, realSvc.DeleteForDiscoveryIf("ds-a1", storedSeen))
	_, err = realSvc.Get(apiInterface.Parameters{Name: "ds-a1"})
	require.True(t, databaseModel.IsKeyNotFound(err), "the row must be gone after a matching conditional delete")
}

// failingCreateService fails CreateForDiscovery for a single datasource.
type failingCreateService struct {
	*fakeGlobalDatasourceService
	name string
	err  error
}

func (f *failingCreateService) CreateForDiscovery(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	if entity.Metadata.Name == f.name {
		return nil, f.err
	}
	return f.fakeGlobalDatasourceService.CreateForDiscovery(entity)
}

func TestApply_ReturnsErrorsAndContinues(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	errDB := errors.New("database unavailable")
	fake := &failingCreateService{fakeGlobalDatasourceService: newFakeService(), name: "ds-bad", err: errDB}
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")

	err := svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-bad"), makeEntity("ds-good")})

	require.ErrorIs(t, err, errDB)
	assert.ErrorContains(t, err, `"ds-bad"`)
	assert.Contains(t, fake.store, "ds-good", "an error must not stop the other datasources")
}

func TestApply_StopsWhenContextIsCanceled(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService()
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, svc.Apply(ctx, []*v1.GlobalDatasource{makeEntity("ds-a1")}), context.Canceled)
	assert.Empty(t, fake.store)
}

// A cancelled context with an empty discovery result must still bail out: the
// entities loop never runs (so its own check is skipped), so Apply must guard
// before the stale sweep and never delete.
func TestApply_CanceledContextWithEmptyEntitiesSkipsSweep(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// A stale owned datasource that the sweep would delete if it ran.
	stale := storeEntityAt("ds-stale", "kube-prod", clock.now.Add(-10*grace))
	fake := newFakeService(stale)
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, svc.Apply(ctx, nil), context.Canceled)
	assert.Empty(t, fake.deletes, "a cancelled context must not run the stale sweep")
	assert.Contains(t, fake.store, "ds-stale", "the stale datasource must survive a cancelled apply")
}

// Cancellation that lands between deletions inside the sweep must stop the loop:
// exactly one stale datasource is deleted even though several are past grace.
func TestApply_StopsSweepMidLoopOnCancel(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	fake := newFakeService(
		storeEntityAt("ds-stale-1", "kube-prod", clock.now.Add(-10*grace)),
		storeEntityAt("ds-stale-2", "kube-prod", clock.now.Add(-10*grace)),
		storeEntityAt("ds-stale-3", "kube-prod", clock.now.Add(-10*grace)),
	)
	ctx, cancel := context.WithCancel(context.Background())
	svc := newService(t, &cancelOnDeleteService{fakeGlobalDatasourceService: fake, cancel: cancel}, kubeSource(), clock, "kube-prod")

	// Empty cycle → every owned datasource is stale and eligible for the sweep.
	require.ErrorIs(t, svc.Apply(ctx, nil), context.Canceled)
	assert.Len(t, fake.deletes, 1, "the sweep must stop after the first delete once cancelled")
}

// cancelOnDeleteService cancels the provided context the first time
// DeleteForDiscoveryIf is called, simulating a shutdown that lands mid-sweep.
type cancelOnDeleteService struct {
	*fakeGlobalDatasourceService
	cancel context.CancelFunc
}

func (f *cancelOnDeleteService) DeleteForDiscoveryIf(name string, expectedLastSeen time.Time) error {
	err := f.fakeGlobalDatasourceService.DeleteForDiscoveryIf(name, expectedLastSeen)
	f.cancel()
	return err
}

// failingExistingService fails Get and UpdateForDiscovery, the two calls Apply
// makes when a datasource already exists, each for one datasource.
type failingExistingService struct {
	*fakeGlobalDatasourceService
	errGet, errUpdate error
}

func (f *failingExistingService) Get(parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	if parameters.Name == "ds-get" {
		return nil, f.errGet
	}
	return f.fakeGlobalDatasourceService.Get(parameters)
}

func (f *failingExistingService) UpdateForDiscovery(entity *v1.GlobalDatasource, parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	if entity.Metadata.Name == "ds-update" {
		return nil, f.errUpdate
	}
	return f.fakeGlobalDatasourceService.UpdateForDiscovery(entity, parameters)
}

func TestApply_ReturnsGetAndUpdateErrors(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	// Stored entries are stale (owned, past grace) so the conflict→update path runs.
	fake := &failingExistingService{
		fakeGlobalDatasourceService: newFakeService(
			storeEntityAt("ds-get", "kube-prod", clock.now.Add(-10*grace)),
			storeEntityAt("ds-update", "kube-prod", clock.now.Add(-10*grace)),
			storeEntityAt("ds-good", "kube-prod", clock.now.Add(-10*grace)),
		),
		errGet:    errors.New("get failed"),
		errUpdate: errors.New("update failed"),
	}
	svc := newService(t, fake, kubeSource(), clock, "kube-prod")
	good := makeEntity("ds-good")

	err := svc.Apply(context.Background(), []*v1.GlobalDatasource{makeEntity("ds-get"), makeEntity("ds-update"), good})

	require.ErrorIs(t, err, fake.errGet)
	require.ErrorIs(t, err, fake.errUpdate)
	assert.ErrorContains(t, err, `"ds-get"`)
	assert.ErrorContains(t, err, `"ds-update"`)
	assert.Same(t, good, fake.store["ds-good"], "an error must not stop the other datasources")
}
