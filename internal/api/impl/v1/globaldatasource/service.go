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

	"github.com/brunoga/deep"
	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	"github.com/perses/perses/internal/api/netguard"
	"github.com/perses/perses/internal/api/plugin/schema"
	"github.com/perses/perses/internal/api/validate"
	"github.com/perses/perses/pkg/model/api"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	datasourceV1 "github.com/perses/perses/pkg/model/api/v1/datasource"
	"github.com/perses/perses/pkg/model/api/v1/role"
	"github.com/sirupsen/logrus"
)

type service struct {
	globaldatasource.Service
	dao   globaldatasource.DAO
	sch   schema.Schema
	authz authorization.Authorization
	// proxyCfg is used to validate the proxy of the datasource (e.g. its timeout) against the server configuration.
	proxyCfg config.HTTPProxyConfig
	guard    *netguard.Guard
}

func NewService(cfg config.DatasourceConfig, dao globaldatasource.DAO, sch schema.Schema, authz authorization.Authorization, guard *netguard.Guard) globaldatasource.Service {
	return &service{
		dao:      dao,
		sch:      sch,
		authz:    authz,
		proxyCfg: cfg.Proxy.HTTP,
		guard:    guard,
	}
}

func (s *service) Create(ctx *echo.Context, entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	copyEntity, err := deep.Copy(entity)
	if err != nil {
		return nil, fmt.Errorf("failed to copy entity: %w", err)
	}
	if errPerm := s.checkSecretPermission(ctx, copyEntity); errPerm != nil {
		return nil, errPerm
	}
	// The source field is server-managed. Ignore any value sent by the client.
	copyEntity.Source = nil
	return s.create(copyEntity)
}

// CreateForDiscovery persists a new GlobalDatasource from a discovery cycle,
// preserving the Source stamped by the caller (unlike Create, which clears it).
func (s *service) CreateForDiscovery(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	return s.create(entity)
}

// create persists entity as-is. Source policy is the caller's responsibility:
// the API entry point clears it, the discovery entry point preserves it.
func (s *service) create(entity *v1.GlobalDatasource) (*v1.GlobalDatasource, error) {
	if err := s.validate(entity); err != nil {
		return nil, apiInterface.HandleBadRequestError(err.Error())
	}
	// Update the time contained in the entity.
	entity.Metadata.CreateNow()
	if err := s.dao.Create(entity); err != nil {
		return nil, err
	}
	return entity, nil
}

func (s *service) Update(ctx *echo.Context, entity *v1.GlobalDatasource, parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	copyEntity, err := deep.Copy(entity)
	if err != nil {
		return nil, fmt.Errorf("failed to copy entity: %w", err)
	}
	if errPerm := s.checkSecretPermission(ctx, copyEntity); errPerm != nil {
		return nil, errPerm
	}
	return s.update(copyEntity, parameters, false)
}

// UpdateForDiscovery updates an existing GlobalDatasource from a discovery cycle,
// preserving the Source stamped by the caller (unlike Update, which keeps the
// stored Source so that editing via API/UI/DaC does not drop the discovery stamp).
func (s *service) UpdateForDiscovery(entity *v1.GlobalDatasource, parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return s.update(entity, parameters, true)
}

// update persists entity after merging the stored metadata. When fromDiscovery
// is false (API/UI/DaC path) the server-managed Source is preserved from the
// stored entity; when true (discovery path) the caller's Source is kept as-is.
func (s *service) update(entity *v1.GlobalDatasource, parameters apiInterface.Parameters, fromDiscovery bool) (*v1.GlobalDatasource, error) {
	if err := s.validate(entity); err != nil {
		return nil, apiInterface.HandleBadRequestError(err.Error())
	}
	if entity.Metadata.Name != parameters.Name {
		logrus.Debugf("name in Datasource %q and name from the http request %q don't match", entity.Metadata.Name, parameters.Name)
		return nil, apiInterface.HandleBadRequestError("metadata.name and the name in the http path request don't match")
	}
	// find the previous version of the Datasource
	oldEntity, err := s.dao.Get(parameters.Name)
	if err != nil {
		return nil, err
	}
	entity.Metadata.Update(oldEntity.Metadata)
	if !fromDiscovery {
		entity.Source = oldEntity.Source
	}
	if updateErr := s.dao.Update(entity); updateErr != nil {
		logrus.WithError(updateErr).Errorf("unable to perform the update of the GlobalDatasource %q, something wrong with the database", entity.Metadata.Name)
		return nil, updateErr
	}
	return entity, nil
}

