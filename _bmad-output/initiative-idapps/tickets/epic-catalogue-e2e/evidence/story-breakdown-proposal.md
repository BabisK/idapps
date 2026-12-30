# Catalogue e2e implementation story proposal

Date: 2026-11-13. Accepted by the user, including execution order, checkpoints and empty dispatch notes; rendered to `../../../archive-v6/spec-catalogue-e2e/stories.yaml`. This is the retained proposal and acceptance record, not a contract companion or an executable dispatch file.

Authority: `../../../archive-v6/spec-catalogue-e2e/SPEC.md`, `../stack.md`, `../test-contract.md`, `../ci-contract.md`, and the finalized `../../../architecture-idapps-2026-11-13/architecture-idapps-2026-11-13.md`. Existing capability IDs and architecture decisions are preserved. No implementation or runtime verification is claimed.

Execution follows the numbered order below. Prerequisites identify direct dependencies; stories for separate apps remain independent even when listed consecutively. The coverage validator can be implemented and tested before all suites exist, but its complete-inventory gate must not be enabled with exclusions or placeholders to accommodate the rollout.

## Proposed stories

Descriptions below become the dispatch descriptions, with a maximum of two sentences each. CAP references point into `../../../archive-v6/spec-catalogue-e2e/SPEC.md`; AD references point into the finalized architecture.

