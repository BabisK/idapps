# Stack and existing contracts

## Confirmed choices

Use Go with Ginkgo v2/Gomega. `go.mod` already includes both, the repository requires this BDD style, and `internal/integration/docker_test.go` provides a real-launcher/real-Docker precedent. Ginkgo supports cleanup callbacks and context-based deadlines ([documentation](https://onsi.github.io/ginkgo/)). This recommendation is based on repository fit, not a claim that Python cannot handle these tests.

Python/pytest offers convenient dependency fixtures and teardown ([fixture documentation](https://docs.pytest.org/en/stable/how-to/fixtures.html)), but would introduce another contributor test toolchain. The user explicitly selected Go/Ginkgo and Linux amd64 for initial required CI execution.

Reuse the existing Docker Go SDK for generic fixture operations unless implementation evidence favors Testcontainers-Go. [Testcontainers-Go](https://golang.testcontainers.org/) is a viable helper library with wait strategies; adopting it is optional. Fixture orchestration must not require the launcher to invoke Docker CLI commands or host shell scripts.

## Brownfield boundaries

| Existing behavior | Consequence for this feature |
| --- | --- |
| `internal/catalogue/tree.go` and `internal/update/fetch.go` reject unexpected catalogue paths; catalogue files are parsed as JSON. | Keep suites, seed data and fixture Dockerfiles outside `catalogue/`; simply adding `app_test.go` beside `app.json` breaks catalogue acceptance. |
| `catalogue/<app>/app.json` and `catalogue/metadata.json` are the production source. | Load the candidate checkout through existing validation and store/archive seams; never test a separately reconstructed app definition. |
| The integration package already activates a local generation and invokes a built binary. | Factor reusable test-only support; a production CLI option for loading arbitrary local catalogues is unnecessary. |
| Existing real-engine coverage is an opt-in Redis scenario using a preloaded image. | Retain its role; it does not satisfy per-app functional coverage. |
| Services use fixed container/volume names and host ports; command apps can use host networking and user-directory mounts. | CI provides one disposable VM per app. Contributors arrange local execution environments. The shared harness uses temporary user files and refuses resource collisions without rewriting descriptors. |
| Existing workflows run ordinary Go tests, validation and cross-build/native checks; Renovate edits descriptor image objects. | Add a dedicated e2e lane and reliable change selection; preserve existing validation and native checks. |
| `renovate.json` groups all catalogue images under `catalogue images`, separately from Go and GitHub Actions dependencies. | Replace broad grouping with independent proposals; combine shared-image occurrences only when parsed identities and proposed transitions match deterministically, never by guessing app relationships. |

The native-launcher SPEC CAP-6 and `app-compatibility.md` currently prescribe manual real-engine checks and cached images. **This feature supersedes those restrictions only for the dedicated automated catalogue e2e lane**, where image provisioning is allowed. Default tests remain offline; native support obligations remain. Reconcile those older planning statements when implementation updates verification documentation rather than treating them as a reason to omit CI execution.

Record actual environments and outstanding runtime coverage in `docs/verification.md` during implementation. This specification records required behavior and research, not executed Docker compatibility tests.

## Proposed test-only layout

Each app has its own package at `e2e/catalogue/<app>/` with `app_test.go`, an allowed Ginkgo suite bootstrap `suite_test.go`, and optional `testdata/`. Put reusable Go helpers and their adjacent tests in `internal/e2e`. Each suite owns independent pinned fixture inputs beside its tests; no cross-app dependency mapping is needed. Contributors should not need a new workflow per app.

The runner derives app identities from descriptor directory names and checks them against suite discovery and inherited Ginkgo `app:<name>` labels. Select both the app package and exact app label for execution; inventory validation and compilation across the catalogue do not imply executing all Docker scenarios. The helper API and convenience runner remain implementation choices, but documentation must provide one-app and all-app commands usable locally and in CI.

CI expands the selected app set into a dynamic matrix using one parameterized job template. Adding an app and suite requires no new workflow job or maintained app list. Execution-environment setup belongs to the repository only for CI; contributors independently arrange their local machine/environment. Repository test support still provisions scenario dependency containers and isolates temporary launcher/user state, without managing a local host or VM lifecycle.
