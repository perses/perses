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

import { ThemeProvider } from '@mui/material';
import type { Theme } from '@mui/material/styles';
import { getTheme } from '@perses-dev/components';
import { fireEvent, render, screen } from '@testing-library/react';
import type { ReactElement } from 'react';
import { vi } from 'vitest';

import { tagColor } from '../utils/tagColor';
import { TagChip } from './TagChip';

function renderChip(ui: ReactElement, mode: 'light' | 'dark' = 'light'): ReturnType<typeof render> {
  return render(<ThemeProvider theme={getTheme(mode)}>{ui}</ThemeProvider>);
}

function chipOf(label: string): HTMLElement {
  const root = screen.getByText(label).closest('.MuiChip-root');
  if (!(root instanceof HTMLElement)) {
    throw new Error(`missing chip for ${label}`);
  }
  return root;
}

function expectColors(label: string, theme: Theme): void {
  const background = tagColor(label);
  expect(chipOf(label)).toHaveStyle({
    backgroundColor: background,
    color: theme.palette.getContrastText(background),
  });
}

describe('TagChip', () => {
  it('renders the supplied tag label', () => {
    renderChip(<TagChip label="fleet" />);
    expect(screen.getByText('fleet')).toBeInTheDocument();
  });

  it.each(['light', 'dark'] as const)('applies the hashed background and the %s theme contrast color', (mode) => {
    renderChip(<TagChip label="fleet" />, mode);
    expectColors('fleet', getTheme(mode));
  });

  it('keeps a caller style object, including a search highlight', () => {
    renderChip(<TagChip label="fleet" sx={{ backgroundColor: 'rgb(255, 243, 205)', color: 'rgb(102, 60, 0)' }} />);
    expect(chipOf('fleet')).toHaveStyle({ backgroundColor: 'rgb(255, 243, 205)', color: 'rgb(102, 60, 0)' });
  });

  it('keeps a caller style array', () => {
    renderChip(<TagChip label="fleet" sx={[{ cursor: 'pointer' }, { fontWeight: 700 }]} />);
    expect(chipOf('fleet')).toHaveStyle({ cursor: 'pointer', fontWeight: 700 });
  });

  it('calls onDelete from the icon and from Backspace or Delete', () => {
    const onDelete = vi.fn();
    renderChip(<TagChip label="fleet" onDelete={onDelete} />);
    fireEvent.click(screen.getByTestId('CancelIcon'));
    fireEvent.keyUp(chipOf('fleet'), { key: 'Backspace' });
    fireEvent.keyUp(chipOf('fleet'), { key: 'Delete' });
    expect(onDelete).toHaveBeenCalledTimes(3);
  });

  it('renders no delete icon without onDelete', () => {
    renderChip(<TagChip label="fleet" />);
    expect(screen.queryByTestId('CancelIcon')).not.toBeInTheDocument();
  });
});
