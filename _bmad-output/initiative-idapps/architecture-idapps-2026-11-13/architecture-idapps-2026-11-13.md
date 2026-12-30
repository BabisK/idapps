---
name: catalogue-e2e
type: architecture-spine
title: Architecture Spine — Catalogue e2e
purpose: build-substrate
altitude: feature
paradigm: pipes-and-filters
scope: Independent catalogue app verification and Renovate image-update CI
status: final
created: 2026-11-13
updated: 2026-11-13
binds: [CAP-1, CAP-2, CAP-3, CAP-4, CAP-5, CAP-6, CAP-7, CAP-8]
sources:
  - ../../../specs/spec-catalogue-e2e/SPEC.md
  - ../../../specs/spec-catalogue-e2e/stack.md
  - ../../../specs/spec-catalogue-e2e/test-contract.md
  - ../../../specs/spec-catalogue-e2e/ci-contract.md
  - ../../../../AGENTS.md
companions: []
---

# Architecture Spine — Catalogue e2e

## Design Paradigm

**Pipes and filters:** discover/validate/select → independent app executions → aggregate gate. Contributor suites extend the execution stage; shared test support owns common mechanics and boundary contracts. Production catalogue and launcher behavior remain authoritative.

```mermaid
flowchart LR
    checkout["Candidate checkout + event diff"] --> planner["Discover / validate / select"]
    planner --> plan["Immutable execution plan"]
    plan --> template["One app-job template"]
    template --> appA["Fresh VM: selected app A"]
    template --> appB["Fresh VM: selected app B"]
    appA --> results["App-keyed results + diagnostics"]
    appB --> results
    plan --> gate["Required catalogue-e2e gate"]
    results --> gate
```

## Invariants & Rules

### AD-1 — Catalogue-driven job expansion [ADOPTED]

- **Binds:** CAP-1, CAP-4, CAP-5, CAP-8; discovery, selection, workflow template.
- **Prevents:** Per-app workflow maintenance, stale app lists and competing fixed ports/resources.
- **Rule:** Discover app identities from the validated catalogue. One generic app-execution job template expands a dynamic matrix into one fresh GitHub-hosted Linux amd64 VM job per selected app. Derive package and label from app identity. Adding an app with its conforming suite requires no workflow edit or central app-specific harness implementation. Full selection expands all current apps; affected selection expands exactly their union. Disable matrix fail-fast.

### AD-2 — Execution-environment ownership [ADOPTED]

- **Binds:** CAP-5, CAP-6; CI, harness and contributor documentation.
- **Prevents:** Local host/VM provisioning becoming a repository responsibility.
- **Rule:** Repository-owned execution-environment setup is limited to CI. Contributors independently arrange their machines/environments. Provide test commands and prerequisites without local host/VM provisioning or lifecycle machinery. Shared test support still owns temporary launcher/user state and scenario fixture mechanics. CI uses disposable PR VMs without repository/service secrets or persistent privileged infrastructure; contributor checkout code runs through ordinary PR execution, never privileged `pull_request_target` execution. Local environments are never assumed disposable.

### AD-3 — Independent app verification [ADOPTED]

- **Binds:** CAP-3, CAP-4, CAP-8; fixtures and change selection.
- **Prevents:** Cross-app integration promises and transitive test fan-out.
- **Rule:** Each app suite owns its independently pinned fixtures and inputs; it does not consume another app descriptor or execute another app suite. No cross-app dependency declarations, registry or graph. Any byte change under an app descriptor or test directory selects that surviving app, regardless of JSON field or actor. Union multiple app changes. Shared catalogue/runtime/harness/fixture-support/module/selector/Renovate/workflow changes select all; unavailable or uncertain diff information selects all. Compare complete PR merge-base/head or push before/after changes, inspecting both rename paths. Deletions validate absence of orphan suites without selecting an absent app; renames select the surviving identity. Validated unrelated-documentation or deletion-only changes may select none. Shared-image PRs test each changed app independently.

### AD-4 — Candidate catalogue and launcher authority [ADOPTED]

- **Binds:** CAP-2; preparation, invocation and provenance.
- **Prevents:** Testing published definitions, substituted images or reconstructed Docker commands.
- **Rule:** Build the launcher from the candidate checkout. Shared test support validates and activates that checkout's exact catalogue through existing archive/store/lock seams in temporary user state. Retain all candidate image/runtime settings and resource identities; never fetch published `main`, rewrite descriptors, trim the catalogue or add production test hooks. App assertions invoke the built launcher with argv arrays, explicit working directory/environment and controllable stdin; capture stdout, stderr and status separately. Record checkout revision, actual candidate content hash, build identity, generation and resolved image identities; local uncommitted inputs must affect recorded content identity. Fixture setup/probing may use Docker APIs or protocol clients.