| ID | Title | Description | Prerequisites |
| --- | --- | --- | --- |
| 1 | Define versioned execution plan and result contracts | Establish shared test-only Go plan/result types, validation and serialization for CAP-1/4/6/8 under AD-6, including candidate identity, selection basis, sorted unique app sets, prerequisite outcomes, scenario/cleanup outcomes and failure diagnostics. Bind plans and results to a unique CI run/attempt or local nonce so fresh reruns cannot inherit stale success. | None |
| 2 | Activate and invoke the exact checkout candidate | Implement CAP-2 candidate validation/activation through existing archive/store/lock seams and built-launcher subprocess invocation under AD-4, using temporary user paths, argv/stdin/environment/workdir and separate output/status capture. Preserve the complete catalogue and all descriptor settings while recording revision, uncommitted content identity, build identity, generation and resolved app image identity. | 1 |
| 3 | Provide safe generic fixture and resource lifecycle helpers | Implement CAP-3/5/6 under AD-5: resolve one local Docker endpoint before configuration isolation, bind fixtures/launcher/cleanup to it, provision pinned generic fixtures with reachable endpoints and bounded readiness, and track exact acquired resources and engine identity. Refuse collisions and foreign-resource adoption, collect diagnostics before fresh-context bounded teardown after partial setup/failure/cancellation, and fail cleanup errors without managing contributor hosts. | 1, 2 |
| 4 | Validate catalogue coverage and exact app labels offline | Implement CAP-1/8 inventory and suite discovery under AD-7, deriving app identities from validated descriptors and requiring matching packages plus exactly one inherited app label on every scenario. Compile all suites and reject missing/orphan/empty/mislabeled/focused/pending required coverage before Docker execution, with no fixture side effects during discovery or ordinary Go tests. | 1 |
| 5 | Plan affected apps from complete changes | Implement CAP-4/8 planning under AD-1/3/6 for PR merge-base/head, push before/after and manual app/all requests, emitting the immutable shared plan. Cover any app-entry/suite/fixture byte change, unions, both rename paths, additions/deletions, shared-input full selection, uncertain-diff fallback and validated empty selection without dependency graphs or actor/key filtering. | 1, 4 |
| 6 | Run scoped suites and aggregate fresh complete results | Implement CAP-6/8 with the same opt-in uncached package-and-exact-label runner for contributors and CI, consuming the plan without reselection and emitting distinct app-keyed diagnostics under AD-6/7. Aggregate exact planned/reported app equality, prerequisite/job/scenario/cleanup success and fresh invocation identities, rejecting missing/duplicate/mismatched/stale reports, hidden failures, required skips or cancellation while allowing only validated empty plans. | 1, 2, 3, 4, 5 |
| 7 | Add the seeded psql reference suite | Fulfil CAP-1/2/3/8 and the `../test-contract.md` psql reference with independently pinned PostgreSQL fixtures, known schema/rows, exact noninteractive query results and nonzero SQL-error status through the candidate launcher. Demonstrate that psql-only execution starts no unrelated suite or fixtures and document the reusable contributor bootstrap and local command example. | 6 |
| 8 | Add the stateful AWS Emulator reference suite | Fulfil CAP-1/2/3/8 and the `../test-contract.md` AWS reference by verifying reproducible version/checksum and pinned container-build inputs, then invoking candidate AWS CLI create/read/delete operations against the ready local emulator. Use isolated generated credentials/config, reachable HTTPS and mounted CA paths with trusted TLS and telemetry disabled, and document the fixture/build example without real AWS services. | 6 |
| 9 | Add the postgres service suite | Cover CAP-1/2/5 for postgres with contributor-authored SQL behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Exercise the unchanged candidate descriptor through the shared harness and its own app label without consuming another app suite or descriptor. | 6 |
| 10 | Add the pg_dump command suite | Cover CAP-1/2/3 for pg_dump with meaningful dump-content or restore assertions against its independently pinned and seeded PostgreSQL fixture under `../test-contract.md`. Invoke the unchanged candidate launcher and assert relevant output/status with the exact app label. | 6 |
| 11 | Add the mysql-server service suite | Cover CAP-1/2/5 for mysql-server with contributor-authored SQL behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Exercise unchanged descriptor identities and settings through the shared harness without cross-app fixture coupling. | 6 |
| 12 | Add the mariadb-server service suite | Cover CAP-1/2/5 for mariadb-server with contributor-authored SQL behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Exercise unchanged descriptor identities and settings through the shared harness without cross-app fixture coupling. | 6 |
| 13 | Add the mysql command suite | Cover CAP-1/2/3 for mysql with observable query results and relevant exit status against its own pinned seeded database fixture under `../test-contract.md`. Invoke the candidate launcher with exact app scoping and no dependency on mysql-server or mariadb-server catalogue definitions. | 6 |
| 14 | Add the mysqldump command suite | Cover CAP-1/2/3 for mysqldump with meaningful dump-content or restore assertions against its own pinned seeded database fixture under `../test-contract.md`. Invoke the candidate launcher with exact app scoping and assert relevant output/status without importing another app's fixtures. | 6 |
| 15 | Add the redis service suite | Cover CAP-1/2/5 for redis with protocol operations, launcher start/stop and persistence where applicable under `../test-contract.md`. Use the shared harness with unchanged candidate resource names, ports, image and arguments rather than copying the older integration test's descriptor rewrites. | 6 |
| 16 | Add the redis-cli command suite | Cover CAP-1/2/3 for redis-cli with observable stateful operations against its own pinned Redis fixture under `../test-contract.md`. Invoke the candidate launcher and assert relevant output/status under its exact app label without selecting the redis suite. | 6 |
| 17 | Add the redis-stack service suite | Cover CAP-1/2/5 for redis-stack with meaningful product protocol/UI behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Exercise the unchanged candidate settings through the shared harness and report functional failures without substituting another app image. | 6 |
| 18 | Add the etcd service suite | Cover CAP-1/2/5 for etcd with stateful protocol behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Assert behavior supported by the unchanged candidate configuration rather than altering descriptor data paths or runtime settings for the test. | 6 |
| 19 | Add the etcdctl command suite | Cover CAP-1/2/3 for etcdctl with observable stateful operations against its own independently pinned etcd fixture under `../test-contract.md`. Invoke the candidate launcher and assert relevant output/status with exact app scoping, independent of the etcd catalogue descriptor. | 6 |
| 20 | Add the memcached service suite | Cover CAP-1/2/5 for memcached with protocol store/retrieve behavior and launcher start/stop under `../test-contract.md`. Exercise unchanged descriptor settings through the shared harness, with persistence checks only where applicable to the configured service. | 6 |
| 21 | Add the nats-server service suite | Cover CAP-1/2/5 for nats-server with messaging protocol behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Exercise the unchanged candidate settings and app label without assuming unconfigured persistence or borrowing the nats app suite. | 6 |
| 22 | Add the nats command suite | Cover CAP-1/2/3 for nats with observable messaging work against its own independently pinned server fixture under `../test-contract.md`. Invoke the candidate launcher and assert relevant output/status with exact app scoping, independent of the nats-server descriptor. | 6 |
| 23 | Add the pgadmin4 service suite | Cover CAP-1/2/3/5 for pgadmin4 with meaningful authenticated application/UI behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Own any pinned database fixture and seed inputs in this suite, retaining unchanged app settings and avoiding help/version or mere port-readiness acceptance. | 6 |
| 24 | Add the phpmyadmin service suite | Cover CAP-1/2/3/5 for phpmyadmin with meaningful application/UI behavior, launcher start/stop and persistence where applicable under `../test-contract.md`. Own any pinned database fixture and seed inputs in this suite, retaining unchanged app settings and avoiding help/version or mere port-readiness acceptance. | 6 |
| 25 | Add the go command suite | Cover CAP-1/2 for go with functional work on a temporary project through the candidate launcher, asserting generated output or executed results and relevant exit status under `../test-contract.md`. Exercise descriptor argv and mounted working-directory behavior with the exact app label and no personal files. | 6 |
| 26 | Add the helm command suite | Cover CAP-1/2 for helm with meaningful chart work and asserted output/status through the candidate launcher under `../test-contract.md`. Keep chart/config inputs suite-owned and isolated, exercising unchanged mounts/settings without requiring a personal cluster. | 6 |
| 27 | Add the helmfile command suite | Cover CAP-1/2/3 for helmfile with meaningful processing of suite-owned helmfile/chart inputs and asserted output/status through the candidate launcher under `../test-contract.md`. Own any pinned dependencies independently and use isolated configuration without requiring a personal cluster or executing the helm app suite. | 6 |
| 28 | Add the kubectl command suite | Cover CAP-1/2/3 for kubectl with meaningful Kubernetes object or API work and asserted output/status through the candidate launcher under `../test-contract.md`. Supply isolated kubeconfig and any independently pinned local API fixture needed by the chosen behavior, with no personal cluster or credentials. | 6 |
| 29 | Wire the dynamic per-app CI lane and stable gate | Fulfil CAP-4/5/6/8 and `../ci-contract.md` with PR/push/manual planning, prerequisite validation/build, one generic matrix job creating a fresh Linux amd64 VM per selected app, distinct invocation-scoped artifacts and the stable `catalogue-e2e` aggregate. Preserve offline/native checks, disable fail-fast, run without repository/service secrets, and verify exact app selection, missing/cancelled-result failure, empty-plan success, new-app discovery without workflow edits and measured timeout/concurrency/retention budgets. | 1–28 |
| 30 | Separate catalogue image proposals and verify Renovate behavior | Fulfil CAP-7 under AD-8 by replacing broad catalogue grouping, preserving Go/Actions grouping and schedule, and validating extraction/proposal boundaries with the actual scheduled Renovate runtime. Demonstrate unrelated transitions stay separate, shared proposals require proven normalized identity plus exact current pins and identical target transitions, uncertainty falls back to separate app proposals, and each changed app receives its own candidate e2e execution. | 29 |
| 31 | Complete acceptance evidence and required-check verification | Demonstrate all SPEC success signals and companion acceptance cases on Linux amd64, including all 22 suites, environment/image-only candidate changes, app independence/scoping, fresh complete reruns, injected failure/readiness/cleanup cases and foreign-resource preservation. Verify the required `catalogue-e2e` branch rule and merge blocking, finish contributor authoring/fixture/one-app/all-app guidance, reconcile narrowly superseded native-launcher verification statements and record actual evidence/gaps in `docs/verification.md` without claiming other platforms or prescribing contributor host provisioning. | 29, 30 |

