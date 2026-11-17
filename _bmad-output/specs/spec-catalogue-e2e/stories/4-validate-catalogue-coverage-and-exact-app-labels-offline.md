---
title: 'Validate catalogue coverage and exact app labels offline'
type: 'feature'
created: '2026-11-17'
status: 'done'
baseline_revision: 'd3583e5ee9215742279fe8c278d71383df139e5c'
review_loop_iteration: 0
followup_review_recommended: true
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


### 2026-11-17 — Review pass
- verdicts: 13 findings — high 0, medium 5, low 3, false 5, maybe-false 0
- findings:
  - `[medium]` `[patch]` V1 — Inherited discovery settings lack consumer regressions — Pre-verified gap: no test supplies hostile GOFLAGS or inherited execution opt-in before CheckCatalogueCoverage. Add valid synthetic discovery cases asserting complete structural evidence and untouched fixture sentinels under hostile Go/Ginkgo/catalogue settings. Applied: Consumer tests now set hostile GOFLAGS, persisted GOENV flags, execution opt-in and Ginkgo filter/report variables; both scenarios remain discoverable and BeforeSuite/BeforeEach/body sentinels remain untouched.
  - `[low]` `[patch]` E1 — Scenario issue ordering follows randomized report order — CheckCatalogueCoverage appends per-scenario issues in SpecReports order, which varies with Ginkgo's seed, while sorting only returned scenario names. Sort issue messages before rendering; this is a direct deterministic-diagnostic correction. Applied: Per-app issue messages are sorted before formatting; a repeated multi-container case verifies stable alpha-before-zeta diagnostics.
  - `[low]` `[patch]` B1 — Windows compiled test filenames lack an executable suffix — Local Go os/exec/lp_windows.go findExecutable tries PATHEXT for extensionless paths, while explicit go test -c output preserves suite-N. Use a consistent .exe suffix for compile and execute on Windows; no broader runtime-support claim follows. Applied: One native binary-name helper supplies .exe on Windows for both compile and discovery. The e2e package cross-compiles for windows/amd64.
  - `[medium]` `[patch]` B2 — Private module routing bypasses GOPROXY=off — Local Go modfetch.lookup routes matching GONOPROXY paths directly before its off-proxy check; inherited GOPRIVATE supplies that routing default. Neutralize private direct routing and prove an uncached dependency cannot reach VCS/network resolution. Applied: Offline subprocesses override private routing. A positive control reaches a fake Git sentinel; CheckCatalogueCoverage rejects the same uncached dependency with GOPROXY=off without reaching it.
  - `[medium]` `[patch]` B3 — Persisted Go settings reappear when environment overrides are removed — Deleting GOFLAGS permits Go's persisted GOENV file to supply flags again. Explicit GOFLAGS= and GOENV=off are needed alongside current host/offline controls; use a temporary hostile Go env file rather than altering user configuration. Applied: GOFLAGS= and GOENV=off now override persisted configuration; conflicting private settings are neutralized and temporary-config regressions pass without editing user settings.
  - `[low]` `[reject]` B4 — Descendant termination is not implemented outside Linux — The existing !linux process helper is a no-op, so non-Linux descendants may survive a timeout even though WaitDelay bounds the checker return. The initial required execution/verification target is Linux; this rare non-Linux timeout limitation is low-impact here and full OS process-tree management exceeds a direct correction. Record the verification boundary without adding an unverified new process manager.
  - `[medium]` `[patch]` B5 — Nonregular reports can block outside the process deadline — readCoverageReport opens the path before checking its type; a FIFO blocks os.Open after the bounded subprocess has ended. Reject nonregular/symlink artifacts before opening and keep consumption cancellation-aware and size-bounded. Applied: Reports are Lstat-checked, opened nonblocking/no-follow on Unix, verified again by type/inode, and read with context and size checks. The FIFO regression returns without blocking; other hosts retain a regular-file-checked fallback.
  - `[medium]` `[patch]` B6 — Fixture suppression and discovery cancellation lack direct cases — Existing sentinels cover BeforeEach only and the nanosecond timeout expires in compilation. Add BeforeSuite/body sentinels plus discovery-phase hang and parent-cancellation cases that prove the process reached discovery. Applied: Synthetic bootstrap tests independently track BeforeSuite, BeforeEach and It effects; separate discovery-started cases exercise child timeout and parent cancellation after compilation.
  - `[false]` `[reject]` I1 — Coverage validation is not a mandatory bootstrap execution prerequisite — This story supplies the offline validation prerequisite, not the scoped runner/aggregate pipeline. The approved story sequence assigns consuming it before Docker execution to story 6 and CI enforcement later. The checker itself completes compilation before discovery and never starts Docker; bootstrap does not claim to be the integrated gate.
  - `[false]` `[reject]` I2 — Arbitrary initializer/report-hook fixture effects remain possible — AD-5 explicitly forbids import-time Docker activity, and the contributor contract places fixtures in execution callbacks. Dry-run suppresses those conforming callbacks; documentation expressly disclaims an OS sandbox for arbitrary Go code. The stronger reading requires forbidden author behavior and is not the promised fixture contract.
  - `[false]` `[reject]` I3 — Synthetic validation does not establish current real catalogue coverage — The actual command correctly fails for all 22 missing suites, independently confirmed by root verification. No successful current coverage or CI enforcement is claimed; real suites are delivered by later accepted stories, and the synthetic cases exercise the checker rather than fabricate app results.
  - `[false]` `[reject]` I4 — Duplicate identical labels violate literal occurrence cardinality — The approved test contract and AD-7 require one matching app identity; Ginkgo labels have set semantics. Distinct effective identities are checked and outermost placement is required, so repeating the same literal is not conflicting identity. Unknown/different values still fail.
  - `[false]` `[reject]` I5 — Structural It discovery does not prove meaningful functional assertions — The implementation and intent contract explicitly describe structural coverage and prohibit inferring correctness from descriptions. Functional suite review/runtime evidence belongs to app/execution stories; the synthetic empty bodies are test fixtures and are never reported as real app success.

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

