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

import { compareNaturally } from '../../../utils/sortUtils';

export const compareFolderItems = (
  a: FolderItem,
  b: FolderItem,
  dashboardNames?: ReadonlyMap<string, string>,
): number => {
  if (a.kind !== b.kind) {
    return a.kind === 'Folder' ? -1 : 1;
  }

  const getName = (item: FolderItem): string =>
    item.kind === 'Folder' ? item.name : dashboardNames?.get(item.name) || item.name;

  return compareNaturally(getName(a), getName(b));
};
