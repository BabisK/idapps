# Catalogue execution harness

Catalogue suites live in `e2e/catalogue/<app>`. Each package supplies
`TestCatalogueE2E`, calls `e2e.RunCatalogueSuite`, and puts the exact inherited
`app:<app>` label on its top-level behavior container. Use Ginkgo/Gomega to
assert observable work through the captured launcher. Ordinary `go test ./...`
and structural discovery do not start fixtures.

Run `go run ./tools/catalogue-coverage` to inspect structure offline. Dry-run
still evaluates Go initializers, registration and report hooks; it is not a
sandbox. Keep Docker access and fixture setup out of those phases. Structural
discovery cannot judge assertion quality or detect runtime skips.

## Planning

The offline planner captures and builds the candidate, validates the catalogue,
compiles/discovers every app suite, and emits a sealed plan. Write its output
outside the checkout:

```sh
go run ./tools/catalogue-plan -event pr -base BASE_COMMIT -head HEAD_COMMIT -module-cache /external/modcache > /external/plan.json
go run ./tools/catalogue-plan -event push -base BEFORE_COMMIT -head AFTER_COMMIT -module-cache /external/modcache > /external/plan.json
go run ./tools/catalogue-plan -event manual-app -app postgres -module-cache /external/modcache > /external/plan.json
go run ./tools/catalogue-plan -event manual-all -module-cache /external/modcache > /external/plan.json
```

PR comparisons use the unique merge-base; pushes compare supplied trees.
Missing or uncertain comparison evidence, a mismatched head, or local changes
select all apps. Documentation-only comparisons may produce explicit empty
selection after successful validation/discovery. Local planning uses a fresh
nonce; CI supplies `-run-id` and positive `-attempt`. Consumers do not reselect.

The runner requires the exact Go version in `go.mod`, a populated module cache
outside the checkout, a usable local Docker Engine, and explicit opt-in. The
normal launcher prerequisites, including stable host identity, still apply.
Contributors arrange their own execution environment. The harness does not
provision a host or VM and never treats the selected engine as disposable.

## Commands

Populate the module cache with the repository's pinned dependencies using
`go mod download`. Keep the cache outside the checkout. The runner compiles and
executes with the pinned Go executable, offline module resolution and controlled
Go configuration. Missing dependencies fail preparation.

The canonical contributor command delegates to the same supervising runner:

```sh
IDAPPS_CATALOGUE_E2E=1 go test -count=1 ./e2e/catalogue/psql -args -ginkgo.label-filter=app:psql -ginkgo.fail-on-empty
```

The outer process registers scenarios but executes none of them. A fresh capture
builds the launcher, validates/compiles/discovers the complete inventory, and
executes the selected package in a managed child. The bootstrap prints the
retained report directory. Extra filters, retries, dry-run, contradictory modes
and noncanonical labels fail execution. Discovery remains a separate dry-run
mode with execution opt-in cleared.

Local convenience commands create a fresh manual plan and random local nonce:

```sh
IDAPPS_CATALOGUE_E2E=1 go run ./tools/catalogue-run -app psql -module-cache /external/modcache -reports /external/run-1
IDAPPS_CATALOGUE_E2E=1 go run ./tools/catalogue-run -all -module-cache /external/modcache -reports /external/run-2
```

Report parents must already exist; the invocation's report directory must not
exist. Both it and the adjacent `<reports>.plan.json` must be outside the
checkout. Each app has a distinct `<app>.json` file published without overwrite.
Private manifests, broker capabilities and raw Ginkgo reports are temporary and
are removed after parent-owned cleanup.

Existing plans are consumed without reselection. Supply independently current
identity from the coordinator, rather than copying identity out of an old plan:

```sh
IDAPPS_CATALOGUE_E2E=1 go run ./tools/catalogue-run -plan /external/plan.json -app psql -run-id "$CURRENT_RUN_ID" -attempt "$CURRENT_ATTEMPT" -module-cache /external/modcache -reports /external/job-psql
IDAPPS_CATALOGUE_E2E=1 go run ./tools/catalogue-run -plan /external/plan.json -all -nonce "$CURRENT_LOCAL_NONCE" -module-cache /external/modcache -reports /external/local-jobs
```

`-app` must already be selected by the sealed plan. `-all` consumes its existing
selected set, including an explicit validated empty set. All-app local runs use
one retained capture and fresh sequential app sessions. They continue reporting
independent apps after ordinary failures; cancellation stops new execution.

