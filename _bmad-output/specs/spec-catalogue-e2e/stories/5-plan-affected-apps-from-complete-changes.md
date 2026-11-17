---
title: 'Plan affected apps from complete changes'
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

**Problem:** No planner translates complete candidate changes into the independent app set that must execute. Last-commit, field-filtered or incomplete comparisons could omit required verification or fan out app-only changes unnecessarily.

**Approach:** Validate the complete candidate, compute affected surviving apps from PR merge-base/head or push before/after changes, support explicit manual app/all requests, and emit the shared immutable invocation-bound plan. Use conservative full selection when comparison information is uncertain.

## Boundaries & Constraints

**Always:** Derive current app identities from the validated catalogue and conforming compiled suites. Select any byte change beneath an app's catalogue or suite/fixture directory, union all changes and both rename paths, and omit absent apps only after removal/orphan validation. Shared inputs select all current apps. Compare complete revisions, preserve actual candidate content identity including local changes, and produce sorted unique sets with explanatory selection basis. Only successful full prerequisites permit an emitted plan, including a validated no-app plan. Bound subprocesses and leave ordinary tests offline.

**Never:** Maintain a second app list, inspect descriptor keys to suppress changes, filter by actor, infer app dependencies or image relationships, expand fixture use into another app suite, start Docker during planning, mutate descriptors/user resources, alter v1 wire fields, fabricate coverage or passing prerequisites, enable an incomplete CI lane, or add Git/Docker CLI dependencies to the production launcher.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
| --- | --- | --- | --- |
| PR comparison | Valid base/head with several commits and branch divergence | Compare the unique merge-base through head; select complete affected union | Missing/unavailable/ambiguous comparison falls back to all |
| Push comparison | Valid before/after, including multi-commit or non-ancestor update | Compare complete before/after trees | Missing/zero/invalid/unavailable revisions fall back to all |
| App-owned changes | Any descriptor byte, suite, seed or build input change, additions and both rename/copy paths | Select matching surviving identities only; no reverse dependencies | Unknown or malformed path evidence conservatively selects all |
| Deletion | Removed descriptor and corresponding suite, valid current inventory | Omit absent identity; deletion-only selection may be empty | Invalid catalogue or remaining orphan suite fails planning |
| Shared inputs | Metadata/schema, runtime, modules, shared support/selector, Renovate or workflow changes | All current apps | Unclassified non-document inputs conservatively select all |
| Unrelated documentation | Complete valid comparison affecting only unrelated docs | Explicit empty plan with successful prerequisites | Never infer empty from missing diff or failed validation |
| Manual requests | One existing exact app or explicit all | Exactly that app or all current apps | Unknown/empty app, contradictory or unknown mode fails |
| Candidate coherence | Dirty/staged/untracked/ignored content or comparison head differs from checkout | Preserve captured content identity; event selection conservatively falls back to all | Concurrent capture/selection drift or unreadable inputs fails; manual scope remains explicit |
| Prerequisite/process failure | Invalid catalogue, missing/mislabeled/empty suite, failed compilation/build, timeout/cancellation or malformed Git output | No successful plan or runtime effects; actionable bounded failure | Uncertain Git comparison alone uses fallback, but cancellation remains failure |
| Fresh identity | New CI attempt or local nonce with same changes | Independently sealed plan bound to that invocation and exact candidate | Invalid identity cannot produce a plan |

</intent-contract>

## Code Map

