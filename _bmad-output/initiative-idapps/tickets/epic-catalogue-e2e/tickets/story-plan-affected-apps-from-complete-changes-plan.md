---
title: 'Plan affected apps from complete changes'
type: 'feature'
created: '2026-11-17'
status: 'done'
baseline_revision: '32169628c4d94cec21aff1cb63888c2c9fde944e'
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: [oversized]
deferred:
  - summary: >-
      Compiler build diagnostics remain intentionally sanitized and omit useful detail.
    evidence: |-
      Pre-existing story 2 behavior returns the build phase and exit status while withholding compiler text that may contain source literals. Existing tests enforce that boundary. A safe richer diagnostic interface needs a separate explicit redaction design; story 5 does not regress the prior error behavior.
    location: >-
      internal/e2e/candidate.go:122
    severity: low
ticket: 5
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
- `_bmad-output/initiative-idapps/archive-v6/spec-catalogue-e2e/SPEC.md, _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/ci-contract.md, _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/test-contract.md, _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/stack.md` and architecture AD-1/3/6/7 — complete comparison, app independence and freshness authority. No current real app suites exist: the integrated command must still fail the 22 missing suites until later stories supply them.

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

### 2026-11-17 — Review pass
- verdicts: 21 findings — high 0, medium 15, low 3, false 3, maybe-false 0
- findings:
  - `[medium]` `[patch]` B1 — Git index flags hide captured local bytes — Verified with an actual temporary repository: assume-unchanged yields empty status after a tracked edit. Skip-worktree is the same unsupported cleanliness evidence. Refuse affected selection when these flags hide tracked inputs. Applied: The adapter refuses hidden index flags, compares raw tracked blobs and modes to index evidence, and checks status with explicit mode tracking; regressions cover hidden flags, mode and normalization.
  - `[medium]` `[patch]` B2 — Local clean filters execute during status — Verified an actual configured clean-filter sentinel runs during git status. Reject configured external filter evidence before status so offline planning cannot invoke it or normalize hidden local bytes. Applied: Effective included configuration is inspected before status; repository and worktree filter sentinels remain untouched.
  - `[medium]` `[patch]` B3 — Filesystem traversal ignores the overall deadline — Capture/final inventories and the directory walk contain no context checks and can continue after the caller deadline. Add cooperative cancellation to these private traversals, retaining bounded subprocess behavior; do not promise interruption of arbitrary blocked kernel I/O. Applied: Private capture, replacement, coverage-layout, final inventory and Git-directory traversals check cancellation; file reads, hashing and copies cooperate between bounded chunks.
  - `[low]` `[defer]` B4 — Compiler diagnostics are not exposed — The build error intentionally remained sanitized in story 2; existing tests forbid returning source-literal secrets. This is a pre-existing diagnostic usability limitation, not a regression from the new bounded buffer. A safe richer diagnostic interface needs a separate explicit redaction design.
  - `[medium]` `[patch]` B5 — Coverage resolves a different Go executable — Capture uses runtime.GOROOT/bin/go but coverage invokes go from PATH. The new integrated prerequisite claim exposes this mismatch. Resolve the same pinned executable for suite compilation and test hostile PATH routing without relying on another installed toolchain. Applied: Coverage uses runtime.GOROOT/bin/go; a hostile PATH regression succeeds without invoking its compiler.
  - `[medium]` `[patch]` B6 — Event selections lack integrated sealed-plan regressions — The code composes independently tested helpers but the public planner only tests manual/empty success. Add actual PR/shared/local/unavailable event plans and verify their sealed selection basis and exact sets. Applied: Real conforming planner cases now verify scoped PR unions, shared all, fallback and dynamic membership with verified seals.
  - `[low]` `[patch]` B7 — Rename/copy scores accept out-of-range digits — The private parser accepts R101/C999999 as complete evidence. Add a direct numeric-range correction and independent malformed-score cases. Applied: The parser enforces scores in 0..100; R101 and C999999 have independent failures.
  - `[medium]` `[patch]` V1 — Explicit coverage cache is indistinguishable in tests — Pre-verified gap: every planning fixture supplies the ambient module cache. Add a successful plan with the populated explicit cache and a different empty ambient cache. Applied: A successful public planner case supplies a populated explicit cache with a different empty ambient cache.
  - `[medium]` `[patch]` V2 — Captured inputs can mutate after discovery without a guard regression — Pre-verified gap: existing planning drift mutates only source; earlier capture tests run before this guard. Mutate the captured tree after real discovery and require an error with Plan{}. Applied: A separate case mutates the captured tree after real discovery and requires Plan{} with an error.
  - `[medium]` `[patch]` V3 — Empty status misses index-hidden local changes — Verified duplicate of B1; final inventory compares source against its already-edited capture, so it does not establish equality to HEAD. Applied: Resolved by the shared hidden-index and raw-byte correction.
  - `[medium]` `[patch]` E1 — Index flags and disabled mode tracking hide changes — Same cleanliness root cause as B1, with core.fileMode=false as an additional verified path: Git status can ignore captured executable-mode changes. Make mode evidence explicit and conservative alongside the index-flag correction. Applied: The shared correction checks raw bytes/modes and forces mode tracking, including core.fileMode=false.
  - `[medium]` `[patch]` E2 — Legacy grafts rewrite merge-base ancestry — Verified an actual .git/info/grafts file changes merge-base even with GIT_NO_REPLACE_OBJECTS=1; setting GIT_GRAFT_FILE to the null device restores real ancestry. Add that environment override and regression. Applied: GIT_GRAFT_FILE uses the null device, with an actual legacy-graft ancestry regression.
  - `[false]` `[reject]` I1 — Actual CI event delivery is not wired — The resolved story is the planner capability under the approved pipe stages; workflow event/artifact/job wiring is assigned to story 29 and downstream runner consumption to story 6. The command accepts explicit event revisions without claiming operational CI delivery.
  - `[medium]` `[patch]` I2 — Real app byte changes are not exercised through planning — The path-only tests cannot establish descriptor-format/field edits reach an integrated plan. Add representative real valid descriptor edits and scoped sealed plans, with a cheap actual Git table for independent field/format categories; no JSON-key filtering enters implementation. Applied: An integrated valid descriptor format edit reaches a sealed PR union; independent actual Git comparisons cover format, environment, image-tag and digest edits.
  - `[medium]` `[patch]` I3 — Integrated dynamic/event sets are under-tested — Verified overlap with B6/I2: integrated tests lack PR unions, new/renamed/deleted identity and conservative fallback results. Extend the synthetic conforming planner cases with successful dynamic membership and exact sealed sets. Applied: The integrated suite verifies new, renamed and deleted app inventories, exact unions and fallback results without selector edits.
  - `[false]` `[reject]` I4 — Current real catalogue cannot produce a successful plan — The actual command correctly emits no plan and identifies exactly all 22 missing suites. Later suite stories intentionally supply them; no passing current coverage or runtime/CI claim is made.
  - `[false]` `[reject]` I5 — Deleted app identities are omitted — The original story and ci-contract explicitly select surviving current apps and forbid executing absent ones. Valid deletion may therefore yield an explicitly validated empty selection.
  - `[medium]` `[patch]` I6 — Copy detection selects an unchanged source app — The actual copy regression currently expects both apps even though only the destination changed. Complete endpoint byte comparison requires destination-only scope. Stop requesting copy detection so copies are additions; retain both old/new rename paths and NUL parser safety. Applied: Copy detection flags were removed; actual copies are additions selecting only the destination, while real rename pairs remain covered.
  - `[medium]` `[patch]` R1 — The documentation exemption includes executable code — Root inspection confirms docs/helper.go and any other docs executable/fixture input select empty. Exempt known documentation file types only; unknown non-document inputs must select all, while app-owned paths still take precedence. Applied: Only known documentation extensions are exempted below docs; executable/unclassified docs inputs select all, including an integrated two-app case.
  - `[medium]` `[patch]` R2 — Worktree filter configuration bypasses the new guard — Root reproduced unchanged tracked bytes plus an mtime update invoking a filter defined in config.worktree while --local omitted it. The guard now reads effective included configuration under the sanitized environment, and an independent committed-input sentinel case requires fallback without execution. Shares B2's effective-filter guard root cause. Applied: The --local restriction was removed and the worktree-filter sentinel regression passes.
  - `[low]` `[patch]` R3 — Windows cannot establish a Unix executable-mode test state — Local Go os/file.go:636 and syscall Windows Chmod show only the owner-write bit is used. The new test would fail without exercising a real execute-bit change. Skip that unsupported setup specifically on Windows and retain all other Git cases and Linux assertions. Applied: Only the unsupported Windows execute-bit setup is skipped; the Linux assertion and other Git cases remain active.


