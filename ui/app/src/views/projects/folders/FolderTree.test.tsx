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
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { describe, expect, it, vi, afterEach } from 'vitest';

import { renderWithoutRipple as render } from './folderTestUtil';
import { FolderTree } from './FolderTree';
import type { ResolvedPath } from './model';

const ROOT_URL = '/projects/myproject/folders/root';

const monitoring: FolderItem = {
  kind: 'Folder',
  name: 'monitoring',
  items: [{ kind: 'Dashboard', name: 'Monitor Dashboard' }],
};

const deep: FolderItem = {
  kind: 'Folder',
  name: 'deep',
  items: [monitoring, { kind: 'Dashboard', name: 'Deep Dashboard' }],
};

const special: FolderItem = {
  kind: 'Folder',
  name: 'SRE / Ops',
  items: [],
};

const shallow: FolderItem = {
  kind: 'Folder',
  name: 'shallow',
  items: [special],
};

const rootFolder = {
  metadata: {
    name: 'root',
    project: 'myproject',
  },
  spec: {
    display: { name: 'Root Display' },
    items: [deep, shallow, { kind: 'Folder', name: 'empty', items: [] }, { kind: 'Dashboard', name: 'Root Dashboard' }],
  },
} as FolderResource;

interface TreeHarnessProps {
  folder?: FolderResource;
  targetPath?: ResolvedPath;
  expandedPaths?: ReadonlySet<string>;
  toggleFolder?: (url: string) => void;
}

const noop = (): void => undefined;

function Pathname(): ReactElement {
  const { pathname } = useLocation();

  return <span data-testid="pathname">{pathname}</span>;
}

function TreeHarness({ folder, targetPath, expandedPaths, toggleFolder }: TreeHarnessProps): ReactElement {
  return (
    <>
      <FolderTree
        folder={folder ?? rootFolder}
        projectName="myproject"
        targetPath={targetPath}
        isPathExpanded={(url) => expandedPaths?.has(url) ?? false}
        toggleFolder={toggleFolder ?? noop}
      />
      <Pathname />
    </>
  );
}

function renderTree(props: TreeHarnessProps = {}, path = ROOT_URL): ReturnType<typeof render> {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <TreeHarness {...props} />
    </MemoryRouter>,
  );
}

const view = (expandedPaths: ReadonlySet<string>): ReactElement => (
  <MemoryRouter>
    <TreeHarness expandedPaths={expandedPaths} />
  </MemoryRouter>
);

