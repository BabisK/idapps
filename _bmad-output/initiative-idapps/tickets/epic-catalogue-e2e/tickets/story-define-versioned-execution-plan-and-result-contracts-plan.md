---
title: 'Define versioned execution plan and result contracts'
type: 'feature'
created: '2026-11-13'
status: 'done'
baseline_revision: '73b5c724a8fbac9eb10b2f07eefa478eefcca2dd'
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: [oversized]
deferred: []
ticket: 1
---

<intent-contract>

## Intent

**Problem:** Planner, app jobs and aggregate gate need compatible evidence that identifies the exact candidate and invocation; stale or incomplete reports must not masquerade as fresh success.

**Approach:** Define a versioned, test-only Go JSON contract, validation, serialization and plan/report binding primitives for selection, prerequisites, execution and diagnostics. Leave selection, execution and gate decisions to their later stories.

## Boundaries & Constraints

**Always:** Follow R1/R4/R6/R8 and architecture AD-6/7. Support explicit validated empty selection and structurally valid unsuccessful or cancelled evidence. Treat validation as structural and relational, not as a success verdict. Preserve all evidence including failed attempts and diagnostic categories. Use Go, Ginkgo v2/Gomega, adjacent tests and offline default tests. Plans and reports are invocation-scoped; consumers cannot modify a sealed plan without invalidating its ID.

**Never:** Implement planner, runner, coverage discovery, gate aggregation, CI, Docker/network access, catalogue modifications or production launcher changes. Do not infer success from the presence of a report, normalize away malformed data, or allow a partial rerun to reuse a prior attempt's evidence. Do not include secrets in diagnostic data.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Round trip | Valid sealed plan and app report, including failed or cancelled outcomes | Strict JSON decode, validate, encode and decode preserve all evidence and binding | No error |
| Freshness | Same candidate and app with a different CI attempt or local nonce | Different plan ID; old report cannot bind to new plan | Binding error |
| Invalid representation | Unknown version/field, duplicate JSON key, trailing JSON, missing required field, malformed enum, hash, identity, app set or inconsistent outcome | Reject rather than silently accept or repair | Descriptive error |
| Empty plan | Empty selected set with successful inventory validation and explicit empty selection basis | Valid plan with no app reports expected | No error |
| Unsuccessful prerequisites or execution | Failed/cancelled prerequisites, skipped/focused/pending scenario, failed cleanup or absent process exit after interruption | Evidence remains encodable and decodable; it is not a success assertion | No structural error when internally consistent |
| Mismatch | Modified sealed plan, report for unselected app or different invocation, candidate or plan ID | Reject binding | Descriptive error |

</intent-contract>

## Code Map

- `_bmad-output/initiative-idapps/archive-v6/spec-catalogue-e2e/SPEC.md`, `../test-contract.md`, `../ci-contract.md`, and `_bmad-output/initiative-idapps/architecture-idapps-2026-11-13/architecture-idapps-2026-11-13.md` — governing capabilities and AD-6/7, including fresh attempts, diagnostics and exact set equality; no gate implementation in this story.
- `internal/catalogue/tree.go:14` and `internal/catalogue/catalogue.go:179` — existing name and strict JSON validation precedents. `validAppName` is unexported; contract must not alter production API. Actual inventory membership is a later planner responsibility.
- `internal/catalogue/catalogue_test.go:15` and `internal/catalogue/suite_test.go:10` — Ginkgo/Gomega behavior organization and suite bootstrap.
- `internal/update/fetch.go:22` and `internal/update/state.go:385` — `Generation.Commit` is 40 lowercase hex and `Generation.SHA256` is the 64-hex archive hash; activation verifies bytes against the hash. `state.go:525` exposes the active snapshot. Record these identities as execution evidence without changing production APIs.
- `internal/integration/docker_test.go:29` — existing opt-in real-engine test; read-only precedent, not a dependency or a suitable descriptor-rewriting model.
- `internal/e2e/` does not exist yet; establish a generic shared test-support package with no app imports or runtime side effects. `go.mod` already provides test dependencies.

