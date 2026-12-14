# Perses UI

This serves as the monorepo root for the packages that make up the Perses UI.

## UI quick start

If you are new to Perses, please review the rest of this README first before starting development.

### Perses app

- Start the backend server in development mode by running this script from the project root: `./scripts/api_backend_dev.sh`
- Change to the `ui` directory.
- Install dependencies: `npm install`
- Start the Perses app: `npm run start`
- Open the app: http://localhost:3000/

### Run Vitest tests

- Change to the `ui` directory.
- Install dependencies: `npm install`
- Run tests: `npm run test`

### Check React code health

- Run `npm run lint` for the regular Oxlint checks, including the React Doctor rules configured in `.oxlintrc.json`.
- Run `npm run doctor` for the full React Doctor project scan. Pull requests and pushes to `main` also run the scan in
  GitHub Actions.

### Run end-to-end tests

- Follow the instructions to start the Perses app.
- Change to the `ui` directory.
- Run the end-to-end tests from the command line: `npm run e2e`

## Package organization

The UI is split across multiple npm packages so features can be embedded and extended independently. For a full overview of each package, how they relate, and the dependency graph, see [UI package architecture](./ARCHITECTURE.md).

The UI-based code for Perses is organized as a monorepo using [turborepo](https://turbo.build/repo).

The root `package.json` in `ui` has
[NPM workspaces](https://docs.npmjs.com/cli/v7/using-npm/workspaces) enabled, so running `npm install` will install
dependencies for all packages and add symlinks to the local versions for packages that depend on other packages in the
workspace. The root `package.json` also contains `devDependencies` that are commonly used across multiple packages in
the workspace.

Perses is broken up in to a number of separate packages to allow for flexibility when embedding functionality. You can generate a graph of the dependencies by using the [turbo cli's `--graph` option](https://turbo.build/repo/docs/reference/command-line-reference#--graph). For example, `npm run start -- --graph=graph.svg` will output a graph of the dependencies of the `start` command in SVG format.

### Applications

- [`app`](./app): The main Perses UI React application.

### Libraries

The following packages include components, plugins, utilities, and other code that is used to compose the Perses UI React application and can be used by consumers to compose their own applications. These packages now live in the [`perses/shared`](https://github.com/perses/shared) repository and are published to npm with the `@perses-dev` namespace. If you want to work on them locally, follow the linking instructions documented in the shared repo.

- [`components`](https://github.com/perses/shared/tree/main/components): common components available to the app, plugins, or users who want to embed common Perses UI elements into their own applications.
- [`dashboards`](https://github.com/perses/shared/tree/main/dashboards): Dashboard components and related utilities.
- [`explore`](https://github.com/perses/shared/tree/main/explore): Explore UI and related utilities.
- [`plugin-system`](https://github.com/perses/shared/tree/main/plugin-system): All the type definitions and components that power our plugins, also includes the
  definitions for the runtime available to plugins (e.g. the current time range state, the current variable
  state).

The `core` package remains part of this repository and is consumed by the app and ashared packages.

### Internal tooling

The following packages are internal tooling that assists with development of the Perses UI. These are not published and are not intended for use outside of the project.

- [`e2e`](./e2e): End-to-end tests.

## Development Environment

First, check out the [UI Guidelines](./ui-guidelines.md) for some information on how the codebase is organized and our
approach to development in the UI. You'll need to have the following installed locally before you can start developing:

- [Node.js](https://nodejs.org/) v24 or higher: we suggest using [NVM](https://github.com/nvm-sh/nvm) for installing
  and managing versions.
- [NPM](https://npmjs.com/) v11 or higher: a version of `npm` that supports workspaces (use
  `npm --version` to check your version locally)

## Running Scripts

You can use the `-w ${WORKSPACE_NAME}` flag of `npm run` to run scripts inside
workspace packages from this root folder. For example, to start the main app,
you would run:

```sh
npm run start -w app
```

Keep in mind that since `npm install` symlinks to other local packages in the workspace, you may need to build some
packages first locally before they will be available to the local packages that depend on them (e.g. you need to build
`core` before building/running `app` locally).

You can also run a script across all packages in the workspace using NPM's
`--workspaces` flag.

Note: If you are trying to run the app (`npm run start -w app`), you may need to
first [setup a local backend server](https://github.com/perses/perses/blob/main/CONTRIBUTING.md).

## Experimental: `next` components

The UI is migrating from MUI to the primitives in `@perses-dev/components/next` (built on Base UI). The migrated components are behind an experimental flag in the [server configuration](../docs/configuration/configuration.md#experimental-config-for-ui-components). MUI is the default and the fallback.

```yaml
frontend:
  experimental:
    enable_next_components: true
```

- **Flag off or missing (default):** the app does not mount a `ComponentsProvider`, so every component renders its MUI implementation.
- **Flag on:** the app mounts a `ComponentsProvider` with the default `next` components in `app/src/context/DarkMode.tsx`. Migrated library components, such as `Variable` in `@perses-dev/dashboards`, then render their `next` implementation.
- **Local development and e2e:** `dev/config.yaml` keeps the flag off, so the app renders MUI like a default deployment. To work on the `next` implementation, set it to `true` and restart the backend.
- **Rule for migrated components:** while the flag exists, a migrated component must keep an MUI twin and pick one with `useHasComponentsProvider()`. A component that calls `useComponents()` with no fallback throws when the flag is off. Keep unit tests for both implementations, since e2e runs with the flag off.

## Troubleshooting

### I am getting build errors. What do I do?

Occasionally, after switching branches or installing new dependencies, your environment may start throwing build errors.
To fix, try clearing all dist folders by running `npm run clean` in the ui folder (before rerunning `npm start`).

If this does not work, `npm run reinstall` can be used to remove all `node_modules` folders and clear the `dist`
folders.
