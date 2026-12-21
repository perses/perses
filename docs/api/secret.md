# Secret

When defining a datasource, you will probably need to provide a basic authentication, a certificate, or a token to be
used when the Perses backend will contact your Datasource.

We have two different objects to store sensitive data: `GlobalSecret` and `Secret`.
You should use one or the other depending on which object your datasource corresponds to.

- To store sensitive data for a `GlobalDatasource`, you need to create a `GlobalSecret`.
- For a `Datasource` object or a datasource defined directly in a dashboard, you need to create a `Secret`. `GlobalSecret` cannot be used here.

A `Secret` is defined like that:

```yaml
kind: "Secret"
metadata:
  project: <string>
  name: <string>
spec: <secret_specification>
```

And a `GlobalSecret`:

```yaml
kind: "GlobalSecret"
metadata:
  name: <string>
spec: <secret_specification>
```

See the next section to get details about the `<secret_specification>`

## Secret specification

NOTE: Basic Auth, Authorization, OAuth and SigV4 are mutually exclusive.
Use one of the authenticators, do not combine multiple authenticators.

```yaml
basicAuth: <Basic Auth specification> # Optional

# The HTTP authorization credentials for the targets.
authorization: <Authorization specification> # Optional

# The OAuth credentials used to connect to targets.
oauth: <OAuth specification> # Optional

# The AWS Signature Version 4 configuration used to sign the requests sent to the targets.
sigv4: <SigV4 specification> # Optional

# Config used to connect to the targets.
tlsConfig: <TLS Config specification> # Optional
```

### Basic Auth specification

```yaml
username: <string>
password: <string> # Optional
passwordFile: <filename> # Optional
```

### Authorization specification

```yaml
type: <string> | default = "Bearer" # Optional

# The HTTP credentials like a Bearer token.
# One of credentials or credentialsFile is required, and they are mutually exclusive.
credentials: <string> # Optional
credentialsFile: <filename> # Optional
```

### OAuth Config specification

```yaml
# ClientID is the application's ID.
clientID: <string>
# ClientSecret is the application's secret.
clientSecret: <string>
clientSecretFile: <filename> # Optional
# TokenURL is the resource server's token endpoint URL. 
# This is a constant specific to each server.
tokenURL: <string> 
# Scopes specifies optional requested permissions.
scopes: 
- <string> # Optional
# EndpointParams specifies additional parameters for requests to the token endpoint.
endpointParams: <map[string][]string> # Optional
# AuthStyle optionally specifies how the endpoint wants the
# client ID & client secret sent. The zero value means to
# auto-detect.
authStyle: <int> # Optional 
```

### SigV4 specification

```yaml
# The AWS region of the service (e.g. us-east-1). Only its format is checked, not that the region exists.
region: <string>
# The name of the AWS service the requests are signed for (e.g. aps, monitoring).
serviceName: <string>

# The static credentials. accessKey must be set together with one of secretKey or secretKeyFile,
# and secretKey and secretKeyFile are mutually exclusive.
# When they are omitted, the credentials of the Perses server are used (see below).
accessKey: <string> # Optional
secretKey: <string> # Optional
secretKeyFile: <filename> # Optional

# The IAM role to assume to sign the requests. It is assumed with the static credentials if any,
# with the credentials of the Perses server otherwise.
roleArn: <string> # Optional
# The external ID used when assuming the role. It requires roleArn.
externalId: <string> # Optional
```

NOTE: The `region` is only checked against the format of an AWS region name (for example `us-east-1`, `us-gov-west-1`
or `cn-north-1`). Perses doesn't verify that the region exists.

NOTE: Without `accessKey`, the requests are signed with the identity of the Perses server (environment, shared
configuration, instance or container role...). This is refused unless the administrator sets
`datasource.proxy.http.sigv4.allow_default_credentials` to `true`. It also applies when `roleArn` is set without
`accessKey`, since the role is then assumed with the identity of the server.