### 2026-11-17 — Follow-up review pass
- verdicts: 16 findings — high 0, medium 8, low 4, false 4, maybe-false 0
- findings:
  - `[medium]` `[patch]` FV1 — Overall planner deadline lacks a consumer regression — Pre-verified gap: direct coverage timeouts do not protect the public planner's single WithTimeout wrapper. Add bounded public-planner deadline/empty-plan evidence through the existing callback seam, distinct from phase timeouts. Applied: A real planner case reaches the coverage callback, awaits its 20-second overall deadline under a distinct 60-second caller watchdog, and requires bounded failure with Plan{}.
  - `[medium]` `[patch]` FE1 — Promisor objects can trigger lazy network fetches — Root reproduced a missing commit invoking a configured transport in a promisor repository; GIT_NO_LAZY_FETCH=1 prevents that attempt. Set the environment guard and require fallback without a transport sentinel. Applied: Sanitized Git commands set GIT_NO_LAZY_FETCH=1; missing promisor-tree evidence falls back without executing a configured transport sentinel.
  - `[medium]` `[patch]` FB1 — Case-insensitive Git settings hide extra captured names — Root reproduced core.ignoreCase=true hiding an added case-colliding file on a case-sensitive filesystem. Force exact case evidence or otherwise conservatively detect the extra captured input. Applied: Git commands force core.ignorecase=false; a real case-collision setup checks support and requires conservative fallback.
  - `[medium]` `[patch]` FB2 — Nested Git metadata escapes status — Root reproduced nonempty docs/.git/input being absent from status; capture excludes only root .git and therefore records these bytes. Treat nested Git metadata as uncertain local input rather than allowing an empty/partial event selection. Applied: The source directory walk rejects nested .git metadata as uncertain, while retaining root .git exclusion.
  - `[medium]` `[patch]` FB3 — CLI signals do not cancel bounded children — The command passes Background while child commands use separate process groups. Normal interrupt/termination bypasses cancellation and deferred private-artifact cleanup. Use a signal-aware parent context and an actual command/process regression on supported platforms. Applied: The command passes a signal.NotifyContext parent; an actual built-command test proves reached-child termination, no plan and private capture cleanup.
  - `[medium]` `[patch]` FB4 — Inspection failures are mislabeled as drift — Capture and planning collapse context/filesystem/Git errors into changed-checkout messages, losing errors.Is cancellation/deadline evidence that consumers need to classify failure. Preserve wrapped inspection causes and reserve drift messages for actual identity mismatches. Applied: Capture and planner wrap inspection errors, preserving errors.Is cancellation/deadline classification; real drift diagnostics remain separate.
  - `[medium]` `[patch]` FB5 — Cache aliases are resolved only inside capture — Capture resolves the cache but coverage receives the original alias. Retargeting it between phases changes compilation inputs and can bypass the earlier outside-checkout check. Resolve once in the planner and use that physical path for both phases; test alias retargeting. Applied: The planner resolves the cache before either phase, and a real callback retargets the original alias while the sealed plan continues using the physical cache.
  - `[medium]` `[patch]` FB6 — Context-aware file consumption accumulates whole files — The new bytes.Buffer helper still makes ignored/tracked large files consume proportional memory, increasing the old full-read limitation during capture. Stream inventory framing/hash/copy and raw tracked-byte hashing with fixed-size buffers while preserving exact bytes and drift checks. Applied: Inventory framing/hash/copy, binary hashing and raw index checks use a fixed 32 KiB streaming buffer with byte-count and metadata drift checks; bounded progress/cancellation regression passes.
  - `[low]` `[reject]` FB7 — Production catalogue validation is context-free — The authoritative ReadTree operation is pre-existing, caps catalogue payload at 5 MiB and has no context API. Cancellation is checked at surrounding cooperative boundaries; interrupting its internal validation would require a new production interface or a more complex subprocess/lifecycle. This rare short overrun is low impact and not worth that added surface; no arbitrary blocked kernel-call guarantee is claimed.
  - `[low]` `[patch]` FB8 — Already-cancelled reads still open paths — readFileContext checks cancellation after os.Open. Add the direct pre-open context check, including a regression that proves cancellation takes precedence before path access. Applied: Cancellation is checked before os.Open; a cancelled missing-path test verifies priority over path access.
  - `[false]` `[reject]` FI1 — Copy sources must execute because the matrix mentions both paths — The original resolved story requires both rename paths and exact affected-byte ownership; first-pass I6 correctly removed unchanged copy-source selection. Copies are additions at the real comparison surface, while the parser safely accepts both paths if a C record is encountered. No changed source is omitted, and no reverse-dependency promise is made.
  - `[false]` `[reject]` FI2 — Descriptor table constructs placeholder prerequisite evidence — These are deliberately selector/contract unit fixtures, not emitted production plans. Separate public planner cases validate full prerequisites and a real descriptor format change; production PlanCandidate always captures, builds and checks coverage before sealing. No fake prerequisite result reaches the command or a real candidate.
  - `[false]` `[reject]` FI3 — Absent current owners are unknown rather than removed — The public planner first validates the complete current catalogue and suite correspondence. A current orphan or malformed inventory fails; a well-formed changed owner absent from that validated inventory is not executable and must not select unrelated apps solely due to deletion. Uncertain/malformed Git paths still fall back to all. No reachable current affected app is omitted by this rule.
  - `[false]` `[reject]` FI4 — Success is demonstrated only on constructed candidates — carried from I4: the actual command correctly rejects exactly 22 missing real suites with empty stdout. Synthetic conforming candidates establish planner mechanics without claiming current catalogue/runtime/CI acceptance; later suite stories supply real coverage.
  - `[low]` `[patch]` FR1 — Signal marker existence precedes PID readiness — Root inspection confirms shell redirection creates the marker before echo writes its contents. Wait for complete positive PID evidence before signaling the built command, preserving actual child/private cleanup assertions. Applied: The signal regression waits for newline-terminated valid positive PID data before signaling.
  - `[low]` `[patch]` FR2 — Alias test skips supported Windows hosts — The new alias test skips every Windows host based on possible privilege failure. Existing createCoverageSymlink handles actual unsupported/permission failures; reuse it so privileged supported hosts execute the regression. Applied: Both cache aliases use the existing capability-aware symlink helper, removing the blanket Windows skip.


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

