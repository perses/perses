# Datasource

## Choose a scope

There are different scopes in which you can define a datasource, depending on how much you want it to be shared. More about scopes [here](../concepts/datasource-and-variable-scopes.md).

### Dashboard

We have extended the dashboard spec to include a list of datasources:

```typescript
interface DashboardSpec {
  // ... existing dashboard spec ...
  datasources: Record<string, DatasourceSpec>;
}
```

Of course, the scope of such definition is the dashboard where it is defined.
It cannot be used outside the dashboard.

### Project

In case you would like to share a datasource across different dashboards in the **same** project, you will need to
create a `Datasource`.

```yaml
kind: "Datasource"
metadata:
  name: <string>
  project: <string>
spec: <Datasource specification>
```

### Global

When we talk about scope and user permission in a REST API, the easiest way is to associate one permission per endpoint.
If we want to provide a datasource shared by all projects, then it makes sense to have a different object that is
living outside a project.

That’s why we have another resource called `GlobalDatasource`

```yaml
kind: "GlobalDatasource"
metadata:
  name: <string>
spec: <Datasource specification>
source: <Source specification> # Optional, read-only, server-managed
```

### Source (read-only)

`GlobalDatasource` objects created by a [datasource discovery](../configuration/datasource-discovery.md) carry a
server-managed `source` field recording their origin. It is read-only: any value sent by a client on create or update is
ignored. A datasource that was not created by a discovery (UI/percli/DaC, provisioning, or a pre-upgrade datasource) has
no `source`.

```yaml
# Set when the datasource is managed by a discovery configuration.
discovery:
  # The unique name of the owning discovery configuration.
  name: <string>
  # The kind of discovery: "kubernetes" or "http".
  type: <string>
  # The timestamp of the most recent discovery cycle that produced this datasource (RFC 3339).
  # It drives grace-period deletion: a datasource a discovery no longer produces is removed once
  # now - last_seen exceeds the grace period (twice the discovery's refresh interval). A datasource
  # that was adopted but not yet refreshed by a cycle has a zero last_seen and is never deleted on
  # the basis of staleness.
  last_seen: <RFC 3339 timestamp> # Optional
```

You can filter the list of global datasources by owning discovery with the `discovery_name` and `discovery_type` query
parameters, e.g. `GET /api/v1/globaldatasources?discovery_name=<name>`.

## Datasource specification

```yaml
display: <Display specification> # Optional

# If true, then it's the default datasource for the type defined in the plugin.
default: <boolean> | default = false # Optional

# The definition of the plugin datasource
plugin: <plugin>
```

### Plugin definition

```yaml
# The type of the datasource. For example, `PrometheusDatasource`
kind: <string>

# The actual definition of the datasource. It will depend on the type defined in the previous field `kind`
spec: <Plugin specification>
```

Please refer to the plugin documentation to know the definition of the `spec` field.

### Selecting / Referencing a Datasource

In the panels, you will be able to select a datasource. Like proposed in the first draft, the selector will be like
this:

```typescript
interface DatasourceSelector {
  kind: string;
  // name is the unique name of the datasource to use
  // If name is omitted, that effectively means "use the default datasource for this kind".
  name?: string;
}
```

The priority order is `"Local datasource in the dashboard" > "Project datasource" > "Global datasource"`.

So if by any chance you have a local datasource that is named exactly like a Project datasource, or a Global datasource,
we will consider that the user intentionally wanted to override the upper datasource. We will use the one with the
smallest scope.

### How to use the Perses' HTTP proxy

As described before, you can provide a proxy configuration that will be used by the Perses server to redirect any
queries to the datasource.

It means in the case of the Prometheus datasource,
if the field `directUrl` is not set then the FE needs to use the Perses server to contact the datasource.

For that, the FE will have to determinate which URL should be used to contact the Perses server based on what kind of
datasource is used.

