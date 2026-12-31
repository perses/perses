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
import { act, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { FolderContents } from './FolderContents';
import { renderWithoutRipple as render } from './folderTestUtil';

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

const makeDashboards = (count: number): FolderItem[] =>
  Array.from({ length: count }, (_, index) => makeDashboard(`dashboard-${String(index).padStart(3, '0')}`));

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
      <MemoryRouter initialEntries={[ROOT_URL]}>
        <FolderContents items={items} projectName={projectName} rootFolder={rootFolder} folderPath={folderPath} />
        <LocationIndicator />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

interface ViewportMock {
  setViewport: (next: { innerHeight?: number; listTop?: number }) => void;
  restore: () => void;
}

function mockListViewport({ innerHeight, listTop }: { innerHeight: number; listTop: number }): ViewportMock {
  const originalInnerHeight = Object.getOwnPropertyDescriptor(window, 'innerHeight');
  const originalGetBoundingClientRect = Element.prototype.getBoundingClientRect;

  let currentTop = listTop;

  Object.defineProperty(window, 'innerHeight', {
    configurable: true,
    writable: true,
    value: innerHeight,
  });

  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element): DOMRect {
    if (this instanceof HTMLElement && this.getAttribute('aria-label') === 'Folder contents') {
      return new DOMRect(0, currentTop, 800, 0);
    }
    return originalGetBoundingClientRect.call(this);
  });

  return {
    setViewport: (next) => {
      if (next.innerHeight !== undefined) {
        Object.defineProperty(window, 'innerHeight', {
          configurable: true,
          writable: true,
          value: next.innerHeight,
        });
      }
      if (next.listTop !== undefined) {
        currentTop = next.listTop;
      }
    },
    restore: () => {
      if (originalInnerHeight) {
        Object.defineProperty(window, 'innerHeight', originalInnerHeight);
      }
      vi.restoreAllMocks();
    },
  };
}

