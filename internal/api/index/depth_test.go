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

package index

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJSONDepth(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      string
		limit    int
		expected int
	}{
		{name: "scalar", raw: `"text"`, limit: 10, expected: 0},
		{name: "empty object", raw: `{}`, limit: 10, expected: 1},
		{name: "array in an object", raw: `{"a": [1, {"b": 2}], "c": {}}`, limit: 10, expected: 3},
		{name: "brackets in strings", raw: `{"a": "{[{[", "b[": "]}"}`, limit: 10, expected: 1},
		{name: "escaped quotes in strings", raw: `{"a": "\"{[", "b": "\\", "c": {}}`, limit: 10, expected: 2},
		{name: "escaped backslash then escaped quote", raw: `{"a": "\\\"[", "b": [[]]}`, limit: 10, expected: 3},
		{name: "unterminated string", raw: `[{"a": "[[`, limit: 10, expected: 2},
		{name: "at the limit", raw: `[[[]]]`, limit: 3, expected: 3},
		{name: "beyond the limit", raw: `[[[[[[]]]]]]`, limit: 3, expected: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, jsonDepth([]byte(tc.raw), tc.limit))
		})
	}
}

// nestedDashboard returns a dashboard whose spec.deep value contains levels objects, nested in each other under the
// key "a", with the string "deep" in the last one: the string is nested levels+2 deep, with the dashboard and its spec.
func nestedDashboard(levels int) json.RawMessage {
	return json.RawMessage(`{
		"kind": "Dashboard",
		"metadata": {"name": "nested", "project": "demo", "tags": ["shallow"]},
		"spec": {
			"display": {"name": "My display"},
			"panels": {"cpu": {"spec": {"display": {"name": "CPU usage"}}}},
			"deep": ` + strings.Repeat(`{"a":`, levels) + `"deep"` + strings.Repeat(`}`, levels) + `
		}
	}`)
}

func searchOriginals(t *testing.T, c *client, text string) []string {
	t.Helper()
	results, err := c.Search(nil, v1.KindDashboard, "", text)
	require.NoError(t, err)
	originals := make([]string, 0, len(results))
	for _, result := range results {
		originals = append(originals, result.Original)
	}
	return originals
}

// extractDocument extracts the values of the document with the keys, and returns the builder.
func extractDocument(t *testing.T, keys []string, doc json.RawMessage) *fieldsBuilder {
	t.Helper()
	indexer := newProjectIndexer(keys, "", nil, nil)
	b := &fieldsBuilder{}
	b.reset(len(doc))
	for i, k := range indexer.indexedKeys {
		b.extractKeyFields(rawDocument(doc), uint32(i), k)
	}
	return b
}

func TestClientAdd_valuesNestedTooDeep(t *testing.T) {
	keys := []string{"metadata.name", "metadata.tags", "metadata.tags|@reverse", "spec.display.name", "spec.panels.@dig:display.name", "spec.deep"}
	for _, tc := range []struct {
		name            string
		levels          int
		expectedTooDeep bool
		expected        map[string][]string
	}{
		{
			name:   "value at the limit",
			levels: maxIndexedDepth - 2,
			expected: map[string][]string{
				"nested":     {"nested"},
				"shallow":    {"shallow"},
				"display":    {"My display"},
				"CPU":        {"CPU usage"},
				"deep":       {"deep"},
				"production": {},
			},
		},
		{
			// The string "deep" is skipped, and the key evaluated by gjson with a modifier is skipped too, as the
			// dashboard is nested too deep. The other values are indexed, including the ones found by @dig.
			name:            "value beyond the limit",
			levels:          maxIndexedDepth - 1,
			expectedTooDeep: true,
			expected: map[string][]string{
				"nested":  {"nested"},
				"shallow": {"shallow"},
				"display": {"My display"},
				"CPU":     {"CPU usage"},
				"deep":    {},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nestedDashboard(tc.levels)
			b := extractDocument(t, keys, doc)
			assert.Equal(t, tc.expectedTooDeep, b.tooDeep)
			assert.False(t, b.overBudget)

			c := New(config.Search{IndexKeys: config.IndexKeys{Dashboard: keys}}, newDisabledAuthz(t), nil).(*client)
			require.NoError(t, c.add(doc))
			for text, expected := range tc.expected {
				assert.Equal(t, expected, searchOriginals(t, c, text), "query %q", text)
			}
			assert.Equal(t, []string{"nested"}, dashboardNames(t, c, "demo"))
		})
	}
	t.Run("key evaluated by gjson with a modifier", func(t *testing.T) {
		// The tag is indexed twice when the dashboard isn't nested too deep, by metadata.tags and by its reverse.
		assert.Len(t, extractDocument(t, []string{"metadata.tags", "metadata.tags|@reverse"}, nestedDashboard(maxIndexedDepth-3)).fields, 2)
		b := extractDocument(t, []string{"metadata.tags", "metadata.tags|@reverse"}, nestedDashboard(maxIndexedDepth-1))
		assert.True(t, b.tooDeep)
		assert.Len(t, b.fields, 1)
	})
}

