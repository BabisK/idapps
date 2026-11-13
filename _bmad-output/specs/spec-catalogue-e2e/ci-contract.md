# Change selection and CI contract

## Trigger and selection

Execute on pull-request creation/updates and branch pushes, independent of author, including Renovate. Provide manual one-app and full-catalogue runs. Compare the PR merge-base to its head; compare push before/after revisions. Include the full multi-commit change set, not just the last commit. Missing, invalid or unavailable comparison revisions fall back to all current apps.

| Changed input | Required execution |
| --- | --- |
| Any file beneath `catalogue/<app>/`, including any byte-level `app.json` change | That surviving app only; no filtering by JSON key or semantic difference. Invalid entries still fail validation. |
| Added environment variable, changed argument/mount/user/network/port, image tag-only or digest-only Renovate update | Same affected-app rule. |
| `e2e/catalogue/<app>/` suite, fixture data or fixture build input | That surviving app only. Each suite owns its fixtures independently of other catalogue apps. |
| Shared catalogue metadata/schema, launcher/runtime sources, `go.mod`/`go.sum`, shared harness or fixture support, selector, Renovate configuration/extraction or relevant workflow | All current apps. |
| Added app | Validate and require its suite, then run it. |
| Deleted app | Validate removal and absence of orphan coverage; do not execute the absent app or select other apps solely because of its deletion. |
| Renamed app or suite | Inspect both old and new paths; validate inventory correspondence and run the surviving app. |
| Only unrelated documentation | Inventory validation may produce an explicit successful no-app result. |

Take the union across all changed paths. Do not require a repository workflow edit for each new app. The workflow's event/path configuration must not prevent shared-input changes or Renovate PRs from reaching selection.

Each selected app executes only its own package and exact `app:<name>` label. An app-only edit must not execute the whole catalogue. Apps are independent: no dependency declarations, cross-app integration guarantee or reverse-dependency expansion is required. Fixtures do not select another app suite. Shared image PRs select each changed app independently. Full execution is limited to explicit all-app requests, shared inputs and conservative fallback when selection is uncertain.

Discover the app inventory from the validated catalogue and generate a dynamic matrix for the selected set. Define exactly one generic app-execution job template, instantiated as one fresh hosted Linux amd64 VM job per selected app. Derive package and label parameters from the validated app identity. Do not maintain per-app workflow job definitions or a second handwritten app list; adding an app and its conforming suite must automatically include it. A full run expands all current apps; an affected-app run expands only the selected union.

## Independent Renovate proposals

Replace the current `catalogue images` group in `renovate.json` so unrelated catalogue image version/digest updates are proposed in separate PRs. Each PR must run all changed apps independently, with a required `catalogue-e2e` outcome. Preserve current Go module/GitHub Actions grouping and scheduling unless separately requested.

Combine multiple descriptor occurrences in one image-update PR only when parsed descriptor values establish the same image reference and proposed update:

- The same registry/repository identity, using documented Docker reference normalization only.
- The same exact current tag and digest presence/value; absent and present digest pins are different identities.
- The same proposed target tag/digest transition.

Do not infer sameness from app names, similar version strings, matching repository basenames, mirrors or assumed compatibility. Conflicting pins, distinct current tags/targets, unknown identity or an inability to enforce the boundary in Renovate produce separate app PRs. Never rewrite/drop pins to manufacture a match. Equality here establishes the same declared reference, not immutable bytes for mutable tags; e2e results still record resolved image identities.

For example, the checked descriptors for `postgres`, `psql` and `pg_dump` all declare repository `postgres`, tag `15.1-alpine3.16` and no digest, so an identical proposed transition can be combined without guessing. Names are illustrative; derive grouping from descriptor values on each run. Independent proposals do not require replaying every intermediate upstream release.

Validate the changed config against the Renovate version used by repository CI and exercise extraction and proposal/branch construction with representative fixture updates. Two unrelated image upgrades must produce separate proposals. Verify that identical references/transitions may share a PR; same-tag/different-repository cases, different current tags/digest pins, different target transitions and ambiguous identities stay separate. Every changed app receives its own scoped test execution. Schema validation alone does not establish PR boundaries. [Renovate grouping and branch configuration reference](https://docs.renovatebot.com/configuration-options/).

## Required lane

Run catalogue inventory/semantic validation and suite compilation before real-engine execution. Initially execute on Linux amd64 in disposable Docker/host environments described in `test-contract.md`. Permit provisioning app/fixture images in this lane; default offline tests and existing native checks retain their behavior.

Provide a stable aggregate check named `catalogue-e2e`. It succeeds only after successful selection/validation/build and successful results for every selected app. Missing results, unexpectedly empty suites, selected job skips/cancellation and execution failures cannot satisfy it. An explicit validated empty selection may succeed. Disable matrix fail-fast so unrelated selected apps report their results.

Run contributor code on disposable PR runners without repository/service secrets or persistent privileged infrastructure. Use ordinary PR execution; do not run untrusted checkout code in a privileged `pull_request_target` context. Retain per-app results and failure diagnostics even if another app fails.

Make the aggregate check required by the repository branch ruleset. If rules are not repository-managed, document that administrative setup and its verified state; a workflow alone does not establish merge blocking.

## Selector and gate acceptance

Verify selection for each descriptor field category, environment-variable addition, tag-only/digest-only image updates, suite/fixture changes, shared full reruns including Renovate configuration, app independence, additions/deletions/renames, multi-commit PRs/pushes, unavailable-base fallback and empty selection. Verify aggregate failure for selector/build/inventory failure, a missing selected result and a failed app; verify a validated no-app change succeeds.

Verify a newly added app with a conforming suite appears in the generated matrix and executes through the existing job template without a workflow edit. Verify every selected app gets a distinct VM job and the aggregate checks exactly the planned app set.

Verify a `postgres`-only descriptor or suite change selects no `psql` or `pg_dump` suite; an identical shared-image update that edits all three descriptors selects all three independently. Fixture setup never consumes another catalogue app definition or invokes its suite.

Demonstrate a descriptor-only Renovate-style image update executes the app suite against the checkout generation and resolved candidate image. Demonstrate a broken app operation fails the stable check with diagnostics. No claim of runtime support for other architectures or operating systems follows from this Linux amd64 lane.
