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

import type { DashboardApi, DashboardSummary, ListDashboardsFilters } from '@perses-dev/client';
import { useMemo } from 'react';

import { searchDashboards, searchDashboardsByTags } from './search-client';

// The tag menu asks for one project and every tag. An omitted project or an empty tag list
// follows the DashboardApi contract: every project, and no tag filter.
export async function listDashboards(filters?: ListDashboardsFilters): Promise<DashboardSummary[]> {
  const project = filters?.project;
  const tags = filters?.tags ?? [];
  const hits = tags.length > 0 ? await searchDashboardsByTags(project, tags) : await searchDashboards(project);
  return hits.map((hit) => ({
    metadata: hit.metadata,
    displayName: hit.displayName,
  }));
}

export function buildDashboardUrl(params: { project: string; name: string }): string {
  return `/projects/${encodeURIComponent(params.project)}/dashboards/${encodeURIComponent(params.name)}`;
}

export function useDashboardApi(): DashboardApi {
  return useMemo(
    () => ({
      listDashboards,
      buildDashboardUrl,
    }),
    [],
  );
}
