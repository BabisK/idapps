---
title: 'Validate catalogue coverage and exact app labels offline'
type: 'feature'
created: '2026-11-17'
status: 'ready-for-dev'
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Problem:** The catalogue has no offline check establishing that every validated app has a corresponding compiled, nonempty Ginkgo suite with its exact inherited app identity. Missing or mis-scoped coverage could otherwise reach Docker execution or silently pass.

**Approach:** Add catalogue-driven package inventory, compilation and Ginkgo dry-run discovery, together with an explicit suite bootstrap. Produce deterministic structural coverage evidence and actionable failures without running scenario fixtures.

## Boundaries & Constraints

**Always:** Derive identities from the semantically validated checkout catalogue. Require package paths `e2e/catalogue/<app>` and exactly one matching distinct inherited `app:<app>` identity per scenario, attached to its top-level behavior container. Compile every existing app suite before discovery; inspect the complete unfiltered Ginkgo tree. Fail missing/orphan/nonexecutable/empty coverage, conflicting/unknown/mismatched labels, focus, pending, structurally skipped scenarios, compilation and discovery errors. Keep default Go tests offline and explicit execution opt-in. Discovery must suppress fixture setup/scenario bodies. Use bounded subprocesses and private temporary artifacts, returning failures without treating dry-run success as real app execution.

**Never:** Maintain a second app list, add placeholders or exclusions to make missing suites pass, place test files under `catalogue/`, import app suites into shared support, alter production launcher behavior or v1 plan/result fields, start Docker during inventory/discovery, apply an app filter that hides bad scenarios, infer functional correctness from test descriptions, or enable an incomplete required CI lane.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
| --- | --- | --- | --- |
| Valid inventory | Valid descriptors and matching compiled, labeled suites | Sorted app/package inventory with nonempty discovered scenarios; fixtures remain inactive | No error; evidence explicitly structural |
| Invalid catalogue | Bad descriptor/tree/semantic resource configuration | Existing validation fails before suite subprocesses | Preserve catalogue-phase failure |
| Missing/orphan suite | Descriptor lacks a package, or app package lacks descriptor | Identify all offending app identities deterministically | Nonzero/failing inventory; no exclusions |
| Unusable suite | Directory lacks a runnable Go test package/bootstrap, compile fails, or zero It nodes | Reject with app/package and phase | No successful coverage from empty/missing reports |
| App labels | Missing/unknown/conflicting/wrong identity, or leaf-only labeling | Reject any affected scenario; descriptive labels allowed | Exact app-label matching; no filter conceals errors |
| Hidden required coverage | Focused, pending or structurally skipped nodes, including inherited focus/pending | Reject the suite despite other runnable scenarios | No successful gate from partial discovery |
| Modes and side effects | Ordinary go test, discovery, or explicit opt-in execution of a conforming suite | Ordinary mode skips before RunSpecs; discovery compiles/registers but runs no execution fixtures; opt-in executes | Misconfigured discovery cannot become execution |
| Process/report failure | Timeout, failed process, malformed/missing/multiple/mismatched report | Bounded failure with app/phase diagnostics and temp cleanup | Never accept stale artifacts or absent discovery |

</intent-contract>

## Code Map

- `internal/catalogue/tree.go` — `ReadTree`/`ParseTree` perform tree, schema and semantic validation and return `Catalogue.Apps`; reuse this authority, then sort keys. `tools/catalogue-compat/main.go` demonstrates validation-version policy.
- `internal/e2e/contract.go` — existing diagnostic/prerequisite types and immutable v1 contracts; structural inventory is separate from app-result execution success. Stories 5/6 will consume this support without changing these wire fields.
- `internal/e2e/candidate.go`, `invoke.go`, `catalogue_suite.go` (new) — existing code has no import-time Docker activity; app fixtures remain execution callbacks. Keep candidate/activation/session APIs compatible.
- Local `github.com/onsi/ginkgo/v2` v2.34.0 source — `types.Report` JSON is an array, exposes `SuiteHasProgrammaticFocus`, `SpecReports`, hierarchy/leaf labels, node types and states. Dry-run reports runnable It nodes as passed without executing their bodies: never call this runtime success. `SpecReport.Labels()` deduplicates; inspect hierarchy placement as well as distinct effective identity.
- `internal/integration/docker_test.go` — older opt-in real-engine lane remains unchanged; it is not app inventory coverage and must not be executed by discovery.
- `e2e/catalogue/<app>/` — intended independent app packages; none exist yet. Later stories supply all 22 real suites. Correct validation of this checkout currently fails with all missing identities, not a fabricated green gate.
- `_bmad-output/specs/spec-catalogue-e2e/test-contract.md`, `stack.md`, architecture spine AD-7 — package/label convention, no fixture side effects during discovery, no production dependency on test support.

## Tasks & Acceptance

