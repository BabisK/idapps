# Catalogue end-to-end suites

Each app suite belongs in `e2e/catalogue/<app>` and has a canonical bootstrap:

```go
func TestCatalogueE2E(t *testing.T) {
    e2e.RunCatalogueSuite(t, "App suite")
}

var _ = Describe("app behavior", Label("app:example"), func() {
    It("performs a useful action", func() { /* assertions */ })
})
```

Use the exact catalogue identity on the outermost behavior container. Other labels may coexist. Put fixture creation, Docker access and cleanup in execution callbacks such as `BeforeSuite`, `BeforeEach`, and `It`; do not perform them in initializers, tree construction, bootstrap code, or report hooks.

Run `go run ./tools/catalogue-coverage` to validate the catalogue and inspect suite structure offline. The command compiles suites and uses Ginkgo dry-run; its result is structural evidence, not proof that application behavior works. Dry-run still evaluates Go initializers, registration and report hooks; it is not a sandbox. It cannot detect runtime skips or judge assertions.

Ordinary `go test` skips these suites. Once a conforming `psql` suite is supplied and its dependencies are available, run it explicitly with:

```sh
IDAPPS_CATALOGUE_E2E=1 go test -count=1 ./e2e/catalogue/psql -args -ginkgo.label-filter=app:psql -ginkgo.fail-on-empty
```

The command bypasses the Go test cache and limits execution to the `psql` package and its `app:psql` label. Real app suites are still being added, so the coverage command currently reports missing suites; CI enforcement has not been enabled.

## Catalogue E2E planning

The offline planner captures and builds the checkout, validates the catalogue, compiles and discovers every app suite, and emits a sealed plan. Supply an existing Go module cache outside the checkout; dependencies must already be available there. Write the output outside the checkout so it does not become candidate input.

```sh
go run ./tools/catalogue-plan -event pr -base BASE_COMMIT -head HEAD_COMMIT -module-cache /path/to/cache > /tmp/catalogue-plan.json
go run ./tools/catalogue-plan -event push -base BEFORE_COMMIT -head AFTER_COMMIT -module-cache /path/to/cache > /tmp/catalogue-plan.json
go run ./tools/catalogue-plan -event manual-app -app postgres -module-cache /path/to/cache > /tmp/catalogue-plan.json
go run ./tools/catalogue-plan -event manual-all -module-cache /path/to/cache > /tmp/catalogue-plan.json
```

PR comparisons use the unique merge-base; push comparisons use the supplied trees. Missing or uncertain comparison evidence, a mismatched head, or local changes select all apps. A documentation-only comparison can produce an empty selection only after successful validation and discovery. Each local invocation has a fresh nonce; CI can instead provide `-run-id` and a positive `-attempt`. Downstream execution must consume the sealed plan without selecting apps again.

The current catalogue is missing its real app suites, so integrated planning currently fails until those suites exist. This planner does not claim runtime or CI acceptance.
