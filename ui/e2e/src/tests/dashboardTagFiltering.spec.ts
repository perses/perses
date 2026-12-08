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

import { expect, test } from '../fixtures/persesTest';
import { AppProjectPage } from '../pages';

test.describe('ProjectView dashboard list tag filtering', () => {
  const project = 'testing';

  test('filters the list to dashboards carrying any of the selected tags', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.toggleTagFilters(['tagfilter-web', 'tagfilter-staging']);

    await expect(projectPage.dashboardRow('TagFilter Venus')).toBeVisible();
    await expect(projectPage.dashboardRow('TagFilter Earth')).toBeVisible();
    await expect(projectPage.dashboardRow('TagFilter Mercury')).toBeHidden();
  });

  test('matches a tag through the toolbar search', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.searchDashboards('tagfilter-nested');

    await expect(projectPage.dashboardRow('TagFilter Folder')).toBeVisible();
    await expect(projectPage.dashboardRow('TagFilter Jupiter')).toBeVisible();
    await expect(projectPage.dashboardRow('TagFilter Mercury')).toBeHidden();
  });
});