- `internal/e2e/contract.go` — reuse `Invocation`, `Candidate`, `Selection`, `Prerequisites`, `Plan`, selection constants and `SealPlan`/`VerifyPlan`; `contract_json.go` owns strict `EncodePlan`/`DecodePlan`. Validity is not aggregate success. Empty selection requires successful inventory/validation. Preserve the v1 wire contract.
- `internal/e2e/candidate.go` — `Capture(ctx, root, moduleCache)` captures every non-`.git` file, including ignored/untracked inputs, checks HEAD and source drift through building, and returns a private `Checkout` with actual candidate/build evidence. `inventory` can compare the source again after planning; keep helper output outside checkout and always close captured artifacts. Captured `Root` has no `.git`.
- `internal/e2e/coverage.go` — `CheckCatalogueCoverage` performs semantic catalogue validation, app/package correspondence, all-suite compilation and full structural discovery. Run it against the captured root; derive current identities from returned `Coverage.App`. On error, no plan is emitted: do not invent individual passing prerequisite phases or refactor this API merely for phase accounting.
- `internal/e2e/process_linux.go`, `process_other.go` — existing bounded process-group support and documented non-Linux descendant limitation; reuse for Git commands with context, WaitDelay and bounded output.
- `internal/catalogue/tree.go`, `tools/catalogue-coverage/` — semantic authority and thin Go-tool CLI/BDD patterns. Production packages remain read-only.
- `.github/workflows/`, `renovate.json`, `main.go`, `cmd/`, `internal/`, `tools/`, `go.mod`, `go.sum` — actual shared-input roots. App-owned roots are only `catalogue/<app>/` and `e2e/catalogue/<app>/`. Prior stories 1–4 establish contracts/capture/lifecycle/discovery; runtime runner/aggregation and CI wiring are later stories.
- `_bmad-output/specs/spec-catalogue-e2e/{SPEC.md,ci-contract.md,test-contract.md,stack.md}` and architecture AD-1/3/6/7 — complete comparison, app independence and freshness authority. No current real app suites exist: the integrated command must still fail the 22 missing suites until later stories supply them.

## Tasks & Acceptance

**Execution:**
1. `internal/e2e/selection.go` — implement a generic selector over validated current identities and complete changed-path records, with exact manual modes, sorted union, explanatory basis, shared/uncertain fallback and validated empty representation. Paths use repository-relative slash syntax; malformed/traversal/absolute evidence cannot silently become unrelated. App-owned paths take precedence over documentation rules. Use no field parsing or central app list.
2. `internal/e2e/selection_git.go` — acquire complete PR/push change evidence using bounded Git argv subprocesses against the source checkout. Resolve commits to full canonical IDs, require one unambiguous PR merge-base, inspect both rename/copy paths with a NUL-delimited status parser, disable external diff/textconv and neutralize inherited repository/index/config/replacement redirection. Failed, oversized, truncated, unsupported or ambiguous comparison evidence selects all, retaining a clear reason; caller cancellation is an error. Event head must match captured candidate revision for affected selection. Dirty/staged/untracked/ignored non-`.git` inputs conservatively select all rather than omitting captured bytes. Do not fetch revisions or use a shell.
3. `internal/e2e/planning.go` — compose exact capture/build, full captured-root coverage, event/manual selection and `SealPlan`. Accept explicit request and invocation values; establish all five successful prerequisite outcomes only after those operations succeed. Return an error and no plan on prerequisite failure. Check source revision/content again after selection/coverage so drift cannot produce a plan for different inputs. Keep returned plan independent of private files and clean the capture on every exit. Require a nonempty current inventory for explicit app/all modes; allow explicit empty only from a fully validated comparison.
4. `internal/e2e/selection_test.go`, `selection_git_test.go`, `planning_test.go` — adjacent Ginkgo/Gomega cases cover every matrix row. Use actual temporary Git histories for multi-commit PR divergence and push, additions/deletions/renames, both copy paths and unusual NUL-delimited names; malformed parser cases exercise conservative fallback. Assert individual descriptor field/format-only changes select the app without actor filtering, suite/fixture edits select only their owner, postgres does not select psql/pg_dump, shared changes select all and unrelated docs select none. Include missing/all-zero/shallow/ambiguous revision evidence, dirty/staged/untracked/ignored input, head mismatch, cancellation and source drift. Use small synthetic conforming captured modules for successful sealed plan/empty integration and actual coverage/build failures; no temporary writes inside the real checkout and no live Docker/network.
5. `tools/catalogue-plan/main.go`, `main_test.go` — thin offline command with `-root`, explicit outside-checkout `-module-cache`, positive overall `-timeout`, `-event` (`pr`, `push`, `manual-app`, `manual-all`), `-base`/`-head` and `-app` where relevant. Reject contradictory mode flags. CI identity requires `-run-id` and positive `-attempt` together; otherwise generate a fresh cryptographically random 128-bit lowercase local nonce. Emit only shared encoded sealed JSON on stdout; diagnostics on stderr with nonzero exit on no-plan failure. Exercise the actual command using a synthetic conforming checkout and invalid/missing coverage; decode its output with the shared consumer and verify a second local invocation is fresh.
6. `docs/catalogue-e2e.md` — document PR/push/manual planning commands, explicit revisions and cache prerequisite, outside-checkout JSON output, conservative fallback, validated empty semantics, and that downstream execution must consume the sealed plan without reselection. State that current missing real suites prevent successful integrated planning and no runtime/CI acceptance is claimed.