`-timeout` bounds preparation and execution (default 15 minutes).
`-app-timeout` bounds each child (default 5 minutes).
`-cleanup-timeout` bounds each independent fence, diagnostic and removal phase
(default 10 seconds). All budgets must be positive. The canonical Go bootstrap
also leaves cleanup time before the outer Go test deadline.

## Suite context

Use context only inside managed execution, such as a Ginkgo `BeforeSuite`,
`BeforeEach` or `It`. Do not contact Docker or start fixtures at import time.

```go
func TestCatalogueE2E(t *testing.T) {
    e2e.RunCatalogueSuite(t, "psql")
}

var _ = Describe("psql", Label("app:psql"), func() {
    When("the dependency has been seeded", func() {
        It("returns ordered rows", func(ctx SpecContext) {
            suite, err := e2e.CurrentSuite()
            Expect(err).NotTo(HaveOccurred())
            // Start the fixture and construct the connection argv here.
            process, err := suite.Invoke(ctx, e2e.InvocationOptions{
                Args:    args,
                Stdin:   []byte("SELECT id, name FROM reference.items ORDER BY id;\n"),
                Timeout: 20 * time.Second,
            })
            Expect(err).NotTo(HaveOccurred())
            Expect(process.ExitCode).To(HaveValue(Equal(0)))
            Expect(process.Stdout).To(Equal("1|apple\n2|pear\n"))
        })
    })
})
```

`Invoke` accepts the app argument tail, stdin bytes, environment, an optional
absolute isolated work directory and a positive timeout. The parent supplies
the selected app prefix and private Docker observer. It retains stdout, stderr,
exit status, resolved app images and actual build/generation/platform evidence.
An ordinary nonzero process status is available for assertions and does not
constitute an infrastructure failure. Setup, transport, observation and
infrastructure errors latch failure even when suite code ignores a returned
error. Each scenario must assert its intended behavior.

`suite.WorkDir` and `suite.HomeDir` are private paths for generated files and
fixture credentials. Keep generated output outside captured source inputs.
The runner rechecks the retained source and binary before each app and before
accepting successful execution. It does not rewrite descriptors, resource names,
ports, mounts or image declarations.

`suite.StartFixture(ctx, spec)` accepts the existing generic `e2e.FixtureSpec`:

```go
fixture, err := suite.StartFixture(ctx, e2e.FixtureSpec{
    Name: "database",
    Image: pinnedFixtureImage, // Fully qualified image with an exact sha256 pin.
    Port: "5432",
    Timeout: 30 * time.Second,
    SeedInputs: seedBytes,
    SeedChecksums: seedSHA256,
    Seed: func(ctx context.Context, endpoint string, inputs map[string][]byte) error {
        return seedDatabase(ctx, endpoint, inputs)
    },
    Ready: func(ctx context.Context, endpoint string) error {
        return probeDatabase(ctx, endpoint)
    },
    Redact: []string{fixturePassword},
})
Expect(err).NotTo(HaveOccurred())
```

Callbacks remain contributor Go code; no central app registry or smoke-test DSL
is needed. Fixture build contexts and seed data use exact checksum manifests.
The parent invokes seed/readiness callbacks through correlated requests while
the original acquisition request is outstanding. Callback contexts are capped
by the fixture and app deadlines. Callback panic, disconnect and timeout fail
the operation. Readiness must probe observable service readiness rather than
sleep for a fixed duration. Fixture endpoints use loopback host ports suitable
for unchanged host-networked command descriptors.

Register known secrets with `suite.RegisterSecrets(ctx, secret)` before use, or
pass them in fixture/invocation `Redact`. The parent redacts retained free text,
argv tails, streams, logs and errors. Seed bytes, environment values and raw
callback messages are not retained as diagnostics. Coordination credentials are
not copied into launcher or fixture environments. The private Unix service
limits concurrency, request count, body size and aggregate input bytes; larger
inputs stream across bounded HTTP reads within a 16 MiB message limit. The
aggregate per-app input quota is 64 MiB with at most 4,096 requests.

The parent alone owns the session's exact acquisition ledger. After child
failure, crash or cancellation it stops/drains operations, collects available
diagnostics and attempts fresh-context cleanup. Unknown ownership, changed
engines, unresolved acquisitions and cleanup errors cannot produce success.
Foreign resources are preserved; global prune and name-prefix deletion are
never used. This boundary supervises conforming suite code; it is not an OS
sandbox or execution attestation for arbitrary Go code.

