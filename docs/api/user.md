# User

For the moment, user is a way to create an account and then get a write access to a project you created.

## User Specification

```yaml
kind: "User"
metadata:
  # User name for login
  name: <string>
spec:
  firstName: <string> # Optional
  lastName: <string> # Optional

  nativeProvider: <Native Provider specification> # Optional

  # Save the context of the oauth provider used if the user has been created from an external OIDC or OAuth
  # authentication provider.
  oauthProviders:  
  - <OAuth Provider specification> # Optional
```

### Native Provider specification

```yaml
# Password when provided is hashed and salted before going to the database
# Password is optional because depending on the Perses configuration, you might be able to login with external
# authentication provider or not be able to create a user at all.
# It can happen when the Perses server relies on a ldap database for authentication.
password: <string> # Optional
```

### OAuth Provider specification

```yaml
# Identifying the provider
issuer: <string>

# Email of the user in the provider
email: <string>

# Identifying the user in the provider
subject: <string>
```

## API definition

### Get a list of `User`

```bash
GET /api/v1/users
```

URL query parameters:

- name = `<string>` : filters the list of users based on their login name (prefix).

### Get a single `User`

```bash
GET /api/v1/users/<name>
```

### Create a single `User`

```bash
POST /api/v1/users
```

When the authentication is enabled, this endpoint is the sign-up: it doesn't need a token, and it refuses (`409`) a name that a `RoleBinding` or a `GlobalRoleBinding` already names. It doesn't exist when the sign-up is disabled (`disable_sign_up`), which is forced when the authentication is enabled without the native provider. See [Sign-up and role bindings](../security.md#sign-up-and-role-bindings).

### Update a single `User`

```bash
PUT /api/v1/users/<name>
```

### Delete a single `User`

```bash
DELETE /api/v1/users/<name>
```
