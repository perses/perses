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
	"bytes"
	"math"
	"strings"
)

// The time to extract the values of a document grows quickly with its nesting: each level of a value is read again to
// flatten the levels it contains, and the @dig modifier gets its key at every level, then flattens each value found.
// Real dashboards are nested less than 20 levels deep, but a dashboard of 64 KB could take seconds to index. Two limits
// bound this work, and the values they exclude are not indexed, while the rest of the document is:
//   - maxIndexedDepth bounds the nesting of the indexed values. It is counted while the values are extracted, as gjson
//     also finds values inside strings that look like JSON, whose nesting a scan of the document doesn't see.
//   - the scan budget (see scanBudget) bounds the total work, which stays high for a large document made of many
//     values nested just below maxIndexedDepth.

// maxIndexedDepth is the maximum nesting of an indexed value: the number of objects and arrays containing it, the
// document included. For example, the value of metadata.name is nested 2 levels deep.
const maxIndexedDepth = 250

const (
	// scanBudgetFactor is the number of times the extraction can read the size of a document. The extraction of the
	// values of a real dashboard reads each byte once per level containing it, i.e. less than 20 times for each key.
	scanBudgetFactor = 256
	// minScanBudget is the budget of the small documents.
	minScanBudget = 1 << 20
)

// scanBudget returns the number of bytes that the extraction of the values of a document of this size can read.
func scanBudget(size int) int {
	if size > math.MaxInt/scanBudgetFactor {
		return math.MaxInt
	}
	return max(minScanBudget, size*scanBudgetFactor)
}

// jsonDepth returns the nesting depth of a JSON document, counting its objects and arrays: 0 for a scalar, 1 for {} or
// [1]. It stops at the first value nested deeper than limit, and then returns limit+1.
// It expects a valid JSON document: unlike gjson, it doesn't read the values inside strings.
func jsonDepth(raw []byte, limit int) int {
	depth, maxDepth := 0, 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '"':
			// The string is skipped at once: its closing quote is the first one that isn't escaped, i.e. that isn't
			// preceded by an odd number of backslashes.
			for {
				j := bytes.IndexByte(raw[i+1:], '"')
				if j < 0 {
					return maxDepth
				}
				i += j + 1
				backslashes := 0
				for k := i - 1; raw[k] == '\\'; k-- {
					backslashes++
				}
				if backslashes%2 == 0 {
					break
				}
			}
		case '{', '[':
			depth++
			if depth > limit {
				return limit + 1
			}
			maxDepth = max(maxDepth, depth)
		case '}', ']':
			depth--
		}
	}
	return maxDepth
}

// hasModifier returns whether the gjson key may use a modifier, like @dig. A modifier starts with @, and a key rarely
// contains one for another reason: any @ is considered as a modifier, as the place where gjson reads one depends on
// the syntax around it (a component, a pipe, a multipath, an argument).
func hasModifier(key string) bool {
	return strings.Contains(key, "@")
}
