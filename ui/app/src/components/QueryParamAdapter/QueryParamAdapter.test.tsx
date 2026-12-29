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

import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactElement } from 'react';
import { createMemoryRouter, Outlet, RouterProvider, ScrollRestoration } from 'react-router-dom';
import { QueryParamProvider, StringParam, useQueryParam } from 'use-query-params';

import { QueryParamAdapter } from './QueryParamAdapter';

function Layout(): ReactElement {
  return (
    <>
      <ScrollRestoration />
      <QueryParamProvider adapter={QueryParamAdapter}>
        <Outlet />
      </QueryParamProvider>
    </>
  );
}

function Dashboard(): ReactElement {
  const [env, setEnv] = useQueryParam('env', StringParam);
  return (
    <>
      <p>env: {env}</p>
      <button onClick={() => setEnv('prod', 'replaceIn')}>replace</button>
      <button onClick={() => setEnv('prod', 'pushIn')}>push</button>
    </>
  );
}

function renderRouter(): ReturnType<typeof createMemoryRouter> {
  const router = createMemoryRouter(
    [
      {
        Component: Layout,
        children: [
          { path: 'dashboard', Component: Dashboard },
          { path: 'other', element: null },
        ],
      },
    ],
    { initialEntries: ['/dashboard?env=dev'] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

describe('QueryParamAdapter', () => {
  beforeEach(() => {
    window.scrollY = 0;
    vi.spyOn(window, 'scrollTo').mockImplementation(((_x: number, y: number) => {
      window.scrollY = y;
    }) as typeof window.scrollTo);
  });

  afterEach(() => {
    cleanup();
    sessionStorage.clear();
    vi.restoreAllMocks();
    window.scrollY = 0;
  });

  it.each([
    ['replace', 'REPLACE'],
    ['push', 'PUSH'],
  ])('keeps the scroll position on a query param %s', async (button, action) => {
    const router = renderRouter();
    window.scrollY = 600;

    fireEvent.click(screen.getByRole('button', { name: button }));

    expect(await screen.findByText('env: prod')).toBeInTheDocument();
    expect(router.state.historyAction).toBe(action);
    expect(window.scrollY).toBe(600);
  });

  it('scrolls to the top on a new page and restores the position when going back', async () => {
    const router = renderRouter();
    window.scrollY = 600;
    fireEvent.click(screen.getByRole('button', { name: 'replace' }));
    await screen.findByText('env: prod');

    await act(() => router.navigate('/other'));
    expect(window.scrollY).toBe(0);

    await act(() => router.navigate(-1));
    expect(screen.getByText('env: prod')).toBeInTheDocument();
    expect(window.scrollY).toBe(600);
  });
});