## Tasks & Acceptance

**Execution:**
- [x] `internal/e2e/contract.go` — define the v1 exported Go value types and JSON tags below, strict structural/relational validation, sealing and binding primitives; return contextual errors. Do not implement policy aggregation.
- [x] `internal/e2e/contract_json.go` — provide deterministic JSON encode/decode functions for plan and report; reject duplicate keys at every depth, unknown fields, missing required fields, null in required fields, trailing values and unsupported versions. Preserve array order and distinguish empty arrays from absent/null.
- [x] `internal/e2e/contract_test.go`, `internal/e2e/suite_test.go` — exercise the matrix and all validation rules using independent Ginkgo behaviors and representative golden JSON, including mutation, cross-attempt and local nonce binding, each diagnostic kind, partial provenance and unresolved image acquisition, all unsuccessful states, unknown fields/duplicate keys and malformed/missing fields. Verify encode determinism and decoded failure evidence without Docker.

**Acceptance Criteria:**
- Given a producer with candidate, invocation, selection and prerequisite evidence, when it seals and serializes a valid plan, then independent consumers can verify its deterministic ID and read the same fields without selecting apps again.
- Given a planned app and outcome evidence, when a report is serialized and bound against its plan, then the app, invocation, candidate and plan ID must all match; a changed plan, unselected app or previous CI attempt/local nonce is rejected.
- Given failed, cancelled, skipped, focused, pending or cleanup-failed evidence, when it is structurally complete, then it remains valid and losslessly serializable for a later gate to reject; validation itself does not declare success.
- Given an explicitly validated empty selection, when its plan is sealed and decoded, then it is representable without app reports; invalid or unvalidated empty selections cannot be sealed.
- Given ordinary Go tests, when the contract tests run, then they require no Docker, network, app suite, production changes or end-user test dependency.

## Spec Change Log

- Planning readiness repair: added execution-only build and activated-generation provenance, and distinguished candidate app images from fixture images. The original strict report omitted AD-4 evidence and left image ownership ambiguous. Preserve source Candidate/plan binding, optional partial-failure evidence, strict decoding and the later gate’s ownership of success decisions.

## Review Triage Log

### 2026-11-13 — Review pass