* datasource is at project scope.

  ```
    var datasource; 
    if datasource.kind == 'Datasource'; then 
      url= '/proxy/projects' + datasource.metadata.project + '/datasources/' + datasource.metadata.name 
  ```

* datasource is at global scope.

  ```
    var datasource; 
    if datasource.kind == 'GlobalDatasource'; then 
      url= '/proxy/globaldatasources/' + datasource.metadata.name 
  ```

### How to use the Perses' SQL proxy

When using the `SQLProxy` kind, the Perses server takes the request body from the FE and executes the query
against the datasource's SQL database as opposed to redirecting the request like the `HTTPProxy` kind.

The FE can determine the URL for the SQL proxy the same way as the [HTTP proxy](#how-to-use-the-perses-http-proxy).

The method needs to be `POST` with the body in the request and the JSON schema should look like this:

```
  {
    "query": "select * from table limit 5"
  }
```  

## API definition

### `Datasource`

#### Get a list of `Datasource`

```bash
GET /api/v1/projects/<project_name>/datasources
```

URL query parameters:

- kind = `<string>` : should be used to filter the list of datasources with a specific kind
- default = `<boolean>` : should be used to filter the list of datasources to only have the default one. You should have
  one default datasource per kind
- name = `<string>` : should be used to filter the list of datasources based on the prefix name.

Example:

The following query should return an empty list or a list containing a single Prometheus datasource.

```bash
GET /api/v1/projects/<project_name>/datasources?kind=Prometheus&default=true
```

#### Get a single `Datasource`

```bash
GET /api/v1/projects/<project_name>/datasources/<datasource_name>
```

#### Create a single `Datasource`

```bash
POST /api/v1/projects/<project_name>/datasources
```

#### Update a single `Datasource`

```bash
PUT /api/v1/projects/<project_name>/datasources/<datasource_name>
```

#### Delete a single `Datasource`

```bash
DELETE /api/v1/projects/<project_name>/datasources/<datasource_name>
```

### `GlobalDatasource`

#### Get a list of `GlobalDatasource`

```bash
GET /api/v1/globaldatasources
```

URL query parameters:

- kind = `<string>` : should be used to filter the list of datasource with a specific kind
- default = `<boolean>` : should be used to filter the list of datasource to only have the default one. You should have
  one default datasource per kind
- name = `<string>` : should be used to filter the list of datasource based on the prefix name.
- discovery_name = `<string>` : filter to only return datasources managed by the named discovery configuration. Datasources without a `source` (see below) are excluded.
- discovery_type = `<string>` : filter by discovery mechanism type. Accepted values: `kubernetes`, `http`.

Example:

The following query should return an empty list or a list containing a single Prometheus datasource.

```bash
GET /api/v1/globaldatasources?kind=Prometheus&default=true
```

The following query returns all datasources managed by the `kube-prod` Kubernetes discovery:

```bash
GET /api/v1/globaldatasources?discovery_name=kube-prod&discovery_type=kubernetes
```

#### `source` field

`GlobalDatasource` objects carry an optional read-only `source` field set by the server:

```yaml
source:
  discovery:
    name: <string>   # name of the discovery configuration that manages this datasource
    type: <string>   # discovery type: "kubernetes" or "http"
```

- **`source` is absent** — the datasource was not created by a discovery process. It may have been created through the API (UI, percli, DaC), provisioned, or discovered before the version that introduced this field.
- **`source` is set** — the datasource is managed by the named discovery configuration. The server stamps and preserves this field automatically; it is read-only.

#### Get a single `GlobalDatasource`

```bash
GET /api/v1/globaldatasources/<name>
```

#### Create a single `GlobalDatasource`

```bash
POST /api/v1/globaldatasources
```

#### Update a single `GlobalDatasource`

```bash
PUT /api/v1/globaldatasources/<name>
```

#### Delete a single `GlobalDatasource`

```bash
DELETE /api/v1/globaldatasources/<name>
```
