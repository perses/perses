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

import type { FolderItem } from '@perses-dev/client';

import { resolveFolderItems } from './folderPathUtil';

describe('folderUtil', () => {
  describe('resolveFolderItems', () => {
    it('returns an undefined path for malformed URL encoding', () => {
      const result = resolveFolderItems([], '100%');

      expect(result).toStrictEqual({
        path: undefined,
        deepestExistingPath: [],
      });
    });

    it('preserves the deepest existing path when a segment is malformed', () => {
      const deep: FolderItem = {
        kind: 'Folder',
        name: 'deep',
        items: [],
      };

      const result = resolveFolderItems([deep], 'deep/100%');

      expect(result).toStrictEqual({
        path: undefined,
        deepestExistingPath: [deep],
      });
    });
  });
});