describe('FolderContents', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
  });

  it('renders immediate folders and dashboards', () => {
    renderContents();

    expect(screen.getByRole('list', { name: 'Folder contents' })).toBeInTheDocument();
    expect(screen.getAllByRole('listitem')).toHaveLength(2);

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

    expect(screen.queryByRole('list', { name: 'Folder contents' })).not.toBeInTheDocument();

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
    vi.useFakeTimers();

    try {
      renderContents({ items: [makeFolder('Monitoring')] });

      const link = screen.getByRole('link', { name: 'Monitoring' });
      const label = screen.getByText('Monitoring');

      Object.defineProperties(label, {
        scrollWidth: { configurable: true, value: 80 },
        clientWidth: { configurable: true, value: 100 },
      });

      await userEvent.hover(link);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(200);
      });

      expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('FolderContents virtualization', () => {
  let viewport: ViewportMock | undefined;

  afterEach(() => {
    viewport?.restore();
    viewport = undefined;
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('does not virtualize a folder with 99 items', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(99) });

    const list = screen.getByRole('list', { name: 'Folder contents' });
    const rows = screen.getAllByRole('listitem');

    expect(rows).toHaveLength(99);
    expect(list.style.paddingTop).toBe('');
    expect(list.style.paddingBottom).toBe('');
    expect(rows[0]).not.toHaveAttribute('aria-setsize');
    expect(rows[0]).not.toHaveAttribute('aria-posinset');
  });

  it('virtualizes a folder with 100 items at the threshold boundary', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(100) });

    const list = screen.getByRole('list', { name: 'Folder contents' });
    const rows = screen.getAllByRole('listitem');

    // 10 visible rows (440 / 44) + 10 bottom overscan rows
    expect(rows).toHaveLength(20);
    expect(rows[0]).toHaveAttribute('aria-setsize', '100');
    expect(rows[0]).toHaveAttribute('aria-posinset', '1');
    expect(rows[19]).toHaveAttribute('aria-posinset', '20');
    expect(list).toHaveStyle({ paddingTop: '0px', paddingBottom: '3520px' });
  });

  it('mounts only the visible slice plus overscan for a large folder', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(500) });

    const list = screen.getByRole('list', { name: 'Folder contents' });
    const rows = screen.getAllByRole('listitem');

    expect(rows).toHaveLength(20);
    expect(rows[0]).toHaveAttribute('aria-setsize', '500');
    expect(rows[0]).toHaveAttribute('aria-posinset', '1');
    expect(screen.getByRole('link', { name: 'dashboard-000' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'dashboard-499' })).not.toBeInTheDocument();
    expect(list).toHaveStyle({ paddingTop: '0px', paddingBottom: '21120px' });
  });

  it('shifts the rendered slice and spacers when scrolling', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(500) });

    const list = screen.getByRole('list', { name: 'Folder contents' });

    await act(async () => {
      viewport?.setViewport({ listTop: -4400 });
      window.dispatchEvent(new Event('scroll'));
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });

    const rows = screen.getAllByRole('listitem');
    // Visible: rows 100..109; overscan: 10 above (90..99) + 10 below (110..119)
    expect(rows).toHaveLength(30);
    expect(rows[0]).toHaveAttribute('aria-setsize', '500');
    expect(rows[0]).toHaveAttribute('aria-posinset', '91');
    expect(rows[29]).toHaveAttribute('aria-posinset', '120');
    expect(screen.queryByRole('link', { name: 'dashboard-000' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'dashboard-090' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'dashboard-119' })).toBeInTheDocument();
    expect(list).toHaveStyle({ paddingTop: '3960px', paddingBottom: '16720px' });
  });

  it('updates the visible window when the viewport is resized', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(500) });

    const list = screen.getByRole('list', { name: 'Folder contents' });
    expect(screen.getAllByRole('listitem')).toHaveLength(20);

    await act(async () => {
      viewport?.setViewport({ innerHeight: 880 });
      window.dispatchEvent(new Event('resize'));
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });

    // 20 visible rows (880 / 44) + 10 bottom overscan rows
    expect(screen.getAllByRole('listitem')).toHaveLength(30);
    expect(screen.getByRole('link', { name: 'dashboard-029' })).toBeInTheDocument();
    expect(list).toHaveStyle({ paddingTop: '0px', paddingBottom: '20680px' });
  });

  it('clamps indices safely when the list is completely outside the viewport', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    renderContents({ items: makeDashboards(500) });

    const list = screen.getByRole('list', { name: 'Folder contents' });

    await act(async () => {
      viewport?.setViewport({ listTop: -30000 });
      window.dispatchEvent(new Event('scroll'));
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });

    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    expect(list).toHaveStyle({ paddingTop: '22000px', paddingBottom: '0px' });

    await act(async () => {
      viewport?.setViewport({ listTop: 5000 });
      window.dispatchEvent(new Event('scroll'));
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });

    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    expect(list).toHaveStyle({ paddingTop: '0px', paddingBottom: '22000px' });
  });

  it('mounts and focuses the first row when tabbing forward into a list below the viewport', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 5000 });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, enabled: false },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <button type="button">Before list</button>
          <FolderContents items={makeDashboards(500)} projectName="myproject" rootFolder="root" folderPath={[]} />
          <button type="button">After list</button>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    const list = screen.getByRole('list', { name: 'Folder contents' });
    expect(list).toHaveAttribute('tabindex', '0');

    const beforeButton = screen.getByRole('button', { name: 'Before list' });
    beforeButton.focus();

    await userEvent.tab();

    const firstLink = screen.getByRole('link', { name: 'dashboard-000' });
    expect(firstLink).toHaveFocus();
    expect(list).not.toHaveAttribute('tabindex');
  });

  it('mounts and focuses the last row when shift-tabbing backward into a list above the viewport', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: -30000 });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, enabled: false },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <button type="button">Before list</button>
          <FolderContents items={makeDashboards(500)} projectName="myproject" rootFolder="root" folderPath={[]} />
          <button type="button">After list</button>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    const list = screen.getByRole('list', { name: 'Folder contents' });
    expect(list).toHaveAttribute('tabindex', '0');

    const afterButton = screen.getByRole('button', { name: 'After list' });
    afterButton.focus();

    await userEvent.tab({ shift: true });

    const lastLink = screen.getByRole('link', { name: 'dashboard-499' });
    expect(lastLink).toHaveFocus();
    expect(list).not.toHaveAttribute('tabindex');
  });

  it('clamps spacers and recovers when navigating to a smaller virtualized folder', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: -17600 });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, enabled: false },
      },
    });

    const { rerender } = render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <FolderContents items={makeDashboards(500)} projectName="myproject" rootFolder="root" folderPath={[]} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const list = screen.getByRole('list', { name: 'Folder contents' });
    expect(screen.getByRole('link', { name: 'dashboard-400' })).toBeInTheDocument();
    expect(list).toHaveStyle({ paddingTop: '17160px', paddingBottom: '3520px' });

    viewport.setViewport({ listTop: 0 });
    rerender(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <FolderContents items={makeDashboards(120)} projectName="myproject" rootFolder="root" folderPath={['sub']} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const updatedList = screen.getByRole('list', { name: 'Folder contents' });
    const rows = screen.getAllByRole('listitem');
    expect(rows).toHaveLength(20);
    expect(rows[0]).toHaveAttribute('aria-setsize', '120');
    expect(rows[0]).toHaveAttribute('aria-posinset', '1');
    expect(updatedList).toHaveStyle({ paddingTop: '0px', paddingBottom: '4400px' });
  });

  it('updates the visible range and spacers when navigating between folders with the same item count', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: -4400 });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, enabled: false },
      },
    });

    const { rerender } = render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <FolderContents items={makeDashboards(200)} projectName="myproject" rootFolder="root" folderPath={['a']} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const list = screen.getByRole('list', { name: 'Folder contents' });
    expect(screen.getAllByRole('listitem')).toHaveLength(30);
    expect(screen.getByRole('link', { name: 'dashboard-090' })).toBeInTheDocument();
    expect(list).toHaveStyle({ paddingTop: '3960px', paddingBottom: '3520px' });

    viewport.setViewport({ listTop: 0 });
    rerender(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[ROOT_URL]}>
          <FolderContents items={makeDashboards(200)} projectName="myproject" rootFolder="root" folderPath={['b']} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const rows = screen.getAllByRole('listitem');
    const updatedList = screen.getByRole('list', { name: 'Folder contents' });
    expect(rows).toHaveLength(20);
    expect(rows[0]).toHaveAttribute('aria-setsize', '200');
    expect(rows[0]).toHaveAttribute('aria-posinset', '1');
    expect(screen.queryByRole('link', { name: 'dashboard-090' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'dashboard-000' })).toBeInTheDocument();
    expect(updatedList).toHaveStyle({ paddingTop: '0px', paddingBottom: '7920px' });
  });

  it('keeps duplicate sibling keys stable without console warnings when virtualized', async () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });
    const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    const items = [makeFolder('shared'), makeFolder('shared'), ...makeDashboards(118)];

    renderContents({ items });

    expect(screen.getAllByRole('link', { name: 'shared' })).toHaveLength(2);
    expect(consoleSpy.mock.calls.some((args) => args.join(' ').includes('same key'))).toBe(false);

    await act(async () => {
      viewport?.setViewport({ listTop: -440 });
      window.dispatchEvent(new Event('scroll'));
      await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });

    expect(screen.getAllByRole('link', { name: 'shared' })).toHaveLength(2);
    expect(consoleSpy.mock.calls.some((args) => args.join(' ').includes('same key'))).toBe(false);
  });

  it('cleans up listeners, ResizeObserver, and pending animation frames on unmount', () => {
    viewport = mockListViewport({ innerHeight: 440, listTop: 0 });

    const disconnectSpy = vi.fn();
    const observeSpy = vi.fn();
    class MockResizeObserver implements ResizeObserver {
      observe = observeSpy;
      unobserve = vi.fn();
      disconnect = disconnectSpy;
    }
    vi.stubGlobal('ResizeObserver', MockResizeObserver);

    const addListenerSpy = vi.spyOn(window, 'addEventListener');
    const removeListenerSpy = vi.spyOn(window, 'removeEventListener');
    const rafSpy = vi.spyOn(window, 'requestAnimationFrame').mockReturnValue(42);
    const cancelRafSpy = vi.spyOn(window, 'cancelAnimationFrame');

    const { unmount } = renderContents({ items: makeDashboards(200) });

    expect(observeSpy).toHaveBeenCalledWith(document.body);

    const scrollCall = addListenerSpy.mock.calls.find(([event]) => event === 'scroll');
    const resizeCall = addListenerSpy.mock.calls.find(([event]) => event === 'resize');
    expect(scrollCall).toBeDefined();
    expect(resizeCall).toBeDefined();

    window.dispatchEvent(new Event('scroll'));
    expect(rafSpy).toHaveBeenCalled();

    unmount();

    expect(removeListenerSpy).toHaveBeenCalledWith('scroll', scrollCall?.[1]);
    expect(removeListenerSpy).toHaveBeenCalledWith('resize', resizeCall?.[1]);
    expect(disconnectSpy).toHaveBeenCalledTimes(1);
    expect(cancelRafSpy).toHaveBeenCalledWith(42);
  });
});
