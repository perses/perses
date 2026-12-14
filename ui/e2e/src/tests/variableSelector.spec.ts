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

import type { Locator, Page } from '@playwright/test';

import { describeWithBothComponentModes, test, expect } from '../fixtures/dashboardTest';

test.use({
  dashboardName: 'VariableSelector',
});

/** Values of the `var-<name>` query param, which mirrors the stored variable value (multiple values are comma-joined). */
function urlValues(page: Page, name: string): string[] {
  const value = new URL(page.url()).searchParams.get(`var-${name}`);
  return value === null ? [] : value.split(',');
}

/** Chip shown for a selected value of a multi-value list variable; close the list first so the option text does not match too. */
function chip(page: Page, variableName: string, label: string): Locator {
  return page.getByTestId(`variable-${variableName}`).getByText(label, { exact: true });
}

/**
 * The select-all control of the open list: the unnamed header checkbox ahead of the per-option ones in the MUI
 * selector, or the option row whose name ends with the selected count in the next selector.
 */
function selectAll(page: Page): Locator {
  return page
    .getByRole('checkbox')
    .first()
    .or(page.getByRole('option', { name: /selected$/i }));
}

/** The real options of the open list, without the select-all row. */
function options(page: Page): Locator {
  return page.getByRole('option', { name: /^(?!.*selected$)/i });
}

describeWithBothComponentModes('Dashboard: Variable selector', () => {
  test('single list variable picks an option and closes the list', async ({ page, dashboardPage }) => {
    const cluster = dashboardPage.getVariable('cluster');
    await expect(cluster).toHaveValue('prod');

    await cluster.click();
    await page.getByRole('option', { name: 'staging' }).click();

    await expect(cluster).toHaveValue('staging');
    await expect(page.getByRole('listbox')).toBeHidden();
    await expect.poll(() => urlValues(page, 'cluster')).toEqual(['staging']);
  });

  test('multiple list variable keeps the list open and adds a chip', async ({ page, dashboardPage }) => {
    const region = dashboardPage.getVariable('region');
    await expect(chip(page, 'region', 'us-east')).toBeVisible();

    await region.click();
    await page.getByRole('option', { name: 'eu-west' }).click();

    await expect(page.getByRole('listbox')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(chip(page, 'region', 'eu-west')).toBeVisible();
    await expect.poll(() => urlValues(page, 'region')).toEqual(['us-east', 'eu-west']);
  });

  test('select all under a typed filter only adds the matching options', async ({ page, dashboardPage }) => {
    const region = dashboardPage.getVariable('region');

    await region.fill('eu');
    await expect(options(page)).toHaveText(['eu-west', 'eu-central', 'eu-north']);
    await selectAll(page).click();

    await expect(region).toHaveValue('eu');
    await expect.poll(() => urlValues(page, 'region')).toEqual(['us-east', 'eu-west', 'eu-central', 'eu-north']);
  });

  test('select all without a filter selects the All option', async ({ page, dashboardPage }) => {
    const region = dashboardPage.getVariable('region');

    await region.click();
    await page.getByRole('option', { name: 'All', exact: true }).waitFor();
    await selectAll(page).click();
    await page.keyboard.press('Escape');

    await expect(chip(page, 'region', 'All')).toBeVisible();
    await expect.poll(() => urlValues(page, 'region')).toEqual(['$__all']);
  });

  test('text variable commits the typed value on blur', async ({ page, dashboardPage }) => {
    const namespace = dashboardPage.variableList.getByRole('textbox', { name: 'Namespace' });
    await expect(namespace).toHaveValue('default');

    await namespace.fill('monitoring');
    expect(urlValues(page, 'namespace')).toEqual([]);

    await namespace.blur();
    await expect.poll(() => urlValues(page, 'namespace')).toEqual(['monitoring']);
  });

  test('constant text variable is read-only', async ({ dashboardPage }) => {
    const owner = dashboardPage.variableList.getByRole('textbox', { name: 'Owner' });

    await expect(owner).toHaveValue('perses');
    await expect(owner).toHaveJSProperty('readOnly', true);
  });
});
