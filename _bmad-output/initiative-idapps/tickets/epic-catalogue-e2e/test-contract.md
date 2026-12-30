# Contributor and execution contract

## Coverage and authoring

Discover apps from `catalogue/*/app.json`; require a matching executable suite for every app. The present inventory is `aws`, `etcd`, `etcdctl`, `go`, `helm`, `helmfile`, `kubectl`, `mariadb-server`, `memcached`, `mysql`, `mysql-server`, `mysqldump`, `nats`, `nats-server`, `pg_dump`, `pgadmin4`, `phpmyadmin`, `postgres`, `psql`, `redis`, `redis-cli`, and `redis-stack`.

Each suite includes at least one functional assertion beyond help/version: observable work, protocol interaction, generated output, or UI behavior relevant to that app. Contributors choose scenarios; the harness must not reduce this to a fixed declarative smoke-test DSL. Group behaviors with Ginkgo `Describe` and `When`/`Context`, share meaningful setup, and report independently meaningful cases separately.

Service suites also verify start/stop and persistence where applicable. Command suites assert output and exit status relevant to the operation. Help/version checks can supplement functional scenarios. Missing/orphan suites, zero runnable scenarios, focused/pending tests and entirely skipped required coverage must not produce a successful coverage gate.

Contributor instructions provide a minimal suite bootstrap, one-app/all-app commands, candidate catalogue activation, argv/stdin handling, generic fixture startup, seeding/readiness, pinned fixture inputs, timeouts, cleanup and diagnostic examples. Catalogue inventory validation and suite compilation run before container execution.

## App labels and scoped execution

Apply a Ginkgo label matching the catalogue directory name to each app's top-level behavior container, so every scenario inherits exactly one app identity. For example:

```go
var _ = Describe("psql", Label("app:psql"), func() {
    // Contributor-authored PostgreSQL scenarios.
})
```

