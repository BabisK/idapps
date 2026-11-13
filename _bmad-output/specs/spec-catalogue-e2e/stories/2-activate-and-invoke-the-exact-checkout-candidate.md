---
title: 'Activate and invoke the exact checkout candidate'
type: 'feature'
created: '2026-11-13'
status: 'done'
baseline_revision: '81c808b1646f58ee29128ca29bda526c10914603'
review_loop_iteration: 0
followup_review_recommended: true
context: []
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Problem:** App suites cannot yet establish that the launcher exercised the checked-out candidate, including local edits, rather than a published or reconstructed definition.

**Approach:** Add shared test support that captures and builds the checkout, validates and activates its complete catalogue in isolated state, invokes the built launcher, and produces the existing evidence values for provenance, processes and candidate images.

## Boundaries & Constraints

**Always:** Follow CAP-2 and AD-4/5/7, and reuse the story 1 `internal/e2e` v1 contract without incompatible changes. Build from captured candidate inputs under controlled Go configuration; record canonical checkout revision, content hash, actual binary hash, activated generation commit/archive hash and declared/resolved candidate app image. Preserve every catalogue file and descriptor setting. Validate with the existing archive/store path and activate under its lock. Use explicit isolated home, work, cache, config, data and Docker config; select the local engine using launcher rules before isolation and bind the subprocess through a local observation proxy to that same physical endpoint. Supply argv, stdin, environment and working directory explicitly; capture argv, stdout, stderr and exit status in the existing `Process` evidence with bounded execution and partial-failure evidence. Do not persist stdin, environment or working directory as new wire fields. Sanitize evidence; do not record secrets. Default tests remain offline and use Ginkgo/Gomega adjacent to support code.

**Never:** Fetch published catalogue, trim or rewrite descriptors, substitute app images, add production hooks or alter Docker resources during activation. Do not invoke the Docker CLI or implement fixtures, collision/ownership/teardown, suite scope, planner, report aggregation or CI here; story 3 owns fixture/resource lifecycle and story 6 owns scoped runner/report aggregation. No production package may depend on e2e support.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Candidate | Valid checkout with multiple apps and local edits | Built launcher uses complete validated candidate and records identities; image declaration remains unchanged | No error |
| Changed content | Same revision with modified, deleted or untracked relevant inputs | Content identity changes and built/activated inputs match captured content | Fail on unreadable or unsafe input; never silently omit |
| Invalid candidate | Malformed descriptor, unexpected catalogue entry or archive/store failure | No successful activation or fabricated generation provenance | Return contextual validation/activation error |
| Invocation | Arguments including spaces, stdin, explicit environment/workdir; zero or nonzero process exit | Actual launcher receives exact inputs; stdout, stderr and obtained exit code remain distinct | Nonzero exit is captured observation, not automatically a failed assertion |
| Interrupted launch | Timeout, cancellation or failure to start | Bounded return with available streams and status only if obtained | Return diagnostic; retain partial evidence |
| Image resolution | Successful container create, including immediately auto-removed command | Observe returned container ID and inspect its immutable `.Image` before allowing start; record it against the exact declared reference | If create or observation fails, retain unresolved image and diagnostic; never assert a tag inspection identifies executed bytes |
| Build configuration | Ambient Go overlay, workspace, persisted config or external local replacement | Controlled build cannot consume uncaptured source; snapshot includes untracked and ignored inputs | Reject unsupported external source replacements or unavailable toolchain/dependencies |
| Isolation | Personal files and conflicting Docker context/config exist | Subprocess uses isolated paths and the previously selected local endpoint; personal files remain untouched | Reject invalid/remote endpoint and unsafe environment overrides |

</intent-contract>

## Code Map

