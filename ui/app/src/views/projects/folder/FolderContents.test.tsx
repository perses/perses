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
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { VirtuosoMockContext } from 'react-virtuoso';
import { describe, expect, it, vi } from 'vitest';

import { FolderContents } from './FolderContents';

const VIRTUOUS_VALUE = { viewportHeight: 600, itemHeight: 50 };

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
}

function LocationIndicator(): ReactElement {
  const { pathname } = useLocation();

  return <span data-testid="pathname">{pathname}</span>;
}

function renderContents({
  items = defaultItems,
  projectName = 'myproject',
  rootFolder = 'root',
  folderPath = [],
}: RenderOptions = {}): ReturnType<typeof render> {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        enabled: false,
      },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <VirtuosoMockContext.Provider value={VIRTUOUS_VALUE}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <FolderContents items={items} projectName={projectName} rootFolder={rootFolder} folderPath={folderPath} />
          <LocationIndicator />
        </MemoryRouter>
      </VirtuosoMockContext.Provider>
    </QueryClientProvider>,
  );
}

describe('FolderContents', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
  });

  it('renders immediate folders and dashboards', () => {
    renderContents();

    expect(screen.getByRole('table')).toBeInTheDocument();

    expect(screen.getByRole('columnheader', { name: 'Name' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Monitoring' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Cluster Overview' })).toBeInTheDocument();
  });

  it('does not render nested descendants', () => {
    renderContents();

    expect(screen.getByRole('link', { name: 'Monitoring' })).toBeInTheDocument();

    expect(screen.queryByText('Nested Dashboard')).not.toBeInTheDocument();
  });

  it('generates the correct root-level folder URL', () => {
    renderContents();

    expect(screen.getByRole('link', { name: 'Monitoring' })).toHaveAttribute('href', `${ROOT_URL}/Monitoring`);
  });

  it('generates the correct dashboard URL', () => {
    renderContents();

    expect(screen.getByRole('link', { name: 'Cluster Overview' })).toHaveAttribute(
      'href',
      '/projects/myproject/dashboards/Cluster%20Overview',
    );
  });

  it('navigates to a child folder', async () => {
    renderContents();

    await userEvent.click(screen.getByRole('link', { name: 'Monitoring' }));

    expect(screen.getByTestId('pathname')).toHaveTextContent(`${ROOT_URL}/Monitoring`);
  });

  it('navigates to a dashboard', async () => {
    renderContents();

    await userEvent.click(screen.getByRole('link', { name: 'Cluster Overview' }));

    expect(screen.getByTestId('pathname')).toHaveTextContent('/projects/myproject/dashboards/Cluster%20Overview');
  });

  it('builds child links relative to the selected folder', () => {
    renderContents({
      items: [makeFolder('child')],
      folderPath: ['deep', 'deeper'],
    });

    expect(screen.getByRole('link', { name: 'child' })).toHaveAttribute('href', `${ROOT_URL}/deep/deeper/child`);
  });

  it('encodes slashes inside nested folder names', () => {
    renderContents({
      items: [makeFolder('child')],
      folderPath: ['shallow', 'SRE / Ops'],
    });

    expect(screen.getByRole('link', { name: 'child' })).toHaveAttribute(
      'href',
      `${ROOT_URL}/shallow/SRE%20%2F%20Ops/child`,
    );
  });

  it('encodes special characters in folder and dashboard names', () => {
    renderContents({
      items: [makeFolder('100% CPU'), makeDashboard('CPU / RAM')],
    });

    expect(screen.getByRole('link', { name: '100% CPU' })).toHaveAttribute('href', `${ROOT_URL}/100%25%20CPU`);

    expect(screen.getByRole('link', { name: 'CPU / RAM' })).toHaveAttribute(
      'href',
      '/projects/myproject/dashboards/CPU%20%2F%20RAM',
    );
  });

  it('encodes project and root folder names', () => {
    renderContents({
      projectName: 'team / one',
      rootFolder: 'root & ops',
      items: [makeFolder('child')],
    });

    expect(screen.getByRole('link', { name: 'child' })).toHaveAttribute(
      'href',
      '/projects/team%20%2F%20one/folders/root%20%26%20ops/child',
    );
  });

  it('renders the empty state when no items exist', () => {
    renderContents({ items: [] });

    expect(
      screen.getByRole('heading', {
        name: 'This folder is empty',
        level: 2,
      }),
    ).toBeInTheDocument();

    expect(screen.getByText('No folders or dashboards to display.')).toBeInTheDocument();

    expect(screen.queryByRole('table')).not.toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Browse dashboards' })).toHaveAttribute(
      'href',
      '/projects/myproject/dashboards',
    );
  });

  it('does not render a duplicate page-level heading', () => {
    renderContents();

    // PageHeader in FolderBrowser owns the page h1.
    expect(screen.queryByRole('heading', { level: 1 })).not.toBeInTheDocument();
  });

  it.each([
    ['Folder', 'Production Monitoring And Infrastructure Dashboards'],
    ['Dashboard', 'Application Performance Monitoring Overview'],
  ] as const)('shows a tooltip with the full %s name', async (kind, name) => {
    const item = kind === 'Folder' ? makeFolder(name) : makeDashboard(name);

    renderContents({ items: [item] });

    const link = screen.getByRole('link', { name });

    const label = screen.getByText(name);
    Object.defineProperties(label, {
      scrollWidth: { configurable: true, value: 300 },
      clientWidth: { configurable: true, value: 100 },
    });

    await userEvent.hover(link);

    expect(await screen.findByRole('tooltip')).toHaveTextContent(name);
  });

  it('applies no-wrap styling to long names', () => {
    const name = 'A Very Long Folder Name That Should Be Truncated';

    renderContents({
      items: [makeFolder(name)],
    });

    const link = screen.getByRole('link', { name });
    const text = link.querySelector('span');

    expect(text).not.toBeNull();
    expect(text).toHaveClass('MuiTypography-noWrap');
  });

  it('renders folders and dashboards with the same name', () => {
    renderContents({
      items: [makeFolder('shared'), makeDashboard('shared')],
    });

    const links = screen.getAllByRole('link', { name: 'shared' });
    expect(links).toHaveLength(2);
    expect(links[0]).toHaveAttribute('href', `${ROOT_URL}/shared`);
    expect(links[1]).toHaveAttribute('href', '/projects/myproject/dashboards/shared');
  });

  it('does not show a tooltip for a non-truncated name', async () => {
    renderContents({ items: [makeFolder('Monitoring')] });

    const link = screen.getByRole('link', { name: 'Monitoring' });
    const label = screen.getByText('Monitoring');

    Object.defineProperties(label, {
      scrollWidth: { configurable: true, value: 80 },
      clientWidth: { configurable: true, value: 100 },
    });

    await userEvent.hover(link);

    expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
  });
});
