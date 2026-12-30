# Architecture Reviewer Gate — Good-spine rubric

Verdict: **PASS**, with one low-severity preservation clarification. No critical or high findings; no blocker to finalization.

Reviewed `../architecture-idapps-2026-11-13.md` against the architecture skill's good-spine checklist, the current `SPEC-catalogue-e2e` package and repository policy. The latest user decisions are treated as binding: one generic dynamic CI matrix job per selected app, contributor execution environments outside repository scope, independent app suites and fixtures, and no cross-app dependency graph or integration guarantee.

## Findings

### R1 — State controllable stdin in the shared invocation boundary

- **Severity:** Low.
- **Location:** AD-4.
- **Evidence:** The source `test-contract.md` explicitly requires launcher invocation with controllable stdin. AD-4 lists argv, working directory, environment and separate output streams/status, but omits stdin. The source still carries the requirement, so this is a clarification rather than a conflicting architectural rule.
- **Suggested disposition:** Autofix: add controllable stdin to AD-4's invocation rule. Keep concrete helper API design deferred to its single owner under AD-6.

## Checklist

| Rubric item | Result | Assessment |
| --- | --- | --- |
| Paradigm and real divergence points | Pass | Pipes-and-filters accurately names the selected planner → independent app jobs → aggregate topology. AD-1 fixes catalogue-derived identity and dynamic expansion; AD-3 excludes unsupported cross-app coupling. |
| Enforceable Binds/Prevents/Rule blocks | Pass | Eight decisions identify the builders they constrain and observable failures they prevent. Candidate provenance, endpoint consistency, resource ownership and exact result-set checks can all be verified. |
| Shared data and mutation ownership | Pass | Production catalogue semantics remain authoritative. Test-only shared support owns plan/result types and serializers; planner produces the immutable selected set; jobs consume it without reselection; gate checks the complete expected set. |
| Dependency direction | Pass | Production packages cannot import test support. App suites extend generic helpers, while shared support cannot import suites. Planning/aggregation cannot start fixtures. |
| Deferred decisions | Pass | Concrete JSON fields and helper signatures are deferred only until the shared owner implements them, before pipeline consumers. Fixture pins, scenario content and measured execution budgets have acceptance/enablement conditions. No deferred cross-app graph remains. |
| Operational/environmental envelope | Pass | Fresh Linux amd64 VM per selected CI app, ordinary PR execution, no repository/service secrets or persistent privileged infrastructure, bounded readiness/cleanup, diagnostics and required-check verification are covered. Local environment lifecycle and production deployments are explicitly outside scope. |
| Brownfield fit | Pass | Reuses catalogue/archive/store/lock seams and the existing Docker SDK without production test hooks, descriptor rewriting, extra catalogue files or launcher runtime dependencies. Resource and file preservation remain binding. |
| CAP-1 through CAP-8 coverage | Pass | The capability map covers all eight capabilities with concrete owners and decision references. Required AWS/psql acceptance scenarios remain in source and Deferred, with implementation verification clearly distinguished from executed evidence. |
| Named technology verification | Pass within rubric scope | Stack pins are explicitly inherited repository observations, not latest-version claims; live official Ginkgo, Docker and GitHub matrix references establish fit. A dedicated evidence/freshness reviewer is the authoritative gate lens for that check. |
| Parent-spine inheritance | Not applicable | This feature-level spine derives from a spec and repository policy; no parent spine is declared. |
| Mermaid syntax | Pass by inspection | Both diagrams use valid flowchart directions, quoted node labels and defined/referenced node IDs; no reserved `end` node or unmatched brackets found. No renderer execution claimed. |

This review does not claim that the harness, workflows, app suites, Docker compatibility coverage or branch rules have been implemented or verified in execution.
