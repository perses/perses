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

// Package index contains the implementation of the indexation and the search engine.
// This is for sure not the best performant search engine produced until that day.
// So, if someone would like to rewrite it by using a better algorithme or a third party libraries, here is few key concepts you will need to respect:
//
// 1. You will need to take care about the permissions. It won't be wise to first through everything and then filter by the permission.
// You should do the opposite. First filter the amount of data based of the permission and then search through the rest.
//
// 2. The indexation is done by the API server. It means that the indexation is done in memory and not persisted in the database.
// If your third party library is using a database, makes sure it worth it.
//
// 3. The goal of this search engine is also to provide more information to display in the UI.
// The most wanted thing is the display name of the resource instead of the plain name contained in the metadata.
// Makes sure you are keeping that in mind when you are implementing your own search engine.
//
// 4. Makes sure to have something a bit generic so you can search through Dashboards, Projects, Datasources.
package index

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	"github.com/perses/perses/internal/api/database/model"
	apiInterface "github.com/perses/perses/internal/api/interface"
	"github.com/perses/perses/internal/api/interface/v1/dashboard"
	"github.com/perses/perses/pkg/model/api"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/perses/pkg/model/api/v1/role"
	"github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

type rawDocument json.RawMessage

func (r rawDocument) getField(field string) gjson.Result {
	return gjson.GetBytes(r, field)
}

func (r rawDocument) getFields(field string) []gjson.Result {
	return gjson.GetManyBytes(r, field)
}

func (r rawDocument) getDisplayName() string {
	var displayName string
	displayName = r.getField("spec.display.name").String()
	if len(displayName) == 0 {
		displayName = r.getField("metadata.name").String()
	}
	return displayName
}

func (r rawDocument) getRawMetadata() string {
	return gjson.GetBytes(r, "metadata").Raw
}

// indexedField is a value extracted from a document when it is indexed. To keep the index small, the value and the end
// of the path of the field are stored in the data of the document (see fieldsBuilder), and the field only holds their
// offsets: data[start:valueEnd] is the value, and data[valueEnd:end] the end of the path.
type indexedField struct {
	start, valueEnd, end uint32
	// key is the position, in the indexed keys, of the key (as configured in the search config) the value has been
	// extracted from, combined with pathlessField when the path of the value can't be determined.
	key uint32
}

// pathlessField is the bit of indexedField.key set when the path of the value can't be determined.
const pathlessField = 1 << 31

// keyIndex returns the position of the key of the field in the indexed keys.
func (f indexedField) keyIndex() uint32 {
	return f.key &^ pathlessField
}

func (f indexedField) value(data string) string {
	return data[f.start:f.valueEnd]
}

// path returns the location of the value in the document, e.g. ["metadata", "tags", "1"]: the prefix of its key,
// followed by the end of the path stored in the data. The components share the memory of the data, which is never
// modified, but the slice is new, so the caller can modify it.
// It is nil when the path can't be determined: when the key uses an unsupported syntax, or when the value has been
// found by gjson inside a string (see fieldsBuilder.extractFields).
func (f indexedField) path(data string, keys []indexedKey) []string {
	if f.key&pathlessField != 0 {
		return nil
	}
	prefix := keys[f.key].prefixPath
	names := keys[f.key].names
	encoded := data[f.valueEnd:f.end]
	n := len(prefix)
	for rest := encoded; len(rest) > 0; n++ {
		_, rest = nextPathComponent(rest, names)
	}
	if n == 0 {
		return nil
	}
	path := make([]string, 0, n)
	path = append(path, prefix...)
	for rest := encoded; len(rest) > 0; {
		var name string
		name, rest = nextPathComponent(rest, names)
		path = append(path, name)
	}
	return path
}

type index[T api.Metadata] struct {
	metadata T
	// displayName is the string that will be used for the search display.
	displayName string
	// variables are the dashboard variable names. Tag search returns them so a link can
	// forward only the variables the destination declares, without loading the spec.
	variables []string
	// data holds the values of the fields, and the end of their path.
	data string
	// fields is the list of values that has been collected when the index is created, with the path they come from.
	// It is used to know which fields are available for search.
	fields []indexedField
	// matcher is the search engine that will be used to search through the fields.
	matcher *matcher
}

// searchHit is a search result along with its field match, to allocate both at once.
type searchHit struct {
	result SearchResult
	match  FieldMatch
}

