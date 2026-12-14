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

import { useComponents } from '@perses-dev/components/next';
import { defaultComponents } from '@perses-dev/components/next/primitives/defaults';
import { render, screen } from '@testing-library/react';
import type { ReactElement, ReactNode } from 'react';
import type { Mock } from 'vitest';
import { vi } from 'vitest';

import { DarkModeContextProvider, useDarkMode } from './DarkMode';

let mockStoredDarkMode: boolean | null = null;
let mockServerTheme: 'light' | 'dark' | undefined;
let mockBrowserPrefersDarkMode = false;
let mockEnableNextComponents: boolean | undefined;

vi.mock('@mui/material', () => ({
  CssBaseline: (): null => null,
  ThemeProvider: (props: { children: ReactNode }): ReactNode => props.children,
  useMediaQuery: (): boolean => mockBrowserPrefersDarkMode,
}));

vi.mock('@perses-dev/components', () => ({
  ChartsProvider: (props: { children: ReactNode }): ReactNode => props.children,
  generateChartsTheme: (): Record<string, never> => ({}),
  getTheme: (): Record<string, never> => ({}),
  useLocalStorage: (): [boolean | null, Mock] => [mockStoredDarkMode, vi.fn()],
}));

vi.mock('@perses-dev/dashboards', () => ({
  TOGGLE_THEME_EVENT: 'toggle-theme',
}));

vi.mock('../model/config-client', () => ({
  useConfig: (): object => ({
    data: {
      frontend: {
        default_user_preferences: { theme: mockServerTheme },
        experimental: { enable_next_components: mockEnableNextComponents },
      },
    },
  }),
}));

function DarkModeConsumer(): ReactElement {
  const { isDarkModeEnabled } = useDarkMode();
  return <span>{isDarkModeEnabled ? 'dark' : 'light'}</span>;
}

function NextComponentsConsumer(): ReactElement {
  const { components } = useComponents();
  return <span data-testid="next">{components.Select === defaultComponents.Select ? 'default' : 'other'}</span>;
}

describe('DarkModeContextProvider', () => {
  beforeEach(() => {
    mockStoredDarkMode = null;
    mockServerTheme = undefined;
    mockBrowserPrefersDarkMode = false;
    mockEnableNextComponents = undefined;
  });

  it('uses the server default when no user preference is stored', () => {
    mockServerTheme = 'dark';
    render(
      <DarkModeContextProvider>
        <DarkModeConsumer />
      </DarkModeContextProvider>,
    );

    expect(screen.queryByText('dark')).not.toBeNull();
  });

  it('gives a stored user preference precedence over the server default', () => {
    mockServerTheme = 'dark';
    mockStoredDarkMode = false;
    render(
      <DarkModeContextProvider>
        <DarkModeConsumer />
      </DarkModeContextProvider>,
    );

    expect(screen.queryByText('light')).not.toBeNull();
  });

  it('uses the browser preference when neither user nor server preferences exist', () => {
    mockBrowserPrefersDarkMode = true;
    render(
      <DarkModeContextProvider>
        <DarkModeConsumer />
      </DarkModeContextProvider>,
    );

    expect(screen.queryByText('dark')).not.toBeNull();
  });

  it('mounts the next components provider and theme mode when the experimental flag is enabled', () => {
    mockStoredDarkMode = true;
    mockEnableNextComponents = true;
    render(
      <DarkModeContextProvider>
        <NextComponentsConsumer />
      </DarkModeContextProvider>,
    );

    const consumer = screen.getByTestId('next');
    expect(consumer).toHaveTextContent('default');
    expect(consumer.closest('[data-perses-mode]')).toHaveAttribute('data-perses-mode', 'dark');
  });

  it.each([false, undefined])(
    'does not mount the next components provider when the experimental flag is %s',
    (flag) => {
      mockEnableNextComponents = flag;
      vi.spyOn(console, 'error').mockImplementation(() => undefined);

      expect(() =>
        render(
          <DarkModeContextProvider>
            <NextComponentsConsumer />
          </DarkModeContextProvider>,
        ),
      ).toThrow('No ComponentsContext found');
    },
  );
});
