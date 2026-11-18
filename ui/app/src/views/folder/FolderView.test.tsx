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
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { FolderBrowserProps } from './FolderBrowser';
import FolderView, { resolveFolderItems } from './FolderView';

const { mockUseFolder, mockRefetch } = vi.hoisted(() => ({
  mockUseFolder: vi.fn(),
  mockRefetch: vi.fn(),
}));

vi.mock('../../model/folder-client', () => ({
  useFolder: mockUseFolder,
}));

// FolderBrowser has its own tests. Here we verify that FolderView
// selects the correct folder and passes it to the browser.
vi.mock('./FolderBrowser', () => ({
  FolderBrowser: ({ folder, resolvedPath }: FolderBrowserProps): ReactElement => (
    <section aria-label="Folder browser">
      <span>Current folder: {resolvedPath?.path?.at(-1)?.name ?? folder.metadata.name}</span>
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

describe('resolveFolderItems', () => {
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

  it('does not return a partially resolved path', () => {
    const result = resolveFolderItems(items, 'deep/missing');

    expect(result.path).toBeUndefined();
  });

  it.todo('handles malformed percent-encoded paths without throwing');
});

describe('FolderView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setQueryResult();
  });

  it('fetches the exact root folder', () => {
    renderFolderView();

    expect(mockUseFolder).toHaveBeenCalledWith('myproject', 'root', { enabled: true });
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

  it('renders PathNotFound for an invalid nested folder', () => {
    renderFolderView(`${ROOT_URL}/deep/missing`);

    expect(screen.getByRole('heading', { name: 'Path not found' })).toBeInTheDocument();

    expect(screen.queryByRole('region', { name: 'Folder browser' })).not.toBeInTheDocument();
  });

  it('renders PathNotFound when the root has no children', () => {
    setQueryResult({
      data: {
        ...rootFolder,
        spec: { items: [] },
      },
    });

    renderFolderView(`${ROOT_URL}/missing`);

    expect(screen.getByRole('heading', { name: 'Path not found' })).toBeInTheDocument();
  });

  it('shows a dedicated error for HTTP 404', () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: { status: 404 },
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Folder not found!' })).toBeInTheDocument();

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
  });

  it('shows a recoverable error for HTTP 500', async () => {
    setQueryResult({
      data: undefined,
      isError: true,
      error: { status: 500 },
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Unable to load folder!' })).toBeInTheDocument();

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

    expect(screen.getByRole('heading', { name: 'Unable to load folder!' })).toBeInTheDocument();
  });

  it('handles a missing folder response without assuming 404', () => {
    setQueryResult({
      data: undefined,
    });

    renderFolderView();

    expect(screen.getByRole('heading', { name: 'Unable to load folder!' })).toBeInTheDocument();
  });
});
