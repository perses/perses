Datasource Discovery
====================

Datasource discovery is a feature that allows you to automatically discover and register datasources in your
application. This feature is useful when you have a large number of datasources, and you don't want to manually register
them in your application.

Note: This feature can only be used when registering Global Datasources.

## Ownership and lifecycle

Each discovery entry is identified by its unique `name`. Every Global Datasource a discovery creates is stamped with a
server-managed `source.discovery` field recording the owning discovery name and type, and the time it was last produced
(`last_seen`). This ownership drives the automatic lifecycle:

- **Create / update:** on every refresh, a discovery creates the datasources it produces and updates the ones it already
  owns. An unchanged datasource recently refreshed is left untouched (no needless write).
- **Deletion after a grace period:** a datasource a discovery no longer produces is deleted once it has not been seen for
  the grace period — **twice the discovery's `refresh_interval`**. A datasource that was adopted but never refreshed by a
  cycle (zero `last_seen`) is never deleted on the basis of staleness.
- **Adoption:** a datasource with no `source` (created through the UI/percli/DaC, provisioned, or discovered before this
  field existed) is adopted the first time a discovery produces its name. A datasource owned by a **removed or renamed**
  discovery entry is likewise adopted by whichever live discovery now produces its name — an update, so there is no
  availability gap for the rename case.
- **Collision with another live discovery:** if a datasource is already owned by a *different, still-configured* discovery,
  the other discovery does not take it over; it logs a warning once and skips it.

**Multi-replica safety.** Perses has no leader election: every API-server replica runs every discovery independently
against the shared database. The `2 ×` grace margin absorbs a one-refresh-stale cross-replica read, so a replica with an
older view never deletes a datasource another replica has just (re)created. Deletions are keyed strictly off
`last_seen + grace`, never an immediate "owner disappeared" delete, which guarantees a renamed owner's first cycle adopts
the row before any replica would consider it orphaned.

Datasources left behind by a discovery entry that was removed entirely are cleaned up by a background reconciler on the
same grace schedule, so you never need to delete stale discovered datasources by hand.

## HTTP Service Discovery

Perses is able to discover datasources by querying an HTTP service that returns a list of Global Datasources.
The service must reply with:

- an HTTP 200 response
- the HTTP header Content-Type set to application/json
- a body containing a valid array of JSON

Perses will pull the list of datasources from the service at a configured interval. The list of datasources is then
stored in the Perses' database.

This discovery can easily replace the provisioning of datasources in your application in case you would like something
more dynamic.

### Configuration

To enable the HTTP service discovery, you need to add the following configuration to the Perses configuration file:

```yaml
datasource:
  global:
    discovery:
      - name: "my discovery"
        http_sd:
          url: "http://my-service.com/datasources"
```

If you want more details about how to fine-tune the HTTP config (like adding oauth2 authentication), you can check
the [complete configuration documentation](../configuration/configuration.md#httpsd-config).

## Kubernetes Service Discovery

Perses is able to discover datasources using the Kubernetes API to list the pods or the services. Based on the list of
pods or services found, Perses will generate the associated list of Global Datasources and save it into the database.

This discovery can be useful when you have various Prometheus instances running in your Kubernetes cluster, and you want
to automatically discover them and provide them to your users through Perses.

### Configuration

To enable the Kubernetes service discovery, you need to add the kubeSD config. Here is an example of how to configure it
if you would like to discover the k8s services:

```yaml
datasource:
  global:
    discovery:
    - name: "my discovery"
      kubernetes_sd:
        datasource_plugin_kind: "PrometheusDatasource"
        namespace: "my-namespace"
        service_configuration:
          enable: true
          port_name: "http"
          service_type: "ClusterIP"
        labels:
          app: prometheus
```

If you want more details about how to fine-tune the Kubernetes config, you can check
the [complete configuration documentation](../configuration/configuration.md#kubernetessd-config).
