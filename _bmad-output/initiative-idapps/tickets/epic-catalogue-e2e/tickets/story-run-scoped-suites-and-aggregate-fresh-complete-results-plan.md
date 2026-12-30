---
title: 'Run scoped suites and aggregate fresh complete results'
type: 'feature'
created: '2026-11-17'
status: 'ready-for-dev'
baseline_revision: '433f7a407194255723f98f41e913c6f2dc1c9f00'
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: [oversized]
deferred: []
ticket: 6
---

<intent-contract>

## Intent

**Problem:** A sealed selection and structural coverage check do not execute the selected app or establish a complete, fresh successful result set. Missing reports, hidden failures, cancellation or stale evidence must not satisfy catalogue verification.

**Approach:** Provide one plan-consuming scoped execution harness for contributors and CI, produce truthful app-keyed v1 results, and aggregate them against the independently expected current invocation and external job outcomes. Keep resource ownership in a supervising parent so suite failure cannot discard cleanup authority.

## Boundaries & Constraints

**Always:** Verify the sealed plan, independent expected invocation, selected app membership and exact captured candidate before Docker contact. Validate/compile the complete inventory before execution. Execute only the selected package and exact inherited app label without cached results or reselection. Use the actual captured launcher/catalogue and existing isolation/session/fixture/cleanup helpers. Retain every known failed attempt, setup/hook/operation/cleanup failure and partial diagnostics, even after a child crash. Keep parent-owned resource identity/cleanup, fresh bounded teardown and explicit opt-in. Require exact unique planned/reported app equality, successful prerequisites/jobs/scenarios/cleanup and current identity; only explicitly validated empty plans permit no execution.

**Never:** Change v1 plan/result fields, reselect a consumed plan, repair labels or hide required scenarios with filters/retries, equate serialization or a zero child exit with success, invent missing provenance/scenarios/cleanup evidence, adopt foreign resources, prune Docker, couple app fixtures, start fixtures during ordinary tests/discovery, change production launcher/catalogue behavior, enable incomplete CI or prescribe contributor host/VM setup.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
| --- | --- | --- | --- |
| Scoped success | Fresh valid plan, matching checkout, one selected app | Uncached exact package/label execution; only its callbacks start; bound complete result | Verify actual job, scenario, provenance and cleanup evidence |
| Local/CI parity | Canonical opt-in Go command, local one/all convenience, or existing-plan execution | Same managed runner/context; fresh local nonce or independently supplied CI identity | Ordinary/discovery modes remain offline; contradictory mode/flags fail |
| Identity/prerequisites | Tampered/stale plan, wrong expected attempt/nonce, unselected app, candidate drift or failed prerequisites | Refuse before Docker or unrelated suite setup | Nonzero job, retain honest diagnostics; no successful artifact |
| Fixture/launcher evidence | Pinned fixture, contributor Go seed/readiness callbacks, argv/stdin/env/workdir | Parent owns acquisition and invokes actual selected app; evidence records streams/status/images/platform | Infrastructure/setup errors remain failures even if ignored; expected app nonzero exits remain assertable |
| Failed/hidden execution | Assertion, hook, panic, runtime Skip, focus/pending, zero scenarios, failed attempt followed by pass | Preserve known attempts and reject success | No retry/filter/final-pass concealment |
| Interrupted child | Timeout, signal, crash, disconnect or unresponsive callback after acquisition | Parent cancels/drains operations, collects diagnostics and attempts fresh-context cleanup | Partial result fails; unknown evidence is not fabricated |
| Cleanup failure | Diagnostics/removal error, changed engine/resource ownership or unresolved acquisition | Retain original failure and independent cleanup outcome | Gate fails; preserve foreign resources |
| Report/transport failure | Missing/truncated/oversized/duplicate/mismatched events or final report | Retain received safe evidence and fail job; never accept stale report paths | Bound payloads/time/concurrency and close private endpoints |
| Aggregate rejection | Missing/extra/duplicate/malformed/stale reports; nonpassed prerequisite/job/scenario/cleanup; cancelled job with a present report | Nonzero aggregate with app/stage diagnostics | Check independent current identity and external job outcomes, not artifact presence alone |
| Validated empty | Verified explicit empty plan, passed planning/prerequisites, no app reports | Success without Docker or app jobs | Generic missing work, cancellation or failed planning cannot become empty success |

</intent-contract>

## Code Map

