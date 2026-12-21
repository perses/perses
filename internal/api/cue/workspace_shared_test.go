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

package cue

import (
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceSharedCue(t *testing.T) {
	root := os.Getenv("PERSES_SHARED_DIR")
	if root == "" {
		t.Skip("set PERSES_SHARED_DIR to test workspace shared schemas")
	}
	dir := filepath.Join(root, "cue")
	schemas, err := filepath.Glob(filepath.Join(dir, "common", "*.cue"))
	require.NoError(t, err)
	require.NotEmpty(t, schemas)
	tests, err := filepath.Glob(filepath.Join(root, "cue-test", "common", "*.cue"))
	require.NoError(t, err)
	require.NotEmpty(t, tests)
	instances := load.Instances(append(schemas, tests...), &load.Config{Dir: dir})
	require.Len(t, instances, 1)
	require.NoError(t, instances[0].Err)
	value := cuecontext.New().BuildInstance(instances[0])
	require.NoError(t, value.Validate(cue.Concrete(true)))
}
