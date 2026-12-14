# Contributing

As Perses is still a work in progress, the contribution process is still evolving.

We are using GitHub as our main development and discussion forum.

- All PRs should go there.
- We use pull requests and issues for tracking the development of features that are either uncontroversial and/or small
  and don't need much up-front discussion.
- If you are thinking about contributing something more involved, you can use
  the [GitHub discussions](https://github.com/perses/perses/discussions) feature for design discussions before sending a
  pull request or creating a feature request issue.
- Be sure to add [DCO signoffs](https://github.com/probot/dco#how-it-works) to all of your commits.

If you are unsure about what to do, and you are eager to contribute, you can reach us on the development
channel [#perses-dev](https://cloud-native.slack.com/messages/C07KQR95WBE) on [CNCF slack](https://slack.cncf.io/).

## Opening a PR

To help during the release process, we created a script that generates the changelog based on the git history.

To make it work correctly, commit or PR's title should follow the following naming convention:

`[<catalog_entry>] <commit message>`

where `catalog_entry` can be :

- `FEATURE`
- `ENHANCEMENT`
- `BUGFIX`
- `BREAKINGCHANGE`
- `DOC`
- `IGNORE` - Changes that should not generate entries in the changelog. Primarily used for internal tooling changes that
  do not impact consumers.

This catalog entry will indicate the purpose of your PR.

In the usual workflow, all PRs are squashed. There is two exceptions to this rule:

1. During the release process, the release branch is merge back in the `main` branch. To avoid to lose the commit
   message that holds the tag, this kind of PR **MUST** be merged and not squashed.

2. In case your PR contains multiple kind of changes (aka, feature, bugfix ..etc.) and you took care about having
   different commit following the convention described above, then the PR will be merged and not squashed. Like that we
   are preserving the works you did and the effort you made when creating meaningful commit.

### Native authorization changes

The native authorization checks the permissions of every API request, and rebuilds its whole permission cache each time
a user, a project, a role or a role binding changes. A PR that can affect its performance **MUST** include a benchmark
comparison proving it does not decrease the performance. It concerns changes to:

- `internal/api/authorization/native/`,
- the code that triggers a refresh of the permission cache: `internal/api/impl/auth/`, and the `user`, `project`,
  `role`, `rolebinding`, `globalrole` and `globalrolebinding` services in `internal/api/impl/v1/`.

The benchmarks are in [native_bench_test.go](internal/api/authorization/native/native_bench_test.go). Compare the base
of your branch with your branch using [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat), on the same idle
machine. The runs of both versions are interleaved to limit the noise, and repeated 6 times, the minimum for benchstat
to compute a confidence interval. Replace `origin/main` with the branch of perses/perses targeted by your PR (in a
shallow clone, run `git fetch --unshallow` first):

```bash
BENCH_DIR=$(mktemp -d)
git worktree add --detach "$BENCH_DIR/base" "$(git merge-base origin/main HEAD)"
(cd "$BENCH_DIR/base" && go test -c -o "$BENCH_DIR/base.test" ./internal/api/authorization/native/)
git worktree remove "$BENCH_DIR/base"
go test -c -o "$BENCH_DIR/pr.test" ./internal/api/authorization/native/
for i in 1 2 3 4 5 6; do
  "$BENCH_DIR/base.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/base.txt"
  "$BENCH_DIR/pr.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/pr.txt"
done
go run golang.org/x/perf/cmd/benchstat@latest base="$BENCH_DIR/base.txt" pr="$BENCH_DIR/pr.txt"
```

It takes about 25 minutes. While iterating, you can restrict the benchmarks with `-test.bench <regexp>`, but the final
comparison must run all of them, without fewer runs or a shorter `-test.benchtime`, which would make the result
meaningless.

In the PR description:

- Paste the full `benchstat` output.
- Explain and justify every regression reported by `benchstat` (in `sec/op`, `B/op` or `allocs/op`). A `~` means there
  is no significant difference.
- If the change adds work to a code path that no benchmark covers, add a benchmark for it in the same PR. If it changes
  when the cache is refreshed, explain the impact.
- Don't modify the existing benchmarks or their datasets (`fixtures_test.go`) unless it is required, as the comparison
  with the base would no longer be possible. New benchmarks have no base value: mention them.

### Search index changes

The search index keeps the dashboards in memory to answer the requests of `/api/v1/search/dashboards`. It is updated
each time a dashboard is created, updated or deleted, and rebuilt from the database each time the dashboards change in
it. A PR that can affect its performance **MUST** include a benchmark comparison proving it does not decrease the
performance. It concerns changes to:

- `internal/api/index/`,
- the default search configuration, which defines the indexed fields: `pkg/model/api/config/search.go`,
- the code that updates or rebuilds the index: the `dashboard` service in `internal/api/impl/v1/`, and the refresh of
  the search index in `internal/api/core/core.go`.

The benchmarks are in [index_bench_test.go](internal/api/index/index_bench_test.go) and
[matcher_bench_test.go](internal/api/index/matcher_bench_test.go). Compare the base of your branch with your branch
using [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat), on the same idle machine. The runs of both
versions are interleaved to limit the noise, and repeated 6 times, the minimum for benchstat to compute a confidence
interval. Replace `origin/main` with the branch of perses/perses targeted by your PR (in a shallow clone, run
`git fetch --unshallow` first):

```bash
BENCH_DIR=$(mktemp -d)
git worktree add --detach "$BENCH_DIR/base" "$(git merge-base origin/main HEAD)"
(cd "$BENCH_DIR/base" && go test -c -o "$BENCH_DIR/base.test" ./internal/api/index/)
git worktree remove "$BENCH_DIR/base"
go test -c -o "$BENCH_DIR/pr.test" ./internal/api/index/
for i in 1 2 3 4 5 6; do
  "$BENCH_DIR/base.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/base.txt"
  "$BENCH_DIR/pr.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/pr.txt"
done
go run golang.org/x/perf/cmd/benchstat@latest base="$BENCH_DIR/base.txt" pr="$BENCH_DIR/pr.txt"
```

It takes about 15 minutes. While iterating, you can restrict the benchmarks with `-test.bench <regexp>`, but the final
comparison must run all of them, without fewer runs or a shorter `-test.benchtime`, which would make the result
meaningless.

In the PR description:

- Paste the full `benchstat` output.
- Explain and justify every regression reported by `benchstat` (in `sec/op`, `B/op`, `allocs/op` or
  `retained-B/dashboard`, the memory kept by the index). A `~` means there is no significant difference.
- Explain every change of `results/op`: the search or the listing returns other dashboards, so the measured work
  changed too.
- If the change adds work to a code path that no benchmark covers, add a benchmark for it in the same PR. If it changes
  when the index is updated or rebuilt, explain the impact.
- Don't modify the existing benchmarks or their datasets (`newBenchDataset` in `index_bench_test.go`) unless it is
  required, as the comparison with the base would no longer be possible. New benchmarks have no base value: mention
  them.

### Datasource proxy changes

The queries to a datasource defined with a proxy go through the datasource proxy. For each request, the proxy checks the
permissions of the user, retrieves the datasource, checks its destination against the network policy, retrieves and
decrypts its secret, checks the request against the allowed endpoints, then forwards it to the datasource and sends the
response back. The transport of a saved datasource is cached and reused, while an unsaved datasource gets a new
transport for each request. A PR that can affect its performance **MUST** include a benchmark comparison proving it does not decrease the
performance. It concerns changes to:

- `internal/api/impl/proxy/`, except the SQL proxy (`internal/api/impl/proxy/sql/`),
- the network policy of the proxy: `internal/api/netguard/`,
- the proxy settings of the configuration: `pkg/model/api/config/datasource.go`.

The benchmarks are in [proxy_bench_test.go](internal/api/impl/proxy/proxy_bench_test.go). They send the requests
through the routes of the proxy to a fake datasource, for saved project, global and dashboard datasources and for
unsaved datasources. Compare the base of your branch with your branch using
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat), on the same idle machine. The runs of both versions are
interleaved to limit the noise, and repeated 6 times, the minimum for benchstat to compute a confidence interval.
Replace `origin/main` with the branch of perses/perses targeted by your PR (in a shallow clone, run
`git fetch --unshallow` first):

```bash
BENCH_DIR=$(mktemp -d)
git worktree add --detach "$BENCH_DIR/base" "$(git merge-base origin/main HEAD)"
(cd "$BENCH_DIR/base" && go test -c -o "$BENCH_DIR/base.test" ./internal/api/impl/proxy/)
git worktree remove "$BENCH_DIR/base"
go test -c -o "$BENCH_DIR/pr.test" ./internal/api/impl/proxy/
for i in 1 2 3 4 5 6; do
  "$BENCH_DIR/base.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/base.txt"
  "$BENCH_DIR/pr.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/pr.txt"
done
go run golang.org/x/perf/cmd/benchstat@latest base="$BENCH_DIR/base.txt" pr="$BENCH_DIR/pr.txt"
```

It takes about 3 minutes. While iterating, you can restrict the benchmarks with `-test.bench <regexp>`,
but the final comparison must run all of them, without fewer runs or a shorter `-test.benchtime`, which would make the
result meaningless.

`B/op` and `allocs/op` are precise. `sec/op` also includes the round trip to the fake datasource on the loopback
interface and the work of the fake datasource, so a regression of a few microseconds that doesn't allocate can stay
within the noise. If your change adds computation to every request without allocating, explain its cost, for example
with a CPU profile (`-test.cpuprofile`).

If the change concerns the transport cache (`internal/api/impl/proxy/http/transport_cache.go`) or how the transport of a
datasource is built, also compare the benchmarks of
[transport_bench_test.go](internal/api/impl/proxy/http/transport_bench_test.go) the same way, with the package
`./internal/api/impl/proxy/http/` and other names for the test binaries and the results. They measure the reuse of the
connections, and some of them open a connection per request. On macOS, a closed connection keeps its local port for 30
seconds (`TIME_WAIT`), so pause after each run of a test binary, otherwise a run can fail with
`can't assign requested address` when no local port is left:

```bash
for i in 1 2 3 4 5 6; do
  "$BENCH_DIR/base-http.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/base-http.txt"
  sleep 30
  "$BENCH_DIR/pr-http.test" -test.run '^$' -test.bench . -test.benchmem >> "$BENCH_DIR/pr-http.txt"
  sleep 30
done
```

In the PR description:

- Paste the full `benchstat` output.
- Explain and justify every regression reported by `benchstat` (in `sec/op`, `B/op` or `allocs/op`). A `~` means there
  is no significant difference.
- If the change adds work to a code path that no benchmark covers, add a benchmark for it in the same PR, for example a
  case of `benchCases` for a new kind of authentication.
- Don't modify the existing benchmarks or their fixtures unless it is required, as the comparison with the base would
  no longer be possible. New benchmarks have no base value: mention them.

### Grafana migration changes

The migration of Grafana dashboards (`/api/migrate` and `percli migrate`) runs the CUE migration scripts of the
plugins for every panel, query and variable. Its performance has already degraded twice after a release without
anyone noticing before production use ([#2039](https://github.com/perses/perses/issues/2039),
[#3962](https://github.com/perses/perses/issues/3962)). A PR that can affect its performance **MUST** include a
benchmark comparison proving it does not decrease the performance. It concerns changes to:

- `internal/api/plugin/migrate/` and the loading of the migration schemas in `internal/api/plugin/`,
- upgrades of the `cuelang.org/go` dependency.

The benchmarks are in [migrate_bench_test.go](internal/api/plugin/migrate_bench_test.go). Each iteration decodes a
dashboard of `internal/api/plugin/migrate/testdata/dashboards` and migrates it, like `/api/migrate` does. The plugins
are the test plugins of `internal/api/plugin/migrate/testdata/plugins` and frozen copies of the StatChart and
TimeSeriesChart plugins of `internal/api/plugin/migrate/testdata/bench-plugins`. The migration scripts of the test
plugins have no comments, so only the official ones can reveal a regression like #3962. They are loaded from a copy in
a temporary folder, so the benchmarks don't modify the tracked files of `testdata`.

Compare the base of your branch with your branch using
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat), on the same idle machine. The runs of both versions
are interleaved to limit the noise, and repeated 6 times, the minimum for benchstat to compute a confidence interval.
Replace `origin/main` with the branch of perses/perses targeted by your PR (in a shallow clone, run
`git fetch --unshallow` first):

```bash
BENCH_DIR=$(mktemp -d)
git worktree add --detach "$BENCH_DIR/base" "$(git merge-base origin/main HEAD)"
(cd "$BENCH_DIR/base" && go test -c -o "$BENCH_DIR/base.test" ./internal/api/plugin/)
go test -c -o "$BENCH_DIR/pr.test" ./internal/api/plugin/
for i in 1 2 3 4 5 6; do
  (cd "$BENCH_DIR/base/internal/api/plugin" && "$BENCH_DIR/base.test" -test.run '^$' -test.bench Migrate -test.benchmem >> "$BENCH_DIR/base.txt")
  (cd internal/api/plugin && "$BENCH_DIR/pr.test" -test.run '^$' -test.bench Migrate -test.benchmem >> "$BENCH_DIR/pr.txt")
done
git worktree remove --force "$BENCH_DIR/base"
go run golang.org/x/perf/cmd/benchstat@latest base="$BENCH_DIR/base.txt" pr="$BENCH_DIR/pr.txt"
```

The test binaries read the dashboards and plugins through relative paths, so each one must run from
`internal/api/plugin` of its own tree (the base worktree for the base binary), which is why the base worktree is
removed only after the loop. Otherwise the base code would be measured with the fixtures of your branch.

It takes about 2 minutes. The final comparison must run all the benchmarks, without fewer runs or a shorter
`-test.benchtime`, which would make the result meaningless.

In the PR description:

- Paste the full `benchstat` output.
- Explain and justify every regression reported by `benchstat` (in `sec/op`, `B/op` or `allocs/op`). A `~` means there
  is no significant difference.
- If the change adds work to a code path that no benchmark covers, add a benchmark for it in the same PR.
- Don't modify the existing benchmarks, their list of dashboards or the plugins of `testdata/bench-plugins` unless it
  is required, as the comparison with the base would no longer be possible. New benchmarks have no base value: mention
  them.

## Documentation

Documentation is written in Markdown. To ensure some quality on our documentation, we are running
[mdox](https://github.com/bwplotka/mdox) on Markdown files that use GitHub Flavored Markdown. mdox ensures these files
are well formatted and all links are working.

The `docs/` tree is imported by the [Perses website](https://github.com/perses/website) and rendered with MkDocs
Material, so it is not formatted with mdox.

To format mdox-managed Markdown, install the same mdox version used in CI:

```bash
go install github.com/bwplotka/mdox@v0.10.0
```

Then to format mdox-managed Markdown, run:

```bash
make fmt-docs
```

## Development

This section explains how to build, launch, and start using Perses.

This repository contains two major components of Perses:

- The backend API server written in Go.
- The web application frontend written in TypeScript (using React).

Both components can be started and tested individually as described below.

### Backend API Server

Building and starting the backend API server requires the following tools:

- [Go](https://go.dev/doc/install) (usually the latest version as we are following upstream Go releases closely)
- Make
- [jq](https://stedolan.github.io/jq/download/) to run the populate.sh script below

#### Quick version

With the required dependencies installed, you can run `bash scripts/api_backend_dev.sh` to automatically set up the api
server for local development. The API backend will be available on port 8080.

See "detailed version" for a summary of the steps automated by this script. Follow those instructions if you want more
granular control over building and starting the API server.

#### Detailed version

With the required dependencies installed, you can proceed as follows:

- At the root of the project, build the API server:

```bash
cd ../
make build-api
```

- Finally, run the built binary, using the simple configuration file found in the `dev` folder:

```bash
./bin/perses -config ./dev/config.yaml
```

You should see something like this displayed in your terminal:

```log
$> ./bin/perses -config ./bin/config.yaml
______
| ___ \
| |_/ /__ _ __ ___  ___  ___
|  __/ _ \ '__/ __|/ _ \/ __|
| | |  __/ |  \__ \  __/\__ \
\_|  \___|_|  |___/\___||___/

The secure way to configure your monitoring.               <\
                                                            \\
--------------==========================================>|||<*>//////]
                                                            //
                                                           </

INFO[2025-01-04T11:40:04Z] http server started on [::]:8080

```

The API backend is now available on port 8080 :). You can log in with user: `admin` and password: `password`.

### Web App

See the [ui/README.md](./ui/README.md) file for details around the build process and the structure of the web UI. For an overview of UI npm packages and their dependencies, see [ui/ARCHITECTURE.md](./ui/ARCHITECTURE.md).

### Development Container Image

A Dockerfile can be found at the root of the repo which can build a container
for development purposes which includes both the API and UI.

```
make container-dev
```

The resulting image can be used as follows.

```
# the version here depends on your local git state
=> => naming to localhost:5000/persesdev:v0.51.0-rc.0-48-g18d1e15d

$ docker run -p 8080:8080 localhost:5000/persesdev:v0.51.0-rc.0-48-g18d1e15d
```

The image can be pushed to the registry with a make target.

```
make push-container-dev
```

If you would like to push this image to a remote container registry using the
tag `myregistry.io/myname/myrepo:v0.0.51` then you can use the make targets as
follows. Keep in mind that this is a development image which does not match the
one built by the `goreleaser` build process.

```
export IMAGE_REGISTRY_DEV=myregistry.io/myname
export IMAGE_REPO_DEV=myname
export IMAGE_VERSION_DEV=v0.0.51
make container-dev
make push-container-dev
```