### AD-5 — Fixture and resource lifecycle [ADOPTED]

- **Binds:** CAP-3, CAP-5, CAP-6; fixture helpers, launcher subprocesses and cleanup.
- **Prevents:** Personal-data mounts, foreign-resource cleanup, readiness races and partial-setup leaks.
- **Rule:** App packages own scenario/fixture inputs; generic helpers own container acquisition/build/seed/readiness/log/cleanup mechanics, using the existing Docker SDK by default. No import-time fixture or Docker side effects. Resolve one local Docker endpoint through launcher selection rules before isolating configuration; explicitly bind fixture clients, launcher subprocesses and cleanup to that endpoint, clearing conflicting context selection. Use temporary home/work/state/config/cache/data paths and fixture-only credentials. Fixtures use local development services, requiring no real AWS account, personal credentials or paid external service. Preserve app descriptor ports/names/networking; refuse collisions. Fixture endpoints must be reachable from the unchanged app network mode. Use bounded observable readiness. Track exact created resource identities, ownership and engine identity as resources are acquired; never adopt foreign resources, prune globally or delete by prefix alone. Capture diagnostics before bounded cleanup under a fresh context, including partial setup, failure and cancellation. Cleanup failures fail the app result. CI VM disposal covers abrupt runner termination; local environment lifecycle belongs to the contributor.

### AD-6 — Single plan and result contract

- **Binds:** CAP-1, CAP-4, CAP-6, CAP-8; planner, job template, app runner and gate.
- **Prevents:** Missing executions passing, stale candidate evidence and incompatible report shapes.
- **Rule:** Shared test-only Go support owns versioned JSON plan/result types, validation and serialization. Planner alone produces an immutable plan containing candidate identity, a sorted unique selected app set and selection basis. Scope its identity, artifacts and collection to a unique invocation: CI run ID plus attempt, or a local run nonce. A rerun is a new invocation requiring fresh complete results; incomplete partial reruns cannot inherit earlier successes. Jobs consume that plan without reselection; each emits an app-keyed result bound to the same plan/candidate. The aggregate gate requires successful discovery/validation/compilation/build, exact equality of planned and reported app sets, unique complete results, successful app jobs, nonempty required scenario execution and successful cleanup. Missing/duplicate/mismatched reports, required skips, focus/pending cases, cancellation or failures cannot pass. Only an explicitly validated empty plan may succeed without app execution. Use distinct per-app artifacts, avoiding colliding matrix job outputs. Retain per-app outcomes and diagnostics even when other apps fail, including separate process streams/status, fixture logs, image identities and OS/architecture/Docker versions without personal secrets. Distinguish pull, fixture-build, readiness, assertion and cleanup failures; retries cannot conceal a required failure. Install and verify `catalogue-e2e` as a required branch-rule check before claiming merge blocking.

### AD-7 — Test extension and dependency direction [ADOPTED]

- **Binds:** CAP-1, CAP-3, CAP-6, CAP-8; contributor suites and shared support.
- **Prevents:** Test hooks altering catalogue acceptance, unrelated fixtures starting and end-user test dependencies.
- **Rule:** Production packages never depend on e2e support. App suites depend on generic test helpers; shared test support depends on existing production validation/storage/runtime seams and cannot import app suites. Keep suites, seed data and fixture Dockerfiles outside `catalogue/`. Catalogue basename is the only app key: package `e2e/catalogue/<app>` and top-level inherited Ginkgo label `app:<app>` must agree. Every scenario inherits exactly one matching app identity; reject missing, unknown, conflicting or package-mismatched app labels. Select both package and exact label. Validate every app's nonempty suite and reject orphan/missing/mismatched coverage before Docker execution; inventory/compilation do not execute fixtures. Default Go tests stay offline. Explicit e2e bypasses test caching and fails unavailable prerequisites. Each app performs functional work beyond help/version; services also exercise start/stop and persistence where applicable. The same scoped harness serves CI and contributor commands.

```mermaid
flowchart TD
    suites["Independent app test packages"] --> helpers["Generic fixture + launcher helpers"]
    runner["Generic app runner"] --> contracts["Shared plan/result contract"]
    planner["Planner / gate"] --> contracts
    suites --> contracts
    helpers --> contracts
    helpers --> production["Existing catalogue / storage / update / engine packages"]
    planner --> validation["Existing catalogue validation"]
    helpers --> sdk["Docker Engine Go SDK"]
```

