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

import "encoding/json"

// mixedDatasourceUID is the UID of the datasource of a panel whose targets use different datasources.
const mixedDatasourceUID = "-- Mixed --"

// datasourceUID returns the UID held by a datasource reference, e.g. {"type": "prometheus", "uid": "abc"}, and
// whether the value is a reference. Before Grafana 8.3, the datasource was given by its name, which isn't a reference.
func datasourceUID(datasource json.RawMessage) (string, bool) {
	var ref map[string]any
	if err := json.Unmarshal(datasource, &ref); err != nil || ref == nil {
		return "", false
	}
	uid, _ := ref["uid"].(string)
	return uid, true
}

// hasOwnDatasource tells whether the field `datasource` of a target designates the datasource to run it with, instead
// of the datasource of its panel. Like Grafana, only a missing or null field, or a reference without UID, doesn't.
func hasOwnDatasource(datasource json.RawMessage) bool {
	if len(datasource) == 0 || string(datasource) == "null" {
		return false
	}
	uid, isRef := datasourceUID(datasource)
	return !isRef || len(uid) > 0
}

// inheritPanelDatasource gives the datasource of the panel to its targets that don't have their own, because Grafana
// runs them with the datasource of the panel. It returns whether a target changed.
// The targets are left unchanged when the panel doesn't reference a datasource by its UID. In particular, a target
// without datasource in a panel without datasource or mixing datasources uses the default datasource, which is also
// what it uses in Perses.
func inheritPanelDatasource(targets []json.RawMessage, panelDatasource json.RawMessage) bool {
	panelUID, isRef := datasourceUID(panelDatasource)
	if !isRef || len(panelUID) == 0 || panelUID == mixedDatasourceUID {
		return false
	}
	changed := false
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
			continue
		}
		targets[i] = data
		changed = true
	}
	return changed
}