// match returns the result of the first field matching the text. keys are the indexed keys of the fields.
func (idx *index[T]) match(text string, keys []indexedKey) *SearchResult {
	for _, field := range idx.fields {
		match, ok := idx.matcher.match(text, field.value(idx.data))
		if !ok {
			continue
		}
		match.Key = keys[field.keyIndex()].key
		match.Path = field.path(idx.data, keys)
		hit := &searchHit{
			result: SearchResult{Metadata: idx.metadata, DisplayName: idx.displayName},
			match:  match,
		}
		hit.result.FieldMatch = &hit.match
		return &hit.result
	}
	return nil
}

// indexedKey is a key to index, split into steps to determine the path of the values.
type indexedKey struct {
	key string
	// steps is nil when the key uses a syntax for which the path of the values can't be determined.
	steps []keyStep
	// prefixPath is the beginning of the path of every value: the names of the first step when it is a field step.
	prefixPath []string
	// names are the distinct names of the field steps of the key, which are often the components of the paths of the
	// values, so the paths refer to them instead of storing them (see fieldsBuilder.appendField).
	names []string
}

func newIndexedKey(key string) (indexedKey, error) {
	steps, err := compileKey(key)
	if err != nil {
		return indexedKey{key: key}, err
	}
	k := indexedKey{key: key, steps: steps, names: stepNames(steps, nil)}
	if steps[0].kind == fieldStep {
		k.prefixPath = steps[0].names
	}
	return k, nil
}

func newProjectIndexer(indexedKeys []string, scope role.Scope, authz authorization.Authorization, matcher *matcher) *projectIndexer {
	keys := make([]indexedKey, 0, len(indexedKeys))
	for _, k := range indexedKeys {
		key, err := newIndexedKey(k)
		if err != nil {
			logrus.WithError(err).Warnf("the path of the values indexed with the key %q can't be determined, the search results will only contain the key", k)
		}
		keys = append(keys, key)
	}
	return &projectIndexer{
		scope:       scope,
		authz:       authz,
		indexedKeys: keys,
		idx:         make(map[string]map[string]index[*v1.ProjectMetadata]),
		matcher:     matcher,
	}
}

// projectIndexer is the indexer that will be used to index and search through the resources that belongs to a project.
// Examples of project resources are: Dashboard, Datasource, etc.
type projectIndexer struct {
	// scope is the scope of the resource that will be indexed.
	scope role.Scope
	// authz is the authorization service that will be used to check if the user has the permission to search through the resources.
	authz authorization.Authorization
	// indexedKeys is the list of keys that are indexed for the resource.
	// This is used when adding a document to the index to know which fields to extract from the document.
	// For example: if the indexedKeys is ["metadata.name", "metadata.tags"],
	// then the index will extract the value of metadata.name and metadata.tags from the document and use them for the search.
	indexedKeys []indexedKey
	// idx is the index used for the resources that belongs to a project.
	// The first key is the project name, the second key is the resource name.
	idx map[string]map[string]index[*v1.ProjectMetadata]
	// matcher is the search engine that will be used when creating a new index for a resource.
	matcher *matcher
	// mutex will protect the index.
	mutex sync.RWMutex
}

func (c *projectIndexer) add(raw json.RawMessage) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.addTo(c.idx, raw, &fieldsBuilder{})
}

// add is adding a new document to the index.
// The row will be used to find the various field to be indexed depending on the configuration.
// We are treating the raw JSON instead of the struct because then we can index anything; and we don't need to deal with the Go struct.
// The builder collects the fields of the document, it can be reused for the next document once the function returns.
func (c *projectIndexer) addTo(dst map[string]map[string]index[*v1.ProjectMetadata], raw json.RawMessage, b *fieldsBuilder) error {
	customRaw := rawDocument(raw)
	rawMetadata := customRaw.getRawMetadata()
	var m *v1.ProjectMetadata
	if err := json.Unmarshal([]byte(rawMetadata), &m); err != nil {
		return err
	}
	b.reset()
	for i, k := range c.indexedKeys {
		b.extractKeyFields(customRaw, uint32(i), k)
	}
	if b.tooLarge {
		// The document is still indexed, so that the values it had before are replaced and it stays listed.
		logrus.Warnf("the indexed values of the dashboard %s/%s exceed %d bytes, the values that follow aren't indexed", m.Project, m.Name, maxDataSize)
	}

	displayName := customRaw.getDisplayName()
	idx := index[*v1.ProjectMetadata]{
		metadata:    m,
		data:        string(b.data),
		fields:      slices.Clone(b.fields),
		displayName: displayName,
		variables:   variableNames(customRaw),
		matcher:     c.matcher,
	}
	projectIdx := dst[m.Project]
	if projectIdx == nil {
		projectIdx = make(map[string]index[*v1.ProjectMetadata])
		dst[m.Project] = projectIdx
	}
	projectIdx[m.Name] = idx
	return nil
}