## Proposed human checkpoints

`spec_checkpoint` means review the story spec before implementation. `done_checkpoint` means pause after completion before dispatching another story. The user accepted every value below; each is explicit in `../../../archive-v6/spec-catalogue-e2e/stories.yaml`.

The accepted pauses cover shared interfaces, resource ownership, both reference suites, complete app rollout, CI, Renovate and acceptance. Each story has an accepted empty `invoke_dev_with` string; contract requirements stay in the descriptions and referenced source documents rather than becoming dispatch notes.

| ID | spec_checkpoint | done_checkpoint | invoke_dev_with |
| --- | --- | --- | --- |
| 1 | true | true | empty |
| 2 | true | false | empty |
| 3 | true | true | empty |
| 4 | false | false | empty |
| 5 | false | false | empty |
| 6 | true | false | empty |
| 7 | false | true | empty |
| 8 | true | true | empty |
| 9 | false | false | empty |
| 10 | false | false | empty |
| 11 | false | false | empty |
| 12 | false | false | empty |
| 13 | false | false | empty |
| 14 | false | false | empty |
| 15 | false | false | empty |
| 16 | false | false | empty |
| 17 | false | false | empty |
| 18 | false | false | empty |
| 19 | false | false | empty |
| 20 | false | false | empty |
| 21 | false | false | empty |
| 22 | false | false | empty |
| 23 | false | false | empty |
| 24 | false | false | empty |
| 25 | false | false | empty |
| 26 | false | false | empty |
| 27 | false | false | empty |
| 28 | false | true | empty |
| 29 | true | true | empty |
| 30 | true | true | empty |
| 31 | false | true | empty |