- verdicts: 14 findings — high 0, medium 5, low 3, false 6, maybe-false 0
- findings (edge-case, blind, verification-gap, then intent-alignment reporting order):
  - `[medium]` `[patch]` Non-UTF-8 process output is silently replaced during JSON encoding — Go strings can contain arbitrary bytes and the original validator accepted them; added recursive UTF-8 validation and captured-output regressions. Shares the UTF-8 root cause below.
  - `[false]` `[reject]` Pre-inventory failures need an empty failed plan — the approved contract explicitly reserves empty plans for validated empty selection; failures before a meaningful plan are represented by a failed/missing planning job at the downstream gate. No plan is fabricated or failure treated as success.
  - `[medium]` `[patch]` Invalid UTF-8 can change candidate/invocation identity on round trip — original validation only checked nonempty identity strings; added malformed-string/raw-JSON rejection and identity regressions. Same root cause as the edge-case finding.
  - `[low]` `[patch]` The Go API does not document canonical plan hashing — added a SealPlan comment specifying field order, encoding/json escaping, omitted ID, compact bytes and digest format; no wire change.
  - `[low]` `[patch]` Map iteration makes first prerequisite errors nondeterministic — replaced the map with discovery/inventory/validation/compilation/build order and verified stable diagnostics.
  - `[medium]` `[patch]` Looped independent test cases share one result and stop on the first failure — replaced negative/status loops with descriptive Ginkgo table entries so independent behaviors run and report separately.
  - `[low]` `[patch]` Tamper coverage only changes one scalar — added representative nested diagnostic, selected-app slice and optional-field mutations, including verification after decoding a sealed plan.
  - `[medium]` `[patch]` Invocation matching is masked by plan-ID mismatch — added independent report-only run-ID/attempt/local-nonce mutations with the correct plan ID, candidate and selected app retained.
  - `[false]` `[reject]` Passed job with failed scenarios/cleanup is inconsistent evidence — job, scenario, cleanup and process status are independent observations; expected command failures can be successful assertions. The approved contract explicitly preserves unsuccessful observations and delegates overall success policy to the gate.
  - `[false]` `[reject]` Operational freshness is not exercised by a consumer — this story's intent explicitly leaves selection, execution and gate decisions to later stories. SealPlan/VerifyPlan/BindResult are the specified outer contract surface; standalone decoding intentionally does not establish freshness.
  - `[medium]` `[patch]` Failed/cancelled prerequisites lack serialization coverage — added nonempty-plan round trips retaining these statuses and their diagnostics, without treating structural validity as gate success.
  - `[false]` `[reject]` Attempts lack separate IDs and completeness enforcement — this story requires lossless preservation of supplied failed/retried entries, which array round trips demonstrate. Invocation identity is explicit; collection completeness belongs to the later gate, and no separate scenario-attempt identity is required.
  - `[false]` `[reject]` Unrestricted diagnostic strings do not exclude secrets — the approved contract assigns redaction to evidence producers. This package reads no environment or credentials and emits only supplied values; no secret-producing integration is introduced here.
  - `[false]` `[reject]` Shared support is ordinary Go source rather than restricted by test build tags — test-support packages must be importable by future test tooling; no production package imports internal/e2e, and no launcher dependency or behavior changes.

### 2026-11-13 — Follow-up review pass

- verdicts: 14 findings — high 0, medium 5, low 5, false 4, maybe-false 0
- findings (blind, edge-case, verification-gap, then intent-alignment reporting order):
  - `[medium]` `[patch]` Unpaired surrogate escapes are silently replaced — verified with a standalone Go decoder probe: raw UTF-8 is valid, decoding succeeds and stdout becomes U+FFFD; reject malformed surrogate sequences before normalization, retaining valid pairs and literal escaped backslashes. Shares the edge-case and intent findings below.
  - `[low]` `[patch]` Nested validation errors omit fields and indexes — the scenario/image loops returned generic errors; add diagnostic/image paths so future producers can locate malformed evidence.
  - `[low]` `[patch]` Shape validation map traversal changes the first error — existing object traversal is unordered; use stable traversal and retain the same accepted/rejected documents.
  - `[low]` `[patch]` UTF-8 pointer and nested-fixture checks lack regression cases — add independently reported malformed optional diagnostic/selection pointers and nested image cases to protect the recursive validation added in the first pass.
  - `[low]` `[patch]` Canonical hash golden contains only ASCII — add an independently calculated fixed escaping/Unicode/optional-field golden so a change to encoding/json escaping cannot silently change v1 IDs.
  - `[low]` `[patch]` Optional object/member presence rules lack direct tests — add incomplete provenance and explicit-null optional-field cases while retaining acceptance of omitted optional evidence.
  - `[medium]` `[patch]` Remaining sequential rejection assertions share a result — unlike the previously fixed loops, the unchanged optional-fields block still combined separate behaviors; split these into independently reported Ginkgo entries.
  - `[medium]` `[patch]` Decoder normalizes unpaired UTF-16 surrogate escapes — same demonstrated root cause as the blind finding; reject these wire representations before Go repairs them.
  - `[medium]` `[patch]` Populated process exit codes have no serialization coverage — add zero/nonzero pointer round trips and exact exit_code wire-key assertions, preserving absent status for partial execution.
  - `[false]` `[reject]` Passed job plus failed scenarios/cleanup violates cross-outcome consistency — carried: these are independent observations and the approved contract assigns the overall verdict to the downstream gate; a nonzero process exit can be an expected successful assertion.
  - `[medium]` `[patch]` Wire normalization diverges from evidence preservation — unpaired surrogate escapes reproduce the concrete divergence; fixed by the same pre-decode Unicode validation as the blind/edge-case findings.
  - `[false]` `[reject]` Future consumers may omit BindResult — carried: actual planner/runner/gate integration is explicitly a later story; this story supplies and tests the binding boundary and does not declare decoding to establish freshness.
  - `[false]` `[reject]` Free-form strings do not exclude secrets — carried: sanitization belongs to evidence producers; this package reads no environment or credentials and introduces no producing integration.
  - `[false]` `[reject]` Ordinary internal/e2e source is not test-only compilation — carried: test-support packages must be importable by future test tooling, and no production package imports this package or acquires a test dependency.

