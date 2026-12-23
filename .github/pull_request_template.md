<!--
  See the contributing guide for detailed guidance about contributing.
  https://github.com/perses/perses/blob/main/CONTRIBUTING.md
-->

# Description

<!-- Context useful to a reviewer -->

# Screenshots

<!-- If there are UI changes -->

# Benchmarks

<!-- If there are native authorization, search index, datasource proxy or Grafana migration changes, paste the benchstat output comparing the base and this branch -->

# Checklist

- [ ] Pull request has a descriptive title and context useful to a reviewer.
- [ ] Pull request title follows the `[<catalog_entry>] <commit message>` naming convention using one of the
  following `catalog_entry` values: `FEATURE`, `ENHANCEMENT`, `BUGFIX`, `BREAKINGCHANGE`, `DOC`,`IGNORE`.
- [ ] All commits have [DCO signoffs](https://github.com/probot/dco#how-it-works).

## UI Changes

- [ ] Changes that impact the UI include screenshots and/or screencasts of the relevant changes.
- [ ] Code follows the [UI guidelines](https://github.com/perses/perses/blob/main/ui/ui-guidelines.md).
- [ ] E2E tests are stable and unlikely to be flaky.
  See [e2e](https://github.com/perses/perses/tree/main/ui/e2e#visual-tests) docs for more details. Common issues include:
  - Is the data inconsistent? You need to mock API requests.
  - Does the time change? You need to use consistent time values or mock time utilities.
  - Does it have loading states? You need to wait for loading to complete.

## Native Authorization Changes

- [ ] Changes that can affect the native authorization performance include the `benchstat` comparison between the base
  and this branch, and every regression is justified.
  See [Native authorization changes](https://github.com/perses/perses/blob/main/CONTRIBUTING.md#native-authorization-changes).

## Search Index Changes

- [ ] Changes that can affect the search index performance include the `benchstat` comparison between the base and
  this branch, and every regression is justified.
  See [Search index changes](https://github.com/perses/perses/blob/main/CONTRIBUTING.md#search-index-changes).

## Datasource Proxy Changes

- [ ] Changes that can affect the datasource proxy performance include the `benchstat` comparison between the base
  and this branch, and every regression is justified.
  See [Datasource proxy changes](https://github.com/perses/perses/blob/main/CONTRIBUTING.md#datasource-proxy-changes).

## Grafana Migration Changes

- [ ] Changes that can affect the Grafana migration performance include the `benchstat` comparison between the base
  and this branch, and every regression is justified.
  See [Grafana migration changes](https://github.com/perses/perses/blob/main/CONTRIBUTING.md#grafana-migration-changes).
