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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { VirtuosoMockContext } from 'react-virtuoso';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { FolderContents } from './FolderContents';
import { renderWithoutRipple as render } from './folderTestUtil';

// The real Table uses virtualization. Provide stable viewport
// dimensions so rows can render in the test environment.
const VIRTUOSO_DIMENSIONS = {
  viewportHeight: 600,
  itemHeight: 50,
};

const ROOT_URL = '/projects/myproject/folders/root';

const makeFolder = (name: string, items: FolderItem[] = []): FolderItem => ({
  kind: 'Folder',
  name,
  items,
});

const makeDashboard = (name: string): FolderItem => ({
  kind: 'Dashboard',
  name,
});

const defaultItems: FolderItem[] = [
  makeFolder('Monitoring', [makeDashboard('Nested Dashboard')]),
  makeDashboard('Cluster Overview'),
];

interface RenderOptions {
  items?: FolderItem[];
  projectName?: string;
  rootFolder?: string;
  folderPath?: readonly string[];
  dashboardNames?: Array<{
    metadata: { name: string; project: string };
    displayName: string;
  }>;
  dashboardResponseStatus?: number;
}

function LocationIndicator(): ReactElement {
  const { pathname } = useLocation();

  return <span>Current route: {pathname}</span>;
}

const DEFAULT_DASHBOARD_NAMES = [
  {
    metadata: {
      name: 'Cluster Overview',
      project: 'myproject',
    },
    displayName: 'Cluster Overview',
  },
];

function renderContents({
  items = defaultItems,
  projectName = 'myproject',
  rootFolder = 'root',
  folderPath = [],
  dashboardNames = DEFAULT_DASHBOARD_NAMES,
  dashboardResponseStatus = 200,
}: RenderOptions = {}): ReturnType<typeof render> & { queryClient: QueryClient } {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  });

  vi.stubGlobal(
    'fetch',
    vi.fn(() =>
      Promise.resolve(
        new Response(JSON.stringify(dashboardNames), {
          status: dashboardResponseStatus,
          headers: {
            'Content-Type': 'application/json',
          },
        }),
      ),
    ),
  );
  return {
    ...render(
      <QueryClientProvider client={queryClient}>
        <VirtuosoMockContext.Provider value={VIRTUOSO_DIMENSIONS}>
          <MemoryRouter initialEntries={[ROOT_URL]}>
            <FolderContents items={items} projectName={projectName} rootFolder={rootFolder} folderPath={folderPath} />
            <LocationIndicator />
          </MemoryRouter>
        </VirtuosoMockContext.Provider>
      </QueryClientProvider>,
    ),
    queryClient,
  };
}