func (c *projectIndexer) swap(next map[string]map[string]index[*v1.ProjectMetadata]) {
	c.mutex.Lock()
	c.idx = next
	c.mutex.Unlock()
}

func (c *projectIndexer) delete(metadata *v1.ProjectMetadata) {
	c.mutex.Lock()
	projectIdx := c.idx[metadata.Project]
	if projectIdx != nil {
		delete(projectIdx, metadata.Name)
	}
	if len(projectIdx) == 0 {
		delete(c.idx, metadata.Project)
	}
	c.mutex.Unlock()
}

func (c *projectIndexer) collect(ctx *echo.Context, project string, collector func(idx index[*v1.ProjectMetadata]) *SearchResult) ([]*SearchResult, error) {
	var projectList []string
	if len(project) != 0 {
		if c.authz.IsEnabled() {
			// If the project is provided, we need to check if the user has the permission to read the resources in that project.
			if ok := c.authz.HasPermission(ctx, role.ReadAction, project, c.scope); !ok {
				return nil, apiInterface.HandleForbiddenError(fmt.Sprintf("missing '%s' permission in '%s' project for '%s' kind", role.ReadAction, project, c.scope))
			}
		}
		projectList = append(projectList, project)
	} else if c.authz.IsEnabled() {
		// In that case we are searching through all the projects the user has access to.
		var err error
		projectList, err = c.authz.GetUserProjects(ctx, role.ReadAction, c.scope)
		if err != nil {
			return nil, err
		}
	} else {
		// In case the authorization is not enabled, we are searching through all the projects that are indexed.
		c.mutex.RLock()
		for projectName := range c.idx {
			projectList = append(projectList, projectName)
		}
		c.mutex.RUnlock()
	}
	var results []*SearchResult
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	// If the wildcard is included, it means the user has global access to the resource across the project.
	// Then we should search through the whole list.
	if slices.Contains(projectList, v1.WildcardProject) {
		for _, projectIdx := range c.idx {
			for _, idx := range projectIdx {
				if result := collector(idx); result != nil {
					results = append(results, result)
				}
			}
		}
	} else {
		for _, pr := range projectList {
			projectIdx := c.idx[pr]
			if projectIdx == nil {
				continue
			}
			for _, idx := range projectIdx {
				if result := collector(idx); result != nil {
					results = append(results, result)
				}
			}
		}
	}
	if len(results) == 0 {
		return make([]*SearchResult, 0), nil
	}
	return results, nil
}

func (c *projectIndexer) list(ctx *echo.Context, project string) ([]*SearchResult, error) {
	return c.collect(ctx, project, func(idx index[*v1.ProjectMetadata]) *SearchResult {
		return &SearchResult{
			Metadata:    idx.metadata,
			DisplayName: idx.displayName,
		}
	})
}

func (c *projectIndexer) listByTags(ctx *echo.Context, project string, tags []string) ([]*SearchResult, error) {
	required := normalizeTags(tags)
	if len(required) == 0 {
		return make([]*SearchResult, 0), nil
	}
	return c.collect(ctx, project, func(idx index[*v1.ProjectMetadata]) *SearchResult {
		if !hasEveryTag(idx.metadata, required) {
			return nil
		}
		return &SearchResult{
			Metadata:    idx.metadata,
			DisplayName: idx.displayName,
			Variables:   idx.variables,
		}
	})
}

func (c *projectIndexer) search(ctx *echo.Context, project string, text string) ([]*SearchResult, error) {
	return c.collect(ctx, project, func(idx index[*v1.ProjectMetadata]) *SearchResult {
		return idx.match(text, c.indexedKeys)
	})
}

type Client interface {
	// List is listing all the documents in the index for the given kind and project.
	// The project parameter can be empty, in that case, the list will be done through all the projects.
	List(ctx *echo.Context, kind v1.Kind, project string) ([]*SearchResult, error)
	// ListByTags lists indexed dashboards in the project whose metadata contains every tag.
	// The result is metadata, the display name, and variable names. It does not load dashboard specs.
	ListByTags(ctx *echo.Context, kind v1.Kind, project string, tags []string) ([]*SearchResult, error)
	// Search is searching through the index for the given kind and project.
	// The project parameter can be empty, in that case, the search will be done through all the projects.
	Search(ctx *echo.Context, kind v1.Kind, project string, txt string) ([]*SearchResult, error)
	// Refresh is refreshing the index by reloading all the documents from the database.
	Refresh() error
	// Add is adding a document to the index. If it already exists, it will be updated. If it doesn't exist, it will be created.
	Add(entity api.Entity) error
	// Delete is deleting a document from the index.
	Delete(kind v1.Kind, metadata api.Metadata)
}