## Aggregation

Collect only sanitized app-keyed JSON reports from this invocation into a
dedicated directory. Supply actual external planner and selected-job outcomes:

```sh
go run ./tools/catalogue-gate -plan /external/plan.json -reports /external/collected -run-id "$CURRENT_RUN_ID" -attempt "$CURRENT_ATTEMPT" -planner-status passed -execution-status passed
```

Use `-nonce` for local identity. External statuses use v1 outcome names:
`passed`, `failed`, `cancelled`, `skipped`, or `not_run`. The execution status
must summarize every selected job, including jobs cancelled after report upload.
Do not derive it from artifact presence. For an explicit verified empty plan,
planning and all prerequisites must pass, reports must be absent and execution
must explicitly be `not_run`.

The gate requires a verified seal, current independent identity, passing
prerequisites, exact unique app membership, successful jobs/cleanup and nonempty
passing scenario attempts. Missing, malformed, duplicate, stale and unexpected
reports fail. Runtime reconciliation compares final labels, configuration,
scenario locations and discovered coverage with incrementally received attempts.
Failed attempts, skips, hook failures and missing final reports cannot be hidden
by a final passing scenario or a zero child exit.

## Seeded PostgreSQL reference

Use the [psql suite](../e2e/catalogue/psql/psql_test.go) as a starting point for
a command suite. PostgreSQL is a dependency of this test and has its own image
digest and [SQL seed](../e2e/catalogue/psql/seed.sql). The seed callback waits
for a SQL connection before applying the checksummed file. The readiness
callback verifies the seeded row count. The fixture uses an engine-assigned
loopback port, so the launcher can reach it through the descriptor's host
network. A generated password lives in a mode-0600 libpq passfile in the
isolated working directory, which the descriptor mounts at `/postgres`.

The suite sends SQL through stdin with `-f -` and checks exact ordered rows and
exit status. The SQL-error case checks status 3, the missing relation diagnostic,
and empty stdout even though a second statement follows the error. The runner
collects fixture logs and cleans the fixture, passfile and command containers.
When diagnosing a failure, inspect `psql.json` in the printed reports directory
for the fixture phase, resolved image, stdout, stderr, status and cleanup outcome.

The real suite inventory is still being built. Full inventory validation
currently rejects apps without executable suites before starting Docker, even
for the psql-only command above. Once inventory validation passes, the package
and exact label restrict execution to psql. Discovery of all packages can run
registration code, so put fixture acquisition inside managed execution hooks.

## AWS Emulator reference suite

Use a Linux amd64 host with a local Docker Engine and run as a nonroot
user with access to the Docker socket. Reserve TCP port 9297 on loopback for
the suite. An existing listener causes setup to fail before the suite can
send it requests.

```sh
IDAPPS_CATALOGUE_E2E=1 go test -count=1 ./e2e/catalogue/aws -args -ginkgo.label-filter=app:aws -ginkgo.fail-on-empty
```

The emulator writes a certificate authority, synthetic credentials and
generated configuration under port directory `9297` inside the private
fixture export. The suite copies the CA certificate and static credentials
into its isolated `.aws`, then creates a local configuration for
`us-east-1` and S3 path-style addressing. The launcher mounts those files at
`/tmp/.aws`. Inspect the sanitized `aws.json` report for attempts,
image identities and cleanup results. Keep the export and its signing key
out of logs and uploaded artifacts.

To refresh the image, update the versioned RPM URL, checksum and base manifest
pin together. Prepare the build context with a verified AWS signature, then
build with Docker BuildKit on Linux amd64.

```sh
context=$(mktemp -d)
bash e2e/catalogue/aws/fixture/prepare.sh "$context"
docker buildx build --platform linux/amd64 --network=none --load \
  -t idapps-aws-emulator-fixture "$context"
```

Record the recipe commit, context hashes, installed RPM version and the
Linux amd64 manifest digest from the approved publish workflow for
`ghcr.io/eumorphon/idapps-aws-emulator-fixture`. For AWS suite runs, supply
`IDAPPS_E2E_GHCR_USER` and `IDAPPS_E2E_GHCR_TOKEN` to the harness with
read access to that package. GitHub Actions can use its repository token
with `packages: read` when the package grants the repository access.
Update the suite pin and rerun
the AWS scenarios and cleanup checks on the new digest.
