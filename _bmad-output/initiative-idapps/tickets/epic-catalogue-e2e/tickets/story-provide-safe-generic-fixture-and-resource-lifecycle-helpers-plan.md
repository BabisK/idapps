---
title: 'Provide safe generic fixture and resource lifecycle helpers'
type: 'feature'
created: '2026-11-13'
status: 'done'
baseline_revision: 'd7d82032956415f1323049fc331c71410fe6df6d'
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: [oversized]
deferred: []
ticket: 3
---

<intent-contract>

## Intent

**Problem:** App suites need independently provisioned dependencies and safe cleanup of both fixtures and launcher-created Docker resources, including partial failures. Existing invocation observes created containers but does not own or clean resources.

**Approach:** Extend test-only support with generic pinned fixture operations and a lifecycle bound to the already selected local engine and isolated installation. Retain acquisition and diagnostic evidence, refuse collisions, and clean only proven owned resources under a fresh bounded context.

## Boundaries & Constraints

**Always:** Preserve the v1 plan/result contract and existing candidate, activation, Isolation, Invoke and Observation APIs compatibly. Select the physical endpoint before configuration isolation and use it for fixtures and cleanup, with the launcher proxy forwarding to the same engine. Verify nonempty stable Docker engine identity at acquisition and before destructive cleanup. Keep unchanged descriptor identities and settings, and require observable readiness with deadlines and endpoints reachable by host-networked commands. Register exact acquired resources as soon as evidence exists, gather bounded diagnostics before removal, and propagate setup and cleanup failures distinctly, including cancellation and partial setup. Protect known secrets in textual evidence while retaining exact technical identities. Default tests are offline; explicit e2e prerequisites fail when unavailable.

**Never:** Adopt foreign resources, treat a matching name or prefix as ownership, globally prune, delete unproven resources, rewrite descriptors, manage contributor hosts/VMs, introduce import-time Docker activity, or add app-specific fixture logic or choose upstream fixture pins centrally. Do not alter production launcher behavior or add test dependencies to it.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Fixture lifecycle | Suite supplies pinned image or pinned build inputs, seed and readiness behavior | Acquire/build, start, seed, probe within deadlines; return reachable endpoint, resolved image identity and logs | Pull, build, seed and readiness failures are distinct and trigger teardown |
| Service lifecycle | Fresh isolated installation, unchanged fixed names/ports and volume mounts | Track exact created container IDs and proven newly acquired volumes even if launch fails partway | Existing container, volume or unavailable fixed port fails without adopting or modifying foreign resources |
| Create race | Volume absent on inspection but concurrent foreign volume wins before create | Examine returned/inspected ownership and acquisition evidence; never record or delete foreign volume | Fail collision, retain other acquired resources for cleanup |
| Command cancellation | Anonymous command container is created, launcher times out or create response is partial | Retain trustworthy observed IDs and diagnostics; attempt cleanup using a fresh deadline | Preserve original failure and report cleanup failures; no guessed IDs |
| Engine or resource replacement | Endpoint now answers with another engine ID, or an acquired name resolves to a different/unowned resource | Refuse destructive operation; preserve foreign replacement | Report cleanup failure, continue safe independent cleanup where possible |
| Already removed | An owned container auto-removes or an acquired resource is absent | Treat confirmed absence as complete; avoid deleting a replacement | Unexpected inspection/removal errors fail cleanup |
| Prerequisite unavailable | Explicit execution cannot access selected local Docker endpoint, stable identity or required fixture inputs | Return actionable failure, never skip or claim success | No host provisioning; cleanup anything already acquired |

</intent-contract>

## Code Map

- `internal/e2e/invoke.go` — `NewIsolation` calls `engine.SelectEndpoint` before temporary paths; `Checkout.Invoke` clears Docker context and uses a private proxy, validates state paths and returns partial process/observations. Compose with this rather than bypassing it.
- `internal/e2e/observe.go` — proxy captures each create attempt, trustworthy returned container ID and inspected image before start, including partial failures; observation alone is deliberately not ownership. Preserve proxy streaming and existing API behavior.
- `internal/e2e/contract.go` — v1 `Fixture`, `Image`, `Diagnostic`, `Outcome`, `AppResult` and cleanup fields are downstream evidence boundaries; story 6 composes final results.
- `internal/e2e/activation.go`, `candidate.go` — existing exact checkout capture/activation and isolated generation; reuse without changing production descriptor semantics.
- `internal/engine/service.go` — service start checks fixed names and labels `io.idapps.installation` and `io.idapps.app`, inspects volumes before `VolumeCreate`, and checks returned labels. Create can return an already existing volume; start can fail after a record/volume/create. `clean` operates on service records, so do not assume a successful command proves acquisition.
- `internal/update/resources.go` — `Identity` creates a random installation identity in isolated state; `ServiceRecord` includes engine ID, definition and potentially empty container ID. Records alone do not prove a named volume was acquired.
- `internal/engine/command.go` — anonymous command create and auto-remove can race cancellation; exact observed IDs are needed when normal launcher cleanup fails.
- `internal/engine/endpoint.go` — selection resolves local Unix socket/context and rejects remote endpoints; Linux is the initial e2e runtime. `internal/engine/service_test.go` and `internal/e2e/observe_unix_test.go` show offline fake transport and observation patterns.
- `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/test-contract.md` and architecture AD-5 — authoritative fixture, isolation and teardown requirements; later suites own their pins and seed inputs.