- `internal/e2e/contract.go:47`, `contract_json.go` — v1 `Invocation`, `Plan`, `AppResult`, `Outcome`, strict encode/decode, `VerifyPlan` and `BindResult`. They preserve partial/nonpassed evidence and deliberately do not implement success policy. The gate needs an independently expected invocation: an old plan plus matching old reports otherwise still binds.
- `internal/e2e/planning.go:12`, `candidate.go:33` — planning currently closes its captured checkout. Factor minimal private retained-capture preparation so local planning/execution can share one capture/build; keep public `PlanCandidate` behavior compatible. Existing-plan execution captures once and compares both Candidate fields without selecting again. Captured root has no `.git`; output/manifests/reports must stay outside candidate inputs.
- `internal/e2e/coverage.go`, `catalogue_suite.go:12` — full unfiltered compilation/discovery and canonical bootstrap/mode marker. Ordinary tests skip; discovery only permits dry-run with execution opt-in cleared. Keep those branches compatible and fixture-free. Exact managed execution must additionally validate the runtime report and completeness; discovery does not detect runtime Skip or functional assertion quality.
- `internal/e2e/invoke.go:23,60,76`, `session_preflight.go:21` — private `Isolation`, `InvocationOptions`, `InvokeSession`, selected-app translation and scoped paths. A normal nonzero launcher exit is retained in `Process.ExitCode` and is not itself an infrastructure error. Do not reject deliberate SQL-error assertions. Broker must restrict invocation to its selected app, never permit `update` or another app.
- `internal/e2e/lifecycle.go:46`, `activation.go:19`, `cleanup.go:29` — create fresh `NewSession` before `Activate`; Session owns the in-memory exact acquisition ledger. Child-only ownership is insufficient after crash. Parent keeps these values and calls `Cleanup` after cancelling/draining child operations; cleanup contexts remain independent of scenario cancellation.
- `internal/e2e/fixture.go:66,104` — existing `FixtureSpec` includes Go `Seed`/`Ready` callbacks, pin/checksum validation and partial evidence. Transport serializable inputs and callback IDs, not Go functions; parent supplies proxy closures to the existing helper. Preserve callbacks, reachable endpoints, bounded readiness and exact known-secret redaction.
- Local Ginkgo v2.34.0 `internal/group.go:405–469`, `types/types.go:180` — `ReportAfterEach` runs after the retry loop, not after every attempt. Use per-attempt execution hooks plus final `NumAttempts`, `AdditionalFailures`, state and suite/hook reports; never replace an earlier failure with final pass. Ginkgo report labels/locations/config support runtime completeness checking against discovery.
- `internal/e2e/process_linux.go`, `report_open_unix.go`, existing adjacent fake-engine tests — bounded child process groups, strict fresh regular-report reads and offline fake Docker/socket patterns. Initially verify runtime on Linux amd64; retain native compilation/offline behavior without claiming other Docker platforms.
- SPEC R6/R8, `../test-contract.md`, `../ci-contract.md`, architecture AD-4/5/6/7 and completed stories 1–5 govern freshness, extension direction and safety. All 22 real suites are still absent; this story uses conforming synthetic suites for harness tests, supplies no placeholders and does not wire the required CI lane.

## Tasks & Acceptance

