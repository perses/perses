# Configuration

Perses is configured via command-line flags and a configuration file

## Flags available

```bash
  -config string
    	Path to the YAML configuration file for the API. Configuration settings can be overridden when using environment variables.
  -log.format string
    	log format. Possible value: text, json (default "text")
  -log.level string
    	log level. Possible value: panic, fatal, error, warning, info, debug, trace (default "info")
  -log.method-trace
    	include the calling method as a field in the log. Can be useful to see immediately where the log comes from
  -pprof
    	Enable pprof
  -web.hide-port
    	If true, the address listened to receive the HTTP requests is not logged when the server starts
  -web.listen-address string
    	The address to listen on for HTTP requests, web interface and telemetry. (default ":8080")
  -web.telemetry-path string
    	Path under which to expose metrics. (default "/metrics")
  -web.tls-cert-file string
    	The path to the cert to use for the HTTPS server. It is reloaded when the file changes.
  -web.tls-cipher-suites string
    	Comma-separated list of TLS cipher suite names
  -web.tls-client-ca-file string
    	The path to the CA certificates (PEM) used to verify the client certificates. When set, every client must present a certificate signed by one of them (mTLS), including the health probes. Only these CAs are trusted, not the system ones. It is reloaded when the file changes, but the established connections are not verified again.
  -web.tls-curve-preferences string
    	Comma-separated list of TLS curves (key exchange mechanisms), e.g. "X25519MLKEM768,X25519,CurveP256". Replaces Go's default list, including its post-quantum curves; the order is ignored.
  -web.tls-key-file string
    	The path to the key to use for the HTTPS server. It is reloaded when the file changes.
  -web.tls-max-version string
    	Maximum TLS version (e.g., "1.2", "1.3")
  -web.tls-min-version string
    	Minimum TLS version (e.g., "1.2", "1.3")
```

Example:

```bash
perses --config=./config.yaml --log.method-trace
```

## Configuration File

This service can be configured using a yaml file or the environment variable.

Note: you can use both, environment variable will override the yaml configuration.

```yaml
database:
  file: # the configuration when you want to use the filesystem as a database. Note that you can configure it using the flags, which gives you the choice to not create a configuration file just for that.
    folder: "/path/to/the/database/storage" # It's the path where the file will be read/ stored
    extension: "yaml" # The extension of the files read / stored. "yaml" or "json" are the only extension accepted. Yaml is the default one
```

Note: to have the corresponding environment variable, you have to append all previous keys in the YAML and put it in
uppercase. Every environment variable for this config are prefixed by `PERSES`

For example, the environment variable corresponding to the file extension of the file DB would be:

```bash
PERSES_DATABASE_FILE_EXTENSION=yaml
```

When you have a list of objects, you can use the index to specify the object you want to configure.
For example, to configure the first provisioning folder, the environment variable would be:

```bash
PERSES_PROVISIONING_FOLDERS_0="/path/to/the/folder"
```

Another example, to configure the name of the globaldatasource discovery, the environment variable would be:

```bash
PERSES_DATASOURCE_GLOBAL_DISCOVERY_0_NAME="my-discovery"
```

### Definition

The file is written in YAML format, defined by the scheme described below. Brackets indicate that a parameter is optional.

Generic placeholders are defined as follows:

* `<boolean>`: a boolean that can take the values `true` or `false`
* `<duration>`: a duration matching the regular expression `((([0-9]+)y)?(([0-9]+)w)?(([0-9]+)d)?(([0-9]+)h)?(([0-9]+)m)?(([0-9]+)s)?(([0-9]+)ms)?|0)`, e.g. `1d`, `1h30m`, `5m`, `10s`
* `<filename>`: a valid path in the current working directory
* `<path>`: a valid URL path
* `<int>`: an integer value
* `<secret>`: a regular string that is a secret, such as a password
* `<string>`: a regular string
* `<kind>`: a string that can take the values `Dashboard`, `Datasource`, `EphemeralDashboard`, `Folder`, `GlobalDatasource`, `GlobalRole`, `GlobalRoleBinding`, `GlobalVariable`, `GlobalSecret`, `Project`, `Role`, `RoleBinding`, `Secret`, `User` or `Variable` (not case-sensitive)

```yaml
# Use it in case you want to prefix the API path.
# This can be useful if you are running Perses behind a reverse proxy.
# By default, the API is served with the path /api.
# With this config, it will be served with the path <api_prefix>/api
# Example: "/perses"
api_prefix: <string> # Optional
  
# It contains any configuration that changes the API behavior like the endpoints exposed or if the permissions are activated.
security: <Security config> # Optional

# Database configuration 
database: <Database config> # Optional

# Dashboard configuration
dashboard: <Dashboard config> # Optional

# If provided, Perses server will look to the different folders configured and populate the database based on what it is found
# Be careful: the data coming from the provisioning folder will totally override what exists in the database.
provisioning: <Provisioning config> # Optional

# This configuration allows to fine tune the datasource feature. (To disable, or for discovery)
datasource: <Datasource config> # Optional

# This configuration allows to fine tune the variable feature
variable: <Variable config> # Optional

# The config for the ephemeral dashboard feature. This is the way to activate the feature.
ephemeral_dashboard: < EphemeralDashboard config > # Optional

# Any configuration related to the UI itself
frontend: <Frontend config> # Optional

# The configuration to access and load the runtime plugins 
plugin: <Plugin config> # Optional

# The configuration of the search feature. You can customize the search engine used and the indexation of the resources.
search: <Search config> # Optional

# The configuration to export the traces of the Perses server with the OpenTelemetry protocol (OTLP).
opentelemetry: <OpenTelemetry config> # Optional

# Features that are not stable yet. Behavior and config may change in the future.
experimental: <Experimental config> # Optional
```

### Security config

```yaml
# A flag that will disable any HTTP POST, PUT and DELETE endpoint in the API.
# It will also change the UI to reflect this config, by removing any action button and will prevent the access to a form.
readonly: <boolean> | default = false # Optional
  
# Cookie configuration
cookie: <Cookie config> # Optional
  
# It contains the config regarding the time to live of the refresh/access token.
authentication: <Authentication config> # Optional

# It contains any configuration that changes authorization behavior like default permissions
authorization: <Authorization config> # Optional

# When it is true, the authentication and authorization config are considered.
# And you will need a valid JWT token to contact most of the endpoints exposed by the API
# If no other authorization provider is set, and enable_auth is set to true, then the perses
# native authorization provider will be used
enable_auth: <boolean> | default = false # Optional

# The secret key used to encrypt and decrypt sensitive data stored in the database such as the password of the basic auth for a datasource.
# In case authentication is enabled, it is also used to encrypt the access and refresh token used for authentication.
# Therefore, if auth is enabled, and you did not set this key, Perses will not start and will return an error.
# Also note the key size must be exactly 32 bytes long as we are using AES-256 to encrypt the data.
# One way to generate a valid key could be one of the following command (using only visible characters):
# LC_ALL=C tr -dc '[:graph:]' < /dev/urandom | head -c 32
# openssl rand -base64 24 | head -c 32
encryption_key: <secret> # Optional

# The path to the file containing the secret key.
encryption_key_file: <filename> # Optional

# Configuration for CORS (cross-origin resource sharing).
cors: <CORS config> # Optional

# Configuration of the Content-Security-Policy header sent with the pages of the UI.
content_security_policy: <Content Security Policy config> # Optional

# List of absolute directories from which Secrets and GlobalSecrets are allowed to read files
# (basicAuth.passwordFile, authorization.credentialsFile, oauth.clientSecretFile, sigv4.secretKeyFile,
# tlsConfig.caFile/certFile/keyFile).
# Symlinks are resolved, and the file must remain inside one of these directories.
# When empty (default), any file reference in a Secret or GlobalSecret is rejected.
# This prevents users allowed to create secrets from exfiltrating arbitrary files from the Perses server.
secret_file_allowed_directories: # Optional
  - <string>
```

