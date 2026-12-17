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
	"fmt"
	"reflect"
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	apiInterface "github.com/perses/perses/internal/api/interface"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/sirupsen/logrus"
)

// Clock abstracts time.Now so tests can drive the grace-period logic
// deterministically without sleeping.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// New builds an ApplyService for a single discovery configuration.
//
// gracePeriod is how long a datasource this discovery no longer produces is
// retained before deletion (the caller passes 2 × the entry's refresh interval
// to absorb a one-tick-stale cross-replica read). activeNames is the set of all
// live discovery names, used to tell a defunct owner (adoptable) from a live one
// (must not be taken over). clock is injectable for tests; pass nil for the real
// wall clock.
func New(caseSensitive bool, svc DiscoveryBackend, discoverySource v1.DiscoverySource,
	gracePeriod time.Duration, activeNames map[string]struct{}, clock Clock) (*ApplyService, error) {
	if err := discoverySource.Validate(); err != nil {
		return nil, err
	}
	if clock == nil {
		clock = realClock{}
	}
	return &ApplyService{
		caseSensitive:    caseSensitive,
		svc:              svc,
		discoverySource:  discoverySource,
		gracePeriod:      gracePeriod,
		activeNames:      activeNames,
		clock:            clock,
		warnedCollisions: make(map[string]struct{}),
	}, nil
}

type ApplyService struct {
	caseSensitive   bool
	svc             DiscoveryBackend
	discoverySource v1.DiscoverySource
	// gracePeriod is how long a no-longer-discovered datasource owned by this
	// discovery is kept before the stale sweep deletes it.
	gracePeriod time.Duration
	// activeNames holds every live discovery name. A stored datasource whose
	// owner is absent from this set belongs to a defunct discovery and is
	// adoptable; an owner present in the set but different from this discovery is
	// a live collision and must be left alone.
	activeNames map[string]struct{}
	clock       Clock
	// warnedCollisions tracks datasource names for which a one-time ownership
	// collision warning has already been logged, to avoid repeating it every cycle.
	warnedCollisions map[string]struct{}
}

func (a *ApplyService) Apply(ctx context.Context, entities []*v1.GlobalDatasource) error {
	if err := ctx.Err(); err != nil {
		// Bail out before any read or delete when cancellation is already
		// signalled — an empty discovery result would otherwise skip the loop's
		// own check and still run the stale sweep.
		return err
	}
	var errs []error
	now := a.clock.Now()
	// seen holds every name produced by this cycle, populated right after Flatten
	// (so it is keyed exactly like the stored names) and before any error
	// continue. The stale sweep below must never delete a name this cycle
	// produced, even if persisting it failed — otherwise a transient write error
	// would make a still-live datasource look stale.
	seen := make(map[string]struct{}, len(entities))
	for _, entity := range entities {
		if err := ctx.Err(); err != nil {
			return err
		}
		entity.GetMetadata().Flatten(a.caseSensitive)
		seen[entity.Metadata.Name] = struct{}{}
		entity.Source = &v1.Source{
			Discovery: &v1.DiscoverySource{
				Name:     a.discoverySource.Name,
				Type:     a.discoverySource.Type,
				LastSeen: now,
			},
		}
		_, createErr := a.svc.CreateForDiscovery(entity)
		if createErr == nil {
			continue
		}

		if !databaseModel.IsKeyConflict(createErr) {
			errs = append(errs, fmt.Errorf("globaldatasource %q: %w", entity.Metadata.Name, createErr))
			continue
		}

		param := apiInterface.Parameters{Name: entity.Metadata.Name}
		existing, getErr := a.svc.Get(param)
		if getErr != nil {
			errs = append(errs, fmt.Errorf("globaldatasource %q: %w", entity.Metadata.Name, getErr))
			continue
		}

		existingDiscovery := existing.Source.GetDiscovery()
		switch {
		case existingDiscovery == nil:
			// Nil source: datasource was created through the API, provisioned, or
			// discovered before the version that introduced this field. Adopt it:
			// stamp the source so it is managed going forward.
			logrus.Infof("adopting globaldatasource %q: stamping discovery source %q (%s)", entity.Metadata.Name, a.discoverySource.Name, a.discoverySource.Type)
		case existingDiscovery.Name == a.discoverySource.Name:
			// Already owned by this discovery. Skip the write when nothing changed
			// and the stored lastSeen is still recent, so a steady-state cycle does
			// not rewrite every datasource (and does not bump its Version). recent is
			// capped at the refresh interval (gracePeriod / 2) so a still-discovered
			// datasource is refreshed at least once per interval and its lastSeen can
			// never ride up to the grace threshold.
			recent := a.gracePeriod / 2
			if specEqual(existing, entity) && !existingDiscovery.LastSeen.IsZero() && now.Sub(existingDiscovery.LastSeen) < recent {
				continue
			}
		default:
			// Owned by a different discovery.
			if _, active := a.activeNames[existingDiscovery.Name]; active {
				// Another LIVE discovery owns it — warn once and skip.
				if _, warned := a.warnedCollisions[entity.Metadata.Name]; !warned {
					logrus.Warnf("discovery %q: globaldatasource %q is owned by discovery %q (%s); skipping", a.discoverySource.Name, entity.Metadata.Name, existingDiscovery.Name, existingDiscovery.Type)
					a.warnedCollisions[entity.Metadata.Name] = struct{}{}
				}
				continue
			}
			// Owner is a defunct discovery (not in the active set): adopt it (the
			// rename/removal case). Stamping via update avoids a delete+recreate gap.
			logrus.Infof("adopting globaldatasource %q from defunct discovery %q: re-stamping discovery source %q (%s)", entity.Metadata.Name, existingDiscovery.Name, a.discoverySource.Name, a.discoverySource.Type)
		}

		if _, updateError := a.svc.UpdateForDiscovery(entity, param); updateError != nil {
			errs = append(errs, fmt.Errorf("globaldatasource %q: %w", entity.Metadata.Name, updateError))
			continue
		}
	}

	errs = append(errs, a.sweepStale(ctx, seen, now))
	return errors.Join(errs...)
}

