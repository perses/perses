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

import type { Page, Request } from '@playwright/test';

import grafanaV2TabsDashboard from '../data/grafanaV2TabsDashboard.json' with { type: 'json' };
import { test, expect } from '../fixtures/dashboardTest';

// dev/data "TabsLayout": tabs Overview, Details (default), Empty; each tab's time series queries its own job.
const DASHBOARD_URL = '/projects/testing/dashboards/tabslayout';
const OVERVIEW_QUERY = 'overview_tab_query';
const DETAILS_QUERY = 'details_tab_query';

function recordQueries(page: Page): string[] {
  const queries: string[] = [];
  page.on('request', (request: Request) => {
    if (request.url().includes('/api/v1/query')) {
      queries.push(decodeURIComponent(`${request.url()} ${request.postData() ?? ''}`).replaceAll('+', ' '));
    }
  });
  return queries;
}

async function openDashboard(page: Page, query = ''): Promise<void> {
  await page.goto(`${DASHBOARD_URL}${query}`);
  await page.getByTestId('dashboard-toolbar').waitFor();
}

async function saveAndReload(dashboardPage: { saveChanges: () => Promise<void> }, page: Page): Promise<void> {
  await dashboardPage.saveChanges();
  await page.reload();
  await page.getByTestId('dashboard-toolbar').waitFor();
}

test.use({
  dashboardName: 'TabsLayout',
});

test.describe('Dashboard: Tabs layout', () => {
  test('displays the tabs in order, on the default tab', async ({ dashboardPage }) => {
    await expect(dashboardPage.tabList).toBeVisible();
    await dashboardPage.expectTabLabels(['Overview', 'Details', 'Empty']);
    await dashboardPage.expectActiveTab('Details');
    await expect(dashboardPage.getTab('Details')).toHaveAttribute('title', 'Detailed metrics');
    await expect(dashboardPage.panelGroupHeadings).toHaveText(['Details Metrics', 'Details Notes']);
    await expect(dashboardPage.getPanelByName('Details Note').container).toBeVisible();
    await expect(dashboardPage.page.getByText('Overview Note')).toHaveCount(0);
  });

  test('renders only the panel groups of the selected tab', async ({ dashboardPage, page }) => {
    await dashboardPage.selectTab('Overview');
    await expect(dashboardPage.panelGroupHeadings).toHaveText(['Overview Notes', 'Overview Metrics']);
    await expect(dashboardPage.getPanelByName('Overview Note').container).toBeVisible();
    await expect(page.getByText('Details Note')).toHaveCount(0);
    await expect(page).toHaveURL(/[?&]tab=overview(&|$)/);

    await dashboardPage.selectTab('Empty');
    await expect(dashboardPage.panelGroups).toHaveCount(0);
    await expect(page.getByText('This tab is empty')).toBeVisible();
  });

  test('only queries the panels of the selected tab', async ({ dashboardPage, page }) => {
    const queries = recordQueries(page);
    await openDashboard(page);
    await dashboardPage.expectActiveTab('Details');
    await expect.poll(() => queries.some((query) => query.includes(DETAILS_QUERY))).toBe(true);
    expect(queries.filter((query) => query.includes(OVERVIEW_QUERY))).toEqual([]);

    await dashboardPage.selectTab('Overview');
    await expect.poll(() => queries.some((query) => query.includes(OVERVIEW_QUERY))).toBe(true);
  });

  test('opens the tab of the URL', async ({ dashboardPage, page }) => {
    await openDashboard(page, '?tab=overview');
    await dashboardPage.expectActiveTab('Overview');
    await expect(dashboardPage.getPanelByName('Overview Note').container).toBeVisible();
  });

  test('opens the default tab when the tab of the URL does not exist', async ({ dashboardPage, page }) => {
    await openDashboard(page, '?tab=missing');
    await dashboardPage.expectActiveTab('Details');
  });

  test('opens the tab of a panel viewed in full screen from a link', async ({ dashboardPage, page }) => {
    const viewPanelRef = encodeURIComponent(JSON.stringify({ ref: 'overviewNote' }));
    await openDashboard(page, `?viewPanelRef=${viewPanelRef}`);
    await dashboardPage.expectActiveTab('Overview');
    const overviewNote = dashboardPage.getPanelByName('Overview Note');
    await expect(overviewNote.container).toBeVisible();
    await expect(page.getByText('Details Note')).toHaveCount(0);
    // full screen hides the other groups
    await expect(dashboardPage.getPanelByName('Overview Requests').container).toBeHidden();

    // force: dnd-kit sets aria-disabled on non-draggable grid items (as in full screen), which Playwright inherits
    await (await overviewNote.locateButton('toggle panel Overview Note view mode')).click({ force: true });
    await expect(page).not.toHaveURL(/viewPanelRef=/);
    await dashboardPage.expectActiveTab('Overview');
    await expect(dashboardPage.getPanelByName('Overview Requests').container).toBeVisible();
  });
});

