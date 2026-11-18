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

import type { FolderItem, FolderResource } from '@perses-dev/client';
import { QueryClient, QueryClientProvider, keepPreviousData } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, Route, Routes, Link } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type * as FolderClient from '../../../model/folder-client';
import type { FolderBrowserProps } from './FolderBrowser';
import { resolveFolderItems, parseFolderPath } from './folderPathUtil';
import FolderView from './FolderView';

const { mockUseFolder, mockRefetch } = vi.hoisted(() => ({
  mockUseFolder: vi.fn(),
  mockRefetch: vi.fn(),
}));

vi.mock('../../../model/folder-client', () => ({
  useFolder: mockUseFolder,
}));

vi.mock('./FolderBrowser', () => ({
  FolderBrowser: ({ folder, resolvedPath, notFoundPath }: FolderBrowserProps): ReactElement => (
    <section aria-label="Folder browser">
      <span>Current folder: {resolvedPath?.path?.at(-1)?.name ?? folder.metadata.name}</span>
      {notFoundPath && <span>Invalid path: {notFoundPath}</span>}
    </section>
  ),
}));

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

const rootFolder = {
  metadata: {
    name: 'root',
    project: 'myproject',
  },
  spec: {
    items,
  },
} as FolderResource;

function setQueryResult(overrides: Record<string, unknown> = {}): void {
  mockUseFolder.mockReturnValue({
    data: rootFolder,
    isPending: false,
    isError: false,
    isFetching: false,
    error: null,
    refetch: mockRefetch,
    ...overrides,
  });
}

