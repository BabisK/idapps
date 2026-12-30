---
type: epic
title: Contributor-authored catalogue e2e tests
parent: initiative-idapps
covers:
- R7
status: in-progress
sources:
- _bmad-output/initiative-idapps/archive-v6/spec-catalogue-e2e/SPEC.md
companions:
- _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/ci-contract.md
- _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/stack.md
- _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/evidence/story-breakdown-proposal.md
- _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/test-contract.md
- _bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/validation-report.md
- _bmad-output/initiative-idapps/architecture-idapps-2026-11-13/architecture-idapps-2026-11-13.md
---

# Contributor-authored catalogue e2e tests

## Description

Catalogue contributors and maintainers need evidence that each Docker-backed app still works after descriptor changes, including environment additions and automated image upgrades. Schema validation and fake-engine tests cannot establish that the actual image performs the intended operation with its configured arguments, mounts and dependencies.

## Outcome

All 22 current apps pass their contributor-authored functional suites on Linux amd64. An environment-variable edit and an image-only Renovate update each automatically execute the affected suite against the candidate definition; an intentionally broken operation fails the required check with diagnostics, while teardown leaves unrelated resources and files intact. Two unrelated available image upgrades produce separate Renovate proposals with independent e2e results. A `psql`-only run executes no `aws` or other app scenarios.

## Requirements

- R1 (CAP-1): **intent:** Contributors define the observable behaviors that establish their app works. - **success:** Every current and newly added app has a discoverable, nonempty suite with an app-specific functional assertion; missing, empty or entirely skipped coverage fails the gate. Contributor instructions cover authoring, fixtures and local execution as specified in `test-contract.md`.
- R2 (CAP-2): **intent:** Verify the candidate app through the same launcher behavior users exercise. - **success:** Tests invoke the built launcher against a validated generation from the checked-out descriptors, retaining its exact app image and runtime settings. A broken candidate fails even when the published catalogue works.
- R3 (CAP-3): **intent:** Contributors provide the dependency services and seeded state needed by their scenarios. - **success:** Tests can provision containerized dependencies, wait for readiness and seed state. The `aws` suite performs stateful operations against AWS Emulator; the `psql` suite queries known rows from PostgreSQL and detects SQL errors, following `test-contract.md`.
- R4 (CAP-4): **intent:** Automatically verify affected apps whenever their catalogue entries change. - **success:** Pull-request updates and branch pushes run suites for every affected surviving app, including variable and Renovate image changes and edits to its suite or fixtures. Apps are independent verification units, with no reverse-dependency selection. One parameterized CI job template expands into one fresh VM job per selected app; adding an app and its suite requires no workflow edit. Shared inputs run all suites; uncertain selection falls back to all. Selection cases are defined in `ci-contract.md`.
- R5 (CAP-5): **intent:** Exercise app lifecycles without damaging personal or concurrent resources. - **success:** Runs use temporary user state, preserve descriptor resource identities, refuse resource collisions and attempt bounded cleanup after success, partial setup, failure or cancellation; foreign resources remain untouched. CI provides a disposable VM per app. Contributors arrange their own suitable local execution environments.
- R6 (CAP-6): **intent:** Reproduce failures locally and obtain actionable CI results. - **success:** Documented one-app and all-app runs use the CI harness without reusing cached test results. Per-app outcomes include process output/status, image identities, fixture logs and platform metadata. A stable aggregate check fails on missing required execution or any selected failure.
- R7 (CAP-7): **intent:** Maintainers evaluate each catalogue image update independently. - **success:** Unrelated image version/digest updates produce separate Renovate PRs, replacing catalogue-wide grouping. Shared-image occurrences may share a PR only when descriptor identity and the proposed transition match exactly under the rules in `ci-contract.md`; uncertainty produces separate PRs. Each proposal runs every affected app suite, and a failing required result blocks its merge.
- R8 (CAP-8): **intent:** Contributors execute only the selected app's behaviors. - **success:** Every scenario carries its app identity; a one-app run executes that app's package and matching label, with no unrelated scenarios or fixture startup. Unknown/empty selections fail. Multiple affected apps each run their own scoped suite; full-catalogue selection follows CAP-4.

## Constraints

- Use Go, Ginkgo v2 and Gomega, following repository BDD and adjacent-test conventions. Test support must not add dependencies to end-user launcher operation.
- Initially require real-Docker execution on Linux amd64; report other platforms as unverified by this lane.
- Preserve user-owned files, containers and volumes. Catalogue updates must never change Docker resources; test cleanup must never prune or adopt foreign resources.
- Keep descriptors declarative and accepted by current launchers; do not add executable test hooks or extra files beneath `catalogue/`.
- Keep default unit/fake-engine tests offline. The separate e2e lane may provision images and fixtures; unavailable prerequisites fail an explicitly requested e2e run.
- This contract replaces the prior manual-only/cached-image restriction specifically for catalogue e2e verification; the remaining launcher behavior and platform obligations continue. See `stack.md`.
- Fixture dependencies must be local development services; no real AWS account, personal credentials or paid external service is required.

## Done when

All 22 current apps pass their contributor-authored functional suites on Linux amd64. An environment-variable edit and an image-only Renovate update each automatically execute the affected suite against the candidate definition; an intentionally broken operation fails the required check with diagnostics, while teardown leaves unrelated resources and files intact. Two unrelated available image upgrades produce separate Renovate proposals with independent e2e results. A `psql`-only run executes no `aws` or other app scenarios.

## Boundaries

- Changing app defaults or runtime descriptor semantics to accommodate tests.
- Production hardening or exhaustive testing of upstream products.
- Cross-app integration guarantees, dependency registries and transitive test selection. Each app owns independent test fixtures.
- Establishing native Windows, macOS or ARM64 Docker compatibility in this initial lane.
- Defining, provisioning or managing contributor execution environments; repository-owned execution-environment setup is limited to CI. Scenario dependency fixtures remain part of the tests.
- Implementing the harness, workflows or app suites during this specification run.

## References

- companion — `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/ci-contract.md`
- companion — `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/stack.md`
- companion — `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/evidence/story-breakdown-proposal.md`
- companion — `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/test-contract.md`
- companion — `_bmad-output/initiative-idapps/tickets/epic-catalogue-e2e/validation-report.md`
- companion — `_bmad-output/initiative-idapps/architecture-idapps-2026-11-13/architecture-idapps-2026-11-13.md`

## Notes

- Test-only packages live at `e2e/catalogue/<app>/`, with shared support in `internal/e2e`; this proposed layout avoids changing catalogue acceptance.
- Acceptance includes coverage for all 22 existing apps, rather than ending with only the AWS/PostgreSQL examples.
- Independent Renovate PRs apply to catalogue images; existing Go/GitHub Actions grouping and schedules remain. This does not require a PR for every intermediate upstream release.

- Confirm during implementation the exact reproducible AWS Emulator package version/checksum and image build fit for the CI runner; upstream publishes a build recipe rather than an official prebuilt image.