func New(conf config.Search, authz authorization.Authorization, dao model.DAO) Client {
	return &client{
		dashboards: newProjectIndexer(conf.IndexKeys.Dashboard, role.DashboardScope, authz, &matcher{
			caseSensitive: false,
			excludedChars: conf.ExcludedChars,
		}),
		dao: dao,
	}
}

type client struct {
	dashboards *projectIndexer
	dao        model.DAO
}

func (c *client) add(raw json.RawMessage) error {
	kind := v1.Kind(gjson.GetBytes(raw, "kind").String())
	switch kind {
	case v1.KindDashboard:
		return c.dashboards.add(raw)
	default:
		logrus.Warnf("kind %s is not supported for indexing", kind)
		return nil
	}
}

func (c *client) Add(entity api.Entity) error {
	kind := v1.Kind(entity.GetKind())
	switch kind {
	case v1.KindDashboard:
		raw, err := json.Marshal(entity)
		if err != nil {
			return err
		}
		return c.dashboards.add(raw)
	default:
		logrus.Warnf("kind %s is not supported for indexing", kind)
		return nil
	}
}

func (c *client) Delete(kind v1.Kind, metadata api.Metadata) {
	switch kind {
	case v1.KindDashboard:
		c.dashboards.delete(metadata.(*v1.ProjectMetadata))
	default:
		logrus.Warnf("kind %s is not supported for deleting", kind)
	}
}

func (c *client) Search(ctx *echo.Context, kind v1.Kind, project string, txt string) ([]*SearchResult, error) {
	switch kind {
	case v1.KindDashboard:
		return c.dashboards.search(ctx, project, txt)
	default:
		logrus.Warnf("kind %s is not supported for searching", kind)
		return make([]*SearchResult, 0), nil
	}
}

func (c *client) List(ctx *echo.Context, kind v1.Kind, project string) ([]*SearchResult, error) {
	switch kind {
	case v1.KindDashboard:
		return c.dashboards.list(ctx, project)
	default:
		logrus.Warnf("kind %s is not supported for listing", kind)
		return make([]*SearchResult, 0), nil
	}
}

func (c *client) ListByTags(ctx *echo.Context, kind v1.Kind, project string, tags []string) ([]*SearchResult, error) {
	switch kind {
	case v1.KindDashboard:
		return c.dashboards.listByTags(ctx, project, tags)
	default:
		logrus.Warnf("kind %s is not supported for listing", kind)
		return make([]*SearchResult, 0), nil
	}
}

func variableNames(raw rawDocument) []string {
	values := raw.getField("spec.variables")
	if !values.IsArray() {
		return nil
	}
	var names []string
	for _, variable := range values.Array() {
		name := variable.Get("spec.name").String()
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return names
}

func normalizeTags(tags []string) []string {
	required := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			required = append(required, tag)
		}
	}
	return required
}

func hasEveryTag(metadata *v1.ProjectMetadata, required []string) bool {
	if metadata == nil {
		return false
	}
	for _, tag := range required {
		found := false
		for existing := range metadata.Tags {
			if existing == tag {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (c *client) Refresh() error {
	ch := make(chan json.RawMessage)
	// StreamRaw closes ch in a defer, before the goroutine stores the returned error.
	errc := make(chan error, 1)
	go func() {
		errc <- c.dao.StreamRaw(&dashboard.Query{}, ch)
	}()
	next := make(map[string]map[string]index[*v1.ProjectMetadata])
	var b fieldsBuilder
	for raw := range ch {
		if addErr := c.addToNext(next, raw, &b); addErr != nil {
			logrus.WithError(addErr).Error("failed to add document to index")
		}
	}
	if err := <-errc; err != nil {
		return err
	}
	c.dashboards.swap(next)
	return nil
}

func (c *client) addToNext(dst map[string]map[string]index[*v1.ProjectMetadata], raw json.RawMessage, b *fieldsBuilder) error {
	kind := v1.Kind(gjson.GetBytes(raw, "kind").String())
	switch kind {
	case v1.KindDashboard:
		return c.dashboards.addTo(dst, raw, b)
	default:
		logrus.Warnf("kind %s is not supported for indexing", kind)
		return nil
	}
}
