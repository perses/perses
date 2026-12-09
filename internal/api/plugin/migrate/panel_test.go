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

package migrate

import (
	"encoding/json"
	"fmt"
	"testing"

	"cuelang.org/go/cue/build"
	"github.com/perses/spec/go/dashboard"
	"github.com/perses/spec/go/plugin"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stubQueryScript(plg *plugin.Plugin, empty bool, err error) func(*build.Instance, []byte) (*plugin.Plugin, bool, error) {
	return func(_ *build.Instance, _ []byte) (*plugin.Plugin, bool, error) {
		return plg, empty, err
	}
}

func TestMigrateQuery(t *testing.T) {
	target := json.RawMessage(`{"expr":"up"}`)

	tests := []struct {
		name           string
		queries        map[string]*queryInstance
		stub           func(*build.Instance, []byte) (*plugin.Plugin, bool, error)
		wantMatches    int
		wantQueryKinds []string
	}{
		{
			name:           "no queries - returns 0 (triggers fallback)",
			queries:        map[string]*queryInstance{},
			stub:           stubQueryScript(nil, true, nil),
			wantMatches:    0,
			wantQueryKinds: nil,
		},
		{
			name: "single match - appends query and returns 1",
			queries: map[string]*queryInstance{
				"PromQuery": {kind: plugin.KindQuery},
			},
			stub:           stubQueryScript(&plugin.Plugin{Kind: "PromQuery"}, false, nil),
			wantMatches:    1,
			wantQueryKinds: []string{string(plugin.KindQuery)},
		},
		{
			name: "ambiguous match - two plugins match same target - returns 2 without appending",
			queries: map[string]*queryInstance{
				"PluginA": {kind: plugin.KindQuery},
				"PluginB": {kind: plugin.KindQuery},
			},
			stub:           stubQueryScript(&plugin.Plugin{Kind: "SomePlugin"}, false, nil),
			wantMatches:    2,
			wantQueryKinds: nil,
		},
		{
			name: "all scripts return empty - returns 0 (triggers fallback)",
			queries: map[string]*queryInstance{
				"PluginA": {kind: plugin.KindQuery},
			},
			stub:           stubQueryScript(nil, true, nil),
			wantMatches:    0,
			wantQueryKinds: nil,
		},
		{
			name: "all scripts return error - returns 0 (triggers fallback)",
			queries: map[string]*queryInstance{
				"PluginA": {kind: plugin.KindQuery},
			},
			stub:           stubQueryScript(nil, false, fmt.Errorf("cue evaluation error")),
			wantMatches:    0,
			wantQueryKinds: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			executeQueryScript = tc.stub
			t.Cleanup(func() { executeQueryScript = ExecuteQueryScript })

			result := &dashboard.Panel{}
			matches := migrateQuery(tc.queries, target, result)

			assert.Equal(t, tc.wantMatches, matches)
			require.Len(t, result.Spec.Queries, len(tc.wantQueryKinds))
			for i, kind := range tc.wantQueryKinds {
				assert.Equal(t, kind, result.Spec.Queries[i].Kind)
			}
		})
	}
}