Arrows permit imports. Planning and aggregation must not start fixtures; production packages never import test support or app suites.

### AD-8 — Independent image-update proposals [ADOPTED]

- **Binds:** CAP-7; Renovate extraction/proposals and app selection.
- **Prevents:** Unrelated upgrades sharing a PR, guessed image relationships and validator/bot drift.
- **Rule:** Replace catalogue-wide grouping with independent image-transition proposals. Occurrences may share a PR only with proven normalized registry/repository identity, exact current tag and digest presence/value, and identical proposed target transition. Unknown/conflicting identity or an unenforceable grouping boundary yields separate app proposals. Never infer from app names, mirrors or repository basenames, or rewrite pins to force equality. Verify actual extraction/proposal boundaries against the same Renovate runtime used by the scheduled bot; config schema validation alone is insufficient. Preserve existing Go/Actions grouping and schedule. A shared-image PR provides independent app results, not a cross-app compatibility guarantee.

## Stack Seed

Repository pins observed 2026-11-13; the code owns subsequent versions. These are inherited versions, not latest-version claims. Ginkgo/Gomega and Docker SDK fit were checked against [Ginkgo documentation](https://onsi.github.io/ginkgo/) and [Docker's SDK guidance](https://docs.docker.com/reference/api/engine/sdk/); dynamic matrices against [GitHub's job-matrix documentation](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations).

| Name | Version |
| --- | --- |
| Go | 1.26.8 |
| Ginkgo | v2.34.0 |
| Gomega | v1.44.0 |
| Existing Docker Go SDK (`github.com/docker/docker`) | v28.5.2+incompatible |
| Hosted Linux CI runner | Ubuntu 26.04 amd64 (`ubuntu-26.04`) |

## Structural Seed

```text
e2e/catalogue/<app>/
  app_test.go          # independent behaviors and app label
  suite_test.go        # Ginkgo bootstrap
  testdata/            # optional app-owned seed/build/fixture inputs
internal/e2e/          # shared contracts, planning/gate and generic execution helpers
.github/workflows/    # discovery/plan, one matrix job definition, aggregate check
```

No cross-app dependency manifests and no contributor-environment provisioner. Helper file layout and command entry points remain implementation-owned.

## Capability → Architecture Map

| Capability | Lives in | Governed by |
| --- | --- | --- |
| CAP-1: contributor coverage | App packages, inventory validator | AD-1, AD-6, AD-7 |
| CAP-2: candidate execution | Shared activation/invocation helpers | AD-4, AD-7 |
| CAP-3: scenario fixtures | Independent app packages, generic helpers | AD-3, AD-5, AD-7 |
| CAP-4: affected CI | Planner, parameterized workflow | AD-1, AD-3, AD-6 |
| CAP-5: resource preservation | CI VM, temporary state, cleanup | AD-1, AD-2, AD-5 |
| CAP-6: reproducibility and results | Shared runner, reports, aggregate check | AD-2, AD-4, AD-5, AD-6 |
| CAP-7: independent upgrades | Renovate extraction/proposal checks | AD-3, AD-8 |
| CAP-8: app-only execution | Inventory, planner, scoped suite invocation | AD-1, AD-3, AD-6, AD-7 |

## Deferred

- **Before implementing pipeline consumers:** shared contract owner fixes concrete JSON fields/encoding and helper APIs under AD-6; downstream consumers reuse those definitions.
- **Before accepting each suite:** contributors author meaningful scenarios and pin independent fixture inputs. AWS Emulator package/checksum and reproducible container-build fit require implementation verification; retain fixture CA trust, isolated generated credentials and disabled telemetry. `psql` must assert exact seeded SQL results and nonzero SQL-error status.
- **Before enabling required CI:** measure readiness/execution/cleanup budgets, matrix concurrency and diagnostic retention; preserve bounded execution and complete independent reporting. Establish the actual scheduled Renovate runtime and align proposal validation with it; current action and validator pins alone do not prove alignment.
- **Before declaring acceptance:** execute all 22 current app suites, failure/cleanup/selection cases and real Renovate proposal cases from the source companions; verify required-check configuration and update `docs/verification.md`. This spine claims no executed Docker compatibility coverage or configured branch rules.
- **Outside this feature:** contributor host/VM lifecycle, cross-app integration, additional platform verification, production deployments and unrelated launcher/SDK migrations.
