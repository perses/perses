# Dashboard

Dashboards are the central feature of Perses—the place where users spend most of their time exploring and understanding observability data. A dashboard brings together multiple visualizations on a single page, allowing you to monitor and investigate data from different sources without repeatedly typing queries. By saving these queries and their visual representations, dashboards make investigations faster and more consistent.

A dashboard can be created through the UI or managed [as-code](./dashboard-as-code.md) and it belongs to a [project](./project.md).

A dashboard relies on one or more [datasources](./datasource.md) to fetch its data. Datasources serve as the connection point between Perses and the observability backends.

A dashboard can include [variables](../concepts/variable.md), that allow users to interactively change the query scopes, filter data, or customize dashboard views without modifying the underlying dashboard configuration, making dashboards more flexible and reusable.

A dashboard's visual elements consist of a set of panels. Each panel displays specific data in the form of charts, tables, or other visualization types, allowing users to quickly interpret metrics, traces, logs or profiles. Panels are plugged to the datasources via their configured queries, which are written in the relevant datasource’s query language and specify the exact data to retrieve from this datasource. These queries can also make use of the configured variables to allow dynamic query scope for the end user.

The structured format of Perses dashboards is designed to provide an [open, standardized specification](./open-specification.md) that fosters interoperability across observability tools and serves as a solid foundation for managing dashboards as code.

Perses also supports [migration](../migration.md) from Grafana dashboards to its own data model, making it easy to onboard and reuse existing visualizations without starting from scratch.

## Panel groups and tabs

Panels are organized in panel groups, which can be collapsed, repeated by a variable, or shown only for some variable values.

By default, a dashboard displays all its panel groups one after the other. A dashboard can instead organize its panel groups in tabs: a tab bar is displayed at the top of the dashboard, and each tab holds its own panel groups. Only the panel groups of the selected tab are displayed, so the panels of the other tabs don't run their queries.

- The selected tab is saved in the URL (`?tab=<name>`), so a link opens the dashboard on the same tab. When the URL has no tab, or a tab that doesn't exist anymore, the dashboard opens on its default tab.
- Viewing a panel in full screen, including from a link, selects the tab holding this panel.

In edit mode:

- The **Use Tabs** button of the toolbar switches the dashboard to tabs: all its panel groups go in a first tab. The **Remove Tabs** button then removes the tabs after a confirmation: all the panel groups are kept, one after the other in the order of the tabs.
- The buttons next to the tab bar add a tab, and rename, move or delete the selected tab. Deleting a tab deletes its panel groups and their panels. The last tab can't be deleted.
- Each tab has a label and a name. The name is derived from the label when the tab is created, and it doesn't change when the tab is renamed, so links to the tab keep working. It can be changed from the JSON editor.
- The **move to another tab** button of a panel group header moves the group to another tab. A panel can be moved to a panel group of another tab from the panel editor.

See the [dashboard API](../api/dashboard.md) for the format of the tabs layout.