test.describe('Dashboard: Tabs layout edition', () => {
  test.use({
    modifiesDashboard: true,
  });

  test('adds, renames and moves a tab', async ({ dashboardPage, page }) => {
    await dashboardPage.startEditing();
    await dashboardPage.addTab('CPU & Memory');
    await dashboardPage.expectActiveTab('CPU & Memory');
    await dashboardPage.expectTabLabels(['Overview', 'Details', 'Empty', 'CPU & Memory']);

    await dashboardPage.renameActiveTab('Resources');
    await dashboardPage.moveActiveTab('left');
    await dashboardPage.expectTabLabels(['Overview', 'Details', 'Resources', 'Empty']);

    await saveAndReload(dashboardPage, page);
    await dashboardPage.expectTabLabels(['Overview', 'Details', 'Resources', 'Empty']);
    // the name derived from the first label is kept
    await dashboardPage.selectTab('Resources');
    await expect(page).toHaveURL(/[?&]tab=cpu_memory(&|$)/);
  });

  test('deletes a tab with its panel groups', async ({ dashboardPage, page }) => {
    await dashboardPage.startEditing();
    await dashboardPage.selectTab('Overview');
    await dashboardPage.deleteActiveTab();
    await dashboardPage.expectTabLabels(['Details', 'Empty']);

    await saveAndReload(dashboardPage, page);
    await dashboardPage.expectTabLabels(['Details', 'Empty']);
    await expect(page.getByText('Overview Note')).toHaveCount(0);
  });

  test('does not delete the last tab', async ({ dashboardPage }) => {
    await dashboardPage.startEditing();
    await dashboardPage.selectTab('Empty');
    await dashboardPage.deleteActiveTab();
    await dashboardPage.selectTab('Overview');
    await dashboardPage.deleteActiveTab();
    await dashboardPage.expectTabLabels(['Details']);
    await expect(dashboardPage.getDeleteTabButton()).toBeDisabled();
  });

  test('moves a panel group to another tab', async ({ dashboardPage, page }) => {
    await dashboardPage.startEditing();
    await dashboardPage.expectActiveTab('Details');
    await dashboardPage.movePanelGroupToTab('Details Notes', 'Overview');
    await expect(dashboardPage.panelGroupHeadings).toHaveText(['Details Metrics']);

    await saveAndReload(dashboardPage, page);
    await dashboardPage.selectTab('Overview');
    await expect(dashboardPage.panelGroupHeadings).toHaveText(['Overview Notes', 'Overview Metrics', 'Details Notes']);
    await expect(dashboardPage.getPanelByName('Details Note').container).toBeVisible();
  });

  test('switches tabs to grid and back', async ({ dashboardPage, page }) => {
    await dashboardPage.startEditing();
    await dashboardPage.removeTabs();
    await expect(dashboardPage.panelGroupHeadings).toHaveText([
      'Overview Notes',
      'Overview Metrics',
      'Details Metrics',
      'Details Notes',
    ]);

    await dashboardPage.useTabs();
    await dashboardPage.expectTabLabels(['Tab 1']);
    await expect(dashboardPage.panelGroupHeadings).toHaveCount(4);

    await saveAndReload(dashboardPage, page);
    await dashboardPage.expectTabLabels(['Tab 1']);
    await expect(dashboardPage.panelGroupHeadings).toHaveCount(4);
  });
});

test.describe('Dashboard: Tabs layout import', () => {
  const importedDashboardUrl = 'http://localhost:8080/api/v1/projects/testing/dashboards/grafana-tabs';

  test.beforeEach(async () => {
    // leftover of a previous run
    await fetch(importedDashboardUrl, { method: 'DELETE' });
  });

  test.afterEach(async () => {
    await fetch(importedDashboardUrl, { method: 'DELETE' });
  });

  test('migrates the root tabs of a Grafana dashboard to tabs', async ({ page }) => {
    await page.goto('/import');
    await page.getByRole('textbox').fill(JSON.stringify(grafanaV2TabsDashboard));
    await page.getByRole('button', { name: 'Migrate' }).click();
    await expect(page.getByRole('heading', { name: '2. Migration output' })).toBeVisible();

    await page.getByRole('combobox', { name: 'Project name' }).fill('testing');
    await page.getByRole('option', { name: 'testing', exact: true }).click();
    await page.getByRole('button', { name: 'Import', exact: true }).click();
    await expect(page).toHaveURL(/\/projects\/testing\/dashboards\/grafana-tabs/);

    const tabList = page.getByRole('tablist', { name: 'Dashboard tabs' });
    await expect(tabList.getByRole('tab')).toHaveText(['Overview', 'Details']);
    await expect(tabList.getByRole('tab', { name: 'Overview' })).toHaveAttribute('aria-selected', 'true');
    // a grid tab becomes one group titled after the tab
    const groupHeadings = page.getByTestId('panel-group-header').getByRole('heading', { level: 2 });
    await expect(groupHeadings).toHaveText(['Overview']);

    await tabList.getByRole('tab', { name: 'Details' }).click();
    await expect(groupHeadings).toHaveText(['Requests']);
  });
});