Status: done
Branch: `feat/catalogue-e2e`
Implementation baseline: `32169628c4d94cec21aff1cb63888c2c9fde944e`
Checkpoint: Story 5 has no spec or done checkpoint. Its follow-up has converged;
continue story 6 planning and stop at that specification's configured checkpoint.

Implemented a reusable exact-owner selector, complete bounded Git comparisons,
full candidate capture/build/coverage composition and an offline sealed-plan
command. PRs use the unique merge-base; pushes use both endpoint trees. Manual
scope remains explicit; shared/uncertain inputs select all, valid deletion/docs
may select none, and any prerequisite failure emits no plan. The plan retains
actual captured content and invocation identity and uses the existing v1 seal.
No Docker or production launcher behavior was added or changed.

Files changed:
- [selection.go](../../../../../internal/e2e/selection.go) — sorted exact app ownership, manual modes, conservative fallback and documentation policy.
- [selection_git.go](../../../../../internal/e2e/selection_git.go) — sanitized bounded Git adapter, complete NUL diffs, raw tracked/index evidence and ancestry safeguards.
- [planning.go](../../../../../internal/e2e/planning.go) — captured-root prerequisites, post-discovery coherence checks and sealed plan production.
- [candidate.go](../../../../../internal/e2e/candidate.go) — canonical paths, bounded build/Git processes and cooperative traversal/read/hash/copy cancellation.
- [coverage.go](../../../../../internal/e2e/coverage.go) — explicit module cache and the pinned absolute Go compiler, preserving public coverage API.
- Adjacent [selection tests](../../../../../internal/e2e/selection_test.go), [Git tests](../../../../../internal/e2e/selection_git_test.go), [planning tests](../../../../../internal/e2e/planning_test.go), [candidate tests](../../../../../internal/e2e/candidate_test.go) and [coverage tests](../../../../../internal/e2e/coverage_test.go) — independent offline behavior evidence.
- [command](../../../../../tools/catalogue-plan/main.go), [command test](../../../../../tools/catalogue-plan/main_test.go) and [Linux signal test](../../../../../tools/catalogue-plan/signal_linux_test.go) — strict flags, fresh identity, JSON-only success and actual interrupted-child cleanup; successful command execution is also covered by planning tests.
- [contributor guide](../../../../../docs/catalogue-e2e.md) and this specification — planning commands, scope limits and review evidence.

