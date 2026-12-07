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
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Keep in sync with @perses-dev/dashboards utils/tabName.test.ts.
var tabNameVectors = []struct {
	label    string
	used     []string
	expected string
}{
	{label: "Overview", expected: "overview"},
	{label: "MiXeD Case", expected: "mixed_case"},
	{label: "CPU & Memory", expected: "cpu_memory"},
	{label: "  Disk I/O  ", expected: "disk_i_o"},
	{label: "Requests (p99)", expected: "requests_p99"},
	{label: "v1.2 release", expected: "v1.2_release"},
	{label: "kube-system", expected: "kube-system"},
	{label: "a..b", expected: "a.b"},
	{label: "...hidden...", expected: "hidden"},
	{label: "_-_edges-_-", expected: "edges"},
	{label: "Café Résumé", expected: "cafe_resume"},
	// marks outside U+0300-U+036F are not removed
	{label: "a\u20d7b", expected: "a_b"},
	{label: "a\u1dc4b", expected: "a_b"},
	{label: "中文", expected: "tab"},
	{label: "", expected: "tab"},
	{label: "!!!", expected: "tab"},
	{label: strings.Repeat("a", 100), expected: strings.Repeat("a", 75)},
	{label: "Overview", used: []string{"overview"}, expected: "overview_2"},
	{label: "Overview", used: []string{"overview", "overview_2"}, expected: "overview_3"},
	{label: "", used: []string{"tab"}, expected: "tab_2"},
	{label: strings.Repeat("a", 100), used: []string{strings.Repeat("a", 75)}, expected: strings.Repeat("a", 73) + "_2"},
	{label: "Logs", used: []string{"other"}, expected: "logs"},
}

func TestTabNameFromLabel(t *testing.T) {
	validName := regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
	for _, vector := range tabNameVectors {
		t.Run(vector.label, func(t *testing.T) {
			used := make(map[string]bool, len(vector.used))
			for _, name := range vector.used {
				used[name] = true
			}
			name := tabNameFromLabel(vector.label, used)
			assert.Equal(t, vector.expected, name)
			assert.Regexp(t, validName, name)
			assert.LessOrEqual(t, len(name), 75)
			assert.NotContains(t, name, "..")
			assert.False(t, used[name])
		})
	}
}
