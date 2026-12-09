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

package grafana

import (
	"encoding/json"

	v2 "github.com/perses/perses/internal/api/plugin/migrate/grafana/v2"
)

// isNull tells whether a JSON value is missing or null.
func isNull(value json.RawMessage) bool {
	return len(value) == 0 || string(value) == "null"
}

// datasourceUID returns the field `uid` of a datasource reference, e.g. {"type": "prometheus", "uid": "abc"}, or nil
// when the reference has none, and whether the value is a reference. Before Grafana 8.3, the datasource was given by
// its name, which isn't a reference.
func datasourceUID(datasource json.RawMessage) (json.RawMessage, bool) {
	var ref map[string]json.RawMessage
	if err := json.Unmarshal(datasource, &ref); err != nil || ref == nil {
		return nil, false
	}
	return ref["uid"], true
}

// hasOwnDatasource tells whether the field `datasource` of a target designates the datasource to run it with, instead
// of the datasource of its panel. It follows the schema migration 36 of Grafana, where only a missing or null field,
// or a reference whose UID is missing or null, doesn't:
// https://github.com/grafana/grafana/blob/82a11572bf09c267f2790e53f8bd0c7f64e7e2ea/apps/dashboard/pkg/migration/schemaversion/v36.go#L247-L272
// Unlike this schema migration, a reference with an empty UID doesn't either, as Grafana runs such a target with the
// datasource of its panel anyway.
func hasOwnDatasource(datasource json.RawMessage) bool {
	if isNull(datasource) {
		return false
	}
	uid, isRef := datasourceUID(datasource)
	return !isRef || (!isNull(uid) && string(uid) != `""`)
}

// inheritPanelDatasource gives the datasource of the panel to its targets that don't have their own, as the schema
// migration 36 of Grafana does (see hasOwnDatasource). At runtime, Grafana goes further: unless the panel mixes
// datasources, it runs every target except the expressions with the datasource of the panel, even when the target has
// its own. The migration keeps the narrower rule of the schema migration, so a target keeps its own datasource.
// The targets are left unchanged when the panel doesn't reference a datasource by its UID. In particular, a target
// without datasource in a panel without datasource or mixing datasources uses the default datasource, which is also
// what it uses in Perses.
func inheritPanelDatasource(targets []json.RawMessage, panelDatasource json.RawMessage) error {
	var panelUID string
	if rawPanelUID, isRef := datasourceUID(panelDatasource); isRef {
		// A UID that isn't a string is ignored, like a missing one.
		_ = json.Unmarshal(rawPanelUID, &panelUID)
	}
	if len(panelUID) == 0 || panelUID == v2.MixedDatasourceUID {
		return nil
	}
	for i, target := range targets {
		fields := map[string]json.RawMessage{}
		if err := json.Unmarshal(target, &fields); err != nil || fields == nil {
			// Not an object, so no migration script can use it anyway.
			continue
		}
		if hasOwnDatasource(fields["datasource"]) {
			continue
		}
		fields["datasource"] = panelDatasource
		data, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		targets[i] = data
	}
	return nil
}