Investigation, implementation and fixes used Terra at medium effort. Readiness and
all four implementation review layers used Sol at medium effort; the orchestrator
was unchanged. Readiness reported no blockers before its session ended with a
usage-limit error; the orchestrator independently verified readiness. All four
implementation reviewers completed. Three launched first, and the fourth launched
when capacity opened before triage. No layer was skipped; the source/doc reviewer
diff excluded this narrative and the edge layer alone received claims.

Review: all 21 findings are individually recorded above: high 0, medium 15, low 3,
false 3. Seventeen patch rows resolve through 12 root-cause groups (medium 10,
low 2). One low pre-existing compiler-diagnostic limitation is deferred in the
single frontmatter list: richer output must preserve the tested source-literal
secrecy boundary. Three rejected findings concerned later event/job wiring,
intentional staged real-suite delivery and explicitly absent deleted identities.
No intent gap or spec repair loop was required; the intent contract is unchanged.

The follow-up independently reviewed the first pass's patched forms. All 16 new
findings are individually logged: high 0, medium 8, low 4, false 4. Eleven direct
patch groups (medium 8, low 3) add no new public API. They harden Git case/nested
metadata and lazy-object evidence, CLI signal cancellation, inspection error
preservation, physical cache consistency and bounded streaming, with consumer
regressions for the overall deadline and supported test setup. No additional
item was deferred; the one pre-existing compiler-diagnostic entry remains intact.
One rare context-free production validation overrun was rejected as low impact:
ReadTree caps payload at 5 MiB and adding a production context API or a separate
subprocess is more complexity than this boundary warrants. Four rejected intent
observations concerned unchanged copy-source expansion, deliberate selector unit
fixtures, validated absent identities and staged real-suite delivery. Exact
refutations and the carried rejection are recorded above.
Across both passes: **37 findings — high 0, medium 23, low 7, false 7**.

