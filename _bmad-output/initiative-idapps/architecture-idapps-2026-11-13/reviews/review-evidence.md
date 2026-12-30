# Evidence and technology freshness review

Verdict: **PASS**. No blocking or high/medium evidence gaps. Reviewed the draft spine, its append-only memlog, current repository pins/workflows and relevant production seams; independently checked current primary documentation on 2026-11-13. No source or spine edits.

## Decision evidence

| Decision | Evidence and assessment |
| --- | --- |
| AD-1: catalogue-driven app jobs | Explicit user choice establishes one generic template and one fresh VM job per selected app. [GitHub's matrix documentation](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations) confirms a preceding job can emit JSON consumed with `fromJSON`, creating app-parameterized jobs and app-keyed artifacts. [Hosted-runner specifications](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) list `ubuntu-26.04` as x64 and provide fresh VMs for standard runners, distinguishing the shared-container `ubuntu-slim` exception. The chosen runner is also already used in `.github/workflows/go.yml`. |
| AD-2: environment ownership | Direct user boundary, faithfully recorded: only CI environment setup belongs to the repository. Fixture and temporary-state support do not imply local host provisioning. No unverified infrastructure product is selected. |
| AD-3: independent apps | Direct latest user instruction and reconciled source contract. Earlier memlog entries concerning cross-app consumers are superseded by AD-3, not asserted as current policy. Shared-image proposal grouping creates no dependency or integration claim. |
| AD-4: candidate authority | Existing `internal/catalogue/tree.go` exposes validated tree parsing; `internal/update/state.go` provides locked activation with generation hash validation; `internal/integration/docker_test.go` demonstrates activation followed by built-launcher invocation. The spine deliberately does not copy that older integration test's descriptor rewriting and preloaded-image exceptions. |
| AD-5: fixtures and cleanup | Existing engine code uses the Docker Go client directly with negotiated API compatibility. `internal/engine/endpoint.go` establishes local-only endpoint selection and context precedence; resolving once before temporary configuration isolation is consistent with this reality. [Docker's current SDK guidance](https://docs.docker.com/reference/api/engine/sdk/) supports negotiated API use and retaining an existing SDK version when no new API feature is required. Current examples use the newer Moby module path; the spine correctly identifies this repository's Docker module as inherited rather than newly recommending it. |
| AD-6: plan/results | A normative shared-boundary decision derived from the source's stable aggregate and fail-closed requirements, rather than a claim about an already implemented harness. GitHub's documented per-matrix artifact pattern supports distinct app-keyed reporting. The spine makes no claim that branch rules are already configured. |
| AD-7: test extension | Existing repository policy and dependencies establish Go/Ginkgo v2/Gomega. [Ginkgo documentation](https://onsi.github.io/ginkgo/) confirms inherited labels, exact label filtering, reports, pending/focused handling and fail-on-empty behavior. Package scoping is consistent with ordinary Go test invocation. Runtime-to-test dependency direction is a design rule; no new end-user toolchain dependency is selected. |
| AD-8: Renovate proposals | The existing `renovate.json` has distinct Go/Actions groups, a broad catalogue-images group and JSONata extraction of repository/tag/digest. The spine records required new proposal behavior and requires runtime-matched proposal testing before acceptance; it does not assert that the current config already implements that behavior. |

## Pins and deferred verification

- Go `1.26.8`, Ginkgo `v2.34.0`, Gomega `v1.44.0` and Docker SDK `v28.5.2+incompatible` exactly match `go.mod`. These are verified repository facts, explicitly not latest-version claims or upgrades.
- `.github/workflows/renovate.yml` uses `renovatebot/github-action@v46.3.13`; `.github/workflows/go.yml` separately validates with `renovate@44.226.2`. Neither the action version nor that validator pin establishes the actual scheduled bot runtime. The spine accurately preserves this as verification required before enabling the lane.
- The precise AWS Emulator package/checksum/container build remains unbound and explicitly deferred until the suite implementation. No fabricated image/version is adopted by the spine.
- Execution budgets, fixture pins and helper wire fields remain implementation work with stated revisit conditions. This review establishes architecture evidence and fit, not successful Docker execution, complete app coverage or Renovate proposal behavior.

No corrections required from this lens.