The accepted stories and choices were appended individually to `.memlog.md` and rendered to the fixed sibling `../../../archive-v6/spec-catalogue-e2e/stories.yaml` for schema validation. Story IDs remain provisional until story spec files exist; none exists in this workspace.

## Coverage and ordering checks

| Requirement | Stories |
| --- | --- |
| CAP-1: every current/new app has meaningful coverage | 4, 7–28, 29, 31 |
| CAP-2: unchanged candidate and launcher authority | 2, 7–28, 31 |
| CAP-3: independent generic fixtures and both required references | 3, 7, 8, app stories needing fixtures |
| CAP-4: automatic complete-change selection and generic CI | 5, 29, 31 |
| CAP-5: temporary state, endpoint consistency, ownership and safe cleanup | 2, 3, 7–29, 31 |
| CAP-6: reproducibility, diagnostics, fresh results and required gate | 1, 2, 3, 6, 29, 31 |
| CAP-7: independent image proposals and real-runtime verification | 30, 31 |
| CAP-8: exact package/label scope and independent app execution | 4, 5, 6, 7–29, 31 |
| AD-1/2/3: generic CI, contributor ownership, independent apps | 3, 5, 7–29, 31 |
| AD-4/5: exact candidate, endpoint and resource lifecycle | 2, 3, 7–28, 31 |
| AD-6: shared contract before all pipeline consumers | 1 before 2–31; runner/gate integration in 6 |
| AD-7: extension direction, offline defaults and scoped coverage | 2, 3, 4, 6, 7–29, 31 |
| AD-8: conservative proposal grouping and runtime alignment | 30, 31 |

All 22 checked-out app identities have one proposed suite story each. No app is omitted, excluded, coupled to another app descriptor or assigned a separate workflow definition. Scenario examples guide implementation; contributor-authored behaviors remain authoritative within the existing contract. The AWS package/build pin, execution budgets and Renovate runtime alignment remain scheduled implementation verification, not claimed resolved facts.