**Acceptance Criteria:**
- Given a complete multi-commit PR or push, when the planner runs on its candidate, then its decoded sealed output selects exactly the surviving app union or all for shared/uncertain inputs, with no dependence on author, field category, fixtures of another app or a handwritten app list.
- Given a newly added app and conforming suite or a valid deletion/rename, when the same planner runs, then the resulting dynamic app set needs no selector or workflow edit and cannot include an absent app.
- Given a valid documentation-only comparison, when the command emits a plan, then shared decoding verifies an explicit empty set and all prerequisites passed; given invalid coverage/build, no successful JSON plan is emitted.
- Given identical input trees in distinct invocations, when commands emit plans, then each has the actual captured candidate identity, its own invocation and a verified seal; a consumer can retain the selected set without recomputing it.

## Spec Change Log

## Review Triage Log

## Design Notes

Prefer conservative fallback over elaborate dependency/diff reconstruction. Known unrelated documentation may include root README/CHANGELOG/LICENSE, `docs/` and planning Markdown under `_bmad-output/`; unknown non-document paths select all. An app's own README or fixture documentation remains an app-owned change. Catalogue root metadata/schema and unknown shared e2e paths are shared inputs. No broad Markdown exemption may hide app-owned files or executable shared code.

Revision comparisons describe committed trees. Because capture also includes untracked and ignored inputs, event-mode affected selection is permitted only with complete clean-source evidence; otherwise choose all. Manual one-app remains exactly explicit even with local changes, while candidate hash still records them. Missing event revisions fall back, rather than rejecting a valid catalogue or claiming empty. Git adapter failure details are bounded; no remote operations are necessary. A shallow/incomplete history cannot justify assuming a complete merge-base. Keep immutable plan fields separate from optional execution provenance.

The integrated success path may use all-passed prerequisites because it emits nothing on earlier failure. The later CI gate treats a missing/failed planner job as failure. This story does not need partial-plan publication, a mutable plan update API, a coverage API rewrite or the aggregate policy. No spec or done checkpoint is configured for story 5; story 6 has the next spec checkpoint.

## Verification

- `go test -count=1 ./internal/e2e ./tools/catalogue-plan ./tools/catalogue-coverage` — offline cases and actual Git/command integration pass, without skipped required behaviors.
- `go test ./...` — default repository tests remain offline.
- `go test -race -count=1 ./internal/e2e ./tools/catalogue-plan` — support and command pass race checks.
- `go run ./tools/catalogue-compat` — unchanged production catalogue remains valid.
- `go run ./tools/catalogue-plan -event manual-all -module-cache <existing outside-checkout module cache>` — expected nonzero for this intermediate checkout's missing suites; successful behavior is established on synthetic conforming checkouts.
- `git diff --check` — no whitespace errors.

## Auto Run Result

Status: ready-for-dev
Branch: `feat/catalogue-e2e`

Planning investigation used Terra at medium effort; readiness review used Sol at
medium effort and reported no concrete blocking gaps before its session ended
with a usage-limit error. The orchestrator independently re-read the on-disk spec
and workflow readiness standard: paths/actions, dependency ordering, observable
CLI acceptance, prerequisite failure behavior and candidate consistency are
complete and coherent. No story 5 source changes or Docker activity occurred.
Story 5 has no spec checkpoint; proceed to implementation after committing this
documentation artifact.