## Tasks & Acceptance

**Execution:**
1. `internal/e2e/lifecycle.go` and `internal/e2e/lifecycle_test.go` — add an explicit session with selected `Isolation.Endpoint`, nonempty engine ID, fresh isolated installation identity and synchronized acquisition ledger. Establish a compatible acquisition sink for this session; register trusted response evidence immediately, including partial response evidence, before later inspection or invocation returns. Distinguish anonymous command ownership (trustworthy create response through this invocation's private proxy on this engine) from service ownership (fresh installation and app labels plus acquisition proof). Check fixed names/ports and refuse collisions. No production hooks.
2. `internal/e2e/observe.go`, `internal/e2e/invoke.go` and their existing adjacent tests `internal/e2e/observe_unix_test.go`, `internal/e2e/invoke_unix_test.go` — add a compatible session-aware invocation wrapper and proxy sink while retaining existing public APIs. Forward container and named-volume create response evidence to the ledger before further inspect or response handling can fail; preserve unchanged proxy traffic and observations. Fence in-flight acquisition when closing the session before diagnostics or removal. Test a volume create succeeding followed by container create failure: no successful container observation exists, yet the proven owned volume is tracked and cleaned. Test foreign concurrent volume winners, truncated responses, cancellation and exact anonymous container IDs.
3. `internal/e2e/fixture.go` and `internal/e2e/fixture_test.go` — implement explicit generic Docker API fixture image pull/build, container acquisition, seeding, readiness, endpoint discovery and logs. Validate the pin/input manifest below before Docker acquisition. Use bounded cooperative-context callbacks for seeding and observable readiness, reachable dynamic host endpoints, and ledger registration at acquisition. Keep suite-specific inputs and behavior outside shared support. Test successful seed/readiness and reachable port, invalid pins, and distinct pull/build/seed/readiness failures offline.
4. `internal/e2e/cleanup.go` and `internal/e2e/cleanup_test.go` — after fencing acquisition, collect bounded diagnostics under a fresh context, then remove tracked resources under a separate fresh bounded context. Recheck engine identity and exact resource ownership immediately before each deletion, treat confirmed absence as complete, continue independent safe cleanup on failure, and return cleanup errors alongside original errors. Register and clean owned local helper files and sockets. Do not remove shared image caches. Test cancellation, partial setup, diagnostic ordering, deadlines, replacement/engine changes and preservation of unrelated resources.
5. `internal/e2e/lifecycle_test.go`, `internal/e2e/fixture_test.go`, `internal/e2e/cleanup_test.go` and existing invocation/observation tests — cover every matrix row with fake API and actual captured launcher where needed; use adjacent Ginkgo/Gomega behavioral tests. Prove fixed-port conflict refusal and no side effects in ordinary tests.

**Acceptance Criteria:**
- Given any selected suite, when it provisions its own generic fixture and invokes the candidate, then fixture, launcher and teardown target the same physical engine and the unchanged candidate descriptor is used.
- Given failure or cancellation at any acquisition stage, when teardown runs, then diagnostic and cleanup outcomes remain available to the existing result contract and cleanup failure cannot be reported as success.
- Given ordinary `go test ./...`, when the package is loaded and tested, then no live Docker or external network is required (local fake API transports are allowed) and no fixture starts implicitly.

## Spec Change Log

- 2026-11-13 readiness repair: specified the session acquisition sink and teardown fence, concrete ordered files, volume-before-container-failure regression, and reproducible fixture input validation and evidence. This prevents partial service setup leaks, accidental foreign-volume adoption and unpinned fixture inputs. KEEP the existing v1 contract, transparent proxy, fresh-context cleanup and independent suite ownership.

## Review Triage Log

### 2026-11-13 — Review pass
- verdicts: 21 findings — high 0, medium 16, low 0, false 5, maybe-false 0
- findings:
  - `[medium]` `[patch]` V1 — Fixture creation transport ignores image and binding payload — Pre-verified regression gap: canned create/inspect responses let mutable image or public binding changes pass; validate the actual payload and derive the returned endpoint. Applied: Create payload assertions and a reachable local listener now exercise immutable image selection and loopback dynamic bindings.
  - `[medium]` `[patch]` B1 — Session engine check can exceed invocation timeout — InvokeSession calls sameEngine on its unbounded parent before constructing the deadline; use a single deadline across check, preflight and execution. Applied: One outer deadline now bounds engine verification, preflight and process execution; the stalled-info regression passes.
  - `[medium]` `[patch]` B2 — Fixture anonymous volumes survive container removal — removeContainer sends force=1 without Docker v=1; verified fixture containers may create image-declared anonymous volumes. Request anonymous-volume removal while preserving named-volume checks. Applied: Verified container removal now requests force=1&v=1, asserted by the fake API.
  - `[medium]` `[patch]` B3 — COPY external image bypasses input pins — validateDockerfile checks FROM and remote ADD but accepts COPY --from=mutable-reference; reject unsupported external image-source forms before acquisition. Applied: The conservative validator now rejects COPY/ADD --from and unsupported build triggers/mounts before any Docker request.
  - `[medium]` `[patch]` B4 — Build identity is resolved through a shared mutable tag — StartFixture tags by context hash then inspects that mutable tag; concurrent builds can change the resolved artifact and overwrite a preexisting reference. Consume the build's immutable aux.ID without tagging. Applied: Builds assign no tag, require immutable aux.ID, and inspect/create via that ID; missing-ID and successful-build cases pass.
  - `[medium]` `[patch]` B5 — Engine replacement between preparation and acquisition — A single identity check precedes the entire fixture workflow; a replacement after pull can receive create before cleanup refuses it. Recheck at acquisition boundaries and proxy forwarding. Applied: Fixtures recheck before container create; session proxies recheck before both create types. Replacement cases prove zero forwarded creates.
  - `[false]` `[reject]` B6 — Generic exec/file-transfer APIs are required — The intent requires generic seed/readiness support, supplied through suite callbacks; test-contract.md permits protocol clients. No prescribed container-exec or file-transfer public API is required, and suite callbacks can use their selected endpoint for additional Docker operations.
  - `[medium]` `[patch]` B7 — Fixture log failures are silently discarded — Deferred log collection ignores request and decoding failures, so setup may return nil error without logs. Preserve redacted diagnostics and join the log failure with any setup error. Applied: Deferred log errors now append diagnostics and join existing setup failures.
  - `[medium]` `[patch]` B8 — Fixture errors lose cancellation identity — The fail closure replaces every error with errors.New(clean(...)); FixtureError.Unwrap then exposes only this replacement. Preserve the cause behind redacted Error text. Applied: A private redacted wrapper preserves the original cause; cancellation and deadline errors.Is cases pass without secret text.
  - `[medium]` `[patch]` B9 — Cleanup diagnostics omit their container source — Every collected entry has the same message and unlabelled details; multiple fixture/launcher logs become indistinguishable. Include the exact ID in the diagnostic message. Applied: Cleanup log messages now include the exact container ID.
  - `[medium]` `[patch]` B10 — Seed inputs can be accepted without applying them — SeedInputs/SeedChecksums are verified even when Seed is nil; require the supplied seeding behavior when inputs are supplied. Applied: Seed inputs require a seed callback and are rejected before engine requests otherwise.
  - `[medium]` `[patch]` E1 — Stalled identity request bypasses timeout — Same demonstrated root cause as B1: bound engine verification, preflight and process execution together. Applied: One outer deadline now bounds engine verification, preflight and process execution; the stalled-info regression passes.
  - `[medium]` `[patch]` E2 — Mutable external COPY source is accepted — Same demonstrated root cause as B3: the conservative Dockerfile validator must reject unsupported image-source directives before mutation. Applied: The conservative validator now rejects COPY/ADD --from and unsupported build triggers/mounts before any Docker request.
  - `[medium]` `[patch]` E3 — Image-declared anonymous volumes leak — Same demonstrated root cause as B2: use Docker's anonymous-volume removal option on the verified exact container. Applied: Verified container removal now requests force=1&v=1, asserted by the fake API.
  - `[false]` `[reject]` I1 — StartFixture must enforce teardown automatically — The reusable helper reading is implemented through an acquired-resource ledger plus explicit Cleanup; the intent does not require StartFixture itself to close a session containing other scenario resources. Tests compose teardown on partial failure and cancellation; scenario/result orchestration is a later story.
  - `[medium]` `[patch]` I2 — Cancellation remains only textual fixture evidence — Caller joining of separate setup/cleanup errors is supported and is intentionally explicit, but the fixture cause really is erased; shared fix with B8 preserves cancellation/deadline identity. Applied: A private redacted wrapper preserves the original cause; cancellation and deadline errors.Is cases pass without secret text.
  - `[medium]` `[patch]` I3 — Fixture reachability tests only compare a canned endpoint — Shared verification root cause with V1: validate actual Docker create request and exercise the resulting local observable endpoint in seed/readiness callbacks. Readiness remains suite-provided, as required. Applied: Create payload assertions and a reachable local listener now exercise immutable image selection and loopback dynamic bindings.
  - `[false]` `[reject]` I4 — Full successful service launcher path is not demonstrated — This is a descriptive coverage limit, not a demonstrated contract violation: fake proxy tests cover service volume acquisition before container failure and guarded teardown; preflight covers fixed names/ports; captured launcher integration exercises session plumbing. No real-engine acceptance result is claimed.
  - `[medium]` `[patch]` I5 — Interrupted session acquisition and teardown lack composed coverage — Existing captured cancellation uses Invoke, while session cleanup is tested separately; extend the captured-launcher case to InvokeSession followed by guarded Cleanup to prevent integration regressions. Applied: The captured-launcher cancellation case now uses InvokeSession, retains its exact created ID, releases inspection, and verifies fresh-context cleanup targets that ID.
  - `[false]` `[reject]` I6 — Real-engine execution is missing from offline verification — The intent explicitly requires default tests offline. Explicit NewSession checks fail unavailable prerequisites; live Docker/app acceptance is recorded as an outstanding verification boundary in downstream stories, not falsely claimed by fake tests.
  - `[false]` `[reject]` I7 — Compatibility and scope observation — Positive alignment finding: existing APIs remain available and only internal/e2e source changes; no production or descriptor defect was reported.


### 2026-11-13 — Review pass
- Follow-up pass of `6e2fff793a066c419a49a7e4973a940f9e8341d3`; all four layers ran with Sol at medium effort, with the fourth launched before triage once a slot opened.
- verdicts: 22 findings — high 1, medium 14, low 0, false 7, maybe-false 0
- findings:
  - `[medium]` `[patch]` FV1 — Cleanup ownership-label guards lack independent regression coverage — Pre-verified gap: existing fake labels always match and replacement coverage changes only CreatedAt. Add missing/mismatched installation/app-label cases for both resource types, withholding the relevant DELETE and continuing independent cleanup. Applied: Eight passing table entries cover missing/wrong installation/app labels independently for containers and volumes, checking independent resource removal.
  - `[medium]` `[patch]` FV2 — Persisted service definitions lack preflight coverage — Pre-verified gap: direct preflightService tests bypass persisted resolution. Add saved service records with retired/changed catalogue definitions and assert checks use their recorded container and volume identities. Applied: Activated valid catalogues retire redis or change its names; passing cases prove stop/clean/logs inspect saved container and volume names.
  - `[high]` `[patch]` FB1 — Proxy forwards unproven resource mutations — The session handler validates create operations only, then forwards start/stop/delete without consulting its acquisition ledger. A private-proxy mutation can target an untracked container or volume; inspect exact acquired identity and current ownership immediately before forwarding, with engine verification. This can destroy foreign developer resources, so it is intolerable. Applied: The proxy now checks engine identity and acquired-resource proof before container start/stop/delete and volume delete. Exact container target IDs are required; aliases and foreign targets are refused with zero forwarded mutations.
  - `[medium]` `[patch]` FB2 — Cancellation can lose delayed acquisition identity without reporting uncertainty — close cancels/closes transports before joining handlers; no ID exists if a create reply is still delayed. Preserve decoded evidence and explicitly report unresolved acquisition when no proof was returned, rather than treating handler drainage as proof of complete acquisition knowledge. Applied: Delayed container/volume create responses interrupted by shutdown now produce explicit unresolved-acquisition errors; previously decoded proof is retained.
  - `[medium]` `[patch]` FB3 — Volume transport errors omit session acquisition failure — ErrorHandler updates only container observations; volume create transport failure can leave acquisitionError nil. Share the unresolved-create failure path with FB2 for both resource types. Applied: The proxy error handler now reports unresolved acquisition for either create type, sharing the FB2 handling.
  - `[medium]` `[patch]` FB4 — Output cap can reveal a known-secret prefix — cappedOutput retains only streamLimit raw bytes and redaction runs later; a complete configured secret crossing that boundary is unavailable to the matcher. The new session invocation exposes this shared capture path; retain bounded lookahead, redact, then truncate displayed output. Applied: Capture retains bounded secret-length lookahead; displayed output is redacted before truncation, and a crossing-boundary regression passes.
  - `[medium]` `[patch]` FB5 — Joined cancellation bypasses textual error redaction — invoke's deferred cleaner skips any error satisfying context cancellation/deadline, while a later defer now joins acquisitionError first. A joined secret-bearing acquisition message therefore escapes redaction. Use redacted text with the original wrapped cause for errors.Is. Applied: Private redacted wrappers now preserve causes across invocation/session errors; joined cancellation and secret text are covered by a passing case.
  - `[false]` `[reject]` FB6 — Redact exact image/container identities — The contract explicitly requires exact technical identities. Valid image references and opaque container/image IDs are not credential-bearing text; replacing arbitrary configured substrings would corrupt evidence (including benign substrings in hashes). Textual errors and outputs remain redacted; identities remain exact.
  - `[medium]` `[patch]` FB7 — Create request/response buffering is unbounded — The decoder's LimitedReader does not cap responseCapture's subsequent drain into bytes.Buffer; create request io.ReadAll is likewise unbounded. Bound buffering, retain proof already decoded, and surface an oversized-response/request error. Applied: Create requests/responses have a 1 MiB hard retained-byte limit with explicit overflow errors. Tests cover an oversized trailing field, preserved ID and exact-limit acceptance.
  - `[medium]` `[patch]` FB8 — Alternative Dockerfile escaping bypasses physical-line checks — The validator rejects backslash continuations but accepts # escape=`; Docker can then combine a following remote ADD source into the instruction the validator checked separately. Reject unsupported escape directives before contacting Docker. Applied: The validator rejects unsupported syntax/escape directives before any Docker request; the backtick continuation case passes.
  - `[medium]` `[patch]` FB9 — Fixture port parser accepts unsuitable range/zero values — nat.NewPort explicitly accepts ranges and normalized spelling; StartFixture discards its result and sends the original raw key. Require a single integer in 1..65535 and use its normalized string consistently. Applied: Fixture ports require digits representing one integer from 1 through 65535 and are normalized before create/inspect; invalid-port and leading-zero cases pass.
  - `[medium]` `[patch]` FB10 — Fixture start lacks an engine identity check — After create registration, fixtureRequest sends start without sameEngine. A replacement daemon at that boundary can receive a mutation; recheck before start and retain the existing acquisition evidence on refusal. Applied: A sameEngine check now precedes fixture start; the replacement case preserves the created ID and forwards no start.
  - `[medium]` `[patch]` FE1 — Backtick continuation permits mutable external inputs — Same demonstrated root cause as FB8: reject unsupported escape directives before acquisition. Applied: Same patch as FB8 rejects the unsupported parser directive and passes the regression.
  - `[medium]` `[patch]` FE2 — Recorded management is blocked by snapshot failure — preflightInvocation immediately returns Snapshot errors, while cmd/run.go resolves recorded stop/clean/logs before acting on that error. Resolve supported recorded management first, matching launcher behavior for missing/corrupt catalogue state. Applied: Recorded management resolves before snapshot errors; passing cases cover absent/corrupt snapshots while ordinary start still fails.
  - `[medium]` `[patch]` FE3 — Oversized trailing volume response exhausts buffer — Same demonstrated root cause as FB7: draining the LimitedReader remainder into responseCapture retains arbitrary bytes. Enforce a hard capture limit and report overflow. Applied: Same patch as FB7 bounds response storage and reports overflow while retaining proven acquisition evidence.
  - `[medium]` `[patch]` FE4 — Mutable isolation endpoint can split session engines — NewSession's transport closes over its initial Unix path, but invoke starts its observer from State.Endpoint later. An exported Endpoint change sends launcher traffic elsewhere while fixture/cleanup stay on the original endpoint. Pin it privately and reject or ignore mutation consistently. Applied: NewSession captures its endpoint privately and InvokeSession uses it; a captured-launcher test mutates the exported endpoint and still invokes/cleans on the original engine.
  - `[false]` `[reject]` FI1 — Automatic teardown is not enforced by StartFixture — carried from I1: the explicit Session/Cleanup composition is supported; automatic closure would close other scenario resources and is not required of StartFixture. Setup-failure and cancellation cases compose teardown explicitly.
  - `[false]` `[reject]` FI2 — Setup and cleanup errors are returned separately — carried from the explicit caller-composition disposition in I1/I2: separate acquisition and cleanup errors intentionally remain available for caller aggregation. This API boundary observation does not show loss of either failure; fixture cause identity is already preserved.
  - `[false]` `[reject]` FI3 — No fixture-to-host-network Docker integration demonstration — carried from I6's real-engine acceptance boundary: local listener tests exercise endpoint plumbing offline; actual Docker fixture/launcher reachability belongs to the explicit e2e scenarios. No real-network Docker acceptance is claimed by these helpers.
  - `[false]` `[reject]` FI4 — Actual Docker lifecycle is simulated — carried from I6: the intent requires default tests offline, and these fake-engine tests make no real-Docker lifecycle claim. The residual acceptance boundary remains recorded.
  - `[false]` `[reject]` FI5 — Complete unchanged service lifecycle is not demonstrated — carried from I4: lower-level ownership/acquisition/cleanup and captured-process tests establish the generic support surface; the absence of a live complete service scenario is a documented coverage boundary, not a demonstrated malfunction.
  - `[false]` `[reject]` FI6 — No explicit real-Docker suite entry point — carried from I6: NewSession explicitly fails unavailable prerequisites; a live suite entry point and its acceptance evidence are downstream integration, not claimed by this offline support change.


### 2026-11-17 — Review pass
- Second follow-up pass of `4ff2944b0cfc9fc6a3e4282fc8279ddf1bc2a924`: 17 reviewer findings plus one root verification finding. All four review layers completed before triage; the intent audit was retried after a usage-limit interruption and user resumption.
- verdicts: 18 findings — high 0, medium 12, low 0, false 6, maybe-false 0
- findings:
  - `[medium]` `[patch]` SB1 — Unsupported mutation routes bypass the session policy — verifyMutation returned nil for unrecognized mutation endpoints. Unsupported restart/update/prune/image-delete operations could bypass proof rules if a candidate emitted them; reject unsupported routes. The current interruption path does use kill, so kill remains supported only with exact-ID, engine and ownership checks. Applied: A session route allowlist now rejects unsupported operations. Supported kill(SIGINT), attach/wait/resize and lifecycle calls require exact acquired IDs and fresh engine/ownership checks; unsupported-route and owned/unowned kill cases pass.
  - `[medium]` `[patch]` SB2 — Container bind payload is not checked against isolation — Create observation reads only Image/Labels, so an incorrect candidate request can bind an external or symlinked host directory even though Invoke's cwd/home are private. Validate actual structured bind sources; reject unsupported legacy forms before forwarding. Applied: Actual structured bind sources must pass isolatedDir under the session root; legacy Binds/VolumesFrom are rejected. Proxied foreign/symlink bind requests receive 400 with zero creates.
  - `[medium]` `[patch]` SB3 — Actual named-volume attachments lack acquisition proof — Catalogue preflight does not validate the actual create request's Mounts/Binds/VolumesFrom. A mismatching candidate payload can attach an unproven volume; require current named-volume proof for actual attachments and allow newly allocated anonymous volumes. Applied: Structured named-volume attachments require current ledger/app/label/CreatedAt proof. Replaced/unproven sources are refused before create; source-empty mounts and Config.Volumes anonymous allocation remain supported.
  - `[medium]` `[patch]` SB4 — Invalid named-container labels are rejected after mutation — A named create lacking the session installation/app proof reaches Docker and is rejected only when its ID is registered, leaving no proven ledger entry for cleanup. Validate those labels before forwarding the create. Applied: Named creates now require matching installation and nonempty app labels before forwarding; the proxy test proves rejection without a physical create.
  - `[false]` `[reject]` SB5 — Shutdown falsely declares late creates safely cleaned — The code now returns explicit unresolved-acquisition errors for interrupted container and volume creates (FB2/FB3), preserving any complete proof already decoded. The fence establishes handler drainage, not daemon absence, and invocation does not claim success for this uncertainty. Guessing a late resource ID/name would violate the contract.
  - `[medium]` `[patch]` SB6 — Fixture log request can target a replacement engine — Deferred log collection uses a fresh context but no sameEngine check; a replacement engine can supply evidence for that resource key. Verify engine identity before diagnostic reads and preserve an error/diagnostic on refusal. Applied: Deferred logs check sameEngine under their fresh context and retain a diagnostic/error when it differs; the replacement test sees no log request.
  - `[medium]` `[patch]` SB7 — Pulled fixture resolved identity is only checked for nonemptiness — Built images require a full immutable aux ID, but pulled-image inspect accepts any nonempty string as create selector. Validate full sha256 image IDs for both paths without changing exact identity bytes. Applied: Both pull/build inspect paths require full sha256 IDs; realistic hash fixtures and malformed-inspection rejection pass.
  - `[false]` `[reject]` SB8 — RUN network override bypasses the selected build network — The helper sends /build without version=2. The installed Docker backend uses BuildKit only for explicit BuilderBuildKit; the legacy dispatchRun rejects every RUN flag (builder/dockerfile/dispatchers.go), including --network. The alleged override cannot execute on this build path.
  - `[medium]` `[patch]` SB9 — Interleaved log streams defeat secret matching — fixtureLogs concatenates frames in arrival order; stdout fragments separated by stderr text no longer form the known secret before matching. Reassemble streams before redaction with bounded, safe retained tails. Applied: Stdout and stderr are reassembled/redacted independently, with incomplete known-secret tails withheld at capture bounds. Interleaving, overlap and repeated-long-secret cases pass.
  - `[medium]` `[patch]` SB10 — Fixture log truncation is silent — The decoder caps payload and slices rendered logs but emits no marker/diagnostic. Make incomplete diagnostic text explicit while preserving bounded output and safe redaction. Applied: Plain/framed log truncation now carries an explicit marker within bounded evidence; overflow and secret-tail cases pass.
  - `[medium]` `[patch]` SV1 — Proxy service ownership conditions lack independent coverage — Pre-verified gap: proxy tests cover an anonymous owned container and matching volume, so removal of service-label or volume-label/time comparisons would escape detection. Add registered-resource label/replacement cases with no forwarded mutations. Applied: HTTP-surface proxy tests send registered service start/stop/delete and volume deletes after label/creation-time changes; all return 403 with zero forwarded mutations.
  - `[medium]` `[patch]` SV2 — Nil-returning callback cancellation lacks coverage — Pre-verified gap: tests return explicit context errors but never cancel during a nil-returning readiness callback. Cover readiness-stage failure, cancellation identity and retained resource proof. Applied: A nil-returning readiness callback cancels its parent; the passing case checks readiness-stage context.Canceled and retained acquired ID.
  - `[medium]` `[patch]` SE1 — Expanded ADD source bypasses input verification — An ARG URL followed by ADD $URL contains no URL on the ADD physical line, so Docker can fetch unverified remote bytes despite exact context checksums. Reject ADD in the conservative subset before contacting Docker; supplied context inputs remain available through COPY. Applied: All ADD instructions are rejected before Docker acquisition in the conservative subset; local ADD and ARG URL/ADD $URL regression cases pass. COPY remains supported for validated context files.
  - `[false]` `[reject]` SI1 — Teardown and failure aggregation remain caller-composed — carried from FI1/FI2: explicit Session/Cleanup calls retain both errors; automatic scenario closure is not required of StartFixture/InvokeSession. The repeated boundary observation does not establish a lost failure.
  - `[false]` `[reject]` SI2 — Readiness tests use a separately opened local listener — carried from FI3: offline endpoint/callback tests intentionally do not claim real Docker fixture-to-host-network acceptance, which remains an explicit-suite verification boundary.
  - `[false]` `[reject]` SI3 — Full Docker lifecycle is not exercised by helper/proxy tests — carried from FI4/FI5: controlled protocol/ownership tests and captured-process composition cover this support layer; no live complete service guarantee is claimed.
  - `[false]` `[reject]` SI4 — No real-engine execution entry point is added — carried from FI6: NewSession fails unavailable prerequisites; explicit suite execution and its end-to-end acceptance are separate integration work, not falsely reported as completed here.
  - `[medium]` `[patch]` SR1 — Repeated long secrets expose a partial tail after output shrinkage — Root verification found that bounded raw capture plus later redaction can shrink earlier long secrets enough to display an incomplete configured-secret prefix at the raw capture end. Withhold a possible incomplete secret suffix when input was discarded before formatting; cover repeated long secrets in invocation output. Applied: Invocation capture redacts complete values first, then withholds a trailing proper secret prefix if raw bytes were discarded, before UTF-8 normalization. Repeated-long-secret and overlapping-secret cases pass.

## Design Notes

Fixture inputs are suite-owned. Accept a fully qualified image reference pinned by an immutable `sha256` digest (optionally with a tag); reject tag-only references including `latest`. For builds, require a deterministic content manifest with SHA-256 checksums for the Dockerfile, every static context file, and each downloaded build or seed input; require digest-pinned base images and verify downloaded bytes against supplied checksums. Reject missing, malformed or mismatched pins and checksums before any Docker acquisition, rather than fetching an unverified input during a Docker build. Hash the exact validated context passed to the builder; refuse missing, extra or changed inputs. Dynamic generated seed data may be supplied at execution time when its exact bytes are hashed and safe identity metadata is retained; do not record secrets or seed contents. Fixture `Image` records declared and resolved image identities; `Fixture` records name and bounded redacted logs; safe manifest/checksum metadata belongs in existing `Diagnostic.Details`. Use existing diagnostic kinds: `pull`, `fixture_build`, `readiness`, `cleanup`, and `execution` with explicit seed-stage message/details for seed errors. No new v1 JSON kinds or fields. Pull/build image cache entries are shared: do not assume exclusive ownership or delete unproven images.

A volume name is not a Docker-generated immutable ID, and a successful named-volume Create may return a volume that already existed. A preflight absence check alone has a race. Combine fresh isolated installation identity and the launcher's exact ownership labels with evidence from the actual acquisition response/inspection; reject mismatches, including a concurrent foreign winner, and recheck immediately before deletion. Only delete tracked names with proven ownership; never infer ownership merely from descriptor names or saved service records. Containers use exact create IDs; observe IDs from the launcher even when later image inspection or invocation fails. Treat missing or ambiguous acquisition evidence conservatively and report the resulting failure rather than guessing. An engine identity change forbids destructive operations on the replacement engine. Cleanup and diagnostic calls must be independently bounded even when the scenario context was cancelled. Fence and drain in-flight acquisitions before either phase so no late response escapes the ledger; if the fence cannot complete within its bound, report failure and do not guess ownership.

## Verification

**Commands:**
- `go test -count=1 ./internal/e2e` — offline lifecycle and fixture behaviors pass.
- `go test ./...` — default suite passes offline.
- `go test -race -count=1 ./internal/e2e` — concurrent observation and tracking pass.
- `go run ./tools/catalogue-compat` — catalogue remains valid.
- `git diff --check` — no whitespace errors.

## Auto Run Result

Status: done
Checkpoint: Stop at story 3's accepted `done_checkpoint: true` before dispatching story 4.

Branch: `feat/catalogue-e2e`
Implementation baseline: `d7d82032956415f1323049fc331c71410fe6df6d`

Implemented an explicit session that binds fixture acquisition, candidate invocation
and guarded teardown to one selected local engine and fresh isolated installation.
The synchronized ledger retains exact container IDs and proven volume ownership
before subsequent response processing can fail. Teardown fences acquisitions,
captures bounded redacted diagnostics, then uses an independent fresh deadline for
owned resource removal, preserving errors and refusing replacements.

Changed files:
- [lifecycle.go](../../../../../internal/e2e/lifecycle.go) and [lifecycle_test.go](../../../../../internal/e2e/lifecycle_test.go) — engine/installation binding, acquisition ledger, fence and owned helper identity.
- [cleanup.go](../../../../../internal/e2e/cleanup.go) and [cleanup_test.go](../../../../../internal/e2e/cleanup_test.go) — diagnostic ordering, fresh contexts, ownership rechecks, anonymous-volume removal and independent failure handling.
- [fixture.go](../../../../../internal/e2e/fixture.go) and [fixture_test.go](../../../../../internal/e2e/fixture_test.go) — pinned pull/build inputs, immutable build IDs, seed/readiness callbacks, loopback endpoints, bounded framed logs and redacted errors with preserved causes.
- [invoke.go](../../../../../internal/e2e/invoke.go) and [invoke_unix_test.go](../../../../../internal/e2e/invoke_unix_test.go) — compatible session invocation, shared deadline and captured-launcher cancellation/cleanup.
- [observe.go](../../../../../internal/e2e/observe.go) and [observe_unix_test.go](../../../../../internal/e2e/observe_unix_test.go) — immediate partial-response acquisition evidence, volume proof and engine checks before forwarding creates.
- [session_preflight.go](../../../../../internal/e2e/session_preflight.go) and [session_preflight_test.go](../../../../../internal/e2e/session_preflight_test.go) — fixed container/volume collision checks and TCP/UDP availability without engine mutation.
- This story artifact — approved contract, verification evidence and individual review dispositions.

Implementation and fixes used `gpt-6.1-terra` at medium effort. All four review
layers used `gpt-6.1-sol` at medium effort; the orchestrator stayed unchanged.
Three review slots ran initially; the fourth launched as soon as a slot opened,
before any result was triaged. The reviewer diff excluded this narrative; the
edge reviewer alone received its claims path.

Initial review: 21 observations were individually triaged before grouping: 16 medium
findings produced 11 patch groups, and five observations were rejected with their
individual reasons recorded above. No high/low/maybe-false findings and no deferred
items remain. Rejections concern an unrequired exec/file-transfer public API,
automatic session closure, a full service-launcher demonstration, real-engine
execution in offline tests, and the positive compatibility observation. Explicit
caller composition is preserved; later scenario/result integration is not claimed
as implemented by these generic helpers.

The approved follow-up review independently examined those patched forms and
reported 22 observations: high 1, medium 14 and false 7. All 22 received individual
dispositions above. Fifteen actionable findings formed 12 patch groups (high 1,
medium 11); no items were deferred. The six repeated intent observations retain
their prior caller-composition/offline-boundary dispositions. The seventh rejected
finding proposed redacting exact technical identities, contrary to the contract.

Follow-up fixes add engine/ledger/ownership checks before proxy resource mutations,
explicit uncertainty on interrupted create responses, bounded create I/O, output
lookahead before redaction, cause-preserving error redaction, privately pinned
session endpoints, stricter fixture ports/parser directives and a pre-start engine
check. Regression cases now independently cover cleanup labels and persisted
service definitions after catalogue retirement/change or snapshot failure.

The second approved follow-up examined the proxy ownership checks and unresolved
create handling. It reported 17 observations; root verification added one bounded
redaction case. All 18 received individual dispositions above: medium 12, false 6,
and no high/low/maybe-false findings. Twelve medium patch groups were fixed; no
items were deferred. The rejected observations concerned already reported create
uncertainty, a RUN flag that the selected legacy builder refuses, and four carried
caller-composition/offline-acceptance observations.

The final fixes restrict proxy routes and actual create mounts, validate named
create labels before mutation, preserve guarded kill(SIGINT) and anonymous-volume
compatibility, verify the engine before fixture logs, validate full image IDs,
reject ADD expansions, separate/redact Docker log streams and mark truncation.
Both fixture and invocation capture now protect incomplete known-secret tails
after repeated replacements shrink prior text. Proxy tests exercise changed
ownership and unsafe mounts at HTTP boundaries with zero physical mutations;
fixture tests cover cancellation even when readiness returns nil.

Follow-up review recommendation: **false**. This follow-up patched high 0,
medium 12, low 0 groups. Under the follow-up rule, medium patch volume does not
trigger another review. The previously named high-risk ownership patch has now
received an independent review, its confirmed gaps are fixed, and this work has
converged. Stop at the accepted completion checkpoint before story 4.

Final verification:
- `go test -count=1 ./internal/e2e` with a Ginkgo JSON report — **234 passed, zero skips** after the second follow-up fixes.
- `go test ./...` — passed, using only offline/local fake engines.
- `go test -race -count=1 ./internal/e2e` — passed.
- `go run ./tools/catalogue-compat` — catalogue descriptors and cross-app resources valid.
- `git diff --check` — passed.
- Root inspected the complete implementation diff and all subsequent patches, including this follow-up's mutation, buffering and saved-definition changes.

Matrix audit against the final Ginkgo report (every listed case ran and passed):

| Intent matrix row | Passing behavior evidence |
| --- | --- |
| Fixture lifecycle | `fixture execution` success with a reachable loopback listener; distinct pull/build/seed/readiness stages; seed-failure cleanup; immutable build response and deferred log failures. |
| Service lifecycle | `session service preflight` foreign container/volume refusal and occupied TCP/UDP ports; proxy volume acquisition followed by container failure; captured launcher session integration. |
| Create race | `records a volume before a later container failure and rejects a foreign winner` verifies only proven owned volume removal. |
| Command cancellation | `retains and cleans the exact session container when inspection is cancelled`; proxy/parser cases retain IDs from incomplete JSON and prove fresh-context teardown. |
| Engine/resource replacement | Cleanup refuses engine changes and replacement volumes while continuing safe independent removal; fixture/proxy acquisition checks refuse a replacement engine. |
| Already removed | `treats resources already absent as cleaned without deleting them`; inspection/removal API failures remain errors and allow independent cleanup. |
| Prerequisite unavailable | Missing stable engine identity fails without state acquisition; mutable images, unpinned build bases/external sources and invalid inputs fail before Docker mutation. |

Residual verification boundaries: no real Docker daemon or upstream fixture images
were used. Actual app/host-network acceptance and disposable CI evidence belong to
the explicit e2e stories. Seed/readiness callbacks must cooperate with their context
deadlines. Port availability can change after a probe releases its socket; Docker
must then reject the bind. Docker provides no atomic ownership-conditional named
volume deletion: labels and creation identity are rechecked before deletion, but
an external replacement inside that final API race cannot be excluded atomically.
Shared image cache entries are retained.
A daemon may finish a create after transport cancellation without returning its
identity. Such unresolved acquisition is reported as failure; teardown does not
guess an ID or claim that an unidentified resource was removed.
