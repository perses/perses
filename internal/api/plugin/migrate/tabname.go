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
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	maxTabNameLength = 75
	fallbackTabName  = "tab"
)

var (
	invalidTabNameChars = regexp.MustCompile(`[^a-z0-9_.-]+`)
	repeatedDots        = regexp.MustCompile(`\.{2,}`)
	trailingDots        = regexp.MustCompile(`\.+$`)
)

// tabNameFromLabel derives a valid, unused Perses name from a tab label, with the same rules as getTabNameFromLabel in
// @perses-dev/dashboards.
func tabNameFromLabel(label string, used map[string]bool) string {
	var folded strings.Builder
	for _, r := range norm.NFKD.String(label) {
		if r < '\u0300' || r > '\u036f' { // combining diacritical marks
			folded.WriteRune(r)
		}
	}
	base := invalidTabNameChars.ReplaceAllString(strings.ToLower(folded.String()), "_")
	base = strings.Trim(repeatedDots.ReplaceAllString(base, "."), "_.-")
	if base == "" {
		base = fallbackTabName
	}

	truncate := func(name string, maxLength int) string {
		if len(name) > maxLength {
			name = name[:maxLength]
		}
		return trailingDots.ReplaceAllString(name, "")
	}
	name := truncate(base, maxTabNameLength)
	for suffix := 2; used[name]; suffix++ {
		suffixText := fmt.Sprintf("_%d", suffix)
		name = truncate(base, maxTabNameLength-len(suffixText)) + suffixText
	}
	return name
}