- `_bmad-output/specs/spec-catalogue-e2e/{SPEC.md,test-contract.md,stack.md}` and `_bmad-output/planning-artifacts/architecture/architecture-idapps-2026-11-13/ARCHITECTURE-SPINE.md` — CAP-2 and AD-4 authority; preserve full candidate and bind local endpoint before isolation.
- `internal/e2e/contract.go` and `contract_json.go` — completed story 1 types: `Candidate`, `Process`, `Image`, `Provenance`/build/generation; optional evidence and strict UTF-8 require sanitized valid strings. Preserve wire format and `BindResult` semantics.
- `internal/testutil/catalogue.go` — sorted catalogue tree and ZIP helpers illustrate archive construction; audit file types instead of following symlinks or silently dropping entries. `internal/integration/docker_test.go:102` demonstrates `Generation`, `NewStore`, `WithLock`, `Activate`; its descriptor rewriting, trimmed tree and combined output are explicitly unsuitable.
- `internal/update/fetch.go:27,90` and `internal/update/state.go:340,381,526` — generation requires 40-hex commit and SHA-256 of bytes; activation checks digest and parses full archive, reconciles links in isolated bin, `Snapshot` reads active generation. Archive parser enforces safety, size limits and `catalogue.ParseTree` validation; do not expose private parser or add hooks.
- `internal/engine/command.go:175` — command container is auto-removed; observe Docker create response ID and inspect its immutable image before forwarding create response, before the launcher can start it. Proxy Docker HTTP and upgraded attach streams transparently on a private local endpoint; fixture clients and cleanup remain bound to the original selected physical engine.
- `internal/storage/paths.go:16`, `internal/engine/endpoint.go:18` — launcher resolves XDG paths and Docker context/host precedence. Resolve endpoint before changing environment; clear `DOCKER_CONTEXT` and use isolated `DOCKER_CONFIG` plus proxy `DOCKER_HOST` forwarding to the selected physical endpoint.
- `cmd/root.go:24`, `cmd/run.go:30`, `main.go` — outer launcher entry and status; `internal/engine/command.go:55,175` uses descriptor image reference and forwards args/stdin. `catalogue.Image.Reference` is the declaration source; inspect the created container on the selected physical endpoint, not a fixture identity. `cmd/root_test.go` and `cmd/fake_engine_unix_test.go` illustrate offline fake daemon patterns.

## Tasks & Acceptance

**Execution:**
- [x] `internal/e2e/candidate.go` — capture revision and a deterministic, framed path/type/mode/content identity of the checkout snapshot described below; build the launcher named `idapps` from that same snapshot with controlled Go configuration and hash actual executable bytes. Reject unsupported external sources and fail if capture/build inputs change or cannot be represented safely. Build once for a compatible execution environment and return partial evidence on failure.
- [x] `internal/e2e/activation.go` — archive the complete captured catalogue with original file bytes and paths, compute archive SHA-256, use actual canonical revision as generation commit, activate using isolated `storage.Paths`, `update.NewStore` and `WithLock`; verify active snapshot and return generation provenance only after success. Validation must reject rather than omit invalid entries.
- [x] `internal/e2e/invoke.go` — provide bounded launcher subprocess API with explicit argv, stdin, working directory, isolated environment, selected endpoint and separate stdout/stderr/exit status. Capture a `Process` and partial errors; redact producer evidence. Provide candidate-image declaration and execution-bound resolved identity from the observation proxy below, leaving resolution absent on failure. Do not change image or fixture resources.
- [x] `internal/e2e/observe.go` — provide a private per-invocation local Docker forwarding endpoint transparently relaying HTTP and upgraded attach streams to the selected physical local engine. Inspect each successful create response container ID on that physical engine before returning the response to the launcher; associate immutable container `.Image` with the unchanged declared candidate image and retain observation even after auto-removal. Report inspection failures without fabricating evidence; observation confers no ownership or cleanup rights.
- [x] `internal/e2e/candidate_test.go`, `activation_test.go`, `invoke_unix_test.go`, `observe_unix_test.go` — offline behavior tests for each matrix row, including built launcher subprocess against isolated active catalogue and local fake Docker API, with no live Docker engine or external network; a private local fake Docker socket is permitted. Assert actual Docker create request retains representative image, environment, args, mounts, user and network settings; test multiple descriptors, malformed candidate, modified/deleted/untracked/ignored inputs, hostile Go configuration and external replacement rejection, independent streams/status, stdin and timeout. Exercise transparent attach streams and a fake create whose immutable container image differs from tag inspection, then immediately auto-remove it; assert retained executed-image evidence and unresolved failure behavior. Verify no writes to personal paths and no live engine access.

**Acceptance Criteria:**
- Given a checkout with local descriptor and source changes, when the helper builds, activates and invokes its launcher, then the actual subprocess exercises the full candidate catalogue and retained app settings, and emitted source/build/generation/image evidence identifies the inputs and execution-bound container image identity when observation succeeds.
- Given a broken candidate descriptor and an otherwise usable published catalogue, when activation is attempted, then it fails locally without invoking or fetching the published catalogue.
- Given an isolated invocation with explicit argv, stdin, workdir and environment, when the built launcher runs, then its separate streams and real exit status are observable and timeout/cancellation preserves available evidence.
- Given an ordinary Go test run, when candidate support is tested, then it uses no real Docker or external network (a local fake socket is allowed) and leaves user files and resources untouched.

