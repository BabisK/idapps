# Adversarial architecture review

Reviewed `../architecture-idapps-2026-11-13.md` after source and brownfield reconciliation, against the current catalogue e2e spec and execution/CI companions.

**Verdict:** PASS after focused verification of the applied AD-6 fix. No remaining blocker or critical/high architectural gap found. Independent app verification, a single catalogue-driven job template, and contributor-owned local environments remain intact.

## Resolved medium — Scope plan/result identity to an invocation

**Location:** AD-6, especially the immutable plan and app-keyed result binding.

The plan's required fields include candidate identity, selected apps and selection basis, but invocation identity and result-collection scope are not explicit. A candidate/content hash is not an execution identity: two manual runs or workflow runs can test the same candidate and selected apps, while mutable upstream app tags can resolve to different image contents.

Two independently built units can make incompatible assumptions:

1. The planner defines plan identity as a deterministic hash of candidate identity, selected apps and basis. Repeated runs of unchanged input have the same plan identity.
2. The collector uses app plus plan/candidate identity to find a report, without restricting collection to the current invocation. A previous successful record for that app has the required identities and nonempty execution evidence, although its resolved image or fixture outcome belongs to an earlier invocation.

The broad requirements for actual execution and cache bypass express the intended outcome, but the shared contract currently does not give the collector an unambiguous execution boundary. The minimal fix belongs in AD-6 rather than another configuration system:

> Give each execution plan an invocation identity distinct from candidate/content identity; bind app reports and collection to that invocation. A new requested run must execute its required scenarios. Define rerun-attempt handling in the shared contract so an earlier failed attempt cannot be hidden by an unrelated or stale success record.

This need not prescribe JSON field names or GitHub-specific artifact naming. CI may map its workflow run/attempt metadata to the shared invocation identity; local commands can generate their own token. Exact attempt handling remains an implementation detail as long as the source requirement that retries cannot conceal required failures holds.

**Focused verification:** AD-6 now scopes plan identity, artifacts and collection to a CI run ID plus attempt or local run nonce. It explicitly treats a rerun as a new invocation requiring fresh complete results and prevents incomplete partial reruns from inheriting earlier successes. Earlier reports from the same candidate no longer satisfy the current invocation's identity or completeness requirements. This closes the reported divergence; unchanged areas were not reopened.

## Boundary attacks that the current rules close

- Planner and executor disagreeing about app selection: AD-6 gives selection ownership solely to the planner and requires exact expected/reported app-set equality.
- Fixture helpers and launcher selecting different engines after configuration isolation: AD-5 explicitly resolves one local endpoint and passes it consistently to fixtures, subprocesses and cleanup.
- One app importing another catalogue definition or expanding cross-app consumers: AD-3 forbids those dependencies; shared-image PRs are unions of independently changed apps.
- Partial setup cleanup deleting a foreign resource: AD-5 requires exact identities, engine identity, creation-time ownership tracking and collision refusal, with no prefix deletion or global prune.
- Runtime packages acquiring test dependencies or descriptors acquiring hooks: AD-4/AD-7 preserve production authority and one-way dependencies.
- Per-app job files or a stale workflow app list: AD-1 binds discovery and the dynamic matrix to validated catalogue identities.

During CI implementation, explicitly exercise aggregate behavior after prerequisite/app failure and cancellation: the intended fail-closed outcome must survive workflow scheduling and job-skip semantics, not merely a successful invocation of gate code. This is acceptance evidence for AD-6, not an additional architecture decision.