#### Cookie config

```yaml
# Set the same_site cookie attribute and prevents the browser from sending the cookie along with cross-site requests.
# The main goal is to mitigate the risk of cross-origin information leakage.
# This setting also provides some protection against cross-site request forgery attacks (CSRF)
same_site: < enum | possibleValue = 'strict' | 'lax' | 'none' > | default = lax # Optional

# Set to true if you host Perses behind HTTPS. Default is false
secure: <boolean> | default = false # Optional
```

#### Authentication config

```yaml
# It is the time to live of the access token. By default, it is 15 minutes.
access_token_ttl: <duration> | default = 15min # Optional

# It is the time to live of the refresh token. The refresh token is used to get a new access token when it is expired.
# By default, it is 24 hours.
refresh_token_ttl: <duration> | default = 24h # Optional

# Set it to true to remove the Sign-up page and the endpoint that creates users, also for the administrators.
# Native users (with a password) are then created through the provisioning. OAuth and OIDC users are not affected: they are still created at their first login.
# It is forced to true when the authentication is enabled without the native provider.
# When the native provider is enabled together with an OAuth or OIDC provider, set it to true: see "Sign-up and role bindings" in the security documentation.
disable_sign_up: <boolean> | default = false # Optional

# Authentication providers
providers: <Authentication providers> # Optional
```

##### Authentication providers

Check the [helpers](./oauth-configuration-helpers.md) to help you to configure the different providers.

```yaml
# Enable the native authentication providers
enable_native: <boolean> | default = false # Optional

# List of the OIDC authentication providers
oidc:
  - <OIDC provider> # Optional
# List of the OIDC authentication providers
oauth:
  - <OAuth provider> # Optional
# Kubernetes authentication provider
kubernetes: <Kubernetes provider> # Optional
```

##### OIDC provider

```yaml
# The id of the provider that will be used in the URLs (must be unique for all providers)
slug_id: <string>

# A verbose name for the provider. Will be used to visually identify it in the frontend.
name: <string>

# The Client ID of the Perses application into the provider
client_id: <secret>

# The Client Secret of the Perses application into the provider
client_secret: <secret>

# The path to a file containing the client secret
client_secret_file: <filename> # Optional

device_code:
  # Allow to use a different Client ID for the device code flow
  client_id: <secret> # Optional
  # Allow to use a different Client Secret for the device code flow
  client_secret: <secret> # Optional
  # The path to a file containing the client secret
  client_secret_file: <filename> # Optional
  # Allow using different Scopes for the device code flow
  scopes:
  - <string> # Optional

client_credentials:
  # Allow using a different Client ID for the client credentials flow
  client_id: <secret> # Optional
  # Allow using a different Client Secret for the client credentials flow
  client_secret: <secret> # Optional
  # The path to a file containing the client secret
  client_secret_file: <filename> # Optional
  # Allow using different Scopes for the client credentials flow
  scopes:
  - <string> # Optional

# The callback URL for authorization code (Have to be <your URL> + /api/auth/providers/oidc/{slug}/callback)
# If not set it will get it from the request.
redirect_uri: <string> # Optional

# The needed scopes to authenticate a user in the provider. It's not mandatory because it will depend on the provider
scopes:
  - <string> # Optional

# Some configuration of the HTTP client used to make the requests to the provider
http: <Authentication provider HTTP Config>

# The provider issuer URL
issuer: <string>

# A custom discovery URL if different from {issuer}/.well-known/openid-configuration
discovery_url: <string> # Optional

# Disable PKCE verification
disable_pkce: <boolean> | default = false # Optional

# The additional url params that will be appended to /authorize provider's endpoint
url_params:
  <string>: <string> # Optional

# Logout is the configuration used to perform OIDC logout
logout:
  # Setting this to true will redirect the user to the provider's logout endpoint after the logout process.
  # If false, the user will be logged out from Perses only.
  enabled: <boolean> | default = false # Optional
  # A config option to use a different query parameter for the redirect uri on logout. Some providers (e.g. Cognito) require this.
  logout_redirect_param_name: <string> | default = post_logout_redirect_uri # Optional

# Name of the userinfo property to use as the "login" of the user.
# If not set, or not present in the userinfo response, it falls back to the email, then to the subject.
custom_login_property: < enum | possibleValue = 'name' | 'given_name' | 'family_name' | 'middle_name' | 'nickname' | 'preferred_username' | 'email' > # Optional

# List of the upstream token claims that Perses should persist in its own JWT, and optionally map to Perses roles.
claims:
  - <Claim config> # Optional
```

##### OAuth provider

```yaml
# The id of the provider that will be used in the URLs (must be unique for all providers)
slug_id: <string>

# A verbose name for the provider. Will be used to visually identify it in the frontend.
name: <string>

# The Client ID of the Perses application into the provider
client_id: <secret>

# The Client Secret of the Perses application into the provider
client_secret: <secret>

# The path to a file containing the client secret
client_secret_file: <filename> # Optional

device_code:
  # Allow using a different Client ID for the device code flow
  client_id: <secret> # Optional
  # Allow using a different Client Secret for the device code flow
  client_secret: <secret> # Optional
  # The path to a file containing the client secret
  client_secret_file: <filename> # Optional
  # Allow using different Scopes for the device code flow
  scopes:
    - <string> # Optional

client_credentials:
  # Allow using a different Client ID for the client credentials flow
  client_id: <secret> # Optional
  # Allow using a different Client Secret for the client credentials flow
  client_secret: <secret> # Optional
  # The path to a file containing the client secret
  client_secret_file: <filename> # Optional
  # Allow using different Scopes for the client credentials flow
  scopes:
    - <string> # Optional

# The callback URL for authorization code (Have to be <your URL> + /api/auth/providers/oauth/{slug}/callback)
# If not set it will get it from the request.
redirect_uri: <string> # Optional

# The needed scopes to authenticate a user in the provider
scopes:
  - <string> # Optional

# Some configuration of the HTTP client used to make the requests to the provider
http: <Authentication provider HTTP Config>

# The provider Authorization URL
auth_url: <string>

# The provider Token URL
token_url: <string>

# The provider User Infos URL
user_infos_url: <string>

# The provider Device Auth URL
# If we want to use the device code flow, we need to provide this URL, otherwise an error will fire saying
# it's not supported.
device_auth_url: <string> # Optional

# Name of the property to get "login" from user infos API (if not in the default list ["login", "username"] )
# The login is mandatory to store in the database the name of the user.
custom_login_property: <string> # Optional

# List of the upstream token claims that Perses should persist in its own JWT, and optionally map to Perses roles.
claims:
  - <Claim config> # Optional
```

