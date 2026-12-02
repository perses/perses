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

import { expect, test } from "@playwright/test";

const ROOT_URL = "/projects/testing/folders/e2e-root";

const folder = {
  kind: "Folder",
  metadata: {
    name: "e2e-root",
    project: "testing",
  },
  spec: {
    display: { name: "E2E Root" },
    items: [
      {
        kind: "Folder",
        name: "deep",
        items: [
          {
            kind: "Folder",
            name: "SRE / Ops",
            items: [],
          },
          {
            kind: "Folder",
            name: "100% CPU",
            items: [],
          },
        ],
      },
      {
        kind: "Dashboard",
        name: "Overview",
      },
    ],
  },
};

test.beforeEach(async ({ page }) => {
  await page.route(
    "**/api/v1/projects/testing/folders/e2e-root",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(folder),
      });
    },
  );
});

test.describe("Folder View", () => {
  test("displays the root folder and its contents", async ({ page }) => {
    await page.goto(ROOT_URL);

    await expect(page.getByRole("heading", { name: "E2E Root" })).toBeVisible();

    await expect(page.getByText("Folder Tree")).toBeVisible();

    await expect(page.getByText("Folder Contents")).toBeVisible();

    await expect(page.getByText("2 items")).toBeVisible();

    await expect(
      page.locator(`a[href="${ROOT_URL}/deep"]`).first(),
    ).toBeVisible();
  });

  test("navigates through nested folders with encoded slashes", async ({
    page,
  }) => {
    await page.goto(ROOT_URL);

    await page.locator(`a[href="${ROOT_URL}/deep"]`).last().click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep`);

    await page
      .locator(`a[href="${ROOT_URL}/deep/SRE%20%2F%20Ops"]`)
      .last()
      .click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep/SRE%20%2F%20Ops`);

    await expect(
      page.getByRole("heading", { name: "SRE / Ops" }),
    ).toBeVisible();

    await expect(
      page
        .locator("#folder-view-breadcrumbs")
        .getByRole("link", { name: "deep" }),
    ).toHaveAttribute("href", `${ROOT_URL}/deep`);
  });

  test("handles percent signs in folder names", async ({ page }) => {
    await page.goto(`${ROOT_URL}/deep`);

    const folderUrl = `${ROOT_URL}/deep/100%25%20CPU`;

    const folderLink = page
      .getByRole("link", {
        name: "100% CPU",
      })
      .last();

    await expect(folderLink).toHaveAttribute("href", folderUrl);

    await folderLink.click();

    await expect(page).toHaveURL(folderUrl);

    await expect(page.getByRole("heading", { name: "100% CPU" })).toBeVisible();

    await expect(
      page.locator("#folder-view-breadcrumbs").getByRole("link", {
        name: "deep",
      }),
    ).toHaveAttribute("href", `${ROOT_URL}/deep`);
  });

  test("navigates through folder breadcrumbs", async ({ page }) => {
    await page.goto(`${ROOT_URL}/deep/SRE%20%2F%20Ops`);

    const breadcrumbs = page.locator("#folder-view-breadcrumbs");

    // Verify the current folder.
    await expect(
      page.getByRole("heading", { name: "SRE / Ops" }),
    ).toBeVisible();

    // Navigate to the parent folder.
    await breadcrumbs.getByRole("link", { name: "deep" }).click();

    await expect(page).toHaveURL(`${ROOT_URL}/deep`);
    await expect(page.getByRole("heading", { name: "deep" })).toBeVisible();

    // Navigate back to the root folder.
    await breadcrumbs.getByRole("link", { name: "E2E Root" }).click();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(page.getByRole("heading", { name: "E2E Root" })).toBeVisible();
  });

  test("expands and collapses folders independently", async ({ page }) => {
    await page.goto(ROOT_URL);

    const deepUrl = `${ROOT_URL}/deep`;
    const nestedUrl = `${deepUrl}/SRE%20%2F%20Ops`;

    const nestedFolder = page.locator(`a[href="${nestedUrl}"]`);

    // Initially, the branch is collapsed.
    await expect(nestedFolder).toHaveCount(0);

    const expandButton = page
      .getByRole("button", {
        name: "Expand folder",
      })
      .first();

    await expect(expandButton).toHaveAttribute("aria-expanded", "false");

    // Expand without navigating.
    await expandButton.click();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(nestedFolder).toBeVisible();

    const collapseButton = page
      .getByRole("button", {
        name: "Collapse folder",
      })
      .first();

    await expect(collapseButton).toHaveAttribute("aria-expanded", "true");

    // Collapse the branch.
    await collapseButton.click();

    await expect(nestedFolder).toHaveCount(0);
    await expect(page).toHaveURL(ROOT_URL);
  });

  test("supports browser back and forward navigation", async ({ page }) => {
    const deepUrl = `${ROOT_URL}/deep`;
    const nestedUrl = `${deepUrl}/SRE%20%2F%20Ops`;

    await page.goto(ROOT_URL);

    // Navigate to the first nested folder.
    await page.locator(`a[href="${deepUrl}"]`).last().click();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole("heading", { name: "deep" })).toBeVisible();

    // Navigate to the deeper folder.
    await page.locator(`a[href="${nestedUrl}"]`).last().click();

    await expect(page).toHaveURL(nestedUrl);
    await expect(
      page.getByRole("heading", { name: "SRE / Ops" }),
    ).toBeVisible();

    // Go back to the parent folder.
    await page.goBack();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole("heading", { name: "deep" })).toBeVisible();

    // Go back to the root folder.
    await page.goBack();

    await expect(page).toHaveURL(ROOT_URL);
    await expect(page.getByRole("heading", { name: "E2E Root" })).toBeVisible();

    // Move forward again.
    await page.goForward();

    await expect(page).toHaveURL(deepUrl);
    await expect(page.getByRole("heading", { name: "deep" })).toBeVisible();
  });

  test("displays a not-found error for HTTP 404", async ({ page }) => {
    await page.route(
      "**/api/v1/projects/testing/folders/e2e-root",
      async (route) => {
        await route.fulfill({
          status: 404,
          contentType: "application/json",
          body: JSON.stringify({ message: "Folder not found" }),
        });
      },
    );

    await page.goto(ROOT_URL);

    await expect(
      page.getByRole("heading", { name: "Folder not found!" }),
    ).toBeVisible();

    await expect(
      page.getByRole("link", { name: "Back to project" }),
    ).toBeVisible();

    await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
  });

  test("recovers from a server error using Retry", async ({ page }) => {
    let recover = false;

    await page.route(
      "**/api/v1/projects/testing/folders/e2e-root",
      async (route) => {
        await route.fulfill({
          status: recover ? 200 : 500,
          contentType: "application/json",
          body: JSON.stringify(
            recover ? folder : { message: "Internal server error" },
          ),
        });
      },
    );

    await page.goto(ROOT_URL);

    await expect(
      page.getByRole("heading", { name: "Unable to load folder!" }),
    ).toBeVisible();

    // Simulate the server recovering before the user retries.
    recover = true;

    await page.getByRole("button", { name: "Retry" }).click();

    await expect(page.getByRole("heading", { name: "E2E Root" })).toBeVisible();

    await expect(page.getByText("Folder Contents")).toBeVisible();
  });

  test("handles mobile layout without horizontal page overflow", async ({
    page,
  }) => {
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 844 });
      await page.goto(ROOT_URL);

      await expect(
        page.getByRole("heading", { name: "E2E Root" }),
      ).toBeVisible();

      const tree = page.getByText("Folder Tree");
      const contents = page.getByText("Folder Contents");

      await expect(tree).toBeVisible();
      await expect(contents).toBeVisible();

      // On mobile, the contents panel appears below the tree.
      const treeBounds = await tree.boundingBox();
      const contentsBounds = await contents.boundingBox();

      expect(treeBounds).not.toBeNull();
      expect(contentsBounds).not.toBeNull();
      expect(contentsBounds!.y).toBeGreaterThan(treeBounds!.y);

      // The entire page must remain within the viewport.
      const dimensions = await page.evaluate(() => ({
        scrollWidth: document.documentElement.scrollWidth,
        clientWidth: document.documentElement.clientWidth,
      }));

      expect(dimensions.scrollWidth).toBeLessThanOrEqual(
        dimensions.clientWidth,
      );

      // Find the table's horizontal scrolling container.
      const scrollResult = await page
        .getByText("Name", { exact: true })
        .first()
        .evaluate((element) => {
          let parent = element.parentElement;

          while (parent) {
            const style = getComputedStyle(parent);

            if (
              ["auto", "scroll"].includes(style.overflowX) &&
              parent.scrollWidth > parent.clientWidth
            ) {
              parent.scrollLeft = parent.scrollWidth;

              return {
                scrollLeft: parent.scrollLeft,
                scrollWidth: parent.scrollWidth,
                clientWidth: parent.clientWidth,
              };
            }

            parent = parent.parentElement;
          }

          return null;
        });

      expect(scrollResult).not.toBeNull();
      expect(scrollResult!.scrollWidth).toBeGreaterThan(
        scrollResult!.clientWidth,
      );
      expect(scrollResult!.scrollLeft).toBeGreaterThan(0);
    }
  });
});