## Design Notes

### V1 wire contract and API

Use exported Go structs and constants in package `internal/e2e`; JSON keys below are exact snake_case. All listed fields are required unless stated optional; optional fields are omitted when absent, never null. If an optional object is present, validate all of its required members; missing and null required members are rejected even when their Go zero values could otherwise mask omission. Arrays are non-null (including empty arrays); strings required to be nonempty must contain non-whitespace. Version is integer `1`; reject all others. Reject unknown enum values, fields and duplicate object keys. App identity uses the catalogue basename syntax `^[a-z][a-z0-9_-]{0,62}$`, excluding the reserved names in `tree.go:16`; this does not assert inventory membership. Validate sorted unique `selected_apps` lexically by bytes; do not sort or deduplicate inputs silently.

- `Invocation`: `kind` (`ci` or `local`), `run_id` and positive integer `attempt` for CI, or `nonce` for local; reject fields belonging to the other kind. `run_id` is a nonempty opaque string. The caller obtains a unique CI run ID/attempt or generates a fresh cryptographically random 128-bit local nonce encoded as exactly 32 lowercase hexadecimal characters; validation enforces this nonce format. The contract does not read environment variables.
- `Candidate`: `revision` (nonempty checkout revision, preserving the full canonical identifier obtained from version control), `content_sha256` (64 lowercase hex, hash of actual candidate content including local modifications). Actual content hashing and build identity acquisition belong to story 2.
- `Outcome`: `status` (`passed`, `failed`, `cancelled`, `skipped`, `not_run`), `diagnostics` array. Non-passed states require at least one diagnostic; passed may retain diagnostics. A diagnostic has `kind` (`selection`, `inventory`, `validation`, `compilation`, `build`, `pull`, `fixture_build`, `readiness`, `assertion`, `cleanup`, `execution`, `cancellation`, `other`), nonempty `message`, and optional `details` string. These are sanitized by the producing consumer.
- `Plan`: `version`, `invocation`, `candidate`, `selection` object, `selected_apps`, `prerequisites`, `plan_id`. `selection` has `kind` (`affected`, `all`, `fallback_all`, `manual_app`, `manual_all`, `empty`) and nonempty `reason`; optional `base_revision`, `head_revision` and `requested_app` are nonempty when present. `manual_app` requires `requested_app` and exactly that one selected app; all other kinds forbid it. `empty` requires zero selected apps and successful inventory and validation prerequisites; other kinds require at least one app. This represents a failed planning attempt with nonempty intended selection and failing prerequisites; a failure before a meaningful plan exists is reported by the later gate as a missing/failed planning job, not manufactured as an empty plan. `prerequisites` has exactly `discovery`, `inventory`, `validation`, `compilation`, `build`, each an `Outcome`; non-success is representable. The later planner owns the truth and ordering of these outcomes.
- `AppResult`: `version`, `plan_id`, `invocation`, `candidate`, `app`, `job` (Outcome), `scenarios` array, `cleanup` (Outcome), `diagnostics` array, `processes` array, `fixtures` array, `app_images` array, `platform`, and optional `provenance`. A scenario has nonempty `name`, `app`, `status` (`passed`, `failed`, `cancelled`, `skipped`, `pending`, `focused`) and `diagnostics`; its app must equal the report app, and non-passed status requires a diagnostic. Preserve multiple attempts as separate entries; never collapse a failure into a later pass. A process has `argv` array of strings, `stdout`, `stderr`, and optional integer `exit_code` (absent if no exit status was obtained); stdout/stderr may be empty. A fixture has nonempty `name`, `logs` string and `images` array. Each image in either `app_images` or a fixture’s `images` has nonempty `declared` and optional nonempty `resolved` strings. `app_images` describes only the candidate app image; fixture image identities occur only within their owning fixture. Missing `resolved` represents an image not yet resolved or a failed acquisition; the corresponding outcome and diagnostics describe failure. An empty image array represents acquisition not yet attempted or no image applicable. `platform` has `os`, `arch`, `docker_version` strings, each possibly empty if unavailable. Optional `provenance`, if present, contains optional `build` and `generation` objects and must contain at least one. `build` requires `binary_sha256` (64 lowercase hex, hash of the actual built launcher binary). `generation` requires `commit` (40 lowercase hex) and `archive_sha256` (64 lowercase hex), matching the activated `update.Generation` identities. Omit the object not yet available on partial failure; do not infer or fabricate identities. Provenance is execution evidence, not part of the sealed plan or source `Candidate`, and binding continues to compare the original candidate values. Presence alone does not establish success or integrity; story 2 acquires and verifies the actual identities and story 6 decides required success evidence. Empty arrays and unavailable details permit partial setup/cancellation evidence; job and cleanup outcomes describe why. Producers must redact secrets before recording streams, arguments, logs and diagnostics.