WARNING: The IAM policy attached to the credentials is the only limit on the AWS actions a datasource can call.
`allowedEndpoints` filters on the HTTP method and path, but AWS JSON APIs select the action with the `X-Amz-Target`
header (and Query APIs in the body), so it can't restrict the actions. For example, a CloudWatch datasource that allows
`POST /` lets its users call any action the identity is allowed to, such as `PutMetricData`. Give the identity a
read-only policy, for example for CloudWatch:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["cloudwatch:GetMetricData", "cloudwatch:ListMetrics"],
      "Resource": "*"
    }
  ]
}
```

NOTE: The calls made to retrieve the credentials (for example STS `AssumeRole` or the instance metadata) don't go
through the datasource proxy network guard. See the
[DatasourceProxy config](../configuration/configuration.md#datasourceproxy-config) for the details.

WARNING: The UI secret editor doesn't support `sigv4` yet. Opening a sigv4 secret in it and saving it drops the `sigv4`
block, and the datasource then sends unsigned requests. Manage the sigv4 secrets with `percli` or the API until the editor supports them.

### TLS Config specification

```yaml
# CA certificate to validate API server certificate with. At most one of ca and ca_file is allowed.
ca: <secret> # Optional
caFile: <filename> # Optional

# Certificate and key for client cert authentication to the server.
# At most one of cert and certFile is allowed.
# At most one of key and keyFile is allowed.
cert: <secret> # Optional
certFile: <filename> # Optional
key: <secret> # Optional
keyFile: <filename> # Optional

# ServerName extension to indicate the name of the server.
# https://tools.ietf.org/html/rfc4366#section-3.1
serverName: <string> # Optional

# Disable validation of the server certificate.
insecureSkipVerify: <boolean> | default = false # Optional
# Minimum acceptable TLS version. Accepted values: TLS10 (TLS 1.0), TLS11 (TLS
# 1.1), TLS12 (TLS 1.2), TLS13 (TLS 1.3).
# If unset, Perses will use Go default minimum version, which is TLS 1.2.
# See MinVersion in https://pkg.go.dev/crypto/tls#Config.
minVersion: <string> # Optional
# Maximum acceptable TLS version. Accepted values: TLS10 (TLS 1.0), TLS11 (TLS
# 1.1), TLS12 (TLS 1.2), TLS13 (TLS 1.3).
# If unset, Perses will use Go default maximum version, which is TLS 1.3.
# See MaxVersion in https://pkg.go.dev/crypto/tls#Config.
maxVersion: <string> # Optional
```

### Example

```yaml
kind: "Secret"
metadata:
  project: <string>
  name: <string>
spec:
  authorization:
    type: "Bearer"
    credentials: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
  tlsConfig:
    insecureSkipVerify: false
```

## API definition

### `Secret`

#### Get a list of `Secret`

```bash
GET /api/v1/projects/<project_name>/secrets
```

URL query parameters:

- name = `<string>` : filters the list of secrets based on their names (prefix).

#### Get a single `Secret`

```bash
GET /api/v1/projects/<project_name>/secrets/<secret_name>
```

#### Create a single `Secret`

```bash
POST /api/v1/projects/<project_name>/secrets
```

#### Update a single `Secret`

```bash
PUT /api/v1/projects/<project_name>/secrets/<secret_name>
```

#### Delete a single `Secret`

```bash
DELETE /api/v1/projects/<project_name>/secrets/<secret_name>
```

### Global `Secret`

#### Get a list of global `Secret`

```bash
GET /api/v1/globalsecrets
```

URL query parameters:

- name = `<string>` : filters the list of global secrets based on their names (prefix).

#### Get a single global `Secret`

```bash
GET /api/v1/globalsecrets/<name>
```

#### Create a single global `Secret`

```bash
POST /api/v1/globalsecrets
```

#### Update a single global `Secret`

```bash
PUT /api/v1/globalsecrets/<name>
```

#### Delete a single global `Secret`

```bash
DELETE /api/v1/globalsecrets/<name>
```