Status: done
Branch: `feat/catalogue-e2e`
Implementation baseline: `d3583e5ee9215742279fe8c278d71383df139e5c`
Checkpoint: Story 4 has no spec or done checkpoint; the caller may continue its
recommended follow-up review without requesting approval.

Implemented catalogue-driven structural inventory, native compilation and complete
Ginkgo dry-run discovery with a canonical opt-in bootstrap and offline command.
Every required app must have a matching package, top-level inherited identity and
nonempty unfocused/nonpending structural coverage. Discovery does not execute
fixture callbacks or declare runtime success. Invalid inputs fail with bounded
phase diagnostics and private artifacts are removed.

Files changed:
- [coverage.go](../../../../internal/e2e/coverage.go) — validated inventory, compile/discovery orchestration, report checks, controlled Go environment and deterministic results.
- [coverage_test.go](../../../../internal/e2e/coverage_test.go) — synthetic modules exercise inventory, labels, hidden coverage, malformed reports, offline routing and process cancellation.
- [catalogue_suite.go](../../../../internal/e2e/catalogue_suite.go) and [catalogue_suite_test.go](../../../../internal/e2e/catalogue_suite_test.go) — canonical bootstrap, explicit discovery/opt-in modes and independent fixture sentinels.
- [report_open_unix.go](../../../../internal/e2e/report_open_unix.go) and [report_open_other.go](../../../../internal/e2e/report_open_other.go) — bounded report-opening support with Unix nonblocking/no-follow behavior and portable fallback.
- [main.go](../../../../tools/catalogue-coverage/main.go) and [main_test.go](../../../../tools/catalogue-coverage/main_test.go) — offline command and actual subprocess CLI tests.
- [catalogue-e2e.md](../../../../docs/catalogue-e2e.md) — suite authoring, bootstrap/mode contract and structural-discovery limits.
- This story specification — planning, individual review dispositions and verification evidence.

Planning investigation and implementation/fixes used Terra at medium effort;
readiness and all four implementation review layers used Sol at medium effort.
The orchestrator was unchanged. Three reviewers ran first; the fourth launched
when capacity opened, before triage. No review layer was skipped. The code/doc
reviewer diff excluded this narrative; the edge layer alone received its claims.

All 13 findings were individually triaged: medium 5, low 3, false 5. Seven patch
groups (medium 5, low 2) were applied; none deferred. One low non-Linux process-tree
limitation was rejected because it requires substantial new platform management
outside the initially verified Linux lane. Five rejected intent observations
concerned later execution-gate wiring, forbidden arbitrary initializer effects,
staged real-suite delivery, Ginkgo identity-set semantics and functional assertions
that structural discovery does not claim to establish. Exact reasons are above.

Follow-up review recommendation: **true**. Patched groups: high 0, medium 5, low 2.
Specific remaining review risk: the new offline private-routing/GOENV controls and
nonregular-report opening/cancellation safeguards pass full and targeted checks
but their patched forms have not yet received independent review.

Final verification:
- `go test -count=1 ./internal/e2e` with a Ginkgo report — **263 passed, zero skips**.
- `go test -count=1 ./tools/catalogue-coverage` with a separate report — **1 passed, zero skips**.
- `go test ./...` — passed; existing opt-in Docker integration remains inactive.
- `go test -race -count=1 ./internal/e2e ./tools/catalogue-coverage` — passed.
- `go run ./tools/catalogue-compat` — descriptors and cross-app resources valid.
- `go run ./tools/catalogue-coverage` — expected nonzero; root verified exactly all **22 missing app suites** and no coverage success claim.
- `GOOS=windows GOARCH=amd64 go test -c -o /tmp/idapps-story4-windows.test.exe ./internal/e2e` — compilation passed; no Windows runtime acceptance is claimed.
- `git diff --check` — passed. Root inspected the complete implementation diff and every review patch, including both new report-opening files.

Matrix audit against the passing reports:

| Row | Passing behavior evidence |
| --- | --- |
| Valid inventory | Bootstrap discovery returns sorted scenario names; synthetic command reports the app/package without fixture effects. |
| Invalid catalogue | Metadata validation fails before compilation. |
| Missing/orphan | Deterministic missing/orphan diagnostics; real checkout reports all 22 missing suites. |
| Unusable suite | Bad compilation, absent bootstrap and zero-It cases fail. |
| App labels | Wrong, conflicting and leaf-only identities fail; repeated same identity plus descriptive labels passes. |
| Hidden coverage | Inherited focus, pending and XDescribe cases fail. |
| Modes/side effects | BeforeSuite/BeforeEach/body sentinels remain absent for ordinary/discovery modes and appear only on explicit synthetic opt-in; conflicting modes fail. |
| Process/report failure | Malformed/empty/multiple/mismatched reports, FIFO, compile timeout, discovery hang and parent cancellation fail boundedly. |

Residual limits: real app suites are intentionally still missing, and no Docker
execution or CI-enforcement acceptance is claimed. Ginkgo registration, Go
initializers and report hooks remain trusted author code under the documented
no-fixture-effects contract; dry-run is not a sandbox. Runtime Skip and assertion
quality require later execution/review. Process-group descendant termination is
verified on Linux; outside Linux, WaitDelay bounds return but complete descendant
termination has not been established.