###### Claim config

```yaml
# The name of the claim in the upstream access token (e.g. "roles", "groups").
claim_name: <string>

# Map the values of the claim to Perses roles.
mappings:
  - # The value of the claim to match.
    claim_value: <string>
    # The name of the role granted when the claim contains the value.
    # When project is empty, it refers to a GlobalRole. Otherwise, it refers to a Role of the given project.
    role_name: <string>
    # The project of the Role. Leave it empty to refer to a GlobalRole.
    project: <string> # Optional
```

##### Kubernetes provider

```yaml
# Determines if the Kubernetes authentication provider is enabled. This provider must be enabled
# alongside the kubernetes authorization provider, and cannot be used alongside any other
# authentication providers
enable: <boolean>

```

###### Authentication provider HTTP Config

```yaml
# Request timeout
timeout: <duration> | default = 1m # Optional

# TLS configuration.
tls_config: <TLS config> # Optional
```

#### Authorization config

```yaml
# Authorization provider
provider: <Authorization providers> # Optional
```

##### Authorization Providers

```yaml
# native authorization provider
native:
  <Native provider>
# Kubernetes authorization provider
kubernetes: <Kubernetes authorization provider> # Optional
```

##### Native provider
```yaml
# Determines if the native authorization provider is enabled. If security.enable_auth is set to true and the
# Kubernetes authorization provider is not enabled, then this value will be automatically set to true
enable: <boolean> #Optional
# Time interval that check if the RBAC cache need to be refreshed with db content. Only for SQL database setup.
check_latest_update_interval: <duration> | default = 30s # Optional

# Default permissions for guest users (logged-in users)
guest_permissions:
  - <Permissions> # Optional
```

##### Permissions

```yaml
# Actions authorized by the permission
actions:
  - <enum= "read" | "create" | "update" | "delete" | "*">
# Resource kinds that are concerned by the permission
scopes:
  - <enum= kind | "*">
```


##### Kubernetes authorization provider
```yaml
# Must be enabled alongside the Kubernetes authentication provider.
enable: <boolean>
# The active user in the kubeconfig should have "create" permissions for the `TokenReview` and 
# `SubjectAccessReview` resources. If the kubeconfig parameter isn't set, the pods service account token
#  will be used
kubeconfig: <string> # Optional
# query per second (QPS) the k8s client will use with the apiserver
qps: <int> | default = 500  # Optional
# burst QPS the k8s client will use with the apiserver
burst: <int> | default = 1000  # Optional
# time an authorizer allow response will be cached for
authorizer_allow_ttl: <duration> | default = 5m  # Optional
# time an authorizer denied will be cached for
authorizer_deny_ttl: <duration> | default = 30s  # Optional
# time an authenticator response will be cached for
authenticator_ttl: <duration> | default = 2m  # Optional
```

#### CORS config

```yaml
# Enable CORS middleware.
# See also: https://fetch.spec.whatwg.org/#cors-protocol
enable: <boolean> | default = false # Optional

# Configure the value of the Access-Control-Allow-Origin response header.
# Each value is an exact origin (`scheme://host[:port]`, e.g. `https://perses.dev`), or `*` to allow every origin.
# DEPRECATED: the wildcard patterns, where '*' matches 0 or more characters and '?' matches 1 character
# (e.g. `https://*.example.com`), are deprecated and will be removed in v0.58.0. List the exact origins instead.
# The patterns can allow more origins than expected: `https://*example.com` also allows `https://evilexample.com`,
# and a `*` label matches one or more labels while the labels on its left are ignored, so `https://*.example.com`
# also allows `https://a.b.example.com` and `https://admin.*.example.com` also allows `https://victim.example.com`.
# See https://github.com/perses/perses/issues/4721.
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Access-Control-Allow-Origin
allow_origins: <string[]> | default = ["*"] # Optional

# Configure the value of the Access-Control-Allow-Methods response header.
# If left empty, the header will be filled from the `Allow` header specified
# in the request.
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Access-Control-Allow-Methods
allow_methods: <string[]> | default = [] # Optional

# Configure the value of the Access-Control-Allow-Headers response header. 
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Access-Control-Allow-Headers
allow_headers: <string[]> | default = [] # Optional

# Configure the value of the Access-Control-Allow-Credentials response header.
# The browsers reject the requests with credentials answered with the response header `Access-Control-Allow-Origin: *`.
# The entries of `allow_origins` are checked in order, and the origins matched by `*` receive this header. Hence, when
# `enable` and `allow_credentials` are true, Perses refuses to start if `allow_origins` is not set (its default value is
# `["*"]`) or if its first entry is `*`, as every origin would receive `Access-Control-Allow-Origin: *`.
# DEPRECATED: `*` placed after other entries of `allow_origins` (e.g. `["https://app.example.com", "*"]`) while
# `allow_credentials` is true is deprecated and will be rejected in v0.58.0. Only the origins matched by an entry
# before `*` can send requests with credentials. See https://github.com/perses/perses/issues/4721.
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Access-Control-Allow-Credentials
allow_credentials: <boolean> | default = false # Optional

# Configure the value of Access-Control-Expose-Headers response header.
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Access-Control-Expose-Headers
expose_headers: <string[]> | default = [] # Optional

# Configure how long (in seconds) the results of a preflight request can be cached.
max_age: <integer> | default = 0 # Optional
```

#### Content Security Policy config

```yaml
# Stop sending the Content-Security-Policy header with the pages of the UI.
# See also: https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CSP
disable: <boolean> | default = false # Optional

# The value of the Content-Security-Policy header. It can be written on several lines.
# The default policy only allows the scripts served by Perses (the UI and the plugins) to run: the inline scripts,
# the inline event handlers and the javascript: URLs are blocked.
# See the security considerations (https://perses.dev/perses/docs/security/) for the details of the default policy.
policy: <string> | default = "script-src 'self' 'unsafe-eval'; object-src 'none'; base-uri 'self'" # Optional
```

### Database config

```yaml
# Config in case you want to use a file DB.
# Prefer the SQL config in case you are running multiple Perses instances.
# When no database is configured, a file DB stored in the folder "./local_db" is used.
file: <Database file config> # Optional

# The SQL config. It cannot be used at the same time as the file config.
sql: <Database SQL config> # Optional
```

#### Database File config

```yaml
# The path to the folder containing the database
folder: <filename>

