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
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWorkspaceChartMigrations(t *testing.T) {
	root := os.Getenv("PERSES_PLUGINS_DIR")
	if root == "" {
		t.Skip("set PERSES_PLUGINS_DIR to test workspace chart migrations")
	}
	workspace, err := os.OpenRoot(root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, workspace.Close()) })
	for _, chart := range []string{"barchart", "gaugechart", "piechart", "statchart", "table", "timeserieschart"} {
		t.Run(chart, func(t *testing.T) {
			dir := filepath.Join(root, chart, "schemas", "migrate")
			instance, err := LoadMigrateSchema(dir)
			require.NoError(t, err)
			inputs, err := fs.Glob(workspace.FS(), path.Join(chart, "schemas", "migrate", "tests", "*", "input.json"))
			require.NoError(t, err)
			require.NotEmpty(t, inputs)
			for _, inputPath := range inputs {
				t.Run(path.Base(path.Dir(inputPath)), func(t *testing.T) {
					input, err := workspace.ReadFile(inputPath)
					require.NoError(t, err)
					expected, err := workspace.ReadFile(path.Join(path.Dir(inputPath), "expected.json"))
					require.NoError(t, err)
					result, skipped, err := executeCuelangScript(instance, input, "#panel", "panel")
					require.NoError(t, err)
					require.False(t, skipped)
					actual, err := json.Marshal(result)
					require.NoError(t, err)
					require.JSONEq(t, string(expected), string(actual))
				})
			}
			if chart == "timeserieschart" {
				// The line style lookup has no fallback, so an unknown style must fail the migration.
				_, _, err := executeCuelangScript(instance, []byte(`{"type":"timeseries","fieldConfig":{"defaults":{"custom":{"lineStyle":{"fill":"unknown"}}}}}`), "#panel", "panel")
				require.Error(t, err)
			}
		})
	}
}
