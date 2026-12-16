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

package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/perses/perses/internal/api/plugin/migrate/grafana"
	testUtils "github.com/perses/perses/internal/test"
	"github.com/sirupsen/logrus"
)

// This file contains benchmarks for the Grafana dashboard migration, based on the dashboards of
// migrate/testdata/dashboards. The plugins are the test plugins of migrate/testdata/plugins plus frozen copies of two
// official plugins (StatChart and TimeSeriesChart, with their migration scripts and the CUE packages they import) in
// migrate/testdata/bench-plugins. The test plugins alone are not enough: their migration scripts have no comments and
// no embedded declarations, so a CUE regression like #3962 (the comments of the script are added again to the shared
// AST by every build) would go unnoticed. The migration has twice become much slower or much more memory hungry after
// a release without anyone noticing before production use (#2039, #3962), and these benchmarks are meant to catch
// that kind of regression.
//
// Like /api/migrate, each iteration decodes the Grafana dashboard (which converts the Grafana v2 layout and rearranges
// the panels of the expanded rows) and then migrates it.
//
// Run them with:
//   go test -run '^$' -bench Migrate -benchmem ./internal/api/plugin/
//
// A pull request that can affect the performance of the migration should include a benchstat comparison of these
// benchmarks between its base and its branch: see the "Grafana migration changes" section of CONTRIBUTING.md.
// Keep the list of dashboards below stable, otherwise the comparison with the base is not possible.

// migrateBenchDashboards are the Grafana dashboards of migrate/testdata/dashboards used by the benchmarks. They cover
// the main parts of the migration: panels, queries, variables, rows (including repeated rows), repeated panels,
// annotations, and the Grafana v2 dashboard layout.
var migrateBenchDashboards = []struct {
	name string
	file string
}{
	{name: "basic", file: "basic_grafana_dashboard.json"},
	{name: "row-repeat", file: "row_repeat_grafana_dashboard.json"},
	{name: "panel-repeat", file: "panel_repeat_grafana_dashboard.json"},
	{name: "annotations", file: "annotations_grafana_dashboard.json"},
	{name: "grafana-v2", file: "grafana_v2_grafana_dashboard.json"},
	{name: "grafana-v2-repeated-rows", file: "grafana_v2_repeated_rows_grafana_dashboard.json"},
}

// silenceMigrateBenchLogs hides the warnings logged by the migration, for example for the queries that the test
// plugins don't handle, so that they don't flood the benchmark output.
func silenceMigrateBenchLogs(b *testing.B) {
	b.Helper()
	level := logrus.GetLevel()
	logrus.SetLevel(logrus.ErrorLevel)
	b.Cleanup(func() { logrus.SetLevel(level) })
}

// loadMigrateBenchPlugins loads the test plugins and the frozen official plugins from a copy in a temporary folder:
// loading plugins rewrites plugin-modules.json (in map order) in the folder they are loaded from, and doing so in
// testdata would modify a tracked file.
func loadMigrateBenchPlugins(b *testing.B) Plugin {
	b.Helper()
	dir := b.TempDir()
	for _, folder := range []string{"plugins", "bench-plugins"} {
		if err := os.CopyFS(dir, os.DirFS(filepath.Join("migrate", testDataFolder, folder))); err != nil {
			b.Fatal(err)
		}
	}
	return loadTestPlugins(dir)
}

// readMigrateBenchDashboard returns the raw JSON of a dashboard. It is decoded inside the timed loop.
func readMigrateBenchDashboard(file string) []byte {
	return testUtils.ReadFile(filepath.Join("migrate", testDataFolder, "dashboards", file))
}

// migrateBenchDashboard decodes a Grafana dashboard and migrates it, like /api/migrate does.
func migrateBenchDashboard(pl Plugin, input []byte) error {
	grafanaDashboard := &grafana.Dashboard{}
	if err := json.Unmarshal(input, grafanaDashboard); err != nil {
		return err
	}
	_, err := pl.Migration().Migrate(grafanaDashboard, false)
	return err
}

// BenchmarkMigrate measures the decoding and the migration of a single Grafana dashboard into a Perses dashboard.
func BenchmarkMigrate(b *testing.B) {
	silenceMigrateBenchLogs(b)
	pl := loadMigrateBenchPlugins(b)
	for _, d := range migrateBenchDashboards {
		input := readMigrateBenchDashboard(d.file)
		b.Run(d.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := migrateBenchDashboard(pl, input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkMigrateAll measures the decoding and the migration of all the dashboards of migrateBenchDashboards one
// after the other with the same plugins, like a bulk migration does.
func BenchmarkMigrateAll(b *testing.B) {
	silenceMigrateBenchLogs(b)
	pl := loadMigrateBenchPlugins(b)
	inputs := make([][]byte, 0, len(migrateBenchDashboards))
	for _, d := range migrateBenchDashboards {
		inputs = append(inputs, readMigrateBenchDashboard(d.file))
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, input := range inputs {
			if err := migrateBenchDashboard(pl, input); err != nil {
				b.Fatal(err)
			}
		}
	}
}