# The file extension and so the file format used when storing and reading data from/to the database
extension: <string> | default = yaml # Optional

# Whether the database is case-sensitive.
# Be aware that to reflect this config, metadata.project and metadata.name from the resources managed can be modified before the insertion in the database.
case_sensitive: <boolean> | default = false # Optional
```

#### Database SQL config

This is the configuration to connect to a SQL database. Note that Perses will create the tables needed to store the data if they do not exist. The database user must have the rights to create tables.

!!! warning
    PostgreSQL is not supported. Prefer to use MySQL or MariaDB.

```yaml
# TLS configuration.
tls_config: <TLS config> # Optional

# Username used for the connection
user: <secret> # Optional

# The path to a file containing the username
user_file: <filename> # Optional

# The password associated to the user. Mandatory if the user is set
password: <secret> # Optional

# The path to a file containing a password
password_file: <filename> # Optional

# Network type. For example "tcp"
net: <string> # Optional

# The network address. If set then `net` is mandatory. Example: "localhost:3306"
addr: <secret> # Optional

# The path to a file containing the network address
addr_file: <filename> # Optional

# Database name
db_name: <string>
collation: <string> # Optional

# Max packet size allowed
max_allowed_packet: <int> # Optional

# Server public key name
server_pub_key: <string> # Optional

# Dial timeout
timeout: <duration> # Optional

# I/O read timeout
read_timeout: <duration> # Optional

# I/O write timeout
write_timeout: <duration> # Optional

# Allow all files to be used with LOAD DATA LOCAL INFILE
allow_all_files: <boolean> | default = false # Optional

# Allows the cleartext client side plugin
allow_cleartext_passwords: <boolean> | default = false # Optional

# Allows fallback to unencrypted connection if server does not support TLS
allow_fallback_to_plaintext: <boolean> | default = false # Optional

# Allows the native password authentication method. When unset, the driver default (true) is used.
allow_native_passwords: <boolean> | default = true # Optional

# Allows the old insecure password method
allow_old_passwords: <boolean> | default = false # Optional

# Check connections for liveness before using them. When unset, the driver default (true) is used.
check_conn_liveness: <boolean> | default = true # Optional

# Return number of matching rows instead of rows changed
client_found_rows: <boolean> | default = false # Optional

# Prepend table alias to column names
columns_with_alias: <boolean> | default = false # Optional

# Interpolate placeholders into query string
interpolate_params: <boolean> | default = false # Optional

# Allow multiple statements in one query
multi_statements: <boolean> | default = false # Optional

# Parse time values to time.Time
parse_time: <boolean> | default = false # Optional

# Reject read-only connections
reject_read_only: <boolean> | default = false # Optional

# Whether the database is case-sensitive.
# Be aware that to reflect this config, metadata.project and metadata.name from the resources managed can be modified before the insertion in the database.
case_sensitive: <boolean> | default = false # Optional

# Maximum amount of time a connection may be reused. Keep it shorter than the server's wait_timeout
# to avoid reusing connections the server has already closed.
conn_max_lifetime: <duration> | default = 3m # Optional

# Maximum amount of time a connection may be idle before it is closed.
conn_max_idle_time: <duration> | default = 1m # Optional

# Maximum number of open connections to the database. A value <= 0 means unlimited.
max_open_conns: <int> # Optional

# Maximum number of connections in the idle connection pool. A value <= 0 keeps the Go default (2).
max_idle_conns: <int> # Optional
```

### TLS config

See the [TLS Config](../api/secret.md#tls-config-specification) specification.

### Provisioning config

```yaml
interval: <duration> | default = 1h # Optional

# Can be used to update provisioning on change instead of waiting for the configured interval.
# Interval is still used to reconcile the state.
enable_watch: <boolean> | default = false # Optional

# List of folder that Perses will read periodically. 
# Every known data found in the different folders will be injected in the database regardless what exist.
folders:
  - <string>
```

### Variable config

```yaml
global:
  # It is used to disable the global variable feature.
  # Note that if the global datasource is disabled, the global variable will also be disabled.
  disable: <boolean> | default = false # Optional

project:
  # It is used to disable the project variable feature.
  # Note that if the global datasource and the project datasource are disabled,
  # then the project variable will also be disabled.
  disable: <boolean> | default = false # Optional

# When used is preventing the possibility to add a variable directly in the dashboard spec.
disable_local: <boolean> | default = false # Optional
```

### Datasource config

```yaml
global:
  # It is used to disable the global datasource feature.
  # It will also remove the associated proxy.
  # Also, since the global variable depends on the global datasource, it will also disable the global variable feature.
  disable: <boolean> | default = false # Optional
  discovery: 
  - <GlobalDatasourceDiscovery config> # Optional

project:
  # It is used to disable the project datasource feature.
  # It will also remove the associated proxy.
  disable: <boolean> | default = false # Optional

# When used is preventing the possibility to add a datasource directly in the dashboard spec.
# It will also disable the associated proxy.
disable_local: <boolean> | default = false # Optional

# Configuration of the datasource proxy: the destinations it is allowed to reach, and the configuration specific to each kind of proxy.
proxy: <DatasourceProxy config> # Optional
```


#### DatasourceProxy config

The datasource proxy forwards the requests to the URL (or connects to the SQL host) defined in the datasource spec, which
is provided by the users. Without restriction, anyone allowed to create a datasource, or to use the unsaved proxy
endpoints, could use Perses to reach any service accessible from the Perses server and read its response
(Server-Side Request Forgery): the Perses API itself, the cloud metadata endpoints, the Kubernetes API, etc.

The destination is verified when a datasource (or a secret defining an OAuth token URL) is saved and before a request is
proxied. More importantly, it is verified at connection time on every IP address the destination resolves to (including
the redirections followed to get an OAuth token), so it cannot be bypassed with a DNS name pointing to a forbidden IP
address. A URL containing credentials (`http://user:password@host`) is refused: use a secret instead.

The following networks are **denied by default**:

- loopback: `127.0.0.0/8`, `::1`
- "this" network (`0.0.0.0/8`) and unspecified addresses (`::`)
- link-local: `169.254.0.0/16`, `fe80::/10`
- cloud metadata and credentials endpoints: `169.254.169.254` (AWS, GCP, Azure, OpenStack, Oracle, DigitalOcean...),
  `169.254.170.2` (AWS ECS), `169.254.170.23` and `fd00:ec2::23` (AWS EKS Pod Identity), `fd00:ec2::254` (AWS IPv6),
  `100.100.100.200` (Alibaba Cloud), `168.63.129.16` (Azure WireServer), `192.0.0.192` (Oracle Cloud, legacy)
- multicast, reserved and broadcast addresses: `224.0.0.0/4`, `240.0.0.0/4`, `ff00::/8`
- deprecated IPv4-compatible addresses (`::/96`), Teredo (`2001::/32`) and local-use NAT64 (`64:ff9b:1::/48`)
- when Perses is running in a Kubernetes cluster, the IP of the Kubernetes API service (`KUBERNETES_SERVICE_HOST`)