func (s *service) Delete(_ *echo.Context, parameters apiInterface.Parameters) error {
	return s.dao.Delete(parameters.Name)
}

// DeleteForDiscovery removes a GlobalDatasource created by a discovery cycle.
// It mirrors the *ForDiscovery pattern (Create/Update) by going straight to the
// DAO, bypassing the (nil) *echo.Context the HTTP Delete path would carry.
func (s *service) DeleteForDiscovery(name string) error {
	return s.dao.Delete(name)
}

func (s *service) Get(parameters apiInterface.Parameters) (*v1.GlobalDatasource, error) {
	return s.dao.Get(parameters.Name)
}

func (s *service) List(q *globaldatasource.Query) ([]*v1.GlobalDatasource, error) {
	dtsList, err := s.dao.List(q)
	if err != nil {
		return nil, err
	}
	result := v1.FilterDatasource(q.Kind, q.Default, dtsList)
	result = filterByDiscovery(result, q)
	return result, nil
}

// filterByDiscovery filters datasources by discovery name and/or type when set in the query.
func filterByDiscovery(list []*v1.GlobalDatasource, q *globaldatasource.Query) []*v1.GlobalDatasource {
	if q.DiscoveryName == "" && q.DiscoveryType == "" {
		return list
	}
	result := make([]*v1.GlobalDatasource, 0)
	for _, ds := range list {
		if q.MatchDiscovery(ds) {
			result = append(result, ds)
		}
	}
	return result
}

// checkSecretPermission ensures that the user that creates/updates a datasource with a secret actually has the secret
// reader permission.
func (s *service) checkSecretPermission(ctx *echo.Context, datasource *v1.GlobalDatasource) error {
	if !s.authz.IsEnabled() {
		return nil
	}

	hasSecret, proxyErr := datasourceV1.HasSecret(datasource.Spec.Plugin.Spec)
	if proxyErr != nil {
		logrus.WithError(proxyErr).WithFields(map[string]any{
			"datasource": datasource.Metadata.Name,
		}).Debug("invalid proxy in the datasource spec")
		return apiInterface.HandleBadRequestError(fmt.Sprintf("invalid proxy in the datasource spec: %s", proxyErr))
	}

	if !hasSecret {
		return nil
	}
	if ok := s.authz.HasPermission(ctx, role.ReadAction, v1.WildcardProject, role.GlobalSecretScope); !ok {
		return apiInterface.HandleForbiddenError(fmt.Sprintf("missing '%s' permission for '%s' kind", role.ReadAction, role.GlobalSecretScope))
	}

	return nil
}

func (s *service) MetadataList(_ *globaldatasource.Query) ([]api.Entity, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *service) RawList(_ *globaldatasource.Query) ([]json.RawMessage, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *service) RawMetadataList(_ *globaldatasource.Query) ([]json.RawMessage, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *service) validate(entity *v1.GlobalDatasource) error {
	var list []*v1.GlobalDatasource
	if entity.Spec.Default {
		var err error
		list, err = s.dao.List(&globaldatasource.Query{})
		if err != nil {
			logrus.WithError(err).Errorf("unable to get the list of the global datasource")
			return err
		}
	}
	if err := validate.Datasource(entity, list, s.sch, &s.proxyCfg); err != nil {
		return err
	}
	return s.guard.ValidateDatasourceSpec(entity.Spec)
}