Validate missing, unknown, conflicting or package-mismatched app identities. Other descriptive labels may coexist. Use exact literal app labels rather than description matching or regex guesses. Ginkgo supports inherited labels and label filtering ([documentation](https://onsi.github.io/ginkgo/#spec-labels)).

The canonical opt-in command shape for one app is:

```sh
IDAPPS_CATALOGUE_E2E=1 go test -count=1 ./e2e/catalogue/psql -args -ginkgo.label-filter=app:psql -ginkgo.fail-on-empty
```

The bootstrap/harness supplies isolated candidate activation and scenario dependency fixtures; contributors arrange the machine/environment in which they execute the tests. A convenience runner may wrap this invocation without provisioning a local execution environment. Unknown apps, package/label mismatch and zero selected executable scenarios fail. Scope by package as well as label so unrelated suites and suite-level setup cannot start fixtures. Do not use an unfiltered catalogue-wide test invocation for a one-app request.

CI executes one scoped package/label entry for each app in the selected set. Starting PostgreSQL as a `psql` fixture does not execute or depend on the `postgres` catalogue app suite or descriptor. Apps are independent verification units. Shared changes, uncertain change selection and an explicit all-app run select the full catalogue under `ci-contract.md`. Full inventory validation/compilation remains separate from executing Docker scenarios. Report executed app identities and assert they match the selected set.

## Launcher boundary

Build the launcher from the checkout once per compatible execution environment. Use existing validation/archive/store seams in a test-only helper to activate an isolated generation from that checkout. Run the binary with argv arrays, explicit working directory and environment, and controllable stdin; capture stdout, stderr and exit status separately.

Use the descriptor's image repository/tag/digest, environment, arguments, user settings, mounts, ports and network mode without substitution. Never fetch the published `main` catalogue or replace an app image with a test hard-code. Record the candidate revision/generation and resolved image identity to establish what ran.

Fixtures may use Docker API exec or protocol clients to seed/probe dependencies. Functional assertions about the app under test must exercise its launcher invocation, not a Docker SDK recreation of its command. Keep test-only setup out of descriptor hooks and production runtime APIs.

## Dependency containers

Provide shared Go helpers to start generic dependency containers, build a fixture image when necessary, seed files/data, wait for observable readiness within deadlines, return reachable endpoints, collect logs and clean owned resources. Use pinned fixture inputs and report their resolved versions. Do not require adding a central app-specific harness implementation whenever a contributor adds a new service fixture.

Each suite owns its pinned fixture inputs, setup and seed data independently of other catalogue apps. Do not consume another app's descriptor or invoke its suite as a fixture. No cross-app dependency declarations or integration guarantee are required. Keep app-specific fixture inputs beneath that app's test directory so their changes select its suite; changes to shared fixture helpers select all apps. An independently pinned fixture image is not coupled to a similarly named catalogue app.

Use dynamic fixture ports where compatible with the app's unchanged network mode. Refuse conflicting fixed-port use; CI supplies separate host networks per app. Host-networked command containers must reach fixture endpoints; a container-network alias alone is insufficient for these catalogue entries. Readiness checks use deadlines and actual observable readiness rather than fixed sleeps. Setup failure fails the app result.

## Isolation and teardown

CI uses one fresh hosted Linux amd64 VM per selected app, providing disposable Docker resources and a separate host network suitable for fixed descriptor ports. All app jobs come from one parameterized template. A second Docker daemon alone does not isolate conflicting host-network ports.

Outside CI, each contributor independently arranges a suitable machine/environment and explicitly opts into test execution. The repository does not prescribe or provision a local VM/host topology or manage its lifecycle. Document test commands and prerequisites, without adding local execution-environment setup recipes. Dependency-container fixtures remain part of the test harness.

In every environment, give subprocesses temporary home, current-directory, state, config, cache and data locations; personal `.aws`, `.kube`, database files and credentials must not be mounted into tests. Check for collisions and fail without adopting or modifying existing resources. Never assume the selected Docker context is disposable.

Track exact resources created by the run, including app-created containers/volumes. Register cleanup as resources are acquired, with a fresh bounded context that remains usable after scenario timeout. Collect diagnostics before removal. Attempt teardown on partial setup, assertion failure and cancellation; report cleanup failure. Abrupt CI runner termination is handled by discarding its VM; local host/environment disposal belongs to the contributor. Never use global Docker prune or name-prefix-only deletion.

## Required reference scenarios

| App | Dependency and setup | Observable success |
| --- | --- | --- |
| `aws` | Run `aws/aws-emulator` in a test-only container; prepare its generated local credentials/config/CA certificate in the isolated `.aws` fixture, and wait for its API endpoint. | Invoke the catalogue AWS CLI through IDApps to create, read and delete a resource using supported emulator operations; assert the returned state. Use only local emulator credentials/endpoints. |
| `psql` | Start a pinned PostgreSQL container; seed a known schema and rows and wait for SQL readiness. | Invoke catalogue `psql` noninteractively through IDApps and assert exact query results; a deliberately failing SQL statement with error-stop enabled yields nonzero status. |

AWS's [repository](https://github.com/aws/aws-emulator) and [container guide](https://docs.aws.amazon.com/emulator/latest/userguide/getting-started-docker.html) describe building a container from its Linux package; AWS does not publish a prebuilt image. Supply a test-only Dockerfile with a pinned base and versioned/checksummed package, or an explicitly maintained image built from that recipe. Verify the exact package pin during implementation; do not invent an official image reference or compile the full Rust workspace per test run.

The emulator uses HTTPS and generates configuration/certificates. Make the endpoint reachable from the host-networked AWS CLI container, and ensure certificate paths resolve through the descriptor's `/tmp/.aws` mount. Trust the fixture certificate rather than disabling TLS validation. Disable emulator telemetry. Container orchestration uses the Docker API; upstream Docker CLI examples describe behavior to reproduce, not a new launcher prerequisite.

## Results and acceptance evidence

Local and CI commands use the same harness, always executing requested Docker scenarios rather than accepting Go test cache hits. Ordinary `go test ./...` remains free of Docker execution; explicit e2e execution fails if Docker is absent. Emit app/scenario outcomes, launcher stdout/stderr/status, fixture logs, candidate and resolved image identities, and OS/architecture/Docker versions without personal secrets.

Demonstrate exact candidate use; both reference scenarios; meaningful coverage for all 22 apps; a failing functional assertion; unavailable Docker; fixture timeout; cleanup after partial setup/failure/cancellation; and preservation of unrelated files/resources. Verify a `psql`-only run executes no `aws` or other app scenarios or unrelated suite setup, while its own dependency fixtures may run; unknown apps, missing/mismatched labels and empty selections fail; a multi-app run executes exactly the planned set. Report failures from pulls, fixture builds, readiness, assertions and teardown distinctly. Retries or skips must not conceal a required failed scenario.
