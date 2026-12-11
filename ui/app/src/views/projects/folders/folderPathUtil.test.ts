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
import { describe, expect, it } from 'vitest';

import { parseFolderPath, resolveFolderItems } from './folderPathUtil';

const ROOT_URL = '/projects/myproject/folders/root';

const items: FolderItem[] = [
  {
    kind: 'Folder',
    name: 'deep',
    items: [
      {
        kind: 'Folder',
        name: 'deeper',
        items: [],
      },
    ],
  },
  {
    kind: 'Folder',
    name: 'shallow',
    items: [
      {
        kind: 'Folder',
        name: 'SRE / Ops',
        items: [],
      },
      {
        kind: 'Folder',
        name: '100% CPU',
        items: [],
      },
    ],
  },
  {
    kind: 'Dashboard',
    name: 'Overview',
  },
];

describe('parseFolderPath', () => {
  it.each([
    [ROOT_URL, '', undefined],
    [`${ROOT_URL}/`, '', undefined],
    [`${ROOT_URL}/deep`, 'deep', 'deep'],
    [`${ROOT_URL}/deep/inner/`, 'deep/inner/', 'inner'],
    [`${ROOT_URL}/SRE%20%2F%20Ops`, 'SRE%20%2F%20Ops', 'SRE%20%2F%20Ops'],
    [`${ROOT_URL}/100%`, '100%', '100%'],
  ])('parses %s', (url, nestedPath, encodedName) => {
    expect(parseFolderPath(url)).toEqual({ nestedPath, encodedName });
  });
});

describe('resolveFolderItems', () => {
  it.each([
    { path: '%', expected: [] },
    { path: '100%', expected: [] },
    { path: '%2', expected: [] },
    { path: '%GG', expected: [] },
    { path: '%FF', expected: [] },
    { path: 'deep/100%', expected: ['deep'] },
  ])('rejects malformed URL encoding: $path', ({ path, expected }) => {
    const result = resolveFolderItems(items, path);

    expect(result.path).toBeUndefined();
    expect(result.deepestExistingPath?.map((item) => item.name)).toEqual(expected);
  });

  it('returns an undefined path for malformed URL encoding in an empty root', () => {
    expect(resolveFolderItems([], '100%')).toStrictEqual({
      path: undefined,
      deepestExistingPath: [],
    });
  });

  it.each([
    { path: 'deep', expected: ['deep'] },
    { path: 'deep/deeper', expected: ['deep', 'deeper'] },
    { path: 'deep/deeper/', expected: ['deep', 'deeper'] },
    { path: 'shallow/SRE%20%2F%20Ops', expected: ['shallow', 'SRE / Ops'] },
    { path: 'shallow/100%25%20CPU', expected: ['shallow', '100% CPU'] },
  ])('resolves $path', ({ path, expected }) => {
    const result = resolveFolderItems(items, path);

    expect(result.path?.map((item) => item.name)).toEqual(expected);
  });

  it.each([
    { path: 'unknown', expected: [] },
    { path: 'deep/unknown', expected: ['deep'] },
    { path: 'deep/deeper/unknown', expected: ['deep', 'deeper'] },
    { path: 'Overview', expected: [] },
    { path: 'deep/missing', expected: ['deep'] },
    { path: 'deep/deeper/missing', expected: ['deep', 'deeper'] },
    { path: 'missing', expected: [] },
  ])('rejects invalid folder path and preserves the deepest existing path: $path', ({ path, expected }) => {
    const result = resolveFolderItems(items, path);

    expect(result.path).toBeUndefined();
    expect(result.deepestExistingPath?.map((item) => item.name)).toEqual(expected);
  });
});
