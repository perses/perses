# Security considerations

This page describes the security-relevant deployment choices an operator should
be aware of when running Perses. For reporting vulnerabilities, see
[SECURITY.md](https://github.com/perses/perses/blob/main/SECURITY.md).
Published advisories are listed under the Security tab of the repository.

## Authentication is disabled by default

With the shipped default configuration, `security.enable_auth` is `false` and
every endpoint of the API is reachable without credentials. In that mode, any
client that can reach the API can:

- create, modify and delete projects, dashboards, datasources, secrets and
  other resources;
- use the datasource proxy (see below) to reach any URL the server can reach.

This is convenient for local and evaluation deployments, but in any shared or
internet-exposed deployment you should set `security.enable_auth: true` and
configure an authentication provider (e.g.
`security.authentication.providers.enable_native: true`).

## Sign-up and role bindings

The sign-up lets anyone who can reach Perses create a native user (with a
password) from the sign-up page, and choose its name. When the authentication
is enabled, the sign-up exists only with the native provider, and
`security.authentication.disable_sign_up: true` removes it. OAuth and OIDC
users don't go through the sign-up: they are created at their first login,
whatever the value of `disable_sign_up`.

Role bindings refer to users by name. A binding can name a user who doesn't
exist yet, for example a user who will log in through an OAuth or OIDC provider
for the first time, and the bindings of a deleted user stay in place. So that
nobody gets these roles by signing up with that name, the sign-up is refused
when a `RoleBinding` or a `GlobalRoleBinding` names the user.

This doesn't protect a binding created **after** someone signed up with the
name, including a binding you delete and create again to change its role: the
binding grants the role to that account, whoever created it. If the
name was meant for an OAuth/OIDC user, this user can't log in anymore either,
because the name already belongs to an account with a password. Therefore:

- When you enable the native provider together with an OAuth or OIDC provider,
  set `disable_sign_up: true`. The OAuth and OIDC users are still created at
  their first login, and the native users are created through the
  [provisioning](./configuration/provisioning.md).
- With sign-up enabled, check that the account is the one you expect before
  binding a role to it.

While the sign-up is enabled, the API refuses to create a user that a binding
already names, even for an administrator. Create a native user before binding a
role to them, or create them through the
[provisioning](./configuration/provisioning.md).

Deleting a user doesn't remove them from the role bindings. The name stays
unavailable for sign-up, but anyone who logs in with this name through an OAuth
or OIDC provider gets the roles of these bindings: the check only covers the
sign-up. So when you delete a user, also remove them from the bindings.

## Datasource proxy

The datasource proxy forwards requests to the datasource's configured URL. A few
properties of this design deserve attention:

- **Where the proxy may send requests.** A datasource URL can point at any
  host the Perses server can reach, including loopback, link-local and private
  addresses. Anyone who can create a datasource (anyone, when authentication is
  disabled) can therefore make the server issue requests to internal services
  and read the responses. Restrict datasource creation to trusted users, and
  prefer network-level controls (egress policy, network policies) as defense in
  depth.
- **Secrets are attached to proxied requests.** When a datasource references a
  secret, the proxy decrypts the secret and attaches it to the outbound
  request (for example as a Basic authorization header). A user who can use a
  datasource therefore has access to the plaintext of every secret that
  datasource references. Grant datasource access with the same care as access
  to the secrets themselves, and keep the list of referenced secrets minimal.
- **Connection timeout of HTTP proxy datasources.** A datasource using the
  HTTP proxy can define the timeout used to connect to its URL, but it can only
  lower the timeout set by the server: it is bounded by
  `datasource.proxy.http.max_timeout`, which defaults to
  `datasource.proxy.http.default_timeout` (30s). A long timeout keeps
  goroutines and sockets busy against unreachable hosts, so only increase
  `max_timeout` if you need to, and keep it as low as possible. These settings
  don't apply to SQL proxy datasources.
- **Responses are served under the Perses origin.** The proxy returns the
  response of the datasource from the Perses server, so the browser would
  apply it to the Perses origin. To prevent a datasource from running scripts
  with the session of a user opening a link to it, setting cookies, or
  redirecting to another website, every proxied response gets the
  `Content-Security-Policy: sandbox; default-src 'none'; frame-ancestors 'none'`
  and `X-Content-Type-Options: nosniff` headers. The headers that would apply
  to the Perses origin are also removed: `Set-Cookie`, `Clear-Site-Data`,
  `Refresh`, `Strict-Transport-Security`, `Alt-Svc`, `Service-Worker-Allowed`,
  the CORS headers (`Access-Control-*`, defined by `security.cors` instead),
  and the `Location` / `Content-Location` headers that are not relative. The
  Perses UI queries the proxy with `fetch`, so this has no impact on it, but
  the UI of a datasource (for example the Prometheus UI) can no longer be
  browsed through the proxy.

## Secrets at rest

Secrets are encrypted with `security.encryption_key`. If no key is configured,
a default value is used — fine for evaluation, unacceptable in production.
Generate a random key (32 characters) and configure it via
`security.encryption_key` or `security.encryption_key_file`.

Secret specs may reference files on the server (TLS keys, credential files).
Since file references allow reading arbitrary server paths, they are rejected
unless the referenced path is inside a directory listed in
`security.secret_file_allowed_directories`. Enable that list before using
file-based secrets.

## SQL database backend

When using the SQL backend:

- Use a dedicated database and a dedicated, least-privilege database user for
  Perses.
- The SQL datasource proxy sends read-only queries to the target database. As
  defense in depth, configure the datasource's database user with `SELECT`-only
  privileges — text-level query validation cannot be the only boundary.
- With `database.sql.case_sensitive: true`, ensure the database uses a
  case-sensitive collation; otherwise case variants of names alias each other
  even though the setting is enabled.