## Spec Change Log

- Planning readiness repair: controlled Go configuration and an explicit snapshot inventory close uncaptured build-input paths; a transparent local Docker observation proxy captures the created container image before start, avoiding mutable-tag and auto-removal attribution errors. Keep full catalogue bytes, v1 evidence compatibility, and the later stories’ ownership boundaries.

## Review Triage Log

### 2026-11-13 — Review pass

- verdicts: 19 findings — high 0, medium 14, low 1, false 4, maybe-false 0
- findings (verification-gap, edge-case, blind, then intent-alignment reporting order):
  - `[medium]` `[patch]` Source edit coverage only appends a comment — added a behavior-changing uncommitted init function and asserted its unique output through the captured real launcher; catalogue edits alone cannot satisfy it.
  - `[medium]` `[patch]` Binary hash rejection lacks a negative path — replace the captured executable with a distinguishable script and assert rejection, no fabricated status and no side-effect marker.
  - `[medium]` `[patch]` Shorter secrets expose longer secret suffixes — use deduplicated longest-first single-pass literal replacement, with overlap/order regression coverage. Shared with the blind finding below.
  - `[medium]` `[patch]` UTF-8 conversion prevents invalid-byte secret matching — replace supplied secret bytes before encoding sanitization and verify the secret is fully removed. Shared with the blind finding below.
  - `[medium]` `[patch]` Redaction ordering is nondeterministic and leaks overlapping values — same root as the edge-case prefix finding; sorted deterministic one-pass replacement does not rescan inserted markers.
  - `[medium]` `[patch]` Normalization precedes secret matching — same root as the edge-case invalid-UTF-8 finding; regression covers original byte matching before sanitization.
  - `[medium]` `[patch]` Whole-stdin redaction misses individually echoed credentials — document and use the existing Redact list for each known credential rather than treating all inputs as secrets; independent tests redact two stdin credentials echoed separately and preserve harmless FLAG=1 and ordinary input.
  - `[medium]` `[patch]` Compiler diagnostics can expose private source literals — discard compiler streams and retain build-stage/status errors; a deliberately invalid source literal is absent from returned diagnostics. Shared returned-error boundary with the intent finding below.
  - `[medium]` `[patch]` Tests hardcode the default module cache — resolve the configured GOMODCACHE before installing hostile environment fixtures, allowing offline custom-cache installations.
  - `[medium]` `[patch]` Linux state paths break new macOS default tests — explicitly constrain new runtime tests and isolation to the initially supported Linux lane while preserving cross-platform compilation and existing default tests; no new platform runtime claim.
  - `[medium]` `[patch]` Rejected/malformed create responses lose evidence — retain the declared image, absent created ID/resolution and a contextual diagnostic while forwarding the original response body/status; independent cases cover rejection, malformed JSON and missing ID.
  - `[medium]` `[patch]` Monolithic captured-launcher It hides independent behaviors — share expensive setup in a Ginkgo ordered container with ContinueOnFailure, reporting source execution, archive preservation, descriptor invocation, other-app home mounts, cancellation, file preservation, tampering and failed build independently.
  - `[false]` `[reject]` Independent activation and isolation arguments do not enforce a whole provenance chain — this story exposes composable support primitives with explicit inputs, not a prepared-run orchestrator; the integration test establishes correct composition and verifies the returned identities. Runner/plan/result association is explicitly owned by story 6; no current caller passes mismatched state or claims independent decoding proves association.
  - `[false]` `[reject]` Nil Build can bypass binary validation — every successful Capture returns build provenance; nil-Build constructions are controlled in-package process fixtures, and partial Capture errors are failures requiring cleanup rather than permission to invoke. The supported captured path checks actual bytes, now with an independent tampering regression.
  - `[false]` `[reject]` Fake daemon tests do not establish live Docker allocation/timing — default tests are explicitly offline at this story's boundary; they prove the API ordering before start, and real-Docker acceptance remains the later opt-in suites and verification story.
  - `[medium]` `[patch]` Failed creation lacks unresolved image evidence — same root as the blind create-response finding; preserve declaration and failure diagnostics without fabricating an ID.
  - `[false]` `[reject]` Observation does not support selected Windows named pipes — the governing spec initially requires Linux amd64 and makes no other runtime support claim; the helper now reports unsupported runtime explicitly, and production launcher endpoint behavior is unchanged.
  - `[medium]` `[patch]` Build and operational error text bypasses redaction — omit raw compiler output and sanitize returned operational messages with designated redactions while retaining context cancellation/deadline semantics; tests cover both source-literal and operational-path secrets.
  - `[low]` `[patch]` Archive preservation is sampled rather than asserted for every file — dynamically compare every archived catalogue file and byte against captured inputs, preserving automatic coverage of added apps.

