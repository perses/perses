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
	"errors"
	"fmt"
	"time"

	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/perses/perses/internal/api/discovery/service"
	"github.com/sirupsen/logrus"
)

// orphanReconcilerClock abstracts time.Now so the reconciler can be driven
// deterministically in tests.
type orphanReconcilerClock interface {
	Now() time.Time
}

type realReconcilerClock struct{}

func (realReconcilerClock) Now() time.Time { return time.Now() }

// orphanReconciler deletes global datasources whose owning discovery
// configuration no longer exists (orphans), once they are past the grace period.
type orphanReconciler struct {
	svc         service.DiscoveryBackend
	activeNames map[string]struct{}
	gracePeriod time.Duration
	clock       orphanReconcilerClock
	// startedAt is the process-relative floor: orphan deletion is suppressed until
	// now - startedAt exceeds gracePeriod.
	startedAt time.Time
}

// newOrphanReconciler builds the reconciler. activeNames is the set of all live
// discovery names; gracePeriod is how long an orphan is retained past its last
// lastSeen before deletion. clock may be nil for the real wall clock.
func newOrphanReconciler(svc service.DiscoveryBackend, activeNames map[string]struct{}, gracePeriod time.Duration, clock orphanReconcilerClock) *orphanReconciler {
	if clock == nil {
		clock = realReconcilerClock{}
	}
	return &orphanReconciler{
		svc:         svc,
		activeNames: activeNames,
		gracePeriod: gracePeriod,
		clock:       clock,
		startedAt:   clock.Now(),
	}
}

func (r *orphanReconciler) String() string {
	return "datasource discovery orphan reconciler"
}

func (r *orphanReconciler) Execute(ctx context.Context, _ context.CancelFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := r.clock.Now()
	if now.Sub(r.startedAt) <= r.gracePeriod {
		logrus.Debugf("orphan reconciler: within startup grace (%s since start, grace %s); skipping orphan deletion", now.Sub(r.startedAt), r.gracePeriod)
		return nil
	}
	// List every discovery-owned datasource. The empty DiscoveryName here is a
	// no-op filter; ownership is read from each row's source.discovery below.
	all, err := r.svc.List("")
	if err != nil {
		return fmt.Errorf("orphan reconciler: listing datasources: %w", err)
	}
	var errs []error
	for _, ds := range all {
		if err := ctx.Err(); err != nil {
			// Stop issuing deletes once cancellation (e.g. shutdown) is signalled;
			// the remaining orphans are handled on the next run.
			return errors.Join(append(errs, err)...)
		}
		disc := ds.Source.GetDiscovery()
		if disc == nil {
			// Not discovery-owned (API/UI/DaC/provisioned) — never touched.
			continue
		}
		if _, live := r.activeNames[disc.Name]; live {
			// A live discovery owns (or will reclaim) it — its ApplyService is
			// responsible, not the reconciler.
			continue
		}
		if disc.LastSeen.IsZero() {
			// Adopted but never refreshed by a cycle — never delete on staleness.
			continue
		}
		if now.Sub(disc.LastSeen) <= r.gracePeriod {
			// Still within grace: a renamed owner's first tick may yet adopt it.
			continue
		}
		if deleteErr := r.svc.DeleteForDiscoveryIf(ds.Metadata.Name, disc.LastSeen); deleteErr != nil && !databaseModel.IsKeyNotFound(deleteErr) {
			errs = append(errs, fmt.Errorf("globaldatasource %q: deleting orphan: %w", ds.Metadata.Name, deleteErr))
			continue
		}
		logrus.Infof("orphan reconciler: deleted orphaned globaldatasource %q (defunct discovery %q, last seen %s, grace %s)", ds.Metadata.Name, disc.Name, disc.LastSeen, r.gracePeriod)
	}
	return errors.Join(errs...)
}