func TestMigrateQueries(t *testing.T) {
	target := json.RawMessage(`{"expr":"up"}`)
	devScriptA := &build.Instance{}
	devScriptB := &build.Instance{}
	scriptA := &build.Instance{}
	scriptB := &build.Instance{}
	const noMatchWarning = "failed query migration: no plugins found matching target"
	const ambiguousWarning = "ambiguous query migration: 2 plugins matched the same target"
	// The plugins don't have the kind of the placeholder, so that the kind of the migrated queries is checked too.
	migratedQuery := func(kind plugin.Kind, pluginKind string) dashboard.Query {
		return dashboard.Query{Kind: string(kind), Spec: dashboard.QuerySpec{Plugin: plugin.Plugin{Kind: pluginKind}}}
	}
	placeholder := dashboard.Query{Kind: string(plugin.KindTimeSeriesQuery), Spec: dashboard.QuerySpec{Plugin: defaultQueryPlugin}}

	tests := []struct {
		name         string
		debug        bool
		devQueries   map[string]*queryInstance
		queries      map[string]*queryInstance
		matching     map[*build.Instance]string
		wantQueries  []dashboard.Query
		wantWarnings []string
		wantDebugs   []string
	}{
		{
			name:        "no plugin in development - the target is migrated by a plugin without warning",
			devQueries:  map[string]*queryInstance{},
			queries:     map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:    map[*build.Instance]string{scriptA: "PluginA"},
			wantQueries: []dashboard.Query{migratedQuery(plugin.KindLogQuery, "PluginA")},
		},
		{
			name:        "the plugin in development is used first",
			devQueries:  map[string]*queryInstance{"DevPluginA": {instance: devScriptA, kind: plugin.KindTraceQuery}},
			queries:     map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:    map[*build.Instance]string{devScriptA: "DevPluginA", scriptA: "PluginA"},
			wantQueries: []dashboard.Query{migratedQuery(plugin.KindTraceQuery, "DevPluginA")},
		},
		{
			name:        "the plugin in development doesn't match - the target is migrated by a plugin without warning",
			devQueries:  map[string]*queryInstance{"DevPluginA": {instance: devScriptA, kind: plugin.KindTraceQuery}},
			queries:     map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:    map[*build.Instance]string{scriptA: "PluginA"},
			wantQueries: []dashboard.Query{migratedQuery(plugin.KindLogQuery, "PluginA")},
		},
		{
			name:         "no plugin matches - the placeholder is used with a single warning",
			devQueries:   map[string]*queryInstance{"DevPluginA": {instance: devScriptA, kind: plugin.KindTraceQuery}},
			queries:      map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:     map[*build.Instance]string{},
			wantQueries:  []dashboard.Query{placeholder},
			wantWarnings: []string{noMatchWarning},
		},
		{
			name:       "several plugins match - the placeholder is used with the warning about the ambiguity only",
			devQueries: map[string]*queryInstance{},
			queries: map[string]*queryInstance{
				"PluginA": {instance: scriptA, kind: plugin.KindLogQuery},
				"PluginB": {instance: scriptB, kind: plugin.KindLogQuery},
			},
			matching:     map[*build.Instance]string{scriptA: "PluginA", scriptB: "PluginB"},
			wantQueries:  []dashboard.Query{placeholder},
			wantWarnings: []string{ambiguousWarning},
		},
		{
			name: "several plugins in development match and no other plugin does - the placeholder is used with the warning about the ambiguity only",
			devQueries: map[string]*queryInstance{
				"DevPluginA": {instance: devScriptA, kind: plugin.KindTraceQuery},
				"DevPluginB": {instance: devScriptB, kind: plugin.KindTraceQuery},
			},
			queries:      map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:     map[*build.Instance]string{devScriptA: "DevPluginA", devScriptB: "DevPluginB"},
			wantQueries:  []dashboard.Query{placeholder},
			wantWarnings: []string{ambiguousWarning},
		},
		{
			name:        "no plugin matches with the debug level - the placeholder is used with a single debug message including the target",
			debug:       true,
			devQueries:  map[string]*queryInstance{"DevPluginA": {instance: devScriptA, kind: plugin.KindTraceQuery}},
			queries:     map[string]*queryInstance{"PluginA": {instance: scriptA, kind: plugin.KindLogQuery}},
			matching:    map[*build.Instance]string{},
			wantQueries: []dashboard.Query{placeholder},
			wantDebugs:  []string{noMatchWarning + "; target JSON: " + string(target)},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			executeQueryScript = func(instance *build.Instance, _ []byte) (*plugin.Plugin, bool, error) {
				kind, ok := tc.matching[instance]
				if !ok {
					return nil, true, nil
				}
				return &plugin.Plugin{Kind: kind}, false, nil
			}
			t.Cleanup(func() { executeQueryScript = ExecuteQueryScript })
			level := logrus.GetLevel()
			if tc.debug {
				logrus.SetLevel(logrus.DebugLevel)
			} else {
				logrus.SetLevel(logrus.InfoLevel)
			}
			origHooks := logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))
			t.Cleanup(func() {
				logrus.StandardLogger().ReplaceHooks(origHooks)
				logrus.SetLevel(level)
			})
			hook := logrustest.NewLocal(logrus.StandardLogger())

			m := &completeMigration{mig: &mig{queries: tc.queries}, devMig: &mig{queries: tc.devQueries}}
			result := &dashboard.Panel{}
			m.migrateQueries([]json.RawMessage{target}, result)

			assert.Equal(t, tc.wantQueries, result.Spec.Queries)
			var warnings, debugs []string
			for _, entry := range hook.AllEntries() {
				switch entry.Level {
				case logrus.WarnLevel:
					warnings = append(warnings, entry.Message)
				case logrus.DebugLevel:
					debugs = append(debugs, entry.Message)
				}
			}
			require.Len(t, warnings, len(tc.wantWarnings))
			for i, wantWarning := range tc.wantWarnings {
				assert.Contains(t, warnings[i], wantWarning)
			}
			require.Len(t, debugs, len(tc.wantDebugs))
			for i, wantDebug := range tc.wantDebugs {
				assert.Contains(t, debugs[i], wantDebug)
			}
		})
	}
}
