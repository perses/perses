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

import { ThemeProvider, createTheme } from '@mui/material/styles';
import '@testing-library/jest-dom/vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';

import type { NameCellProps } from './NameCell';
import { NameCell } from './NameCell';

const theme = createTheme();

function renderCell(props: NameCellProps): ReturnType<typeof render> {
  return render(
    <MemoryRouter>
      <ThemeProvider theme={theme}>
        <NameCell {...props} />
      </ThemeProvider>
    </MemoryRouter>,
  );
}

const noop = (): void => {};

describe('NameCell – Folder', () => {
  it('renders the root folder name as a link', () => {
    renderCell({
      kind: 'Folder',
      depth: 0,
      displayName: 'My Folder',
      project: 'p',
      name: 'my-folder',
      path: [],
      isOpen: false,
      onToggleExpanded: noop,
    });

    expect(screen.getByRole('link', { name: 'My Folder' })).toHaveAttribute('href', '/projects/p/folders/my-folder');
  });

  it('renders a nested folder link with encoded path segments', () => {
    renderCell({
      kind: 'Folder',
      depth: 2,
      displayName: '100% CPU',
      project: 'p',
      name: '100% CPU',
      path: ['root', 'SRE / Ops'],
      isOpen: false,
      onToggleExpanded: noop,
    });

    expect(screen.getByRole('link', { name: '100% CPU' })).toHaveAttribute(
      'href',
      '/projects/p/folders/root/SRE%20%2F%20Ops/100%25%20CPU',
    );
  });

  it('shows expand button with aria-expanded=false when closed', () => {
    renderCell({
      kind: 'Folder',
      depth: 0,
      displayName: 'F',
      project: 'p',
      name: 'f',
      isOpen: false,
      onToggleExpanded: noop,
      path: [],
    });
    const button = screen.getByRole('button', { name: 'expand folder' });
    expect(button).toHaveAttribute('aria-expanded', 'false');
  });

  it('shows collapse button with aria-expanded=true when open', () => {
    renderCell({
      kind: 'Folder',
      depth: 0,
      displayName: 'F',
      project: 'p',
      name: 'f',
      isOpen: true,
      onToggleExpanded: noop,
      path: [],
    });
    const button = screen.getByRole('button', { name: 'collapse folder' });
    expect(button).toHaveAttribute('aria-expanded', 'true');
  });

  it('calls onToggleExpanded when the button is clicked', () => {
    const onToggle = vi.fn();
    renderCell({
      kind: 'Folder',
      depth: 0,
      displayName: 'F',
      project: 'p',
      name: 'f',
      isOpen: false,
      onToggleExpanded: onToggle,
      path: [],
    });
    fireEvent.click(screen.getByRole('button', { name: 'expand folder' }));
    expect(onToggle).toHaveBeenCalledTimes(1);
  });

  it('applies left padding based on depth', () => {
    const { container } = renderCell({
      kind: 'Folder',
      depth: 2,
      displayName: 'F',
      project: 'p',
      name: 'f',
      isOpen: false,
      onToggleExpanded: noop,
      path: ['root', 'parent'],
    });
    const box = container.firstChild as HTMLElement;
    expect(box).toHaveStyle({ paddingLeft: '48px' });
  });
});

describe('NameCell – Dashboard', () => {
  it('renders the display name as a link', () => {
    renderCell({
      kind: 'Dashboard',
      depth: 0,
      displayName: 'My Dashboard',
      project: 'myproj',
      name: 'my-dash',
      isOpen: false,
      onToggleExpanded: noop,
      path: [],
    });
    const link = screen.getByRole('link', { name: 'My Dashboard' });
    expect(link).toBeInTheDocument();
    expect(link).toHaveAttribute('href', '/projects/myproj/dashboards/my-dash');
  });

  it('applies left padding with one extra depth level for the chevron offset', () => {
    const { container } = renderCell({
      kind: 'Dashboard',
      depth: 1,
      displayName: 'D',
      project: 'p',
      name: 'd',
      isOpen: false,
      onToggleExpanded: noop,
      path: [],
    });
    const box = container.firstChild as HTMLElement;
    expect(box).toHaveStyle({ paddingLeft: '48px' });
  });
});

describe('NameCell – NoItems', () => {
  it('renders "No Items" text', () => {
    renderCell({
      kind: 'NoItems',
      depth: 0,
      displayName: '',
      project: 'p',
      name: '__no_items__',
      isOpen: false,
      onToggleExpanded: noop,
      path: [],
    });
    expect(screen.getByText('No Items')).toBeInTheDocument();
  });

  it('applies left padding based on depth', () => {
    const { container } = renderCell({
      kind: 'NoItems',
      depth: 2,
      displayName: '',
      project: 'p',
      name: '__no_items__',
      isOpen: false,
      onToggleExpanded: noop,
      path: ['root', 'parent'],
    });
    const box = container.firstChild as HTMLElement;
    expect(box).toHaveStyle({ paddingLeft: '72px' });
  });
});