Orchestrator supplemental patch: `[medium]` exact container/image identities were being
passed through text redaction, allowing an innocuous short flag to corrupt resource
IDs and provenance. Keep these technical identities unchanged; the actual-launcher
regression retains a `1` in the container ID, declared tag and resolved image under
`FLAG=1`. Textual streams/argv/errors still use explicitly designated secret values.

## Design Notes

Capture a stable temporary snapshot of every regular file and directory under the checkout, including tracked, untracked and ignored files, generated files and embedded assets; exclude only `.git` and the helper's own output, which must be outside the checkout. Include sorted relative path, type, executable mode and bytes using unambiguous length framing. Deletion changes the inventory. Reject symlinks and other non-regular entries rather than follow outside content or silently omit it; fail on unreadable entries or concurrent changes. Snapshot content is private temporary material and must not be emitted as evidence. Capture full `git rev-parse HEAD` separately and require the canonical 40 lowercase hex accepted by the store. Build and archive from the same snapshot; verify the source inventory remains unchanged through capture/build and fail on drift.

Build with snapshot as explicit module root and an `idapps` basename, read-only module metadata and VCS stamping disabled because `.git` is intentionally absent (`-mod=readonly`, `-buildvcs=false`). Supply a controlled environment: disable persisted Go configuration with `GOENV=off`, set `GOWORK=off`, clear `GOFLAGS` (including overlays), select the repository-pinned toolchain without automatic download, and use explicit cache/module-cache paths. Offline tests use the available pinned toolchain and dependency cache with `GOPROXY=off` and checksum network access disabled; missing prerequisites fail clearly. Reject `replace` directives targeting local paths outside the snapshot; captured internal replacements remain within the snapshot. Do not let ambient environment select alternate modules, compilers or source overlays. Check both original and captured inventories through building; generated helper output stays outside both source trees. The actual binary hash is independent of source and generation hashes.

Resolve the physical local engine once with `engine.SelectEndpoint` before isolating configuration. Fixtures and cleanup use that exact physical endpoint; the launcher uses a private per-invocation local socket proxy forwarding to it, with `DOCKER_CONTEXT` cleared and isolated `DOCKER_CONFIG`. Relay all requests and responses, including full-duplex HTTP upgrades and streams, without changing Docker request bodies or image references. After each successful container-create response, capture its returned ID and perform a read-only container inspect on the physical engine before returning the create response, thus before the launcher can start and auto-remove it. Associate the inspect `.Image` immutable ID with the candidate declaration and retain it after container removal. No container means no executed image identity; failed inspection is unresolved evidence with a diagnostic and cannot support a claim of executed-image identity. Tag inspection alone is never proof of executed bytes. The proxy observes identities only and does not adopt, own, create or clean resources; story 3 composes its observations with independent ownership tracking. Fixture images remain fixture evidence, and story 6 composes values into the existing result contract.

Image inspection has a bounded deadline. Retain the returned create ID even if inspection fails, and forward the original create response unchanged so the launcher still receives its cleanup identity; an observation error is separate diagnostic evidence, never a fabricated create failure. Provenance describes the image allocated to that exact created container; start/execution failure remains separately observable and is not turned into a success claim. Register proxy listener, connections and temporary files for bounded local cleanup; Docker resource ownership/removal remains story 3.

## Verification

**Commands:**
- `go test -count=1 ./internal/e2e` — offline behaviors pass.
- `go test ./...` — existing default suite passes offline.
- `go run ./tools/catalogue-compat` — catalogue remains valid.
- `git diff --check` — no whitespace errors.

## Auto Run Result

Status: done
Checkpoint: Specification approved on 2026-11-13. No story 2 completion checkpoint; perform recommended follow-up review before story 3 planning.

