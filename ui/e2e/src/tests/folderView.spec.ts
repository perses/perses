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

import { expect, test } from '@playwright/test';

const ROOT_URL = '/projects/testing/folders/e2e-root';

const folder = {
  kind: 'Folder',
  metadata: {
    name: 'e2e-root',
    project: 'testing',
  },
  spec: {
    display: { name: 'E2E Root' },
    items: [
      {
        kind: 'Folder',
        name: 'deep',
        items: [
          {
            kind: 'Folder',
            name: 'SRE / Ops',
            items: [],
          },
          {
            kind: 'Folder',
            name: '100% CPU',
            items: [],
          },
        ],
      },
      {
        kind: 'Dashboard',
        name: 'tagfilter-jupiter',
      },
    ],
  },
};

test.beforeEach(async ({ page }) => {
  await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(folder),
    });
  });
});

test.describe('Folder View', () => {
  test('keeps the folder tree visible when scrolling a long folder', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 600 });

    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        json: {
          ...folder,
          spec: {
            ...folder.spec,
            items: Array.from({ length: 40 }, (_, index) => ({
              kind: 'Folder',
              name: `Team ${index + 1}`,
              items: [],
            })),
          },
        },
      });
    });

    await page.goto(ROOT_URL);

    const tree = page.getByRole('navigation', { name: 'Folders' });
    const list = page.getByRole('list', { name: 'Folder contents' });

    await expect(list.getByRole('listitem')).toHaveCount(40);

    await page.evaluate(() => window.scrollTo(0, 600));

    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await expect
      .poll(() => tree.evaluate((element) => Math.abs(element.getBoundingClientRect().top)))
      .toBeLessThanOrEqual(1);

    await expect(tree.getByRole('link', { name: 'E2E Root', exact: true })).toBeInViewport();
  });

  test('handles malformed folder URLs', async ({ page }) => {
    await page.addInitScript((rootUrl) => {
      if (window.location.pathname === rootUrl) {
        window.history.replaceState(window.history.state, '', `${rootUrl}/100%`);
      }
    }, ROOT_URL);
    await page.goto(ROOT_URL);
    await expect(page).toHaveURL(`${ROOT_URL}/100%`);
    await expect(page.getByRole('heading', { name: 'Path not found' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();
    await expect(page.getByRole('navigation', { name: 'Folders' })).toBeVisible();
  });

  test('reveals the selected folder without scrolling the window', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 600 });

    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        json: {
          ...folder,
          spec: {
            ...folder.spec,
            items: Array.from({ length: 40 }, (_, index) => ({
              kind: 'Folder',
              name: `Team ${index + 1}`,
              items: [],
            })),
          },
        },
      });
    });

    await page.goto(`${ROOT_URL}/Team%2040`);

    const tree = page.getByRole('navigation', { name: 'Folders' });
    const selected = tree.getByRole('link', { name: 'Team 40', exact: true });

    await expect(selected).toHaveAttribute('aria-current', 'page');
    await expect(selected).toBeInViewport();

    expect(await page.evaluate(() => window.scrollY)).toBe(0);
  });

  test.describe('Mobile touch navigation', () => {
    test.use({
      viewport: { width: 320, height: 844 },
      hasTouch: true,
      isMobile: true,
    });

    test('supports opening a dashboard from the folder contents list on mobile', async ({ page }) => {
      await page.goto(ROOT_URL);
      const dashboardLink = page
        .getByRole('list', { name: 'Folder contents' })
        .getByRole('link', { name: 'TagFilter Jupiter', exact: true });
      await expect(dashboardLink).toBeVisible();
      await expect
        .poll(() => dashboardLink.evaluate((element) => element.getBoundingClientRect().height))
        .toBeGreaterThanOrEqual(44);
      await dashboardLink.tap();
      await expect(page).toHaveURL('/projects/testing/dashboards/tagfilter-jupiter');
      await expect(page.getByTestId('dashboard-toolbar')).toBeVisible();
    });

    test('supports touch navigation through the folder contents list', async ({ page }) => {
      const longName = 'Very long folder name '.repeat(8).trim();
      const folderUrl = `${ROOT_URL}/${encodeURIComponent(longName)}`;

      await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
        await route.fulfill({
          json: {
            ...folder,
            spec: {
              ...folder.spec,
              items: [
                {
                  kind: 'Folder',
                  name: longName,
                  items: [],
                },
              ],
            },
          },
        });
      });

      await page.goto(ROOT_URL);

      const list = page.getByRole('list', { name: 'Folder contents' });
      const link = list.getByRole('link', { name: longName, exact: true });

      await expect(link).toBeVisible();
      await expect
        .poll(() => link.evaluate((element) => element.getBoundingClientRect().height))
        .toBeGreaterThanOrEqual(44);

      const hasOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(hasOverflow).toBe(false);

      await link.tap();

      await expect(page).toHaveURL(folderUrl);
      await expect(page.getByRole('heading', { name: longName, exact: true })).toBeVisible();
      await expect(page.getByRole('heading', { name: 'This folder is empty' })).toBeVisible();
    });

    test('supports navigation with long folder names without page overflow', async ({ page }) => {
      const longName = 'Very long folder name '.repeat(8).trim();
      const folderUrl = `${ROOT_URL}/${encodeURIComponent(longName)}`;

      await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
        await route.fulfill({
          json: {
            ...folder,
            spec: {
              ...folder.spec,
              items: [
                {
                  kind: 'Folder',
                  name: longName,
                  items: [],
                },
              ],
            },
          },
        });
      });

      await page.goto(ROOT_URL);

      await page.getByRole('button', { name: 'Folders', exact: true }).tap();

      const tree = page.getByRole('navigation', { name: 'Folders' });
      const link = tree.getByRole('link', { name: longName, exact: true });

      await expect(link).toBeVisible();

      await link.tap();

      await expect(page).toHaveURL(folderUrl);
      await expect(link).toHaveAttribute('aria-current', 'page');

      const hasOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );

      expect(hasOverflow).toBe(false);
    });
  });

  test('navigates to a dashboard from a nested folder', async ({ page }) => {
    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        json: {
          ...folder,
          spec: {
            ...folder.spec,
            items: [
              {
                kind: 'Folder',
                name: 'nested',
                items: [
                  {
                    kind: 'Dashboard',
                    name: 'tagfilter-jupiter',
                  },
                ],
              },
            ],
          },
        },
      });
    });

    await page.goto(`${ROOT_URL}/nested`);

    await expect(page.getByRole('heading', { name: 'nested' })).toBeVisible();

    const dashboardUrl = '/projects/testing/dashboards/tagfilter-jupiter';
    const dashboardLink = page
      .getByRole('list', { name: 'Folder contents' })
      .getByRole('link', { name: 'TagFilter Jupiter', exact: true });

    await expect(dashboardLink).toBeVisible();

    await dashboardLink.click();

    await expect(page).toHaveURL(dashboardUrl);
  });

  test('handles duplicate sibling folder names', async ({ page }) => {
    const duplicateFolder = {
      ...folder,
      spec: {
        ...folder.spec,
        items: [
          { kind: 'Folder', name: 'duplicate', items: [] },
          { kind: 'Folder', name: 'duplicate', items: [] },
        ],
      },
    };

    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(duplicateFolder),
      });
    });

    await page.goto(ROOT_URL);

    const tree = page.getByRole('navigation', { name: 'Folders' });
    const list = page.getByRole('list', { name: 'Folder contents' });

    await expect(tree.getByRole('link', { name: 'duplicate', exact: true })).toHaveCount(2);

    const links = list.getByRole('link', { name: 'duplicate', exact: true });

    await expect(links).toHaveCount(2);

    await links.first().click();

    await expect(page).toHaveURL(`${ROOT_URL}/duplicate`);

    await expect(tree.locator('[aria-current="page"]')).toHaveCount(1);

    await expect(page.getByRole('heading', { name: 'duplicate' })).toBeVisible();
  });

  test('recovers from a network failure using Retry', async ({ page }) => {
    let recover = false;

    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      if (!recover) {
        await route.abort('failed');
        return;
      }

      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(folder),
      });
    });

    await page.goto(ROOT_URL);

    await expect(page.getByRole('heading', { name: 'Unable to load folder' })).toBeVisible();

    const retryButton = page.getByRole('button', {
      name: 'Retry',
      exact: true,
    });

    await expect(retryButton).toBeEnabled();

    recover = true;

    await retryButton.click();

    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Folder contents' })).toBeVisible();
  });

  test('displays an access-denied error for HTTP 403', async ({ page }) => {
    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        status: 403,
        contentType: 'application/json',
        body: JSON.stringify({ message: 'Permission denied' }),
      });
    });

    await page.goto(ROOT_URL);

    await expect(page.getByRole('heading', { name: 'Access denied' })).toBeVisible();

    await expect(page.getByText('You do not have permission to access this folder.')).toBeVisible();

    await expect(page.getByRole('button', { name: 'Retry' })).toHaveCount(0);

    const breadcrumbs = page.getByRole('navigation', { name: 'breadcrumb' });

    await expect(breadcrumbs.getByRole('link', { name: 'Home' })).toBeVisible();

    await expect(breadcrumbs.getByRole('link', { name: 'testing' })).toHaveAttribute('href', '/projects/testing');

    await page.getByRole('link', { name: 'Back to project' }).click();

    await expect(page).toHaveURL(/\/projects\/testing\/?$/);
  });

  test('redirects to the project when no root folder is specified', async ({ page }) => {
    await page.goto('/projects/testing/folders');

    await expect(page).toHaveURL(/\/projects\/testing\/?$/);
  });

  test('preserves the folder layout and allows recovery from an invalid path', async ({ page }) => {
    await page.goto(`${ROOT_URL}/deep/missing`);

    const tree = page.getByRole('navigation', { name: 'Folders' });
    const breadcrumbs = page.getByRole('navigation', { name: 'breadcrumb' });

    await expect(page.getByRole('heading', { name: 'deep' })).toBeVisible();

    await expect(tree).toBeVisible();
    await expect(breadcrumbs).toBeVisible();

    await expect(tree.getByRole('link', { name: 'deep' })).toHaveAttribute('aria-current', 'page');

    await expect(page.getByRole('heading', { name: 'Path not found' })).toBeVisible();

    await expect(page.getByRole('list', { name: 'Folder contents' })).toHaveCount(0);

    const recoveryLink = page.getByRole('link', { name: 'Back to deep' });

    await expect(recoveryLink).toHaveAttribute('href', `${ROOT_URL}/deep`);

    await recoveryLink.click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep`);
    await expect(page.getByRole('list', { name: 'Folder contents' })).toBeVisible();

    await expect(page.getByRole('heading', { name: 'Path not found' })).toHaveCount(0);
  });

  test('displays the root folder and its contents', async ({ page }) => {
    await page.goto(ROOT_URL);

    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();

    const tree = page.getByRole('navigation', { name: 'Folders' });
    const list = page.getByRole('list', { name: 'Folder contents' });

    await expect(tree).toBeVisible();
    await expect(list).toBeVisible();

    await expect(tree.getByRole('link', { name: 'E2E Root' })).toHaveAttribute('aria-current', 'page');

    await expect(tree.getByRole('link', { name: 'deep' })).toBeVisible();
    await expect(list.getByRole('link', { name: 'deep' })).toBeVisible();
  });

  test('navigates through nested folders with encoded slashes', async ({ page }) => {
    await page.goto(ROOT_URL);

    const list = page.getByRole('list', { name: 'Folder contents' });

    await list.getByRole('link', { name: 'deep' }).click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep`);

    await list.getByRole('link', { name: 'SRE / Ops' }).click();
    await expect(page).toHaveTitle(/^SRE \/ Ops \|/);

    await expect(page).toHaveURL(`${ROOT_URL}/deep/SRE%20%2F%20Ops`);

    await expect(page.getByRole('heading', { name: 'SRE / Ops' })).toBeVisible();

    const breadcrumbs = page.getByRole('navigation', { name: 'breadcrumb' });

    await expect(breadcrumbs.getByRole('link', { name: 'deep' })).toHaveAttribute('href', `${ROOT_URL}/deep`);
  });

  test('handles percent signs in folder names', async ({ page }) => {
    await page.goto(`${ROOT_URL}/deep`);

    const folderUrl = `${ROOT_URL}/deep/100%25%20CPU`;

    const folderLink = page.getByRole('list', { name: 'Folder contents' }).getByRole('link', { name: '100% CPU' });

    await expect(folderLink).toHaveAttribute('href', folderUrl);

    await folderLink.click();

    await expect(page).toHaveURL(folderUrl);

    await expect(page.getByRole('heading', { name: '100% CPU' })).toBeVisible();

    const breadcrumbs = page.getByRole('navigation', { name: 'breadcrumb' });

    await expect(breadcrumbs.getByRole('link', { name: 'deep' })).toHaveAttribute('href', `${ROOT_URL}/deep`);
  });

  test('navigates through folder breadcrumbs', async ({ page }) => {
    await page.goto(`${ROOT_URL}/deep/SRE%20%2F%20Ops`);

    const breadcrumbs = page.getByRole('navigation', { name: 'breadcrumb' });

    // Verify the current folder.
    await expect(page.getByRole('heading', { name: 'SRE / Ops' })).toBeVisible();

    // Navigate to the parent folder.
    await breadcrumbs.getByRole('link', { name: 'deep' }).click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep`);
    await expect(page.getByRole('heading', { name: 'deep' })).toBeVisible();

    // Navigate back to the root folder.
    await breadcrumbs.getByRole('link', { name: 'E2E Root' }).click();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();
  });

  test('expands and collapses folders independently', async ({ page }) => {
    await page.goto(ROOT_URL);

    const tree = page.getByRole('navigation', { name: 'Folders' });

    const nestedFolder = tree.getByRole('link', { name: 'SRE / Ops' });

    // Initially, the branch is collapsed.
    await expect(nestedFolder).toHaveCount(0);

    const expandButton = tree.getByRole('button', { name: 'Expand deep' });

    await expect(expandButton).toHaveAttribute('aria-expanded', 'false');

    // Expand without navigating.
    await expandButton.click();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(nestedFolder).toBeVisible();

    const collapseButton = tree.getByRole('button', { name: 'Collapse deep' });

    await expect(collapseButton).toHaveAttribute('aria-expanded', 'true');

    // Collapse the branch.
    await collapseButton.click();

    await expect(nestedFolder).toHaveCount(0);
    await expect(page).toHaveURL(ROOT_URL);
  });

  test('supports browser back and forward navigation', async ({ page }) => {
    const deepUrl = `${ROOT_URL}/deep`;
    const nestedUrl = `${deepUrl}/SRE%20%2F%20Ops`;

    await page.goto(ROOT_URL);
    const list = page.getByRole('list', { name: 'Folder contents' });

    await list.getByRole('link', { name: 'deep' }).click();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole('heading', { name: 'deep' })).toBeVisible();

    await list.getByRole('link', { name: 'SRE / Ops' }).click();

    await expect(page).toHaveURL(nestedUrl);
    await expect(page.getByRole('heading', { name: 'SRE / Ops' })).toBeVisible();

    // Go back to the parent folder.
    await page.goBack();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole('heading', { name: 'deep' })).toBeVisible();

    // Go back to the root folder.
    await page.goBack();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();

    // Move forward again.
    await page.goForward();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole('heading', { name: 'deep' })).toBeVisible();
  });

  test('displays a not-found error for HTTP 404', async ({ page }) => {
    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        status: 404,
        contentType: 'application/json',
        body: JSON.stringify({ message: 'Folder not found' }),
      });
    });

    await page.goto(ROOT_URL);

    await expect(page.getByText('The folder "e2e-root" could not be found.')).toBeVisible();

    await expect(page.getByRole('heading', { name: 'Folder not found' })).toBeVisible();

    await expect(page.getByRole('link', { name: 'Back to project' })).toBeVisible();

    await expect(page.getByRole('button', { name: 'Retry' })).toHaveCount(0);
  });

  test('recovers from a server error using Retry', async ({ page }) => {
    let recover = false;

    await page.route('**/api/v1/projects/testing/folders/e2e-root', async (route) => {
      await route.fulfill({
        status: recover ? 200 : 500,
        contentType: 'application/json',
        body: JSON.stringify(recover ? folder : { message: 'Internal server error' }),
      });
    });

    await page.goto(ROOT_URL);

    await expect(page.getByRole('heading', { name: 'Unable to load folder' })).toBeVisible();

    // Simulate the server recovering before the user retries.
    recover = true;

    await page.getByRole('button', { name: 'Retry' }).click();

    await expect(page.getByRole('heading', { name: 'E2E Root' })).toBeVisible();

    await expect(page.getByRole('list', { name: 'Folder contents' })).toBeVisible();

    await expect(page.getByRole('list', { name: 'Folder contents' }).getByRole('link', { name: 'deep' })).toBeVisible();
  });
});
