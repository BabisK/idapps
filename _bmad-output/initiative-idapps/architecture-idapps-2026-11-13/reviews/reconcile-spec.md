# Source reconciliation — catalogue e2e spine

Verdict: **PASS with three small preservation fixes.** All eight capabilities and the latest user directions land in the spine. No cross-app graph, integration guarantee, repository-managed local execution environment, or handwritten per-app job requirement survives as an active rule.

Reviewed inputs: `SPEC.md`, `stack.md`, `test-contract.md`, `ci-contract.md` and the source `.memlog.md`. The latest append-only decisions supersede the earlier local disposable-environment and reverse-dependency requirements; those historical entries are not findings.

## Findings

1. **Medium — retain the result-diagnostics minimum across pipeline implementers.** AD-4 carries provenance, launcher streams/status and resolved images; AD-5 carries fixture diagnostics. AD-6 owns the common result contract, but it does not explicitly require the OS/architecture/Docker metadata or distinguish pull/build/readiness/assertion/teardown failures. Those are explicit CAP-6 and `test-contract.md` obligations. Add a short minimum-diagnostics clause to AD-6 so the runner and gate contract cannot quietly omit the environmental evidence or collapse fixture setup failures into an opaque result. Concrete JSON encoding can remain deferred.

2. **Medium — carry the fixture-only external-dependency envelope.** The source SPEC requires local-development dependency services and no real AWS account, personal credentials or paid external service. AD-5 says fixture-only credentials but does not bind fixture execution to local services or exclude a required paid/live account. Add that source constraint to AD-5; it is a contributor ownership boundary, not environment provisioning.

3. **Low — state unique app-label identity explicitly.** `test-contract.md` requires every scenario to inherit exactly one matching app identity and rejects missing, unknown, conflicting or package-mismatched identities. AD-7 states package/top-level label agreement but leaves uniqueness implicit. Add “exactly one matching app identity per scenario; reject additional conflicting/unknown app identities.” Ordinary non-app labels remain allowed.

## Preservation confirmed

- One generic template, catalogue discovery, automatic expansion and one fresh VM per selected app: AD-1.
- Contributor-owned local environment, CI-only repository environment setup: AD-2.
- Independent apps and app-owned fixture inputs, no descriptor reuse, graph or transitive fan-out: AD-3 and AD-5.
- Exact candidate launcher/catalogue execution with production semantics: AD-4.
- Safe temporary state, collision refusal, precise resource ownership and bounded cleanup: AD-5.
- Fail-closed aggregate, validated empty selection, independent diagnostics and required branch check: AD-6.
- Ginkgo/Gomega, outside-catalogue packages, offline ordinary tests, meaningful all-app coverage and scoped execution: AD-7 and Deferred.
- Conditional reference/transition-based Renovate sharing, independent app results and runtime-aligned proposal validation: AD-8.
- Exact emulator package/checksum and per-app functional implementation remain visibly deferred, without inventing pins or claiming executed coverage.

No source or spine files were changed by this reconciliation.