**Execution:**
1. `internal/e2e/coverage.go` — implement reusable validated inventory, package correspondence and deterministic diagnostics; discover immediate app package directories, refuse ambiguous/symlinked or nested alternative suite layouts, and retain app/package/scenario identities for later planning/runner use. Do not require or invent a handwritten inventory.
2. `internal/e2e/catalogue_suite.go` and `internal/e2e/catalogue_suite_test.go` — provide a canonical bootstrap helper used by `func TestCatalogueE2E(t *testing.T)`. Without `IDAPPS_CATALOGUE_E2E=1`, ordinary tests skip before RunSpecs. A separate checker-controlled discovery mode admits RunSpecs only when Ginkgo dry-run is actually enabled, while explicit execution opt-in is cleared. Register Gomega failure handling; never supply/repair app labels automatically.
3. `internal/e2e/coverage.go` — compile each suite into a unique temporary test binary using Go directly, then run only its canonical bootstrap with Ginkgo dry-run and a fresh absolute JSON report path. Clear inherited execution/filter/report settings; use host-compatible builds and readonly/offline module resolution. Compile all existing app packages before starting discovery. Read and validate complete reports without a label/name filter, requiring exactly one matching report per package and nonempty It coverage. Inspect all scenario labels/states, including focus/pending that dry-run would not execute. Bound phases/output; clean temporary artifacts on failure/cancellation.
4. `internal/e2e/coverage_test.go` — adjacent Ginkgo/Gomega cases for every matrix row, including real compilation/discovery of small synthetic packages under temporary modules using the existing local dependencies. Exercise inherited labels, repeated identical identity, wrong/multiple labels, focus/pending, absent bootstrap, bad compilation/report, timeout and normal/discovery/opt-in behavior. Sentinel callbacks prove fixture/setup bodies do not execute in discovery or ordinary mode; explicit synthetic opt-in executes without Docker. No temporary edits beneath the actual checkout during tests.
5. `tools/catalogue-coverage/main.go` and `tools/catalogue-coverage/main_test.go` — thin offline command using the same support, configurable checkout root and bounded execution, deterministic successful inventory output and nonzero actionable diagnostics on failure. Test the command boundary against synthetic conforming and invalid inventories. Default root is the current checkout; a valid catalogue with missing suites must fail.
6. `docs/catalogue-e2e.md` — document the canonical bootstrap, inherited top-level label example, offline validation command and opt-in environment. Document fixture placement and discovery limits below. State that real suites are still being added; do not claim current runtime coverage or wire CI enforcement yet.

**Acceptance Criteria:**
- Given a new validated app with a conforming package, when the offline command checks its checkout, then the app appears without changing a central app list or workflow.
- Given an invalid or unscoped required suite, when the same command runs, then it fails before any execution fixture starts and identifies the offending app/package/scenario or phase.
- Given ordinary Go tests or offline discovery of conforming suites, when their bootstrap runs, then fixture sentinels remain untouched; given explicit opt-in synthetic execution, the scenario runs without requiring Docker.

## Spec Change Log

## Review Triage Log

## Design Notes

Use the app directory/import path, not the Go package identifier (hyphenated app names need legal Go identifiers). Count distinct effective `app:` identities; repeated copies of the same identity are harmless, but a matching identity must occur on the outermost behavior container. Suite-level or leaf-only labels do not substitute for the required inherited container label. Other labels coexist normally. Discovery cannot establish meaningful functional assertions or detect a runtime Skip inside a body it intentionally does not execute; author review and story 6's execution gate own those checks.

The canonical bootstrap delegates to the shared helper; keep dependency acquisition in BeforeSuite/BeforeEach/It execution callbacks with normal cleanup. No app fixture, Docker or network activity belongs in package initializers, tree-construction closures, bootstrap code before the helper, or report hooks. Ginkgo dry-run still evaluates registration/bootstrap and report hooks; it is not an OS sandbox for arbitrary contributor code. Enforce the supported mode contract, document this boundary, and test conforming suites with sentinels rather than falsely promising to sandbox arbitrary Go initializers.

Use fresh report paths and package execution directories, inspect report suite paths and node/state metadata, and do not trust a zero process exit or an empty JSON array as coverage. Focus may also produce Ginkgo's focus exit code; preserve the report diagnostic and reject it. Missing current app suites are intentional intermediate delivery failures and must never be silently excluded.

## Verification

- `go test -count=1 ./internal/e2e ./tools/catalogue-coverage` — offline matrix and actual compile/discovery/CLI tests pass.
- `go test ./...` — default suite remains offline.
- `go test -race -count=1 ./internal/e2e ./tools/catalogue-coverage` — checker and existing support pass race checks.
- `go run ./tools/catalogue-compat` — production catalogue remains valid.
- `go run ./tools/catalogue-coverage` — expected nonzero on this intermediate checkout, explicitly reporting all 22 missing suites; positive command behavior is verified by synthetic module tests.
- `git diff --check` — no whitespace errors.

## Auto Run Result

Status: ready-for-dev
Planning investigation used Terra at medium effort; readiness review used Sol at
medium effort, with the orchestrator unchanged. The root re-read the specification
against the ready-for-development gate. Paths, ordered tasks, all matrix rows,
Given/When/Then acceptance and offline subprocess surfaces are actionable.
Current missing app suites remain an explicit failing intermediate state; no
placeholder, exclusion, Docker run or CI acceptance claim is introduced.
