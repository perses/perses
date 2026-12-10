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

import type { ResolvedPath } from './model';

export const getFolderUrl = (projectName: string, rootFolder: string, path: readonly string[] = []): string => {
  return [
    '',
    'projects',
    encodeURIComponent(projectName),
    'folders',
    encodeURIComponent(rootFolder),
    ...path.map(encodeURIComponent),
  ].join('/');
};

export const getDashboardUrl = (projectName: string, dashboardName: string): string => {
  return `/projects/${encodeURIComponent(projectName)}/dashboards/${encodeURIComponent(dashboardName)}`;
};

export const resolveFolderItems = (items: FolderItem[], nestedPath: string): ResolvedPath => {
  const foundPath: FolderItem[] = [];
  const hierarchy = nestedPath.split('/').filter(Boolean);

  let breadth = items;

  for (const segment of hierarchy) {
    let name: string;

    try {
      name = decodeURIComponent(segment);
    } catch {
      break;
    }

    const found = breadth.find((item) => item.kind === 'Folder' && item.name === name);

    if (!found) {
      break;
    }

    foundPath.push(found);
    breadth = found.items ?? [];
  }

  if (foundPath.length === hierarchy.length) {
    return { path: foundPath };
  }

  return {
    path: undefined,
    deepestExistingPath: foundPath,
  };
};

/**
 * Preserve encoded slashes (%2F) in folder names so they are not
 * mistaken for hierarchy separators.
 * Split the path before decoding
 * Example: Folder name SRE / Ops
 */

export const parseFolderPath = (pathname: string): { nestedPath: string; encodedName?: string } => {
  const match = pathname.match(/\/projects\/[^/]+\/folders\/([^/]+)(?:\/(.*))?$/);

  const nestedPath = match?.[2] ?? '';

  return {
    nestedPath,
    encodedName: nestedPath.split('/').findLast(Boolean),
  };
};