// sweepStale deletes the datasources owned by this discovery that it no longer
// produces, once they are past the grace period. It never deletes a datasource
// with a zero lastSeen (adopted but not yet refreshed) and tolerates a NotFound
// from a racing replica that already deleted the same row. It honours ctx
// cancellation before listing and between deletions so a shutdown stops the
// sweep promptly.
func (a *ApplyService) sweepStale(ctx context.Context, seen map[string]struct{}, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owned, err := a.svc.List(a.discoverySource.Name)
	if err != nil {
		return fmt.Errorf("discovery %q: listing owned datasources: %w", a.discoverySource.Name, err)
	}
	var errs []error
	for _, ds := range owned {
		if err := ctx.Err(); err != nil {
			// Stop deleting once cancellation (e.g. shutdown) is signalled; the
			// remaining stale datasources are handled on the next cycle.
			return errors.Join(append(errs, err)...)
		}
		if _, stillSeen := seen[ds.Metadata.Name]; stillSeen {
			continue
		}
		disc := ds.Source.GetDiscovery()
		if disc == nil || disc.LastSeen.IsZero() {
			// Defensive: List filters by discovery name, so disc is non-nil here.
			// A zero lastSeen means adopted-but-not-yet-refreshed — never delete it.
			continue
		}
		if now.Sub(disc.LastSeen) <= a.gracePeriod {
			continue
		}
		if deleteErr := a.svc.DeleteForDiscovery(ds.Metadata.Name); deleteErr != nil && !databaseModel.IsKeyNotFound(deleteErr) {
			errs = append(errs, fmt.Errorf("globaldatasource %q: deleting stale datasource: %w", ds.Metadata.Name, deleteErr))
			continue
		}
		logrus.Infof("discovery %q: deleted stale globaldatasource %q (last seen %s, grace %s)", a.discoverySource.Name, ds.Metadata.Name, disc.LastSeen, a.gracePeriod)
	}
	return errors.Join(errs...)
}

// specEqual reports whether two datasources carry the same Spec. The comparison
// is a deep equality on the full Spec so any plugin-config change (e.g. a URL)
// is detected. LastSeen lives in Source, not Spec, so a lastSeen-only refresh is
// not mistaken for a spec change.
func specEqual(a, b *v1.GlobalDatasource) bool {
	return reflect.DeepEqual(a.Spec, b.Spec)
}
