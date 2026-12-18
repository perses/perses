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

package v1

import (
	"strings"
	"time"
)

// Extra constraints for the name attributes, that reproduce validation we have on the Golang side.
#metadataName: strings.MinRunes(1) & strings.MaxRunes(75) & =~"^[a-zA-Z0-9_.-]+$" & !~"\\.\\." & !~"^\\.|\\.$"

#Metadata: {
	name: #metadataName @go(Name)

	createdAt: null | time.Time @go(CreatedAt)
	updatedAt: null | time.Time @go(UpdatedAt)
	version:   null | uint64    @go(Version)
	// Server-managed fields default until populated by the server.
	createdAt: *"0001-01-01T00:00:00Z" | null | time.Time
	updatedAt: *"0001-01-01T00:00:00Z" | null | time.Time
	version:   *0 | null | uint64
	tags?:     null | [...strings.MinRunes(1) & strings.MaxRunes(50)]
	_tags: [
		if (*tags | null) != null {tags},
		[],
	][0]
	_tagSet:        {for tag in _tags {"\(tag)": true}}
	_tagCount:      len(_tagSet) & <=20
	_tagWhitespace: [for tag in _tags {(strings.TrimSpace(tag) == tag) & true}]
}

#ProjectMetadataWrapper: {
	project: #metadataName @go(Project)
}

#ProjectMetadata: {
	#Metadata...

	#ProjectMetadataWrapper...
}

#PublicMetadata: tags?: null | [...string]