Branch: `feat/catalogue-e2e`
Planning baseline: `81c808b1646f58ee29128ca29bda526c10914603`

Planning and the readiness repair used `gpt-6.1-terra` at medium effort. Readiness
review used `gpt-6.1-sol` at medium effort and identified ambient Go source inputs
and mutable-tag image attribution as material gaps. Both are resolved in this
plan through controlled snapshot builds and execution-bound observation. The
orchestrator re-read the repaired specification and verified its actionable paths,
ordered tasks, Given/When/Then acceptance and surface-level offline test plan.
`git diff --check` passes. No story 2 source changes or real Docker work occurred.


### Implemented change

Shared support captures the complete checkout and builds it offline with controlled
Go settings; validates and activates the full original catalogue under the existing
store lock; invokes the real built launcher with private state and separate streams;
and transparently observes the created container image before start/auto-removal.
Capture/build/source identities, generation hashes and execution-bound image evidence
reuse the v1 contract. Timeout/cancellation returns partial observations; only exact
known secret values are redacted from textual evidence, never technical identities.

### Files changed

- `internal/e2e/candidate.go` — deterministic snapshot, controlled build and binary provenance.
- `internal/e2e/activation.go` — complete catalogue archive, locked activation and generation provenance.
- `internal/e2e/invoke.go` — Linux isolation, owned working-directory checks, bounded subprocesses and explicit text redaction.
- `internal/e2e/observe.go` — transparent local API/upgrade proxy and retained image/create-failure observations.
- `internal/e2e/candidate_test.go` — inventory, unsafe input and external replacement cases.
- `internal/e2e/activation_test.go` — malformed descriptor rejection without provenance.
- `internal/e2e/invoke_unix_test.go` — Linux-constrained actual captured-launcher and invocation/redaction cases.
- `internal/e2e/observe_unix_test.go` — Linux-constrained forwarding, upgrades, failures and cancellation cases.
- This specification — approved plan, completed tasks, triage and verification evidence.

### Review result

All four fresh implementation review layers used `gpt-6.1-sol` at medium effort.
Implementation and fixes used `gpt-6.1-terra` at medium effort; orchestrator unchanged.
Three layers ran concurrently and the fourth began when capacity became available;
triage waited for every layer. All 19 layer findings are individually logged:
15 finding rows fixed through 11 root-cause entries (medium 10, low 1), four rejected
with evidence, none deferred. The supplemental orchestrator identity-preservation
patch adds one medium entry. Total patched entries: high 0, medium 11, low 1.
No intent gap or spec repair loop was required.

Follow-up review recommended: true, because at least two medium entries were patched
on this first pass. The remaining independent-review risk is the changed redaction
boundary and rejected-create evidence added after the initial reviews. These pass
regressions and orchestrator inspection; a fresh follow-up will inspect the patched
code before the next story.

### Verification after patches

- `go test -count=1 -v ./internal/e2e -args -ginkgo.v -ginkgo.no-color` — 126/126 pass, zero failed/pending/skipped.
- `go test ./...` — pass; default tests use no live Docker or external network.
- `go test -race -count=1 ./internal/e2e -args -ginkgo.no-color` — pass.
- `go run ./tools/catalogue-compat` — pass.
- `GOOS=windows GOARCH=amd64 go test -c ./internal/e2e -o /tmp/idapps-story2-e2e-windows.test.exe` — compiles; no Windows runtime claim.
- `git diff --check` — pass.

The orchestrator read the staged unified diff and subsequent source/test patches.
Every matrix row has a test that ran and passed: real edited checkout/source execution
and full archive bytes; inventory edits/deletions/untracked/ignored inputs; malformed
descriptor rejection; actual argv/stdin/environment/cwd delivery and streams/status;
start failure/cancellation/timeout; execution-bound image identity and failed create/
inspection; hostile Go configuration/external replacement; and owned local paths,
selected endpoint and preserved personal-file sentinels.

### Residual limits

Real engine execution is not claimed by these offline fake-daemon tests; resource
ownership/fixture cleanup and actual app suites remain downstream. Runtime isolation
is explicitly Linux-only, with initial required acceptance Linux amd64. Other platforms
retain compilation/default-test behavior without a new Docker support claim. Producers
must designate each known credential with `InvocationOptions.Redact`; arbitrary inputs
are not presumed secret, and the support primitives must be composed with the intended
captured checkout/state by their caller.