Follow-up review recommendation: **false**. This follow-up patched high 0,
medium 8 and low 3 groups. The workflow's follow-up convergence rule is satisfied;
patch volume does not require another pass. The original Git/configuration and
cancellation review risks received independent review and full regression checks.

Final verification:
- `go test -count=1 ./internal/e2e` with Ginkgo JSON — **337 passed, zero skips**.
- `go test -count=1 ./tools/catalogue-plan` with separate JSON — **2 passed, zero skips**.
- `go test -count=1 ./tools/catalogue-coverage` — passed.
- `go test ./...` — passed, default tests remain offline.
- `go test -race -count=1 ./internal/e2e ./tools/catalogue-plan` — passed.
- `go run ./tools/catalogue-compat` — descriptors and cross-app resources valid.
- Actual `catalogue-plan -event manual-all` against this checkout — expected nonzero,
  exactly **22 missing suites**, empty stdout; no fabricated plan or runtime claim.
- Windows/amd64 cross-compilation of `internal/e2e` and `tools/catalogue-plan` — passed; compilation is not Windows runtime acceptance.
- `git diff --check` — passed. Root read the complete initial diff and every patch,
  including streaming, signal handling, lazy-fetch prevention, cache resolution and final test-readiness corrections.

Matrix audit against passing reports:

| Row | Passing behavior evidence |
| --- | --- |
| PR/push comparisons | Divergent multi-commit histories, unique/ambiguous merge bases, before/after trees and integrated sealed PR union. |
| App-owned changes | Descriptor format/environment/tag/digest comparisons; owner-only fixture/suite paths; actual rename and destination-only copy. |
| Deletion/dynamic membership | Real conforming planner cases for new, renamed and removed apps; absent identity omitted only with complete current coverage. |
| Shared/unrelated docs | Integrated two-app shared selection; docs-only sealed empty plan; executable docs inputs select all. |
| Manual requests | Exact app and all via public planner/actual command; unknown and contradictory requests fail. |
| Candidate coherence | Staged/untracked/ignored, hidden index/case/nested metadata, mode and normalization evidence; source/captured drift and cache alias retargeting; bounded streaming/cancellation. |
| Prerequisite/process failure | No-plan build/coverage failure; malformed diff/score and unavailable/shallow/promisor revisions; overall deadline, typed final-inspection cancellation and actual CLI signal/child/private cleanup. |
| Fresh identity | Consecutive actual command plans retain candidate identity and have distinct local nonces/seals; existing CI-attempt binding contract tests also pass. |

Residual limits: actual app suites remain intentionally missing. No real Docker,
CI artifact/job integration or branch-rule acceptance is claimed. Filesystem
cancellation is cooperative between operations/chunks and cannot interrupt an
arbitrary blocked kernel call. Linux process-group behavior remains the initial
verified target; non-Linux descendant termination is not established. Unix execute
bits and POSIX sentinel transports require supported test setup; symlink setup
uses actual capability checks, and the signal process test is Linux-specific.
All 337 Linux support cases and both command cases ran. Git evidence supports the existing canonical 40-hex commit
contract and falls back conservatively on unsupported/incomplete evidence.
