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

import type { DashboardResource } from '@perses-dev/client';
import type { ConsoleMessage, Page } from '@playwright/test';

import type { MockQueryRangeConfig } from '../pages';
import { AppHomePage, DashboardPage } from '../pages';
import { expect, test as testBase } from './persesTest';

type DashboardTestOptions = {
  projectName: string;
  ignoresConsoleErrors: string[];
};

type DashboardTestFixtures = {
  /**
   * Name of the dashboard to load for the tests.
   */
  dashboardName: string;

  /**
   * Set to true if the test set will modify the dashboard. When true, the
   * dashboard will be reset at the end of each test. Do not use in read-only
   * tests because it will unnecessarily slow them down.
   */
  modifiesDashboard: boolean;

  /**
   * Time in unix milliseconds to be returned when `Date.now` is called on the
   * page. Useful for stabilizing tests that depend on the current time.
   */
  mockNow: number;

  /**
   * Responses to return for the '/api/v1/query_range' requests, matched by
   * query. The mocks are registered before the dashboard is opened, so the
   * requests sent while the panels load are mocked too. Requests for other
   * queries are sent to the backend.
   */
  mockQueryRangeRequests: MockQueryRangeConfig;

  /**
   * Overrides the `experimental.enable_next_components` flag that the
   * page receives from the server configuration: `true` renders the `next`
   * components and `false` the MUI ones. When not set, the page uses the flag
   * of the server.
   */
  nextComponents: boolean | undefined;

  dashboardPage: DashboardPage;
};

const BACKEND_BASE_URL = 'http://localhost:8080';
const CONFIG_ROUTE = '**/api/config';

async function getDashboardJson(projectName: string, dashboardName: string): Promise<DashboardResource> {
  const queryUrl = `${BACKEND_BASE_URL}/api/v1/projects/${projectName}/dashboards/${dashboardName}`;
  const results = await fetch(queryUrl);
  const dashboardJson = await results.json();
  return dashboardJson as unknown as DashboardResource;
}

async function createDashboard(content: unknown): Promise<Response> {
  const queryUrl = `${BACKEND_BASE_URL}/api/v1/dashboards`;
  return fetch(queryUrl, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(content),
  });
}

async function duplicateDashboard(projectName: string, dashboardName: string, newDashboardName: string): Promise<void> {
  const originalDashboardJson = await getDashboardJson(projectName, dashboardName);
  const newDashboardJson = {
    ...originalDashboardJson,
    metadata: {
      ...originalDashboardJson.metadata,
      project: projectName,
      name: newDashboardName,
    },
  };
  const result = await createDashboard(newDashboardJson);
  if (!result.ok) {
    throw new Error(
      `Unable to create test dashboard '${newDashboardName}'. Failed with status '${result.status}: ${result.statusText}'. \n${await result.text()}`,
    );
  }
}

async function deleteDashboard(projectName: string, dashboardName: string): Promise<Response> {
  const queryUrl = `${BACKEND_BASE_URL}/api/v1/projects/${projectName}/dashboards/${dashboardName}`;
  const result = await fetch(queryUrl, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
  });
  return result;
}

// We want to throw on console only errors that may mean the app is broken.
const IGNORE_CONSOLE_ERRORS = [
  // Some of the libraries we use (e.g. emotion) throw console errors we do not
  // care about at this time. We track those here, so they can be ignored.
  // See https://github.com/emotion-js/emotion/issues/1105
  'potentially unsafe when doing server-side rendering',
  'MUI X: useResizeContainer - The parent DOM element of the Data Grid has an empty height.',
  'Blocked aria-hidden on an element because its descendant retained focus.',
  'TypeError: Failed to fetch',
];
function shouldIgnoreConsoleError(message: ConsoleMessage, additionalIgnoreErrors: string[] | undefined = []): boolean {
  const msgText = message.text();
  return [...IGNORE_CONSOLE_ERRORS, ...additionalIgnoreErrors].some((ignoreErr) => msgText.includes(ignoreErr));
}

/**
 * Generates a dashboard name to use when duplicating a dashboard for a given
 * test.
 */
function generateDuplicateDashboardName(dashboardName: string, testTitle: string, retry: number): string {
  // Replaces any characters that are not allowed in dashboard names with
  // underscores.
  const normalizedTitle = testTitle.replace(/[^a-zA-Z0-9_.-]+/g, '_');

  return [dashboardName, normalizedTitle, retry].join('__');
}

