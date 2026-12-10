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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi, afterEach } from 'vitest';

import { FolderBrowser } from './FolderBrowser';
import type { FolderContentProps } from './FolderContents';
import { getFolderUrl } from './folderPathUtil';
import { renderWithoutRipple as render } from './folderTestUtil';
import type { ResolvedPath } from './model';
import { PathNotFound } from './PathNotFound';

// FolderContents has its own tests. Keep navigation available here
// without rendering the actual table.
vi.mock('./FolderContents', () => ({
  FolderContents: ({ items, projectName, rootFolder, folderPath }: FolderContentProps): ReactElement => (
    <div data-testid="folder-contents">
      {items.map((item) =>
        item.kind === 'Folder' ? (
          <Link key={item.name} to={getFolderUrl(projectName, rootFolder, [...folderPath, item.name])}>
            {item.name}
          </Link>
        ) : (
          <span key={item.name}>{item.name}</span>
        ),
      )}
    </div>
  ),
}));

const ROOT_URL = '/projects/myproject/folders/root';

const inner: FolderItem = {
  kind: 'Folder',
  name: 'inner',
  items: [],
};

const deep: FolderItem = {
  kind: 'Folder',
  name: 'deep',
  items: [inner, { kind: 'Dashboard', name: 'Deep Dashboard' }],
};

const special: FolderItem = {
  kind: 'Folder',
  name: 'SRE / Ops',
  items: [{ kind: 'Dashboard', name: 'Special Dashboard' }],
};

const shallow: FolderItem = {
  kind: 'Folder',
  name: 'shallow',
  items: [special],
};

const folder = {
  metadata: {
    name: 'root',
    project: 'myproject',
  },
  spec: {
    display: { name: 'Root Display' },
    items: [deep, shallow, { kind: 'Dashboard', name: 'Root Dashboard' }],
  },
} as FolderResource;

const resolvedPaths: Record<string, ResolvedPath> = {
  [`${ROOT_URL}/deep`]: { path: [deep] },
  [`${ROOT_URL}/deep/inner`]: { path: [deep, inner] },
  [`${ROOT_URL}/shallow`]: { path: [shallow] },
  [`${ROOT_URL}/shallow/SRE%20%2F%20Ops`]: {
    path: [shallow, special],
  },
};

function TestRoute(): ReactElement {
  const { pathname } = useLocation();

  return (
    <>
      <FolderBrowser folder={folder} projectName="myproject" resolvedPath={resolvedPaths[pathname]} />
      <span data-testid="pathname">{pathname}</span>
    </>
  );
}