Expose `Validate()` for plan and report, `SealPlan(Plan) (Plan, error)`, `VerifyPlan(Plan) error`, `BindResult(Plan, AppResult) error`, and `EncodePlan`, `DecodePlan`, `EncodeResult`, `DecodeResult` using byte slices and errors. Plan `Validate` permits an empty ID before sealing, otherwise requires `sha256:` followed by 64 lowercase hex; report `Validate` always requires an ID in that format. `SealPlan` validates a copy, requires an empty `plan_id`, and hashes the compact `encoding/json` encoding of the entire plan with `plan_id` omitted; set `plan_id` to `sha256:` plus lowercase hex. Fixed struct field order and Go's JSON escaping define v1 canonical bytes; no maps, indentation or newline in hash input. `VerifyPlan` requires a nonempty ID, validates and recomputes it. Encode/decode verify sealed plans and structurally validate results; `BindResult` verifies the plan and report then compares complete invocation and candidate values, ID and membership. App-result serialization alone cannot verify a plan it has not received. Callers should retain the sealed value as immutable; mutation is detected on verification. Neither binding nor individual validation compares a whole result set or decides whether outcomes pass.

## Verification

**Commands:**
- `go test ./internal/e2e` — all contract behavior tests pass offline.
- `go test ./...` — existing default suite remains offline and passes.
- `go run ./tools/catalogue-compat` — existing catalogue remains valid.

## Auto Run Result

Status: done
Checkpoint: User approved story 1's specification, then authorized the follow-up review before advancing to story 2 on 2026-11-13. Follow-up is complete; story 2 planning may proceed.

Branch: `feat/catalogue-e2e`
Documentation baseline: `73b5c724a8fbac9eb10b2f07eefa478eefcca2dd`

Planning used `gpt-6.1-terra` at medium effort; readiness review used
`gpt-6.1-sol` at medium effort. The review identified missing build/generation
provenance and ambiguous image ownership; both were resolved in the planned
contract. The orchestrator verified the ready-for-development criteria after
the repair. Implementation and review fixes used `gpt-6.1-terra` at medium effort;
all four implementation review layers used `gpt-6.1-sol` at medium effort.
The orchestrator model was unchanged. Three review layers ran concurrently;
the fourth started when capacity became available, before triage began.

### Implemented change

