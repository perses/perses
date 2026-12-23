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

import type { ProjectMetadata } from '@perses-dev/client';

import { buildDashboardUrl, listDashboards } from './dashboard-api';
import { searchDashboards, searchDashboardsByTags } from './search-client';

vi.mock('./search-client', () => ({
  searchDashboards: vi.fn(),
  searchDashboardsByTags: vi.fn(),
}));

const metadata = (project: string, name: string): ProjectMetadata => ({
  project,
  name,
});

describe('listDashboards', () => {
  beforeEach(() => {
    vi.mocked(searchDashboards).mockReset();
    vi.mocked(searchDashboardsByTags).mockReset();
  });

  it('asks the tag search for every tag in the project and keeps the display name', async () => {
    vi.mocked(searchDashboardsByTags).mockResolvedValue([
      { metadata: metadata('demo', 'b'), displayName: 'Dashboard B', variables: ['job'] },
    ]);

    await expect(listDashboards({ project: 'demo', tags: ['test', 'api'] })).resolves.toEqual([
      { metadata: metadata('demo', 'b'), displayName: 'Dashboard B' },
    ]);
    expect(searchDashboardsByTags).toHaveBeenCalledWith('demo', ['test', 'api']);
    expect(searchDashboards).not.toHaveBeenCalled();
  });

  it('lists every project when the project filter is omitted', async () => {
    vi.mocked(searchDashboardsByTags).mockResolvedValue([]);

    await listDashboards({ tags: ['test'] });

    expect(searchDashboardsByTags).toHaveBeenCalledWith(undefined, ['test']);
  });

  it('uses the unfiltered search when no tag is requested', async () => {
    vi.mocked(searchDashboards).mockResolvedValue([]);

    await listDashboards({ project: 'demo', tags: [] });
    await listDashboards();

    expect(searchDashboards).toHaveBeenNthCalledWith(1, 'demo');
    expect(searchDashboards).toHaveBeenNthCalledWith(2, undefined);
    expect(searchDashboardsByTags).not.toHaveBeenCalled();
  });
});

describe('buildDashboardUrl', () => {
  it('builds the project dashboard route and encodes the names', () => {
    expect(buildDashboardUrl({ project: 'Charles Project', name: 'CPU / RAM' })).toBe(
      '/projects/Charles%20Project/dashboards/CPU%20%2F%20RAM',
    );
  });
});