**Execution:**
1. `internal/e2e/gate.go`, `gate_test.go` — implement aggregate policy over a verified plan, independently expected `Invocation`, external planner outcome, external outcome of all selected execution jobs, and raw app results. Validate every input, require current plan identity and all five plan prerequisites passed, exact unique report membership and `BindResult`, then job/cleanup and every recorded scenario attempt passed with nonempty required execution. Successful results require actual build/generation provenance, selected app invocation/image resolution and platform evidence; partial failure may omit unavailable evidence. Check external execution status independently so a cancelled/skipped/failed job cannot pass merely because it uploaded a result. Allow no-execution only for `SelectionEmpty` with passed planning/prerequisites, zero reports and explicit expected no-job outcome. Informational passing diagnostics are allowed: do not infer failure by matching arbitrary text or rejecting every diagnostic kind. Cover the matrix and independent status/identity mutations with Ginkgo cases.
2. `internal/e2e/runner.go`, `runner_test.go` — add prepared execution and one-app/all-selected orchestration. Consume the sealed selected set without reselection. Capture/build once per execution environment, validate full captured coverage and exact source identity before any engine access. For local fresh planning, retain the same validated capture via minimal private changes in `planning.go`; keep existing callers compatible. All-app local execution is sequential with a fresh isolation/session per app, preserving unchanged fixed ports/names and independent cleanup. Recheck the retained source/binary before each app and reject mutation of execution inputs before publishing success; generated test inputs/output belong in private work paths, not the captured source. Continue independent app reporting after an ordinary failure; cancellation stops new work and cannot produce aggregate success. Keep preparation errors and representable partial results app-keyed, without fabricating missing source/build evidence.
3. `internal/e2e/broker_protocol.go`, `broker.go`, `broker_test.go` — implement the parent-owned private local execution service. Bind every request to plan/app/invocation plus a fresh random capability and correlation ID; use private directories/socket permissions, strict bounded frames/payload quotas, finite deadlines/concurrency, no arbitrary network listener and no coordination credentials forwarded to launcher/container environments. Parent alone owns Checkout/Isolation/Session, actual fixture/invoke evidence and final cleanup authority. Support concurrent callback traffic while a fixture request is outstanding: child registers Seed/Ready closures, parent builds proxy closures carrying only correlated validated inputs/endpoints/deadlines, and child runs its original Go callbacks under capped contexts. Handle cancellation, disconnect, panic, malformed/duplicate callback replies and hung callbacks as errors that unblock parent acquisition before cleanup. Never trust child claims of resource ownership or cleanup success. Permit bounded streaming of larger fixture inputs without unbounded protocol frames or recording raw seed/credential payloads. Test real authenticated round trips and parent cleanup after forcibly killed child with a local fake engine.
4. `internal/e2e/suite_context.go`, `suite_context_test.go` — expose the suite-facing context only during managed execution: selected identity and private work/home paths, `StartFixture` retaining existing `FixtureSpec` callbacks, selected-app `Invoke` with argv tail/stdin/environment/workdir/timeout, and registration of known secrets before use. Parent prefixes/validates the selected app and records every operation's partial result/errors. Infrastructure/observation/setup errors latch job failure even when author code ignores them; a normal returned app exit status remains available for contributor assertions, including expected nonzero status. Fixture callbacks and ordinary Gomega assertions remain Go code, with no app-specific registry or declarative smoke-test DSL. Raw broker credentials and artifact ownership are not suite-controlled.
5. `internal/e2e/results.go`, `results_test.go` — incrementally collect correlated scenario/attempt and operation evidence in the parent, then reconcile a fresh complete Ginkgo final report with full discovered required coverage, exact labels/config and child status. Register execution hooks that preserve attempts; `ReportAfterEach` alone is insufficient for retries. Include suite-level/setup/report-hook/teardown failures, runtime skips and additional failures. Use existing v1 status/diagnostic categories, non-null arrays and partial optional provenance honestly. Parent produces the app result after its own cleanup; missing final report or interrupted in-flight work fails even if partial events look successful. Redact text/argv/output/logs/callback and Ginkgo errors using registered secrets while preserving technical identities. Publish distinct app-keyed JSON atomically into an invocation-scoped reports directory, refuse overwrite/duplicate/unsafe paths, and keep raw reports/manifests/capabilities private and separate from retained sanitized diagnostics. Failure before a valid bound result can be formed remains a failed job with diagnostic output, never a fabricated valid report.
6. `internal/e2e/catalogue_suite.go`, `catalogue_suite_test.go`, `planning.go`, `planning_test.go` — preserve existing offline/discovery behavior. Managed child validates its private manifest/handshake and enters RunSpecs using the already prepared parent runtime; it never re-plans/builds/activates or owns teardown. Explicit standalone canonical `go test -count=1 ./e2e/catalogue/<app> -args -ginkgo.label-filter=app:<app> -ginkgo.fail-on-empty` without managed credentials validates package/app/flags and delegates to the same retained-capture local runner, then returns/fails the outer `testing.T` without recursively running its own scenarios. Derive the app from the validated package, create a fresh local nonce, resolve the available pinned module cache under controlled Go configuration, guard recursion and propagate cancellation. Reject focus/skip/extra filters or contradictory managed modes rather than hiding scenarios. All managed test compilation/execution uses the pinned Go executable, controlled environment, explicit opt-in, `-count=1`, exact package/label and fail-on-empty.
7. `tools/catalogue-run/main.go`, `main_test.go`, `tools/catalogue-gate/main.go`, `main_test.go` — thin signal-aware commands over the shared support. Runner supports local one-app/all convenience and existing `-plan` consumption with one app or all already selected apps; local mode creates a fresh manual plan, existing-plan mode requires independently supplied current CI run/attempt or local nonce. Require explicit execution opt-in, outside-checkout module cache and report paths, positive finite budgets and mutually consistent flags. Gate strictly decodes the plan and every app report in its dedicated report directory, rejects unexpected/duplicate/malformed entries, requires independent current identity plus external planner/execution status, and returns nonzero actionable diagnostics for any failed acceptance predicate. Local convenience uses actual preparation/child outcomes; later CI must supply real coordinator conclusions, not infer status from artifact presence. Exercise both actual commands with conforming synthetic candidates and injected failures, including interrupted child cleanup and old-plan/old-result replay.
8. `docs/catalogue-e2e.md` — document context/fixture/invoke examples, raw Go delegation and shared one/all/plan-consumption commands, explicit opt-in and module-cache prerequisite, invocation-scoped result collection, current identity/external status gate inputs, callback/deadline/cleanup/redaction contract and failure diagnostics. Keep contributor environment ownership unchanged. State that real suite delivery and CI/branch-rule acceptance remain later work.