function renderBrowser(path = ROOT_URL): void {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        enabled: false,
      },
    },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/projects/:projectName/folders/:rootFolder/*" element={<TestRoute />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function tree(): HTMLElement {
  return screen.getByRole('navigation', { name: 'Folders' });
}

function contents(): HTMLElement {
  return screen.getByTestId('folder-contents');
}

function expansionButton(folderName: string, action: 'Expand' | 'Collapse'): HTMLElement {
  return within(tree()).getByRole('button', {
    name: `${action} ${folderName}`,
  });
}

describe('PathNotFound', () => {
  it.each([
    ['deep/SRE%20%2F%20Ops', 'SRE / Ops'],
    ['deep/100%', '100%'],
    ['deep/missing/deeper', 'missing'],
  ])('displays the missing folder name for %s', (path, missingName) => {
    render(
      <MemoryRouter>
        <PathNotFound path={path} parentName="deep" parentUrl={`${ROOT_URL}/deep`} />
      </MemoryRouter>,
    );

    expect(screen.getByRole('heading', { name: 'Path not found' })).toBeInTheDocument();

    expect(screen.getByText(`deep has no folder named "${missingName}".`)).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Back to deep' })).toHaveAttribute('href', `${ROOT_URL}/deep`);
  });
});

describe('FolderBrowser', () => {
  const originalScrollIntoView = Element.prototype.scrollIntoView;

  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
  });

  afterEach(() => {
    Element.prototype.scrollIntoView = originalScrollIntoView;
  });

  it('preserves the browser layout when a nested path is invalid', () => {
    render(
      <QueryClientProvider
        client={
          new QueryClient({
            defaultOptions: { queries: { enabled: false } },
          })
        }
      >
        <MemoryRouter>
          <FolderBrowser
            folder={folder}
            projectName="myproject"
            resolvedPath={{ path: [deep] }}
            notFoundPath="deep/missing"
          />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(screen.getByRole('heading', { name: 'deep' })).toBeVisible();

    expect(screen.getByRole('navigation', { name: 'breadcrumb' })).toBeVisible();

    expect(tree()).toBeVisible();

    expect(within(tree()).getByRole('link', { name: 'deep' })).toHaveAttribute('aria-current', 'page');

    expect(screen.getByRole('heading', { name: 'Path not found' })).toBeVisible();

    expect(screen.queryByTestId('folder-contents')).not.toBeInTheDocument();
  });

  it('closes the mobile tree after folder navigation', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: true,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));

    try {
      renderBrowser();

      const button = within(tree()).getByRole('button', {
        name: 'Folders',
      });

      await userEvent.click(button);

      expect(button).toHaveAttribute('aria-expanded', 'true');

      await userEvent.click(expansionButton('deep', 'Expand'));

      expect(button).toHaveAttribute('aria-expanded', 'true');

      await userEvent.click(within(tree()).getByRole('link', { name: 'deep' }));

      expect(button).toHaveAttribute('aria-expanded', 'false');

      await userEvent.click(button);

      expect(button).toHaveAttribute('aria-expanded', 'true');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('reveals the selected folder when navigating below a collapsed ancestor', async () => {
    renderBrowser(`${ROOT_URL}/deep`);

    await userEvent.click(expansionButton('deep', 'Collapse'));

    expect(within(tree()).queryByRole('link', { name: 'inner' })).not.toBeInTheDocument();

    await userEvent.click(within(contents()).getByRole('link', { name: 'inner' }));

    expect(expansionButton('deep', 'Collapse')).toHaveAttribute('aria-expanded', 'true');

    expect(within(tree()).getByRole('link', { name: 'inner' })).toHaveAttribute('aria-current', 'page');
  });

  it('renders the root folder with its contents', () => {
    renderBrowser();

    expect(screen.getByRole('heading', { name: 'Root Display' })).toBeInTheDocument();

    expect(within(contents()).getByText('Root Dashboard')).toBeInTheDocument();

    expect(within(tree()).getByRole('link', { name: 'Root Display' })).toHaveAttribute('aria-current', 'page');
  });

  it('renders the selected nested folder and its immediate contents', () => {
    renderBrowser(`${ROOT_URL}/deep`);

    expect(screen.getByRole('heading', { name: 'deep' })).toBeInTheDocument();

    expect(within(contents()).getByText('Deep Dashboard')).toBeInTheDocument();

    expect(within(contents()).getByRole('link', { name: 'inner' })).toBeInTheDocument();

    expect(within(tree()).getByRole('link', { name: 'deep' })).toHaveAttribute('aria-current', 'page');
  });

  it('automatically expands the active folder path', () => {
    renderBrowser(`${ROOT_URL}/deep/inner`);

    expect(within(tree()).getByRole('link', { name: 'inner' })).toBeInTheDocument();

    expect(expansionButton('deep', 'Collapse')).toHaveAttribute('aria-expanded', 'true');

    expect(within(tree()).getByRole('link', { name: 'inner' })).toHaveAttribute('aria-current', 'page');
  });

  it('collapses automatically expanded branches after navigation', async () => {
    renderBrowser(`${ROOT_URL}/deep`);

    expect(within(tree()).getByRole('link', { name: 'inner' })).toBeInTheDocument();

    await userEvent.click(within(tree()).getByRole('link', { name: 'shallow' }));

    expect(screen.getByTestId('pathname')).toHaveTextContent(`${ROOT_URL}/shallow`);

    expect(within(tree()).queryByRole('link', { name: 'inner' })).not.toBeInTheDocument();

    expect(within(tree()).getByRole('link', { name: 'SRE / Ops' })).toBeInTheDocument();
  });

  it('preserves manually expanded branches across navigation', async () => {
    renderBrowser();

    await userEvent.click(expansionButton('deep', 'Expand'));

    expect(within(tree()).getByRole('link', { name: 'inner' })).toBeInTheDocument();

    await userEvent.click(within(tree()).getByRole('link', { name: 'shallow' }));

    // The branch remains expanded because the user opened it manually.
    expect(within(tree()).getByRole('link', { name: 'inner' })).toBeInTheDocument();

    expect(expansionButton('deep', 'Collapse')).toHaveAttribute('aria-expanded', 'true');
  });

  it('preserves manual collapse when the folder becomes active again', async () => {
    renderBrowser(`${ROOT_URL}/deep`);

    await userEvent.click(expansionButton('deep', 'Collapse'));

    expect(within(tree()).queryByRole('link', { name: 'inner' })).not.toBeInTheDocument();

    await userEvent.click(within(tree()).getByRole('link', { name: 'shallow' }));

    await userEvent.click(within(tree()).getByRole('link', { name: 'deep' }));

    expect(within(tree()).queryByRole('link', { name: 'inner' })).not.toBeInTheDocument();

    expect(expansionButton('deep', 'Expand')).toHaveAttribute('aria-expanded', 'false');
  });

  it('renders clickable parent breadcrumbs and the current folder', () => {
    renderBrowser(`${ROOT_URL}/deep/inner`);

    const breadcrumbs = screen.getByRole('navigation', {
      name: 'breadcrumb',
    });

    expect(within(breadcrumbs).getByRole('link', { name: 'Home' })).toHaveAttribute('href', '/');

    expect(within(breadcrumbs).getByRole('link', { name: 'myproject' })).toHaveAttribute('href', '/projects/myproject');

    expect(within(breadcrumbs).getByRole('link', { name: 'Root Display' })).toHaveAttribute('href', ROOT_URL);

    expect(within(breadcrumbs).getByRole('link', { name: 'deep' })).toHaveAttribute('href', `${ROOT_URL}/deep`);

    // The current folder is displayed as text, not another link.
    expect(within(breadcrumbs).getByText('inner')).toBeInTheDocument();

    expect(within(breadcrumbs).queryByRole('link', { name: 'inner' })).not.toBeInTheDocument();
  });

  it('preserves encoded slashes in folder navigation', async () => {
    renderBrowser(`${ROOT_URL}/shallow`);

    const specialLink = within(tree()).getByRole('link', {
      name: 'SRE / Ops',
    });

    expect(specialLink).toHaveAttribute('href', `${ROOT_URL}/shallow/SRE%20%2F%20Ops`);

    await userEvent.click(specialLink);

    expect(screen.getByTestId('pathname')).toHaveTextContent(`${ROOT_URL}/shallow/SRE%20%2F%20Ops`);

    expect(screen.getByRole('heading', { name: 'SRE / Ops' })).toBeInTheDocument();

    expect(within(contents()).getByText('Special Dashboard')).toBeInTheDocument();
  });

  it('renders no contents for a folder without children', () => {
    renderBrowser(`${ROOT_URL}/deep/inner`);

    expect(contents()).toBeEmptyDOMElement();
  });

  it('keeps the mobile folder tree collapsed by default and allows toggling', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: true,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));

    try {
      renderBrowser();

      const button = within(tree()).getByRole('button', { name: 'Folders' });

      expect(button).toHaveAttribute('aria-expanded', 'false');

      await userEvent.click(button);

      expect(button).toHaveAttribute('aria-expanded', 'true');

      await userEvent.click(button);

      expect(button).toHaveAttribute('aria-expanded', 'false');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('preserves project and root breadcrumbs for deeply nested folders', () => {
    const path: FolderItem[] = Array.from({ length: 9 }, (_, index) => ({
      kind: 'Folder',
      name: `Level ${index + 1}`,
      items: [],
    }));

    render(
      <QueryClientProvider
        client={
          new QueryClient({
            defaultOptions: { queries: { enabled: false } },
          })
        }
      >
        <MemoryRouter>
          <FolderBrowser folder={folder} projectName="myproject" resolvedPath={{ path }} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const breadcrumbs = within(screen.getByRole('navigation', { name: 'breadcrumb' }));

    expect(breadcrumbs.getByRole('link', { name: 'Home' })).toBeVisible();
    expect(breadcrumbs.getByRole('link', { name: 'myproject' })).toBeVisible();
    expect(breadcrumbs.getByRole('link', { name: 'Root Display' })).toBeVisible();
    expect(breadcrumbs.getByRole('link', { name: 'Level 8' })).toBeVisible();
    expect(breadcrumbs.getByText('Level 9')).toBeVisible();
    expect(breadcrumbs.queryByRole('link', { name: 'Level 4' })).not.toBeInTheDocument();
  });
});
