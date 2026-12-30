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
	"time"

	"github.com/perses/common/async"
	"github.com/perses/common/async/taskhelper"
	"github.com/perses/perses/internal/api/dependency"
	httpsd "github.com/perses/perses/internal/api/discovery/http"
	kubesd "github.com/perses/perses/internal/api/discovery/kubernetes"
	"github.com/perses/perses/internal/api/discovery/service"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/spec/go/common"
)

// defaultRefreshInterval mirrors the config package default (5m). It is the
// floor for the orphan reconciler's grace period so the reconciler never races
// ahead of a slow live discovery, and the sole basis for the grace period when
// no discovery entry is configured.
const defaultRefreshInterval = 5 * time.Minute

// gracePeriodFor returns 2 × the refresh interval, the per-entry margin that
// absorbs a one-tick-stale cross-replica read before a no-longer-produced
// datasource is deleted.
func gracePeriodFor(refreshInterval common.Duration) time.Duration {
	return 2 * time.Duration(refreshInterval)
}

// activeNames returns the set of all configured (live) discovery names.
func activeNames(cfg config.Config) map[string]struct{} {
	names := make(map[string]struct{}, len(cfg.Datasource.Global.Discovery))
	for _, c := range cfg.Datasource.Global.Discovery {
		names[c.Name] = struct{}{}
	}
	return names
}

func New(cfg config.Config, serviceManager dependency.ServiceManager, caseSensitive bool) ([]taskhelper.Helper, error) {
	active := activeNames(cfg)
	var helpers []taskhelper.Helper
	for _, c := range cfg.Datasource.Global.Discovery {
		var helper taskhelper.Helper
		var err error
		grace := gracePeriodFor(c.RefreshInterval)
		switch {
		case c.HTTPDiscovery != nil:
			svc, svcErr := service.New(caseSensitive, service.NewGlobalDatasourceBackend(serviceManager.GetGlobalDatasource()), v1.DiscoverySource{Name: c.Name, Type: v1.DiscoveryTypeHTTP}, grace, active, nil)
			if svcErr != nil {
				return nil, svcErr
			}
			helper, err = httpsd.NewDiscovery(c.Name, c.RefreshInterval, c.HTTPDiscovery, svc)
		case c.KubernetesDiscovery != nil:
			svc, svcErr := service.New(caseSensitive, service.NewGlobalDatasourceBackend(serviceManager.GetGlobalDatasource()), v1.DiscoverySource{Name: c.Name, Type: v1.DiscoveryTypeKubernetes}, grace, active, nil)
			if svcErr != nil {
				return nil, svcErr
			}
			helper, err = kubesd.NewDiscovery(c.Name, c.RefreshInterval, c.KubernetesDiscovery, svc, serviceManager.GetSchema())
		}
		if err != nil {
			return nil, err
		}
		helpers = append(helpers, helper)
	}
	return helpers, nil
}

// ReconcilerGracePeriod returns the grace period and tick interval the orphan
// reconciler should use. It is 2 × max(slowest entry refresh interval, 5m) when
// discovery entries exist (so the reconciler never races ahead of a live
// discovery), and 2 × 5m when none are configured.
func ReconcilerGracePeriod(cfg config.Config) time.Duration {
	slowest := defaultRefreshInterval
	for _, c := range cfg.Datasource.Global.Discovery {
		if interval := time.Duration(c.RefreshInterval); interval > slowest {
			slowest = interval
		}
	}
	return 2 * slowest
}

// NewOrphanReconciler builds the standalone orphan reconciler task. It is
// registered unconditionally by core.go (outside the "discovery configured"
// guard) so leftovers are cleaned up even after every discovery entry is
// removed. It deletes datasources whose owning discovery is no longer configured
// and that are past the grace period; a renamed owner's first tick adopts the
// row before the grace elapses.
func NewOrphanReconciler(cfg config.Config, serviceManager dependency.ServiceManager) async.SimpleTask {
	return newOrphanReconciler(service.NewGlobalDatasourceBackend(serviceManager.GetGlobalDatasource()), activeNames(cfg), ReconcilerGracePeriod(cfg), nil)
}