When an IP address is part of both an allowed network (`allowed_networks`) and a denied network (the built-in ones,
`denied_networks` and `deny_private_networks`), **the most specific network wins** (the longest prefix). On equal
prefix lengths, the allowed network wins. For example:

- allowing `127.0.0.0/8` allows the loopback interface (same prefix as the built-in denied network);
- allowing `10.0.0.0/8` doesn't allow the Kubernetes API service IP (denied as a single IP address), you have to allow
  this IP address explicitly;
- allowing `169.254.0.0/16` doesn't allow `169.254.169.254` (denied as a single IP address);
- denying `10.1.0.0/16` while allowing `10.0.0.0/8` denies `10.1.0.0/16`.

IPv4-mapped IPv6 addresses (`::ffff:127.0.0.1`), NAT64 (`64:ff9b::/96`) and 6to4 (`2002::/16`) addresses are verified
against the IPv4 address they embed.

Unix sockets are never allowed for the SQL datasources.

IPv4 addresses must be written in the dotted-decimal notation (e.g. `10.0.0.1`). The other notations (e.g. `2130706433`,
`0x7f000001`, `127.1` or `0177.0.0.1`) are refused, as they are not interpreted the same way by every resolver.

Private networks are allowed by default, as this is where the datasources usually are. Use `deny_private_networks`,
`denied_networks` or `allowed_hosts` to restrict them.

The fields at the root of this section apply to every kind of proxy (HTTP and SQL). The configuration specific to a kind
of proxy lives in a dedicated section (e.g. `http`).

```yaml
# When not empty, it is the exhaustive list of hosts the proxy can reach.
# An entry is an exact hostname (e.g. "prometheus.example.com"), a wildcard matching any subdomain (e.g. "*.monitoring.svc")
# or an IP address. The port must not be provided.
# Note: the denied networks still apply to the IP addresses these hosts resolve to.
# Note: the host of the OAuth token URL defined in the secrets must be part of this list as well.
allowed_hosts: # Optional
  - <string>

# A list of IP addresses or CIDRs that are allowed.
# When an IP address is part of both an allowed and a denied network, the most specific network wins (see above).
# For example, use ["127.0.0.0/8", "::1/128"] if your datasources are running on the same host as Perses.
allowed_networks: # Optional
  - <string>

# A list of IP addresses or CIDRs that are denied, in addition to the built-in ones.
denied_networks: # Optional
  - <string>

# When true, the private networks are denied as well:
# 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10, fc00::/7 and fec0::/10.
deny_private_networks: <boolean> | default = false # Optional

# Configuration specific to the proxy of the datasources of kind HTTPProxy.
http: <HTTPProxy config> # Optional
```