**Acceptance Criteria:**
- Given two conforming app packages and an exact one-app plan, when either the canonical contributor command or plan-consuming runner executes it, then only that app's callbacks run, uncached repeated invocations execute fresh work, and the result binds the actual captured candidate and current invocation.
- Given a running suite that acquired app/fixture resources, when it fails, crashes or is cancelled, then the supervising parent retains resource authority, collects available safe diagnostics, attempts independent bounded teardown and produces failure evidence without touching foreign resources.
- Given a fresh complete successful result set, when the gate checks it with independently current identity and actual successful job outcomes, then it passes; changing any required prerequisite/job/scenario/cleanup or deleting/duplicating/replaying a report makes it fail.
- Given an expected nonzero app operation asserted by its scenario, when infrastructure, scenario and cleanup succeed, then the recorded nonzero process status does not falsely fail the app; ignored infrastructure errors and failed attempts followed by pass still fail.
- Given a verified explicitly empty plan, when the gate receives successful planning/prerequisites and no expected app execution/reports, then it passes without Docker; absent or failed planning never becomes this case.

## Spec Change Log

## Review Triage Log

## Design Notes

The parent supervision boundary is essential: Session's ownership ledger is in memory. A child sidecar file alone cannot safely recover incomplete acquisition after process death. The parent executes resource operations, keeps partial responses and fences/drains them before existing fresh-context cleanup. Callback dispatch must be bidirectional/concurrent so parent StartFixture can await a child Go callback while the original child request is outstanding. Conforming suite code uses this context; no OS sandbox or execution attestation against arbitrary contributor Go is claimed.

The initial raw Go test process delegates after registration; the managed child is compiled/run from the retained exact capture and alone executes scenarios. This avoids claiming an already compiled live-tree binary matches a later capture. Discovery never opens the runtime broker. Local all-app reuse shares the immutable capture/build, not sessions or fixture state. No selection is repeated after sealing.

Plan/result validity is distinct from successful execution. Independent expected invocation rejects a replayed old plan plus old matching reports. External execution outcome represents all selected jobs and must fail if any scheduled selected job fails/skips/cancels, including after result upload; exact app-report equality independently catches omitted jobs. For validated empty plans only, explicit no-job status is expected. Known operation failures and Ginkgo attempts feed structured failed outcomes; informational diagnostics and intentionally asserted app exit codes are not failures by themselves.

## Verification

- `go test -count=1 ./internal/e2e ./tools/catalogue-run ./tools/catalogue-gate ./tools/catalogue-plan ./tools/catalogue-coverage` — independent offline matrix, real subprocess/broker/callback/gate tests pass; local fake Engine/protocol sockets are permitted, no live Docker/external service.
- `go test ./...` — default tests remain offline and app packages remain opt-in.
- `go test -race -count=1 ./internal/e2e ./tools/catalogue-run ./tools/catalogue-gate` — concurrent callback, evidence and cleanup paths pass.
- `go run ./tools/catalogue-compat` — unchanged production catalogue valid.
- Actual runner/gate commands against synthetic conforming checkouts — prove exact scoping, fresh execution, failure/replay rejection, callback/dead child cleanup and explicit empty behavior. Actual repository planning remains an expected 22-missing-suite failure; never add exclusions/placeholders to manufacture success.
- Windows/amd64 cross-compilation of shared support and both commands — compile successfully without a new Docker runtime claim.
- `git diff --check` — no whitespace errors.

## Auto Run Result

Status: ready-for-dev
Branch: `feat/catalogue-e2e`
Planning baseline: `433f7a407194255723f98f41e913c6f2dc1c9f00`
Checkpoint: Story 6 has `spec_checkpoint: true` in the caller's stories.yaml.
This invocation explicitly halts after planning; implementation has not started.

Planning investigation used `gpt-6.1-terra` at medium effort. Readiness review used
`gpt-6.1-sol` at medium effort and found no concrete blocking gaps. It verified
parent-owned cleanup, concurrent callback transport, captured-child delegation,
independent current identity/external job outcomes, expected nonzero app exits,
Ginkgo retry reporting and honest partial evidence against current APIs and the
approved contracts. The orchestrator model was unchanged.

The orchestrator re-read the on-disk spec and readiness standard, checked concrete
paths/actions, dependency ordering, Given/When/Then acceptance and actual public
runner/gate tests, and clarified per-app retained-input checks. The plan is large
but cohesive; `oversized` is recorded. It contains no unresolved placeholder or
implementation dependency. No source code, app suite, Docker resource or CI
configuration was changed for story 6. Frontmatter and whitespace checks pass.

Stories 4 and 5 are implemented and converged. Story 5's final verification passed
337 support cases and both command cases with zero Linux skips, full repository
and race checks, catalogue validation and Windows cross-compilation. Actual
repository planning still correctly fails all 22 missing real suites; this plan
does not claim runtime or CI acceptance.
