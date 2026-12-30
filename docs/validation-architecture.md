# Validation architecture

This page explains how Perses validates the resources it receives (dashboards, datasources, variables…), and how the
work is split between Go and [CUE](https://cuelang.org/). It is meant for contributors working on the server, the CLI or
the plugins.

CUE has three uses in Perses: data validation, described here, the [migration from Grafana](./migration.md), and the
[CUE SDK for Dashboard-as-Code](./dac/cue/README.md). This page only covers the first one.

The short version: **Go validates the Perses resources, CUE validates the plugins they contain.** The structure of a
dashboard, its layouts, its variables or the rules about default datasources are checked in Go. The content of each
plugin (the `spec` of a panel, a query, a variable, a datasource or an annotation) is checked against the CUE schema
provided by the plugin. This is what allows a plugin to be added at runtime without changing the server.

## Overview

When a resource is created or updated, it goes through the following stages. The first failing check stops the
validation and its error is returned to the client (HTTP 400). In a dashboard, the plugin checks report all the invalid
panels, variables or annotations at once. The diagram is a logical view: the model checks always come first, but the
order of the other checks differs between the entry points. For example, on the server, the destination of the proxy of
the local datasources is checked after the plugin checks and the custom lint rules.

```mermaid
flowchart TD
    input["JSON / YAML resource"]
    model["1. Model checks (Go)<br/>unmarshal of the resource"]
    rules["2. Resource checks (Go)<br/>variables, links, default datasources, server configuration"]
    plugins["3. Plugin checks (CUE)<br/>each plugin spec against its schema"]
    lint["4. Custom lint rules (CEL)<br/>dashboards only"]
    stored["Resource stored / 200 OK"]
    rejected["Rejected / 400 Bad Request"]

    input --> model --> rules --> plugins --> lint --> stored
    model -. error .-> rejected
    rules -. error .-> rejected
    plugins -. error .-> rejected
    lint -. error .-> rejected

    classDef cue fill:#e3f2fd,stroke:#1565c0,stroke-width:2px,color:#0d47a1
    class plugins cue
```

1. **Model checks**: the resource is decoded into its Go type. The decoding itself verifies the structure, and each type
   checks its own consistency.
2. **Resource checks**: rules that need more than one field of the resource, or the configuration of the server.
3. **Plugin checks**: each plugin found in the resource is validated against the CUE schema of the plugin.
4. **Custom lint rules**: rules written by the administrator of the server, for the dashboards (not the ephemeral
   dashboards). See [Custom lint rules](./configuration/custom-lint-rules.md).

## What Go checks

### Model checks

The resources are defined as Go types in [`pkg/model/api/v1`](https://github.com/perses/perses/tree/main/pkg/model/api/v1)
and, for the dashboard specification, in the [`perses/spec`](https://github.com/perses/spec) repository. Their
`UnmarshalJSON` and `UnmarshalYAML` methods call a `validate()` method, so a resource that can be decoded is already
consistent. For example, a dashboard checks that:

- its `kind` is `Dashboard`, and its metadata (name, project) is valid,
- its `spec` is not empty,
- every panel referenced by a layout (`$ref`) exists in `spec.panels`.

At this stage, the `spec` of a plugin is not checked: it is decoded as raw data.

### Resource checks

They are implemented in [`internal/api/validate`](https://github.com/perses/perses/tree/main/internal/api/validate):

- **Variables**: a variable name can't be only digits, and can't start with `__`, which is reserved for the built-in
  variables. The variables must not depend on each other in a cycle. On the server, the project and global variables
  are taken into account to compute this order.
- **Links**: the URL of a dashboard link must be relative or use an allowed scheme (`http`, `https`, `mailto`…), so that
  following a link can't execute a script (see
  [`link.go`](https://github.com/perses/perses/blob/main/internal/api/validate/link.go)).
- **Datasource proxy**: the `proxy` of a datasource plugin is decoded and validated in Go, with the types of
  `perses/spec` (e.g. the URL of an HTTP proxy can't be empty, the driver of an SQL proxy must be supported), in
  addition to the CUE schema of the plugin. This check doesn't need any plugin schema.
- **Default datasources**: there can be only one default datasource per plugin kind, among the local datasources of a
  dashboard, and among the project or global datasources.
- **Server configuration**: the timeout of the HTTP proxy of a datasource can't exceed the maximum set by the server,
  and the destination of the proxy must be allowed by the
  [datasource proxy configuration](./configuration/configuration.md#datasourceproxy-config). The local datasources and
  variables of a dashboard are refused when the configuration disables them, and the TTL of an ephemeral dashboard can't
  exceed the maximum TTL of the configuration.

## What CUE checks

The plugin checks are implemented in
[`internal/api/plugin/schema`](https://github.com/perses/perses/tree/main/internal/api/plugin/schema). They apply to
every plugin found in a resource:

| Resource                         | Plugins checked                                                          |
|----------------------------------|--------------------------------------------------------------------------|
| Dashboard or ephemeral dashboard | panels, queries of the panels, variables, annotations, local datasources |
| Datasource                       | the datasource plugin                                                    |
| Variable                         | the variable plugin (list variables)                                     |

For each plugin, the server looks for the schema matching its `kind` and, when given, the `version` and `registry` of
its `metadata`. If no schema is found, the validation fails. Otherwise, the plugin is unified with the schema and the
result must be valid with concrete values only (see
[`cue.go`](https://github.com/perses/perses/blob/main/internal/api/plugin/schema/cue.go)). A field that is missing, of
the wrong type, or out of the constraints of the schema is rejected.

The way to write the schema of a plugin is described in [CUE in Perses](./plugins/cue.md).

!!! note
    The CUE files of [`cue/model`](https://github.com/perses/perses/tree/main/cue/model) (`*_go_gen.cue`) are generated
    from the Go types of `pkg/model` with `make cue-gen`. They are used by the CUE SDK for Dashboard-as-Code, not by the
    server to validate the resources.

## Where validation runs

The same Go package (`internal/api/validate`) is used by the API and by the CLI, so most of the checks are the same
wherever the resource comes from. What changes is the information available: the CLI doesn't know the configuration of a
server, nor the variables of a project, unless it asks a server.

| Entry point                                        | Model checks | Resource checks                       | Plugin checks (CUE)                            | Custom lint rules            |
|----------------------------------------------------|--------------|---------------------------------------|------------------------------------------------|------------------------------|
| API: create or update a resource                   | yes          | yes                                   | yes, plugins loaded by the server              | yes, from the server config  |
| API: [`POST /api/validate/...`](./api/validate.md) | yes          | yes                                   | yes, plugins loaded by the server              | yes, from the server config  |
| `percli lint --plugin.path <path>`                 | yes          | yes, without the server configuration | yes, local plugins                             | with `--custom-rule.path`    |
| `percli lint --online`                             | yes          | yes, done by the server               | yes, done by the server                        | yes, fetched from the server |
| `percli lint --schema <file>`                      | yes          | yes, without the server configuration | dashboards only, against the downloaded schema | with `--custom-rule.path`    |

Without `--plugin.path`, `--online` or `--schema`, `percli lint` only decodes the resources (model checks), and
`--custom-rule.path` alone has no effect. See [`percli lint`](./cli.md#linter) for the usage.

The `--schema` mode validates the whole dashboard against the complete dashboard schema of a server (see
[Plugin schemas](#plugin-schemas)). Unlike the other modes, it also rejects the unknown or misspelled fields outside the
plugins, which are otherwise ignored when decoding the resource. Inside the plugins, the unknown fields are rejected in
every mode when the plugin schema is closed.

There are a few differences between the entry points:

- The name of a variable is verified when a project variable is created, by `POST /api/validate/...` and by
  `percli lint`, but not when
  a project variable is updated, nor when a global variable is created or updated.
- Only the creation or update of a datasource verifies that there is one default datasource per plugin kind among the
  existing datasources. A datasource reported as valid by `POST /api/validate/...` or `percli lint` can therefore be
  refused when it is saved.

## Plugin schemas

### Loading

A plugin module provides its schemas as CUE files of the `model` package, in the folder given by `schemasPath` in its
module definition, usually `schemas` (see [Create a plugin](./plugins/creation.md)). At startup, the server extracts the
plugin archives and loads the schemas of every module (see [Loading plugin](./configuration/load-plugin.md)). Each
schema must define a `kind` and a `spec`. The schemas are stored by plugin type (datasource, panel, query, variable,
annotation), by name, and by version and registry, so that several versions of the same plugin can be loaded side by
side.

A plugin in development mode, registered with `percli plugin start`, is loaded on top of them: when it matches the kind
and the metadata of a plugin, its schema takes precedence over the one of the archives. It is removed when
`percli plugin start` stops.

### Complete dashboard schema

The server can also generate a complete CUE schema of a dashboard, defined as `#Dashboard`. It is built at runtime from
the Go type of the dashboard and, for each plugin type, from the disjunction of the loaded schemas (see
[`dashboard.go`](https://github.com/perses/perses/blob/main/internal/api/plugin/schema/dashboard.go) and
[`merge.go`](https://github.com/perses/perses/blob/main/internal/api/plugin/schema/merge.go)). It therefore matches the
version of the server and the plugins it loads. It contains one schema per plugin name, the one of the plugin in
development mode first: when several versions of a plugin are loaded, only one of them is part of this schema.

The schemas are exposed by the API and the CLI:

| API                                 | CLI                                | Content                               |
|-------------------------------------|------------------------------------|---------------------------------------|
| `GET /api/v1/schemas/dashboards`    | `percli schema get dashboards`     | the complete dashboard schema         |
| `GET /api/v1/schemas/plugins`       | `percli schema get plugins`        | the schemas of all the loaded plugins |
| `GET /api/v1/schemas/plugins/:name` | `percli schema get plugins <name>` | the schema of one plugin              |

## Known limitations

A query schema is stored without its query type (e.g. `TimeSeriesQuery` or `LogQuery`). As a consequence, a query
using a plugin of the wrong type, like a `LogQuery` with the plugin `PrometheusTimeSeriesQuery`, passes the validation.

## See also

- [CUE in Perses](./plugins/cue.md): how to write the schema of a plugin.
- [Custom lint rules](./configuration/custom-lint-rules.md): how to write the custom lint rules.
- [Validate API](./api/validate.md): the validation endpoints.
- [Perses CLI](./cli.md#linter): the `lint` and `schema` commands.