When Perses is using an HTTP proxy configured through the environment (`HTTP_PROXY`, `HTTPS_PROXY`), the connection is
made to this proxy, which is trusted. The final destination is then verified upfront by resolving its name from the
Perses server. If the name can only be resolved by the proxy, only the static verification applies: use `allowed_hosts`
(or the proxy's own access control) to strictly restrict the destinations in this situation.
A datasource cannot target the address of this proxy, neither directly (i.e. when the proxy is bypassed with `NO_PROXY`)
nor through the proxy itself.

The AWS credential calls made for the datasources signing their requests with SigV4 (a `sigv4` secret) are **not**
verified by the guard: the STS `AssumeRole` calls, the EC2 and ECS instance metadata and the web identity token exchange
use the HTTP client of the AWS SDK. The hosts of these calls come from the endpoint rules of the AWS SDK and from the
environment of the Perses server (`AWS_ENDPOINT_URL_STS`, `AWS_ENDPOINT_URL`, `AWS_ROLE_ARN`...), not from the users of
Perses: the region of the secret can only select an endpoint in the domain of an AWS partition (e.g. `amazonaws.com`),
never an arbitrary host. Routing them through the guard would also break the VPC endpoints when the private networks are
denied. The signed requests sent to the datasource still go through the guard, like any other request of the proxy.

Example of a strict configuration, only allowing the datasources running in the `monitoring` namespace of a Kubernetes
cluster:

```yaml
datasource:
  proxy:
    allowed_hosts:
      - "*.monitoring.svc"
      - "*.monitoring.svc.cluster.local"
    http:
      allowed_schemes:
        - https
```

Example of a strict configuration when the datasources are authenticated with OAuth (client credentials) through a
secret. The host of the OAuth token URL defined in the secrets (here `auth.example.com`) must be allowed as well,
otherwise saving the secret is refused, and the requests to the datasources using it are refused:

```yaml
datasource:
  proxy:
    allowed_hosts:
      # The datasources
      - "prometheus.example.com"
      - "*.thanos.example.com"
      # The OAuth token URL of the secrets, e.g. https://auth.example.com/oauth2/token
      - "auth.example.com"
    http:
      allowed_schemes:
        - https
```

Example denying the private networks, while still allowing the network where the datasources are running.
As the most specific network wins, the Kubernetes API service IP and the cloud metadata endpoints remain denied even if
they are part of the allowed network:

```yaml
datasource:
  proxy:
    deny_private_networks: true
    allowed_networks:
      - "10.20.0.0/16"
```

Example allowing the datasources running on the same host as Perses (e.g. `http://localhost:9090`):

```yaml
datasource:
  proxy:
    allowed_networks:
      - "127.0.0.0/8"
      - "::1/128"
```

Example keeping the proxy opened, i.e. allowing every destination like before the verification was introduced.
As the most specific network wins, allowing `0.0.0.0/0` and `::/0` is not enough: every built-in denied network has to
be allowed explicitly, with the same (or a more specific) prefix.

!!! warning
    This configuration lets anyone allowed to create a datasource (or to use the unsaved proxy endpoints) reach any
    service accessible from the Perses server, including the cloud metadata endpoints (and so the credentials of the
    machine) and the Kubernetes API. Only use it if every user able to create a datasource is fully trusted, and never
    with `security.enable_auth` set to `false`.

```yaml
datasource:
  proxy:
    allowed_networks:
      # loopback and "this" network
      - "127.0.0.0/8"
      - "0.0.0.0/8"
      # link-local
      - "169.254.0.0/16"
      - "fe80::/10"
      # cloud metadata and credentials endpoints
      - "169.254.169.254/32"
      - "169.254.170.2/32"
      - "169.254.170.23/32"
      - "100.100.100.200/32"
      - "168.63.129.16/32"
      - "192.0.0.192/32"
      - "fd00:ec2::254/128"
      - "fd00:ec2::23/128"
      # multicast, reserved and broadcast
      - "224.0.0.0/4"
      - "240.0.0.0/4"
      - "ff00::/8"
      # unspecified, IPv6 loopback, deprecated IPv4-compatible addresses, Teredo and local-use NAT64
      - "::/96"
      - "2001::/32"
      - "64:ff9b:1::/48"
      # when Perses is running in a Kubernetes cluster: the IP of the Kubernetes API service (KUBERNETES_SERVICE_HOST)
      - "10.96.0.1/32"
```

Even with this configuration, the URLs containing credentials, the schemes other than `http` and `https`, the Unix
sockets of the SQL datasources, and the direct requests to the HTTP proxy configured through the environment remain
refused.

#### HTTPProxy config

Each datasource has its own pool of connections, so every limit below applies per datasource.
Keeping connections open saves the TCP and TLS handshakes of the next requests, but each idle connection holds a socket and some memory.
When running Perses with a large number of datasources, you may want to lower the idle connection limits.

```yaml
# The list of URL schemes an HTTP datasource is allowed to use. Only "http" and "https" are supported.
allowed_schemes: # Optional. Default: ["http", "https"]
  - <string>

# Limits the total number of connections (in use and idle) that Perses opens, for a given datasource, to a given host.
# Once the limit is reached, the new requests wait until a connection is available, or until they are canceled.
# It can be used to protect Perses (file descriptors) and the datasources from a burst of queries.
# Zero means no limit.
max_conns_per_host: <int> | default = 0 # Optional

# Limits the number of idle connections kept open, for a given datasource, across all hosts.
max_idle_conns: <int> | default = 100 # Optional

# Limits the number of idle connections kept open, for a given datasource, to a given host.
# A datasource usually talks to a single host, so it is in practice the number of idle connections kept per datasource.
max_idle_conns_per_host: <int> | default = 10 # Optional

# The maximum amount of time allowed to establish a connection to a datasource,
# when the datasource doesn't define its own timeout (or sets it to 0).
# When not set, it is 30s, or max_timeout if max_timeout is set to a lower value.
default_timeout: <duration> | default = 30s # Optional

# The highest timeout a datasource can define in its spec (see the `timeout` field of the HTTPProxy spec).
# A datasource can only lower the timeout: the effective timeout is min(datasource timeout, max_timeout).
# A datasource defining a timeout greater than max_timeout is rejected when it is saved,
# and its timeout is clamped to max_timeout when it is used (for example, if max_timeout has been lowered since then).
# Note: after lowering max_timeout, the datasources that define a greater timeout keep working (with the clamped timeout),
# but any update of these datasources is rejected until their timeout is lowered or removed.
# Be careful when increasing it: a long timeout keeps goroutines and sockets busy against unreachable hosts,
# which can be abused to exhaust the resources of the Perses server.
# It must be greater than or equal to default_timeout.
max_timeout: <duration> | default = default_timeout # Optional

# Settings of the datasources authenticated with a secret of kind sigv4 (AWS Signature Version 4).
sigv4: # Optional
  # When true, a sigv4 secret without accessKey signs the requests with the AWS identity of the Perses server
  # (default AWS credential chain, including to assume the roleArn of the secret).
  # Be careful: every user able to create a secret and a datasource can then act with this identity, and assume any role
  # it is allowed to assume (unless the trust policy of the role requires an external ID they don't know).
  # Only enable it if this identity has no more permissions than what these users are allowed to access.
  # When false, such a datasource is refused with a 403.
  allow_default_credentials: <boolean> | default = false # Optional

  # The largest request body, in bytes, a sigv4 datasource accepts.
  # The body is read in memory to be hashed, so a request over the limit is refused with a 413.
  max_body_bytes: <int> | default = 4194304 # Optional
```

#### GlobalDatasourceDiscovery config

```yaml
# The name of the discovery config. It uniquely identifies this discovery configuration and is used as the ownership key for datasources managed by it. Must be unique across all discovery entries.
# WARNING: renaming a discovery entry does not migrate its datasources. The renamed entry skips the datasources owned
# by the old name, so they are no longer updated, and nothing deletes them. Once every Perses instance runs with the
# new name, delete them (GET /api/v1/globaldatasources?discovery_name=<old name> lists them): the renamed entry
# recreates the ones it still discovers at its next refresh.
name: <string>

# Refresh interval to run the discovery
refresh_interval: <duration> | default = 5m # Optional

# HTTP-based service discovery provides a more generic way to generate a set of global datasource and serves as an interface to plug in custom service discovery mechanisms.
# It fetches an HTTP endpoint containing a list of zero or more global datasources.
# The target must reply with an HTTP 200 response.
# The HTTP header Content-Type must be application/json, and the body must be valid array of JSON.
http_sd: <HTTPSD Config> # Optional

# Kubernetes SD configurations allow retrieving global datasource from Kubernetes' REST API
# and always staying synchronized with the cluster state.
kubernetes_sd: <KubernetesSD Config> # Optional
```

##### HTTPSD Config

```yaml
# URL of the HTTP server exposing the global datasource list to retrieve.
url: <url>
# The HTTP authorization credentials for the targets.
# Basic Auth, authorization, oauth, native_auth and k8s_auth are mutually exclusive. Use one of them.
basic_auth: <Basic Auth specification> # Optional
oauth: <Oauth specification> # Optional
authorization: <Authorization specification> # Optional
native_auth: <Native Auth specification> # Optional
k8s_auth: <K8s Auth specification> # Optional

# Config used to connect to the targets.
tls_config: <TLS config> # Optional

headers:
  <string>: <string> # Optional
```

###### Oauth specification

See the [OAuth](../api/secret.md#oauth-config-specification) specification.

###### Native Auth specification

```yaml
# The login of a Perses user, used to authenticate against a Perses server with the native authentication.
login: <string>

# The password of the user.
password: <secret>
```

###### K8s Auth specification

```yaml
# The path to the kubeconfig file used to authenticate the requests.
# If not set, the in-cluster configuration (service account token) is used.
kubeconfig: <filename> # Optional
```

###### Basic Auth specification

See the [BasicAuth](../api/secret.md#basic-auth-specification) specification.

###### Authorization specification

See the [Authorization](../api/secret.md#authorization-specification) specification.

##### KubernetesSD Config

```yaml
# The name of the datasource plugin that should be filled when creating datasources found.
datasource_plugin_kind: <string>

# Kubernetes namespace to constraint the query to only one namespace.
# Leave empty if you are looking for datasource cross-namespace.
namespace: <string> # Optional

# Configuration when you want to discover the services in Kubernetes.
# Exactly one of service_configuration and pod_configuration must be enabled.
service_configuration: <KubeServiceDiscovery Config> # Optional

# Configuration when you want to discover the pods in Kubernetes.
# Exactly one of service_configuration and pod_configuration must be enabled.
pod_configuration: <KubePodDiscovery Config> # Optional

# The labels used to filter the list of resource when contacting the Kubernetes API.
labels:
  <string>: <string> # Optional

# Configuration to automatically mark one of the discovered datasources as the default.
default: <DiscoveryDefault Config> # Optional
```

##### DiscoveryDefault Config

```yaml
# When true, the first discovered datasource whose labels and annotations match the filters below
# will be marked as the default datasource.
enable: <boolean> | default = false # Optional

# Label key/value pairs that the discovered resource must have to be selected as the default.
# All specified labels must be present on the resource.
labels:
  <string>: <string> # Optional

# Annotation key/value pairs that the discovered resource must have to be selected as the default.
# All specified annotations must be present on the resource.
annotations:
  <string>: <string> # Optional
```

##### KubeServiceDiscovery Config

```yaml
# If set to true, Perses server will discovery the service
enable: <boolean> | default = false # Optional

# Name of the service port for the target.
port_name: <string> # Optional

# Number of the service port for the target.
port_number: <int32> # Optional

# The type of the service.
service_type: < enum | possibleValue = 'ClusterIP' | 'NodePort' | 'LoadBalancer' | 'ExternalName' > # Optional
```

##### KubePodDiscovery Config

```yaml
# If set to true, Perses server will discover the pods
enable: <boolean> | default = false # Optional

# Name of the container the target address points to.
container_name: <string> # Optional
  
# Name of the container port.
container_port_name: <string> # Optional
  
# Number of the container port.
container_port_number: <int32> # Optional
```

### EphemeralDashboard config

```yaml
# When true user will be able to use the ephemeral dashboard at project level
enable: <bool> | default = false # Optional

# The interval at which to trigger the cleanup of ephemeral dashboards, based on their TTLs.
cleanup_interval: <duration> | default = 1d # Optional

# The maximum time to live a user can set on an ephemeral dashboard. A request with a greater TTL is rejected.
# When not set, there is no limit.
max_ttl: <duration> # Optional
```

### Frontend config

```yaml
# When it is true, Perses won't serve the frontend anymore.
disable: <bool> | default = false # Optional

# Contains the content to be display in a banner at the top of each page along with the severity of the information
banner: <Banner config> # Optional

# Enables keyboard shortcuts in the UI
enable_keyboard_shortcuts: <bool> | default = true # Optional

# Enables the dashboard "lock" button that pins every plugin to its latest available version.
enable_lock_mode: <bool> | default = false # Optional

# Activating the different kind of explorer supported.
explorer: <Explorer config>

# Lists of dashboards you would like to display in the UI home page
# The legacy flat list of dashboard selectors is still supported but deprecated.
important_dashboards:
  - <Important Dashboard Group config> # Optional

# The markdown content to be displayed on the UI home page
information: <string> # Optional

# The images to display in place of the Perses logo
logo: <Logo config> # Optional

# TimeRange configuration
time_range: <TimeRange config> # Optional

# AutoRefresh configuration
auto_refresh: <AutoRefresh config> # Optional

# Defaults used when a user has not selected their own preference
default_user_preferences:
  timezone: <IANA timezone or "local"> # Optional, default = local
  rows_per_page: <10 | 25 | 50 | 100> # Optional, default = 25
  theme: <"light" | "dark"> # Optional, default = light
```

#### Banner config

```yaml
# The severity of the information to be displayed in the banner. It will change the color of the banner.
severity: <enum | possibleValue = 'info' | 'warning' | 'error'> | default = info # Optional
# The content of the information to be displayed in the banner. It can be html content.
message: <string>
```

#### Logo config

Each image replaces the Perses logo at one place of the UI. When a URL is not set, the Perses logo is kept at this place.
A URL can be an `http` or `https` URL, a path starting with `/` (e.g. `/static/logo.svg`, served by a reverse proxy in
front of Perses), or a `data` URL that embeds the image in the configuration (e.g. `data:image/svg+xml;base64,...`).
The browsers of the users load the image directly from this URL. A path is used as is, it is not prefixed with
`api_prefix`: if Perses is served under `/perses` and the reverse proxy serves the image under this prefix, the path
must include it (e.g. `/perses/static/logo.svg`).

A `data` URL is part of the response of `/api/config`, which the UI loads before displaying anything. Prefer a small
image for a `data` URL (e.g. an optimized SVG), and use an `http` or `https` URL for a bigger one.

If an image can't be loaded, the Perses logo is displayed instead.

```yaml
# URL of the image displayed in the navigation bar, at the top left of every page.
# The image is scaled to fit in 130x32 pixels (64x32 pixels on small screens) and is displayed on the dark blue background of the bar.
navbar_url: <string> # Optional

# URL of the image displayed on the sign-in, sign-up and authentication error pages.
# The image is scaled to fit in 394x116 pixels.
sign_in_url: <string> # Optional
```

#### Explorer config

```yaml
# When true, the explorer feature will be enabled in the UI.
enable: <bool> | default = false
```

#### TimeRange config

```yaml
# The different relative timerange options available in dashboards and explorer
# Use duration format. The display will be computed automatically. Eg: "5m: will be display "Last 5 minutes"
# The options are sorted from the shortest to the longest duration.
options: <duration[]> | default = [ "5m", "15m", "30m", "1h", "6h", "12h", "24h", "7d", "14d" ] # Optional
# Allow you to disable the custom time range (absolute time range)
disable_custom:  <bool> | default = false # Optional
# Allow you to disable the zoom actions (extend or half current time range)
disable_zoom:  <bool> | default = false # Optional
```

#### AutoRefresh config

```yaml
# Allow you to disable dashboard auto-refresh (refresh interval picker hidden; refreshInterval and ?refresh= ignored)
disable:  <bool> | default = false # Optional
# Use duration format. The display will be computed automatically. Eg: "5s: will be display "5 seconds" 0s value means Off
options: <duration[]> | default = [ "0s", "5s", "10s", "15s", "30s", "60s" ]
```

#### Important Dashboard Group config

```yaml
# Optional title displayed above the configured entries
title: <string> # Optional

# Optional description displayed below the title
description: <string> # Optional

# Dashboards or projects displayed in this group. At least one entry is required.
dashboards:
  - <Dashboard Selector config>
```

Important dashboard groups can also be set through environment variables, e.g.:

```bash
PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_TITLE="Quick links"
PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_DASHBOARDS_0_PROJECT="perses"
PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_DASHBOARDS_0_DASHBOARD="Demo"
```

#### Dashboard Selector config

```yaml
# The project name (dashboard.metadata.project)
project: <string>

# The dashboard name (dashboard.metadata.name)
# When omitted, all dashboards from the project are considered important
dashboard: <string> # Optional
```

### Plugin config

```yaml
# The path to the folder containing the plugins
# The default value depends if Perses is running in a container or not.
path: <path> | default = ("plugins" | "/etc/perses/plugins") # Optional

# The list of paths to the directories containing the archived plugins. It allows to specify multiple directories for the archived plugins.
# When Perses is starting, it will extract any archive found in the folders specified in this attribute in the folder specified in the `path` attribute.
archive_paths: 
    - <path> | default = ("plugins-archive" | "/etc/perses/plugins-archive") # Optional

# Allow use of plugins in dev mode.
enable_dev: <bool> | default = false # Optional

# The list of plugin or module activated. Leave empty if you want to activate all plugins found in the `path` directory.
# If not empty, only the plugins whose name is in this list will be activated.
# The name can be the name of the plugin or the name of the module. For example, you can put `Prometheus` to enable the Prometheus module that contains query, variables and datasource plugin.
# Use either Enabled or Disabled. Both can not be used at the same time.
enabled:
    - <string> # Optional
# The list of plugin or module deactivated. Leave empty if you want to activate all plugins found in the `path` directory.
# If not empty, the plugins whose name is in this list will be deactivated.
# The name can be the name of the plugin or the name of the module. For example, you can put `Prometheus` to disable the Prometheus module that contains query, variables and datasource plugin.
# Use either Enabled or Disabled. Both can not be used at the same time.
disabled:
  - <string> # Optional
```

### Dashboard config

```yaml
custom_lint_rules:
  - <CustomLintRule config> # Optional
```

#### CustomLintRule config

Refer to the associated [documentation](./custom-lint-rules.md) for more details.

```yaml
# The name of the custom lint rulea
name: <string>

# The target of the custom lint rule. It is a JSONPath expression.
target: <string>

# The assertion of the custom lint rule. It is a valid CEL expression. 
# The value is the result of the target. The result of the assertion must be a boolean.
assertion: <string>

# The message to display when the assertion is false. 
message: <string>

# If set to true, the custom lint rule is disabled.
disable: <bool> | default = false # Optional
```

### Search config

```yaml
# The interval when it checks if the index cache needs to be refreshed with db content. Only for SQL database setup.
check_latest_update_interval: <duration> | default = 30s # Optional

# The list of characters that will be excluded from the search engine.
excluded_chars: <list of strings> # Optional

# The keys used for indexing the resources in the search engine.
# Adding more keys will allow to search for more attributes of the resources. 
# For example, if you add "spec.display.name" in the list of keys, you will be able to search for a dashboard by its display name.
# But the more keys you add, the more time it will take to index the resources and the more memory it will take to store the index. So be careful when adding keys.
# Example of keys:
# - "metadata.name": it will index the name of the resource (that was the default behavior before the search feature was added)
# - "metadata.tags": it will index the tags of the resource (if it has any)
# - "spec.display.name": it will index the display name of the resource (if it has one)
# - "spec.panels.@dig:display.name": It will index the display name of all panels in a dashboard. The @dig is used to dig into the panels array and index the display name of each panel.
# We are using gjson to find the value of the key in the resource. So you can use any valid gjson path to index the value you want.
# Syntax is available here: https://github.com/tidwall/gjson/blob/master/SYNTAX.md
index_keys:
  dashboard: <list of strings | default = ["metadata.name", "spec.display.name"]> # Optional
```

### OpenTelemetry config

Perses can export the traces of its server with the OpenTelemetry protocol (OTLP), to a receiver like an OpenTelemetry
Collector.

When enabled, Perses creates a span for each HTTP request it receives (except the `/metrics` and
`<api_prefix>/api/v1/health` endpoints, called very often by Prometheus and the probes), and for each request it sends
to an HTTP datasource through the proxy.

The trace context is read from and propagated with the W3C `traceparent`, `tracestate` and `baggage` headers, so a
request coming from a traced application (like a portal embedding Perses panels) and its queries to the datasource are
part of the same trace. The header policy of an HTTP datasource (`allowHeaders` / `dropHeaders`) applies to these
headers too: with `allowHeaders`, list them to propagate the trace context to the datasource.

```yaml
# Enable the export of the traces.
enable: <boolean> | default = false # Optional

# The URL of the OTLP receiver. Required when enabled.
# With the http scheme, the connection is not encrypted. Use https to connect with TLS.
# With the http/protobuf protocol, the traces are sent to the path of the URL, or to /v1/traces when the URL has no path.
endpoint: <url> # Optional

# The transport used to send the telemetry.
protocol: <enum = "grpc" | "http/protobuf"> | default = "grpc" # Optional

# Config used to connect to an https endpoint.
tls_config: <TLS config> # Optional

# The credentials sent with each export request. They require an https endpoint.
# basic_auth, authorization and oauth are mutually exclusive. Use one of them.
basic_auth: <Basic Auth specification> # Optional
authorization: <Authorization specification> # Optional
oauth: <Oauth specification> # Optional

# Headers sent with each export request. Their values are hidden when the configuration is returned by the API,
# but prefer basic_auth, authorization or oauth for the credentials.
headers:
  <string>: <string> # Optional

# Compress the export requests with gzip.
compression: <boolean> | default = false # Optional

# The maximum duration of an export request, retries included.
timeout: <duration> | default = 10s # Optional

# The fraction (between 0 and 1) of the traces started by Perses that are sampled.
# A request received as part of a sampled trace is always traced, whatever this ratio.
# With the default value, Perses only traces the requests that are part of a sampled trace.
sampling_ratio: <float> | default = 0 # Optional
```

The TLS settings, headers and compression that aren't set in this configuration can be set with the standard
`OTEL_EXPORTER_OTLP_*` environment variables (like `OTEL_EXPORTER_OTLP_CERTIFICATE` or `OTEL_EXPORTER_OTLP_HEADERS`).
A setting present in this configuration takes precedence over the environment variable. The endpoint and the timeout
always come from this configuration. The TLS variables are ignored with an http endpoint, when `tls_config` is set
and, with the http/protobuf protocol, when an authentication is set (use `tls_config` instead).

With the http/protobuf protocol, the endpoint is used like the signal-specific `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`
variable: a path in the URL is used as-is. Only a URL without a path is completed with `/v1/traces`.

The standard environment variables `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` can be used to change the name
of the service (`perses` by default) or to add attributes to the resource, like the namespace of the service.

The files of the credentials (`credentialsFile`, `passwordFile` and `clientSecretFile`) are read each time a token is
needed, so a rotated file (like a Kubernetes projected service account token) is taken into account without restarting
Perses.

The sampling decision of a request received with a `traceparent` header comes from the client. Any client able to reach
Perses, including with anonymous requests, can force its requests to be traced by sending a sampled `traceparent`
header, and so increase the volume of traces sent to the receiver. When Perses is exposed publicly, you can limit it in
your collector, or remove the `traceparent` header in the reverse proxy in front of Perses.

The span of a request sent to a datasource records its URL (`url.full`) with the values of the query parameters
replaced by `REDACTED`, as they can carry credentials (of the datasource URL or of the query). The path of the URL is
kept as-is.

Example, with TLS and a bearer token read from a file:

```yaml
opentelemetry:
  enable: true
  endpoint: https://otel-collector.observability:4317
  tls_config:
    caFile: /etc/perses/otel/ca.crt
  authorization:
    type: Bearer
    credentialsFile: /etc/perses/otel/token
  sampling_ratio: 0.1
```

### Experimental config

Features that are not stable yet. Behavior and config may change in the future.

```yaml
# When true, the UI renders the `next` (Base UI) components instead of the MUI ones.
enable_next_components: <bool> | default = false # Optional
```