function renderFolderView(path = ROOT_URL): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/projects" element={<p>Projects page</p>} />
        <Route path="/projects/:projectName" element={<p>Project page</p>} />
        <Route path="/projects/:projectName/folders/:rootFolder/*" element={<FolderView />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('parseFolderPath', () => {
  it.each([
    [ROOT_URL, ''],
    [`${ROOT_URL}/`, ''],
    [`${ROOT_URL}/deep`, 'deep'],
    [`${ROOT_URL}/deep/inner/`, 'deep/inner/'],
    [`${ROOT_URL}/SRE%20%2F%20Ops`, 'SRE%20%2F%20Ops'],
    [`${ROOT_URL}/100%`, '100%'],
  ])('parses %s', (url, nestedPath) => {
    expect(parseFolderPath(url)).toEqual({
      nestedPath,
    });
  });
});

describe('resolveFolderItems', () => {
  it.each(['%', '100%', '%2', '%GG', '%FF', 'deep/100%'])('rejects malformed URL encoding: %s', (path) => {
    const result = resolveFolderItems(items, path);

    expect(result.path).toBeUndefined();
  });
  it.each([
    {
      path: 'deep',
      expected: ['deep'],
    },
    {
      path: 'deep/deeper',
      expected: ['deep', 'deeper'],
    },
    {
      path: 'deep/deeper/',
      expected: ['deep', 'deeper'],
    },
    {
      path: 'shallow/SRE%20%2F%20Ops',
      expected: ['shallow', 'SRE / Ops'],
    },
    {
      path: 'shallow/100%25%20CPU',
      expected: ['shallow', '100% CPU'],
    },
  ])('resolves $path', ({ path, expected }) => {
    const result = resolveFolderItems(items, path);

    expect(result.path?.map((item) => item.name)).toEqual(expected);
  });

  it.each(['unknown', 'deep/unknown', 'deep/deeper/unknown', 'Overview'])('rejects invalid folder path %s', (path) => {
    const result = resolveFolderItems(items, path);

    expect(result.path).toBeUndefined();
  });

  it.each([
    { path: 'deep/missing', expected: ['deep'] },
    { path: 'deep/deeper/missing', expected: ['deep', 'deeper'] },
    { path: 'missing', expected: [] },
    { path: 'Overview', expected: [] },
  ])('preserves the deepest existing path for $path', ({ path, expected }) => {
    const result = resolveFolderItems(items, path);

    expect(result.path).toBeUndefined();
    expect(result.deepestExistingPath?.map((item) => item.name)).toEqual(expected);
  });
});

describe('FolderView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setQueryResult();
  });

  it('does not display stale folder data when switching roots', async () => {
    const { useFolder } = await vi.importActual<typeof FolderClient>('../../../model/folder-client');

    mockUseFolder.mockImplementation(useFolder);

    const queryClient = new QueryClient({
      defaultOptions: {
        queries: {
          placeholderData: keepPreviousData,
          staleTime: Infinity,
          retry: false,
        },
      },
    });

    queryClient.setQueryData(['folders', 'myproject', 'root'], rootFolder);

    // Keep the new folder request pending.
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>(() => {})),
    );

    try {
      render(
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={[ROOT_URL]}>
            <Link to="/projects/myproject/folders/another">Switch root</Link>
            <Routes>
              <Route path="/projects/:projectName/folders/:rootFolder/*" element={<FolderView />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>,
      );

      expect(screen.getByText('Current folder: root')).toBeInTheDocument();

      await userEvent.click(screen.getByRole('link', { name: 'Switch root' }));

      expect(screen.getByRole('progressbar')).toBeInTheDocument();
      expect(screen.queryByText('Current folder: root')).not.toBeInTheDocument();
    } finally {
      queryClient.clear();
      vi.unstubAllGlobals();
    }
  });

  it('fetches the exact root folder', () => {
    renderFolderView();

    expect(mockUseFolder).toHaveBeenCalledWith('myproject', 'root', {
      enabled: true,
      placeholderData: undefined,
    });
  });

  it('renders the root folder', () => {
    renderFolderView();

    expect(screen.getByRole('region', { name: 'Folder browser' })).toBeInTheDocument();

    expect(screen.getByText('Current folder: root')).toBeInTheDocument();
  });

  it('renders a deeply nested folder', () => {
    renderFolderView(`${ROOT_URL}/deep/deeper`);

    expect(screen.getByText('Current folder: deeper')).toBeInTheDocument();
  });

  it('supports trailing slashes', () => {
    renderFolderView(`${ROOT_URL}/deep/deeper/`);

    expect(screen.getByText('Current folder: deeper')).toBeInTheDocument();
  });

  it('supports encoded slashes inside folder names', () => {
    renderFolderView(`${ROOT_URL}/shallow/SRE%20%2F%20Ops`);

    expect(screen.getByText('Current folder: SRE / Ops')).toBeInTheDocument();
  });

  it('shows a loading indicator while fetching', () => {
    setQueryResult({
      data: undefined,
      isPending: true,
    });

    renderFolderView();

    expect(screen.getByRole('progressbar')).toBeInTheDocument();

    expect(screen.queryByRole('region', { name: 'Folder browser' })).not.toBeInTheDocument();
  });

  it('preserves the deepest existing folder for an invalid path', () => {
    renderFolderView(`${ROOT_URL}/deep/missing`);

    expect(screen.getByText('Current folder: deep')).toBeInTheDocument();
    expect(screen.getByText('Invalid path: deep/missing')).toBeInTheDocument();
  });

  it('falls back to the root when no matching folder exists', () => {
    setQueryResult({
      data: {
        ...rootFolder,
        spec: { items: [] },
      },
    });

    renderFolderView(`${ROOT_URL}/missing`);

    expect(screen.getByText('Current folder: root')).toBeInTheDocument();
    expect(screen.getByText('Invalid path: missing')).toBeInTheDocument();
  });

  it('shows a dedicated error for HTTP 404', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: { status: 404 },
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Folder not found' })).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Back to project' })).toHaveAttribute('href', '/projects/myproject');
  });

  it('shows an access denied error for HTTP 403', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: { status: 403 },
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Access denied' })).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Back to project' })).toHaveAttribute('href', '/projects/myproject');
  });

  it('shows a recoverable error for HTTP 500', async () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: { status: 500 },
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Unable to load folder' })).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(mockRefetch).toHaveBeenCalledOnce();
  });

  it('disables Retry while fetching', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      isFetching: true,
      error: { status: 500 },
    });

    renderFolderView();

    expect(screen.getByRole('button', { name: 'Retrying...' })).toBeDisabled();
  });

  it('does not assume HTTP 404 when the status is unknown', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: new Error('Network failure'),
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Unable to load folder' })).toBeInTheDocument();
  });

  it('handles a missing folder response without assuming 404', () => {
    setQueryResult({
      data: undefined,
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Unable to load folder' })).toBeInTheDocument();
  });

  it('displays the actual API error message', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: {
        status: 500,
        message: 'Database connection failed',
      },
    });

    renderFolderView();

    expect(screen.getByText('Database connection failed')).toBeInTheDocument();
    expect(screen.queryByText('Please try again.')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeEnabled();
  });
});