// gjson finds values inside strings that look like JSON, even when they aren't valid JSON: the nesting of such a value
// can't be measured with a scan of the document, in which the dashboard is nested 3 levels deep only.
func TestExtractKeyFields_valuesNestedTooDeepInsideAString(t *testing.T) {
	// gjson reads 1\" as a number, while a JSON parser reads the quote as the start of a string, which hides the
	// brackets that follow.
	inner := `[[1\\\",:` + strings.Repeat("[", 20_000)
	doc := json.RawMessage(`{"kind":"Dashboard","metadata":{"name":"x","project":"p"},"spec":{"list":["` + inner + `"]}}`)
	require.True(t, json.Valid(doc))
	require.LessOrEqual(t, jsonDepth(doc, maxIndexedDepth), 3)

	for _, key := range []string{"spec.list.#.0", "@dig:0"} {
		t.Run(key, func(t *testing.T) {
			b := extractDocument(t, []string{key}, doc)
			// The depth stops the extraction, long before the budget would.
			assert.True(t, b.tooDeep)
			assert.False(t, b.overBudget)
		})
	}
}

// The depth alone doesn't bound the work: a large dashboard made of many values nested just below the limit, each
// containing the key of @dig at every level, is read once per level for each value found.
func TestExtractKeyFields_budget(t *testing.T) {
	chain := strings.Repeat(`{"a":`, maxIndexedDepth-3) + `"x"` + strings.Repeat(`}`, maxIndexedDepth-3)
	doc := json.RawMessage(`{"kind":"Dashboard","metadata":{"name":"x","project":"p"},"spec":{"list":[` + strings.TrimSuffix(strings.Repeat(chain+",", 40), ",") + `]}}`)
	require.Equal(t, maxIndexedDepth, jsonDepth(doc, maxIndexedDepth))

	for _, key := range []string{"spec.list.@dig:a", "spec.list.@dig:a|@this"} {
		t.Run(key, func(t *testing.T) {
			b := extractDocument(t, []string{"metadata.name", key}, doc)
			assert.True(t, b.overBudget)
			assert.False(t, b.tooDeep)
			// The values extracted before the budget is exhausted are indexed.
			assert.NotEmpty(t, b.fields)
		})
	}
}

// The dashboards of the benchmarks, which look like real ones, are indexed far from the limits.
func TestExtractKeyFields_benchDashboardsAreFarFromTheLimits(t *testing.T) {
	docs := newBenchDataset(t, benchDatasetSizes[0])
	for _, keys := range append(benchIndexKeys, benchKeySyntaxes...) {
		t.Run(keys.name, func(t *testing.T) {
			conf := config.Search{}
			require.NoError(t, conf.Verify())
			indexedKeys := append(conf.IndexKeys.Dashboard, keys.extraKeys...)
			for _, doc := range docs {
				b := extractDocument(t, indexedKeys, doc)
				require.False(t, b.tooDeep)
				require.False(t, b.overBudget)
				// The extraction reads the dashboard less than a tenth of the times its budget allows.
				read := scanBudget(len(doc)) - b.budget
				assert.Less(t, read, len(doc)*scanBudgetFactor/10)
			}
		})
	}
}

// The refresh skips the values nested too deep, without skipping the other values and dashboards.
func TestRefresh_valuesNestedTooDeep(t *testing.T) {
	c := New(config.Search{IndexKeys: config.IndexKeys{Dashboard: []string{"metadata.name", "spec.deep"}}}, newDisabledAuthz(t), nil).(*client)
	c.dao = &streamDAO{docs: []json.RawMessage{nestedDashboard(maxIndexedDepth - 1), dashboardRaw("other")}}
	require.NoError(t, c.Refresh())

	assert.ElementsMatch(t, []string{"nested", "other"}, dashboardNames(t, c, ""))
	assert.Equal(t, []string{}, searchOriginals(t, c, "deep"))
}
