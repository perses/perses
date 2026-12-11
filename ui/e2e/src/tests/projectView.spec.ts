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

test.describe('ProjectView', () => {
  const project = 'perses';

  test('can navigate to a dashboard', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    const navigationPromise = page.waitForNavigation();
    await projectPage.navigateToDashboard(project, ['demos', 'Demo']);
    await navigationPromise;
  });

  test('can create a folder with a dashboard that already belongs to another folder', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.createFolder('my_folder', ['Demo']);

    const listRoot = page.locator('#main-dashboard-list');
    await expect(listRoot.getByText('my_folder')).toBeVisible();

    await projectPage.clickDashboardItemInList(['my_folder', 'Demo'], 'main-dashboard-list');
  });

  test('can import a dashboard into the project', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto('testing');

    const importNavigationPromise = page.waitForURL(new RegExp('/import\\?project=testing$'));
    await projectPage.importDashboardButton.click();
    await importNavigationPromise;

    // Unique name, so that the test can be retried.
    const dashboardName = `imported_dashboard_${Date.now()}`;
    const dashboard = {
      kind: 'Dashboard',
      metadata: { name: dashboardName },
      spec: { duration: '1h', panels: {}, layouts: [] },
    };
    await page.getByRole('textbox').fill(JSON.stringify(dashboard));

    // The project of the page the import was started from is selected
    await expect(page.getByRole('combobox', { name: 'Project name' })).toHaveValue('testing');

    const dashboardNavigationPromise = page.waitForURL(`/projects/testing/dashboards/${dashboardName}`);
    await page.getByRole('button', { name: 'Import', exact: true }).click();
    await dashboardNavigationPromise;
  });

  test('can change current tab', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    const variablesNavigationPromise = page.waitForNavigation();
    await projectPage.clickTab('Variables');
    await variablesNavigationPromise;

    const datasourcesNavigationPromise = page.waitForNavigation();
    await projectPage.clickTab('Datasources');
    await datasourcesNavigationPromise;

    const dashboardsNavigationPromise = page.waitForNavigation();
    await projectPage.clickTab('Dashboards');
    await dashboardsNavigationPromise;
  });

  test('can create a variable', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.gotoVariablesTab();

    await projectPage.addVariableButton.click();
    const variableEditor = projectPage.getVariableEditor();
    await variableEditor.setName('list_var');
    await variableEditor.setDisplayLabel('List Var');
    await variableEditor.selectType('list');
    await variableEditor.selectSource('Static List Variable');
    await variableEditor.setListValue('test');
    await variableEditor.saveButton.click();

    await expect(projectPage.variableList).toContainText('$list_var');
  });

  test('keeps the settings of the variable list', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.gotoVariablesTab();

    const displayNameHeader = projectPage.variableList.getByRole('columnheader', { name: 'Display Name' });
    const versionHeader = projectPage.variableList.getByRole('columnheader', { name: 'Version' });
    await expect(displayNameHeader).toHaveAttribute('aria-sort', 'ascending');
    await expect(versionHeader).toBeHidden();

    await displayNameHeader.click();
    await expect(displayNameHeader).toHaveAttribute('aria-sort', 'descending');
    await projectPage.variableList.getByRole('button', { name: 'Columns' }).click();
    await page.getByRole('checkbox', { name: 'Version' }).check();
    await page.keyboard.press('Escape');
    await expect(versionHeader).toBeVisible();

    await page.reload();

    await expect(displayNameHeader).toHaveAttribute('aria-sort', 'descending');
    await expect(versionHeader).toBeVisible();
  });

  test('can create a secret', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.gotoSecretsTab();

    await projectPage.addSecretButton.click();
    const secretEditor = projectPage.getSecretEditor();
    await secretEditor.clickRadioOption('basicAuth');
    await secretEditor.setName('mysupersecret');
    await secretEditor.setBasicAuthUsername('mysuperusername');
    await secretEditor.setBasicAuthPassword('mysuperpassword');
    await secretEditor.saveButton.click();

    await expect(projectPage.secretList).toContainText('mysupersecret');
  });

  test('can create a datasource', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto(project);

    await projectPage.gotoDatasourcesTab();

    await projectPage.addDatasourceButton.click();
    const datasourceEditor = projectPage.getDatasourceEditor();
    await datasourceEditor.setName('my_ds');
    await datasourceEditor.setDisplayLabel('My personal datasource');
    await datasourceEditor.setDescription('This is a datasource for personal use');
    await datasourceEditor.setDefault(false);
    await datasourceEditor.setScrapeInterval('1m');
    await datasourceEditor.setURL('http://localhost:9090');
    await datasourceEditor.saveButton.click();

    await expect(projectPage.datasourceList).toContainText('my_ds');
  });

  test('can navigate to a folder from the dashboards tab', async ({ page }) => {
    const projectPage = new AppProjectPage(page);
    await projectPage.goto('testing');

    await projectPage.dashboardRow('TagFilter Folder').getByRole('link', { name: 'TagFilter Folder' }).click();

    await expect(page).toHaveURL('/projects/testing/folders/tagfilter-folder');
    await expect(page.getByRole('heading', { name: 'TagFilter Folder' })).toBeVisible();

    const dashboardLink = page
      .getByRole('list', { name: 'Folder contents' })
      .getByRole('link', { name: 'TagFilter Jupiter', exact: true });

    await expect(dashboardLink).toBeVisible();
    await dashboardLink.click();

    await expect(page).toHaveURL('/projects/testing/dashboards/tagfilter-jupiter');
    await expect(page.getByTestId('dashboard-toolbar')).toBeVisible();
  });
});