describe('FolderTree', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('does not render empty lists for expanded leaf folders', () => {
    renderTree({
      expandedPaths: new Set([ROOT_URL + '/deep', ROOT_URL + '/deep/monitoring', ROOT_URL + '/empty']),
    });

    expect(screen.getAllByRole('list')).toHaveLength(3);
    expect(screen.getByRole('link', { name: 'monitoring' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'empty' })).toBeInTheDocument();
  });

  it('renders sibling folders in alphabetical order', () => {
    renderTree();

    const names = screen.getAllByRole('link').map((link) => link.textContent);

    expect(names).toEqual(['Root Display', 'deep', 'empty', 'shallow']);
  });

  it('renders the root and immediate folders', () => {
    renderTree();

    expect(screen.getByRole('link', { name: 'Root Display' })).toHaveAttribute('href', ROOT_URL);

    expect(screen.getByRole('link', { name: 'deep' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'shallow' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'empty' })).toBeInTheDocument();
  });

  it('does not render dashboards in the sidebar', () => {
    renderTree({
      expandedPaths: new Set([`${ROOT_URL}/deep`, `${ROOT_URL}/shallow`]),
    });

    expect(screen.queryByText('Root Dashboard')).not.toBeInTheDocument();
    expect(screen.queryByText('Deep Dashboard')).not.toBeInTheDocument();
    expect(screen.queryByText('Monitor Dashboard')).not.toBeInTheDocument();
  });

  it('hides descendants of collapsed folders', () => {
    renderTree();

    expect(screen.queryByRole('link', { name: 'monitoring' })).not.toBeInTheDocument();

    expect(screen.queryByRole('link', { name: 'SRE / Ops' })).not.toBeInTheDocument();
  });

  it('renders descendants of expanded folders', () => {
    renderTree({
      expandedPaths: new Set([`${ROOT_URL}/deep`, `${ROOT_URL}/shallow`]),
    });

    expect(screen.getByRole('link', { name: 'monitoring' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'SRE / Ops' })).toBeInTheDocument();
  });

  it('marks the root as selected when viewing the root', () => {
    renderTree();

    const root = screen.getByRole('link', {
      name: 'Root Display',
    });

    expect(root).toHaveAttribute('aria-current', 'page');

    expect(screen.getByRole('link', { name: 'deep' })).not.toHaveAttribute('aria-current');
  });

  it('marks only the active nested folder as selected', () => {
    renderTree({
      targetPath: { path: [deep, monitoring] },
      expandedPaths: new Set([`${ROOT_URL}/deep`]),
    });

    const selected = screen.getByRole('link', {
      name: 'monitoring',
    });

    expect(selected).toHaveAttribute('aria-current', 'page');

    expect(screen.getByRole('link', { name: 'deep' })).not.toHaveAttribute('aria-current');

    expect(screen.getByRole('link', { name: 'Root Display' })).not.toHaveAttribute('aria-current');

    const currentLinks = screen.getAllByRole('link').filter((link) => link.getAttribute('aria-current') === 'page');

    expect(currentLinks).toHaveLength(1);
  });

  it('exposes the collapsed state through aria-expanded', () => {
    renderTree();

    const button = screen.getByRole('button', { name: 'Expand deep' });

    expect(button).toHaveAttribute('aria-expanded', 'false');
  });

  it('exposes the expanded state through aria-expanded', () => {
    renderTree({
      expandedPaths: new Set([`${ROOT_URL}/deep`]),
    });

    const button = screen.getByRole('button', { name: 'Collapse deep' });

    expect(button).toHaveAttribute('aria-expanded', 'true');
  });

  it('delegates expansion to the parent', async () => {
    const toggleFolder = vi.fn();

    renderTree({ toggleFolder });

    const button = screen.getByRole('button', { name: 'Expand deep' });

    await userEvent.click(button);

    expect(toggleFolder).toHaveBeenCalledExactlyOnceWith(`${ROOT_URL}/deep`);

    // Expansion is controlled by the parent.
    expect(screen.queryByRole('link', { name: 'monitoring' })).not.toBeInTheDocument();
  });

  it('updates when the parent changes expansion state', () => {
    const toggleFolder = vi.fn();

    const viewWithToggle = (expandedPaths: ReadonlySet<string>): ReactElement => (
      <MemoryRouter>
        <TreeHarness expandedPaths={expandedPaths} toggleFolder={toggleFolder} />
      </MemoryRouter>
    );

    const { rerender } = render(viewWithToggle(new Set()));

    expect(screen.queryByRole('link', { name: 'monitoring' })).not.toBeInTheDocument();

    rerender(viewWithToggle(new Set([`${ROOT_URL}/deep`])));

    expect(screen.getByRole('link', { name: 'monitoring' })).toBeInTheDocument();

    rerender(viewWithToggle(new Set()));

    expect(screen.queryByRole('link', { name: 'monitoring' })).not.toBeInTheDocument();
  });

  it('does not navigate when clicking an expansion button', async () => {
    const toggleFolder = vi.fn();

    renderTree({ toggleFolder });

    await userEvent.click(screen.getByRole('button', { name: 'Expand deep' }));

    expect(toggleFolder).toHaveBeenCalledWith(`${ROOT_URL}/deep`);

    expect(screen.getByTestId('pathname')).toHaveTextContent(ROOT_URL);
  });

  it('navigates without toggling when clicking a folder link', async () => {
    const toggleFolder = vi.fn();

    renderTree({ toggleFolder });

    await userEvent.click(screen.getByRole('link', { name: 'deep' }));

    expect(screen.getByTestId('pathname')).toHaveTextContent(`${ROOT_URL}/deep`);

    expect(toggleFolder).not.toHaveBeenCalled();
  });

  it('does not render chevrons for folders without subfolders', () => {
    renderTree({
      expandedPaths: new Set([`${ROOT_URL}/deep`]),
    });

    expect(screen.queryByRole('button', { name: /^(Expand|Collapse) empty$/ })).not.toBeInTheDocument();

    // Monitoring contains dashboards but no child folders.
    expect(screen.queryByRole('button', { name: /^(Expand|Collapse) monitoring$/ })).not.toBeInTheDocument();

    expect(screen.getByRole('button', { name: 'Collapse deep' })).toBeInTheDocument();
  });

  it('keeps sibling expansion states independent', () => {
    const { rerender } = render(view(new Set([`${ROOT_URL}/deep`, `${ROOT_URL}/shallow`])));

    expect(screen.getByRole('link', { name: 'monitoring' })).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'SRE / Ops' })).toBeInTheDocument();

    rerender(view(new Set([`${ROOT_URL}/shallow`])));

    expect(screen.queryByRole('link', { name: 'monitoring' })).not.toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'SRE / Ops' })).toBeInTheDocument();
  });

  it('correctly encodes slashes inside folder names', async () => {
    renderTree({
      expandedPaths: new Set([`${ROOT_URL}/shallow`]),
    });

    const link = screen.getByRole('link', {
      name: 'SRE / Ops',
    });

    expect(link).toHaveAttribute('href', `${ROOT_URL}/shallow/SRE%20%2F%20Ops`);

    await userEvent.click(link);

    expect(screen.getByTestId('pathname')).toHaveTextContent(`${ROOT_URL}/shallow/SRE%20%2F%20Ops`);
  });

  it('distinguishes identical folder names under different parents', () => {
    const alphaShared: FolderItem = {
      kind: 'Folder',
      name: 'shared',
      items: [],
    };

    const betaShared: FolderItem = {
      kind: 'Folder',
      name: 'shared',
      items: [],
    };

    const alpha: FolderItem = {
      kind: 'Folder',
      name: 'alpha',
      items: [alphaShared],
    };

    const beta: FolderItem = {
      kind: 'Folder',
      name: 'beta',
      items: [betaShared],
    };

    const customFolder = {
      ...rootFolder,
      spec: {
        items: [alpha, beta],
      },
    } as FolderResource;

    renderTree({
      folder: customFolder,
      expandedPaths: new Set([`${ROOT_URL}/alpha`, `${ROOT_URL}/beta`]),
    });

    const links = screen.getAllByRole('link', {
      name: 'shared',
    });

    expect(links).toHaveLength(2);

    expect(links[0]).toHaveAttribute('href', `${ROOT_URL}/alpha/shared`);

    expect(links[1]).toHaveAttribute('href', `${ROOT_URL}/beta/shared`);
  });

  it('falls back to the metadata name when no display name exists', () => {
    const customFolder = {
      ...rootFolder,
      spec: {
        items: [],
      },
    } as FolderResource;

    renderTree({ folder: customFolder });

    expect(screen.getByRole('link', { name: 'root' })).toHaveAttribute('href', ROOT_URL);
  });

  it('renders an empty tree when the root contains no items', () => {
    const customFolder = {
      ...rootFolder,
      spec: {
        ...rootFolder.spec,
        items: [],
      },
    } as FolderResource;

    renderTree({ folder: customFolder });

    expect(screen.getAllByRole('list')).toHaveLength(1);

    expect(screen.getAllByRole('link')).toHaveLength(1);

    expect(screen.getByRole('link', { name: 'Root Display' })).toHaveAttribute('aria-current', 'page');
  });

  it('provides a tooltip for long folder names', async () => {
    const longName = 'Production Monitoring And Infrastructure Dashboards';

    const customFolder = {
      ...rootFolder,
      spec: {
        items: [{ kind: 'Folder', name: longName, items: [] }],
      },
    } as FolderResource;

    renderTree({ folder: customFolder });

    const link = screen.getByRole('link', { name: longName });

    const label = screen.getByText(longName);
    Object.defineProperties(label, {
      scrollWidth: { configurable: true, value: 300 },
      clientWidth: { configurable: true, value: 100 },
    });

    await userEvent.hover(link);

    expect(await screen.findByRole('tooltip')).toHaveTextContent(longName);
  });

  it('renders duplicate sibling names without key warnings', () => {
    const consoleSpy = vi.spyOn(console, 'error');

    const folder: FolderResource = {
      ...rootFolder,
      spec: {
        ...rootFolder.spec,
        items: [
          { kind: 'Folder', name: 'Archive', items: [] },
          { kind: 'Folder', name: 'Archive', items: [] },
        ],
      },
    };

    try {
      renderTree({ folder });

      expect(screen.getAllByRole('link', { name: 'Archive' })).toHaveLength(2);

      expect(consoleSpy.mock.calls.some((args) => args.join(' ').includes('same key'))).toBe(false);
    } finally {
      consoleSpy.mockRestore();
    }
  });

  it('scrolls the navigation pane to reveal the selected folder', async () => {
    render(
      <MemoryRouter>
        <nav aria-label="Folders">
          <TreeHarness targetPath={{ path: [deep, monitoring] }} expandedPaths={new Set([`${ROOT_URL}/deep`])} />
        </nav>
      </MemoryRouter>,
    );

    const pane = screen.getByRole('navigation', { name: 'Folders' });
    const selected = screen.getByRole('link', { name: 'monitoring' });

    vi.spyOn(pane, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 280, 100));

    vi.spyOn(selected, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 120, 280, 30));

    await waitFor(() => {
      expect(pane.scrollTop).toBe(50);
    });
  });
});
