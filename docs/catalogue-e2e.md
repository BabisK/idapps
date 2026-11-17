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

Ordinary `go test` skips these suites. Set `IDAPPS_CATALOGUE_E2E=1` to opt in to execution when dependencies are available. Real app suites are still being added, so the coverage command currently reports missing suites; CI enforcement has not been enabled.
