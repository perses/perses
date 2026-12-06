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

import { CssBaseline, GlobalStyles, ThemeProvider, useMediaQuery } from '@mui/material';
import type { Theme } from '@mui/material';
import type { PersesChartsTheme } from '@perses-dev/components';
import { ChartsProvider, generateChartsTheme, getTheme, useLocalStorage } from '@perses-dev/components';
import { ComponentsProvider, ThemeModeProvider } from '@perses-dev/components/next';
import { defaultComponents, defaultIcons } from '@perses-dev/components/next/primitives/defaults';
import { TOGGLE_THEME_EVENT } from '@perses-dev/dashboards';
import type { ReactElement } from 'react';
import React, { createContext, useContext, useEffect, useMemo } from 'react';

import { useConfig } from '../model/config-client';
import '@perses-dev/design-tokens/css';
import '@perses-dev/components/next/css';

// app specific echarts option overrides, empty since perses uses default
// https://apache.github.io/echarts-handbook/en/concepts/style/#theme
const ECHARTS_THEME_OVERRIDES = {};

/**
 * Bridge while MUI and the `next` components coexist: the `--perses-*` semantic tokens take the app's MUI palette so
 * both paths look the same. Keyed on `data-perses-mode` because portaled popups carry the attribute themselves.
 * Delete together with the MUI theme once the migration is complete.
 */
const persesTokenBridge = (theme: Theme): Record<string, Record<string, string>> => ({
  [`[data-perses-mode='${theme.palette.mode}']`]: {
    '--perses-bg-default': theme.palette.background.default,
    '--perses-bg-surface': theme.palette.background.paper,
    '--perses-bg-overlay': theme.palette.background.paper,
    '--perses-border-default': theme.palette.divider,
    '--perses-focus-ring-color': theme.palette.primary.main,
    '--perses-text-primary': theme.palette.text.primary,
    '--perses-text-secondary': theme.palette.text.secondary,
  },
});

// Also read by loader-theme.js to apply the theme to the loading screen, keep them in sync.
const DARK_MODE_PREFERENCE_KEY = 'PERSES_ENABLE_DARK_MODE';

interface DarkModeContext {
  isDarkModeEnabled: boolean;
  setDarkMode: (pref: boolean) => void;
}

export const DarkModeContext = createContext<DarkModeContext | undefined>(undefined);

/**
 * Acts as theme provider for MUI and the `@perses-dev/components/next` primitives, and allows switching to dark mode.
 */
export function DarkModeContextProvider(props: { children: React.ReactNode }): ReactElement {
  const browserPrefersDarkMode = useMediaQuery('(prefers-color-scheme: dark)');
  const { data: config } = useConfig();
  const configuredTheme = config?.frontend.default_user_preferences?.theme;
  const defaultDarkMode = configuredTheme ? configuredTheme === 'dark' : browserPrefersDarkMode;

  const [storedDarkMode, setDarkMode] = useLocalStorage<boolean | null>(DARK_MODE_PREFERENCE_KEY, null);
  const isDarkModeEnabled = storedDarkMode ?? defaultDarkMode;

  useEffect(() => {
    const handleToggleTheme = (): void => {
      setDarkMode(!isDarkModeEnabled);
    };

    window.addEventListener(TOGGLE_THEME_EVENT, handleToggleTheme);
    return (): void => {
      window.removeEventListener(TOGGLE_THEME_EVENT, handleToggleTheme);
    };
  }, [isDarkModeEnabled, setDarkMode]);

  // store the dark mode preference in local storage
  const darkModeContext: DarkModeContext = useMemo(
    () => ({
      isDarkModeEnabled,
      setDarkMode,
    }),
    [isDarkModeEnabled, setDarkMode],
  );

  const theme = useMemo(() => getTheme(isDarkModeEnabled ? 'dark' : 'light'), [isDarkModeEnabled]);
  const chartsTheme: PersesChartsTheme = useMemo(() => {
    return generateChartsTheme(theme, { echartsTheme: ECHARTS_THEME_OVERRIDES });
  }, [theme]);

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline enableColorScheme={true} />
      <GlobalStyles styles={persesTokenBridge} />
      <ChartsProvider chartsTheme={chartsTheme} enablePinning={true}>
        <ThemeModeProvider mode={isDarkModeEnabled ? 'dark' : 'light'}>
          <ComponentsProvider components={defaultComponents} icons={defaultIcons}>
            <DarkModeContext.Provider value={darkModeContext}>{props.children}</DarkModeContext.Provider>
          </ComponentsProvider>
        </ThemeModeProvider>
      </ChartsProvider>
    </ThemeProvider>
  );
}

export function useDarkMode(): DarkModeContext {
  const ctx = useContext(DarkModeContext);
  if (ctx === undefined) {
    throw new Error('No DarkModeContext found. Did you forget a Provider?');
  }
  return ctx;
}