describe('FolderContents integration', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('uses dashboard display names and hides nonexistent dashboards', async () => {
    renderContents({
      items: [makeDashboard('cpu-overview'), makeDashboard('memory-overview'), makeFolder('Monitoring')],
      dashboardNames: [
        {
          metadata: { name: 'cpu-overview', project: 'myproject' },
          displayName: 'CPU Overview',
        },
      ],
    });

    expect(await screen.findByRole('link', { name: 'CPU Overview' })).toBeInTheDocument();

    expect(screen.queryByRole('link', { name: 'memory-overview' })).not.toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Monitoring' })).toBeInTheDocument();
  });

  it('sorts folders before dashboards and alphabetically within each kind', async () => {
    renderContents({
      items: [makeDashboard('Zebra'), makeFolder('Networking'), makeDashboard('Analytics'), makeFolder('Databases')],
      dashboardNames: [
        {
          metadata: { name: 'Zebra', project: 'myproject' },
          displayName: 'Zebra',
        },
        {
          metadata: { name: 'Analytics', project: 'myproject' },
          displayName: 'Analytics',
        },
      ],
    });

    await screen.findByRole('link', { name: 'Databases' });

    const links = screen.getAllByRole('link');

    expect(links.map((link) => link.textContent)).toEqual(['Databases', 'Networking', 'Analytics', 'Zebra']);
  });

  it('renders duplicate sibling folders without dropping rows', async () => {
    renderContents({
      items: [makeFolder('Monitoring'), makeFolder('Monitoring')],
    });

    const links = await screen.findAllByRole('link', {
      name: 'Monitoring',
    });

    expect(links).toHaveLength(2);

    for (const link of links) {
      expect(link).toHaveAttribute('href', `${ROOT_URL}/Monitoring`);
    }
  });

  it('renders folders and dashboards using the real Table', async () => {
    renderContents();

    expect(screen.getByText('Name')).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Monitoring' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Cluster Overview' })).toBeInTheDocument();
  });

  it('shows only immediate children of the selected folder', async () => {
    renderContents();

    expect(await screen.findByRole('link', { name: 'Monitoring' })).toBeInTheDocument();

    expect(screen.queryByText('Nested Dashboard')).not.toBeInTheDocument();
  });

  it('navigates to a child folder', async () => {
    renderContents();

    const link = await screen.findByRole('link', {
      name: 'Monitoring',
    });

    expect(link).toHaveAttribute('href', `${ROOT_URL}/Monitoring`);

    await userEvent.click(link);

    expect(screen.getByText(`Current route: ${ROOT_URL}/Monitoring`)).toBeInTheDocument();
  });

  it('navigates to a dashboard', async () => {
    renderContents();

    const link = await screen.findByRole('link', {
      name: 'Cluster Overview',
    });

    expect(link).toHaveAttribute('href', '/projects/myproject/dashboards/Cluster%20Overview');

    await userEvent.click(link);

    expect(screen.getByText('Current route: /projects/myproject/dashboards/Cluster%20Overview')).toBeInTheDocument();
  });

  it('builds folder URLs relative to the selected nested folder', async () => {
    renderContents({
      items: [makeFolder('child')],
      folderPath: ['deep', 'deeper'],
    });

    expect(await screen.findByRole('link', { name: 'child' })).toHaveAttribute('href', `${ROOT_URL}/deep/deeper/child`);
  });

  it('preserves encoded slashes inside folder names', async () => {
    renderContents({
      items: [makeFolder('child')],
      folderPath: ['shallow', 'SRE / Ops'],
    });

    const link = await screen.findByRole('link', {
      name: 'child',
    });

    expect(link).toHaveAttribute('href', `${ROOT_URL}/shallow/SRE%20%2F%20Ops/child`);

    await userEvent.click(link);

    expect(screen.getByText(`Current route: ${ROOT_URL}/shallow/SRE%20%2F%20Ops/child`)).toBeInTheDocument();
  });

  it('encodes special characters in resource names', async () => {
    renderContents({
      items: [makeFolder('100% CPU'), makeDashboard('CPU / RAM')],
      dashboardNames: [
        {
          metadata: { name: 'CPU / RAM', project: 'myproject' },
          displayName: 'CPU and RAM',
        },
      ],
    });

    expect(await screen.findByRole('link', { name: 'CPU and RAM' })).toHaveAttribute(
      'href',
      '/projects/myproject/dashboards/CPU%20%2F%20RAM',
    );

    expect(screen.getByRole('link', { name: '100% CPU' })).toHaveAttribute('href', `${ROOT_URL}/100%25%20CPU`);
  });

  it('renders the empty state without the table', () => {
    renderContents({ items: [] });

    expect(
      screen.getByRole('heading', {
        name: 'This folder is empty',
        level: 2,
      }),
    ).toBeInTheDocument();

    expect(screen.getByText('No folders or dashboards to display.')).toBeInTheDocument();

    expect(screen.queryByText('Name')).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows a tooltip with the complete folder name', async () => {
    const name = 'Production Monitoring And Infrastructure Dashboards';

    renderContents({
      items: [makeFolder(name)],
    });

    const link = await screen.findByRole('link', { name });

    const label = screen.getByText(name);

    Object.defineProperties(label, {
      scrollWidth: { configurable: true, value: 300 },
      clientWidth: { configurable: true, value: 100 },
    });

    await userEvent.hover(link);

    expect(await screen.findByRole('tooltip')).toHaveTextContent(name);
  });

  it('shows the empty state when all dashboard references are missing', async () => {
    renderContents({
      items: [makeDashboard('missing-dashboard')],
      dashboardNames: [],
    });

    expect(
      await screen.findByRole('heading', {
        name: 'This folder is empty',
        level: 2,
      }),
    ).toBeInTheDocument();

    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('preserves dashboard references when the dashboard query fails', async () => {
    const { queryClient } = renderContents({
      items: [makeDashboard('cpu-overview')],
      dashboardNames: [],
      dashboardResponseStatus: 500,
    });

    await waitFor(() => {
      expect(
        queryClient
          .getQueryCache()
          .getAll()
          .some((query) => query.state.status === 'error'),
      ).toBe(true);
    });

    expect(screen.getByRole('link', { name: 'cpu-overview' })).toBeInTheDocument();
  });
});