Added shared offline v1 JSON contracts for invocation/candidate identity, selection,
prerequisites, per-app outcomes and diagnostics. Plans are deterministically sealed
and verified; reports bind to the exact plan, invocation, candidate and selected app.
Failure/cancellation and partial provenance remain serializable; validity does not
declare gate success. Strict JSON decoding and UTF-8 validation reject malformed
evidence rather than silently repairing it.

### Files changed

- `internal/e2e/contract.go` — shared evidence types, structural/relational validation, sealing and binding.
- `internal/e2e/contract_json.go` — strict plan/report JSON encoding and decoding.
- `internal/e2e/contract_test.go` — 94 independently reported Ginkgo scenarios, including fixed wire examples.
- `internal/e2e/suite_test.go` — offline Ginkgo suite bootstrap.
- This story file — approved specification, implementation state and review/verification record.

### Review result

All four layers reported. The 14 findings were individually triaged above: eight
finding rows were fixed through seven patch entries (one shared UTF-8 root cause),
six were rejected with recorded evidence, and none were deferred. Patched entry
counts: high 0, medium 4, low 3. No intent gap or spec repair loop was required.

Initial review recommendation (superseded by the completed follow-up below): true, because the first pass patched at least two
medium entries. The specific remaining review risk is the recursive UTF-8 validation
and independent invocation-binding checks added after the initial independent reviews;
they passed regression tests and orchestrator inspection but have not received a fresh
independent follow-up pass. This is a review recommendation, not a failing check.

### Verification

- `go test -count=1 -v ./internal/e2e -args -ginkgo.v -ginkgo.no-color` — passed, 52/52 specs, zero failed/pending/skipped.
- `go test ./...` — passed; default tests remain offline.
- `go run ./tools/catalogue-compat` — passed; descriptors and cross-app resources valid.
- `git diff --check` — passed.

The orchestrator read the staged implementation diff and updated diff after review
fixes. Every I/O matrix row has a test that ran and passed: round trips and fixed
wire examples; changed attempts/nonces and independent invocation mismatches;
malformed JSON/identity/selection evidence; validated empty selection; unsuccessful
prerequisite/job/scenario/cleanup evidence; and tampered/unselected/mismatched binding.
Actual Docker execution, evidence production/redaction and aggregate gate policy
remain the explicitly separate downstream stories; no runtime support is claimed here.

### Completed follow-up review

All four fresh review layers used `gpt-6.1-sol` at medium effort. The 14 follow-up
findings are individually recorded above: ten rows resolved through eight patch
entries (three rows share the surrogate root cause), four carried rejections, no
deferrals. Patched entry counts: high 0, medium 3, low 5. `gpt-6.1-terra` at medium
effort applied the fixes. No spec repair loop or intent change was required.

The decoder now rejects unpaired surrogate escapes before Go can normalize them,
while retaining valid pairs and literal escape text. Diagnostic/image errors include
paths and indexes; shape error ordering is deterministic. New independent tests cover
optional/nested UTF-8, null and incomplete optional objects, populated zero/nonzero
exit codes, remaining independent rejection cases and a fixed escaped Unicode/hash
golden. The orchestrator additionally caught a masked surrogate test and required
report-stdout cases that assert the Unicode guard's own error, independently of
plan-ID or unknown-key rejection.

Verification after the final fix: the uncached contract suite passes all 94 specs;
`go test ./...`, `go run ./tools/catalogue-compat` and `git diff --check` pass.
The orchestrator inspected all incremental source/test changes and regenerated the
review diff. Every original matrix behavior remains covered, with no failed, pending
or skipped contract scenarios. The original UTF-8 and invocation-binding review risks
have received an independent follow-up pass and regression verification.

Follow-up review recommended: false. This is a follow-up pass with zero high patches;
the workflow defines it as converged regardless of the number of medium patches.
Runtime consumers, producer-side redaction and real-Docker verification remain the
separate downstream stories. No unresolved finding remains in this story.
