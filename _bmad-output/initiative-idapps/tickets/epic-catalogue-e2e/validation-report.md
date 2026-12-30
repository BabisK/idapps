# Catalogue e2e spec validation

Date: 2026-11-13. Verdict: **PASS — ready for implementation planning.**

Validated eight capabilities, three spec-authored companions and the adopted finalized architecture. No unresolved product-policy conflict or missing requirement blocks planning. This is a validation record, not a contract companion; `../../archive-v6/spec-catalogue-e2e/SPEC.md` remains the downstream entry point.

## Pass 1 — Coherence

| Spec Law | Verdict | Evidence |
| --- | --- | --- |
| 1. Intent and success | PASS | CAP-1 through CAP-8 each have an observable intent/success pair. |
| 2. What versus how | PASS | Intents describe contributor/maintainer outcomes; mechanics are in success criteria, constraints and companions. |
| 3. Decision-bending constraints | PASS | Go/Ginkgo/Gomega, initial Linux amd64 execution, offline default tests, declarative descriptors, resource preservation and local fixture services rule out incompatible approaches. |
| 4. Explicit non-goals | PASS | Cross-app integration, additional platform proof, contributor-environment management and changes to app semantics are excluded. |
| 5. Concrete success | PASS | All 22 apps, candidate environment/image changes, independent upgrade proposals, failing operations, safe teardown and app-only execution have demonstrable outcomes. |
| 6. Stable unique IDs | PASS | Eight unique IDs retain their recorded meaning; superseded selection/isolation mechanics do not renumber capabilities. |
| 8. Lean contract | PASS | Kernel holds the outcomes and boundaries; scenario, selection, grouping and architectural detail lives in named companions. |

The kernel and companions agree with the latest canonical decisions: one generic matrix template creates one fresh CI VM per selected app; contributors own local execution environments; apps own independent fixtures without descriptor dependencies or transitive selection. Earlier memlog entries requiring local disposable-host provisioning and reverse dependencies are superseded history.

The adopted architecture preserves additional implementation obligations: bind fixture/launcher/cleanup operations to one selected local Docker endpoint; record candidate content including uncommitted changes; share versioned plan/result types; scope reports to a unique invocation/attempt; require exact planned/reported app equality and fresh complete rerun results. These are discoverable through the existing architecture companion link and need no duplicate kernel text.

## Pass 2 — Preservation

| Live requirement | Contract location |
| --- | --- |
| Contributor-authored functional coverage for every current/new app; no help/version-only acceptance | CAP-1; `test-contract.md`, Coverage and authoring |
| Exact checkout catalogue and built launcher, retaining image/runtime settings | CAP-2; `test-contract.md`, Launcher boundary; architecture AD-4 |
| Generic container fixtures, bounded readiness and independent pinned inputs | CAP-3; `test-contract.md`, Dependency containers; architecture AD-3/AD-5 |
| AWS Emulator stateful operations, isolated credentials/CA, trusted TLS and disabled telemetry | `test-contract.md`, Required reference scenarios |
| Seeded PostgreSQL query and nonzero SQL-error result through catalogue psql | CAP-3; `test-contract.md`, Required reference scenarios |
| PR/push selection for any app-entry/suite/fixture change, unions and rename/deletion handling | CAP-4; `ci-contract.md`, Trigger and selection |
| Shared-input/uncertain-diff full selection, independent apps and automatic matrix discovery | CAP-4; `ci-contract.md`; architecture AD-1/AD-3 |
| CI-only environment setup, temporary state, collision refusal and precise bounded cleanup | CAP-5; `test-contract.md`, Isolation and teardown; architecture AD-2/AD-5 |
| Same local/CI harness, uncached runs, distinct diagnostics and fail-closed aggregate | CAP-6; `test-contract.md`, Results and acceptance evidence; `ci-contract.md`, Required lane; architecture AD-6 |
| Independent Renovate proposals, proven shared reference/transition equality and conservative fallback | CAP-7; `ci-contract.md`, Independent Renovate proposals; architecture AD-8 |
| Exact package plus inherited app label; no unrelated scenarios or suite setup | CAP-8; `test-contract.md`, App labels and scoped execution; architecture AD-7 |
| Preserve current catalogue acceptance, end-user runtime dependencies and remaining native support obligations | Constraints; `stack.md`, Brownfield boundaries |

Wrapper-only content: skill invocation ceremony and historical toolchain deliberation do not add product scope. No live product claim was dropped. Architecture review reports are process evidence, not additional companions.

## Implementation verification to schedule

These are existing obligations, not unanswered policy questions:

- Before pipeline consumers: define shared plan/result encoding and helper APIs under architecture AD-6.
- Before accepting the AWS suite: verify a reproducible version/checksum and pinned container build, including CLI endpoint/CA paths and supported stateful operations. The kernel's remaining open item belongs to this implementation verification.
- Before accepting each app: author meaningful scenarios and pin independent fixture inputs. Complete all 22 before feature acceptance.
- Before enabling required CI: measure readiness/execution/cleanup budgets, concurrency and diagnostic retention; establish the actual scheduled Renovate runtime and validate proposal boundaries against it.
- Before claiming merge blocking or feature acceptance: verify the required branch check, execute all-app and failure/selection/cleanup cases, and record evidence in `docs/verification.md`.

Retained assumptions: the proposed test-only directory layout, all-22-app acceptance scope, and catalogue-only Renovate changes preserving Go/Actions grouping and schedule. None needs a new product decision to start planning.

## Verification performed

Structural checks passed: five required kernel fields; eight unique intent/success pairs; four resolving companion links; no diagrams in the kernel; exact agreement between the documented inventory and 22 checked-out descriptors; valid descriptor JSON; the documented postgres/psql/pg_dump shared-image example; all capabilities represented in the architecture; no trailing whitespace in the contract files. No `../../archive-v6/spec-catalogue-e2e/stories.yaml` exists to reconcile.

Brownfield inspection confirmed strict catalogue paths, the existing integration activation seams, repository test dependencies, descriptor runtime settings, current catalogue-wide Renovate grouping and separate validator/bot configuration. The existing Redis integration rewrites resources and trims its catalogue; only its activation mechanics are reusable, because the new contract explicitly requires unchanged candidate definitions.

Primary-source checks support the proposed mechanics: [Ginkgo](https://onsi.github.io/ginkgo/) documents inherited labels and failure on empty selection; [GitHub Actions](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations) documents dynamic matrices; [Renovate](https://docs.renovatebot.com/configuration-options/) documents grouping and branch separation. [AWS's container guide](https://docs.aws.amazon.com/emulator/latest/userguide/getting-started-docker.html) still requires building an image from its Linux package and describes generated credentials/certificates; it does not establish the reproducible package pin deferred by this spec.

Validation only: the existing kernel, companions and adopted architecture remain unchanged because they match the live decisions. No Go/Docker suite, Renovate proposal run or branch-rule inspection was performed; no runtime or merge-blocking pass is claimed.