function getMockDateScript(mockNow: number): string {
  // From https://github.com/microsoft/playwright/issues/6347#issuecomment-1085850728
  return `{
    // Extend Date constructor to default to fakeNow
    Date = class extends Date {
      constructor(...args) {
        if (args.length === 0) {
          super(${mockNow});
        } else {
          super(...args);
        }
      }
    }
    // Override Date.now() to start from fakeNow
    const __DateNowOffset = ${mockNow} - Date.now();
    const __DateNow = Date.now;
    Date.now = () => __DateNow() + __DateNowOffset;
  }`;
}

async function overrideNextComponentsFlag(page: Page, nextComponents: boolean): Promise<void> {
  await page.route(CONFIG_ROUTE, async (route) => {
    const response = await route.fetch();
    const config = await response.json();
    config.experimental = { ...config.experimental, enable_next_components: nextComponents };
    await route.fulfill({ response, json: config });
  });
}

/**
 * Fixture for testing specific end-to-end testing dashboards.
 */
export const test = testBase.extend<DashboardTestOptions & DashboardTestFixtures>({
  projectName: 'testing',
  dashboardName: '',
  modifiesDashboard: false,
  mockNow: 0,
  mockQueryRangeRequests: { queries: [] },
  nextComponents: [undefined, { option: true }],
  ignoresConsoleErrors: [],
  dashboardPage: async (
    {
      page,
      projectName,
      dashboardName,
      modifiesDashboard,
      mockNow,
      mockQueryRangeRequests,
      nextComponents,
      ignoresConsoleErrors,
    },
    use,
    testInfo,
  ) => {
    let testDashboardName: string = dashboardName;

    if (modifiesDashboard) {
      testDashboardName = generateDuplicateDashboardName(dashboardName, testInfo.title, testInfo.retry);
      await duplicateDashboard(projectName, dashboardName, testDashboardName);
    }

    if (mockNow) {
      // Injects date mock into the page.
      await page.addInitScript(getMockDateScript(mockNow));
    }

    if (nextComponents !== undefined) {
      await overrideNextComponentsFlag(page, nextComponents);
    }

    const persesApp = new AppHomePage(page);
    const dashboardPage = new DashboardPage(page);

    if (mockQueryRangeRequests.queries.length > 0) {
      // Panels send their queries as soon as the dashboard loads, so the mocks
      // must be in place before navigating to it.
      await dashboardPage.mockQueryRangeRequests(mockQueryRangeRequests);
    }

    const consoleErrors: string[] = [];
    page.on('console', (msg) => {
      if (msg.type() === 'error' && !shouldIgnoreConsoleError(msg, ignoresConsoleErrors)) {
        // Watch for console errors because they are often a sign that something
        // is wrong.
        consoleErrors.push(msg.text());
      }
    });

    await persesApp.navigateToDashboard(projectName, testDashboardName);

    // Use the fixture value in the test.
    // oxlint-disable-next-line react/rules-of-hooks -- Playwright's fixture callback is not a React component.
    await use(dashboardPage);

    await dashboardPage.cleanupMockRequests();
    await page.unroute(CONFIG_ROUTE);

    if (modifiesDashboard) {
      // Clean up the duplicate dashboard created for the test.
      const result = await deleteDashboard(projectName, testDashboardName);
      if (!result.ok) {
        console.error('Failed to clean up the dashboard after a test.');
      }
    }

    // If console errors are found, log the errors to help with debugging and
    // fail the test.
    expect(consoleErrors, `${consoleErrors.length} console errors seen while running test.`).toHaveLength(0);
  },
});

/**
 * Declares a group of tests that runs twice: once with the `next` components
 * and once with the MUI ones. Use it for the tests of a component that has
 * both implementations.
 *
 * @example
 * describeWithBothComponentModes('Dashboard: Variable selector', () => {
 *   test('picks an option', async ({ dashboardPage }) => {});
 * });
 */
export function describeWithBothComponentModes(title: string, tests: () => void): void {
  for (const nextComponents of [true, false]) {
    test.describe(`${title} (${nextComponents ? 'next' : 'MUI'} components)`, () => {
      test.use({ nextComponents });
      tests();
    });
  }
}

export { expect } from './persesTest';
