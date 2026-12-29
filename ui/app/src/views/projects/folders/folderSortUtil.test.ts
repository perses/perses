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

import { compareFolderItems } from './folderSortUtil';

describe('compareFolderItems', () => {
  it('places folders before dashboards and sorts names with numeric suffixes naturally', () => {
    const items: FolderItem[] = [
      { kind: 'Dashboard', name: 'dash-10' },
      { kind: 'Folder', name: 'Team 10' },
      { kind: 'Dashboard', name: 'dash-2' },
      { kind: 'Folder', name: 'Team 2' },
      { kind: 'Folder', name: 'Team 1' },
    ];
    const dashboardNames = new Map<string, string>([
      ['dash-10', 'Team 10'],
      ['dash-2', 'Team 2'],
    ]);

    const sorted = items.toSorted((a, b) => compareFolderItems(a, b, dashboardNames));
    expect(sorted).toEqual([
      { kind: 'Folder', name: 'Team 1' },
      { kind: 'Folder', name: 'Team 2' },
      { kind: 'Folder', name: 'Team 10' },
      { kind: 'Dashboard', name: 'dash-2' },
      { kind: 'Dashboard', name: 'dash-10' },
    ]);
  });
});
