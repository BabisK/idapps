# Brownfield input reconciliation

Verdict: compatible with the repository and latest user directions, with one shared endpoint-selection seam to tighten before handoff.

## Medium — Fixture helpers and launcher need one resolved engine selection

AD-4/AD-5 require fixtures, launcher execution, cleanup and recorded engine ownership, but do not state who resolves the Docker endpoint or require the fixture SDK and launcher to use the same selection. The existing launcher selects `DOCKER_CONTEXT` before `DOCKER_HOST`, reads context metadata, and permits only local Unix sockets/named pipes (`internal/engine/endpoint.go:18`). A fixture helper using ordinary SDK environment defaults can choose another endpoint, particularly after temporary HOME/Docker-config isolation removes context metadata. Recording each created resource's engine identity does not alone prevent this mismatch.

Tighten AD-5: shared execution support resolves the local engine selection once through existing launcher endpoint semantics, supplies that explicit selection consistently to fixture clients and launcher subprocesses, and retains it for cleanup. Resolve intended configuration before isolating user configuration, then propagate only the selected endpoint into temporary subprocess configuration; never mount personal Docker configuration or fall back silently to another engine. Local host provisioning remains contributor-owned.

## Preserved inputs

- AGENTS.md's direct local Engine API/no Docker CLI or shell runtime requirement remains intact. The test-only dependency direction adds no production imports or executable descriptor hooks.
- Existing `catalogue.ReadTree`/archive validation rejects extra catalogue entries; placing suites and fixture inputs under `e2e/` is compatible.
- `update.Generation` plus `Store.WithLock`/`Activate` permit test-only local generation activation without network fetch or a production CLI switch. Actual candidate bytes/hash can distinguish local descriptor edits while retaining a real checkout revision. AD-4 correctly avoids the older Redis test's descriptor rewriting and catalogue trimming.
- Temporary HOME plus XDG state/config/cache/data protects user paths read by `storage.Resolve` and home/cwd bind mounts. Existing launcher service ownership labels, exact container IDs and engine-bound resource records support AD-5's cleanup contract.
- The seeded Go/Ginkgo/Gomega/Docker SDK versions match `go.mod`; Ubuntu 26.04 amd64 matches existing workflow usage. No SDK upgrade or new runtime dependency is required by the spine.
- Ordinary `go test ./...` is run on multiple platforms in the existing workflow; AD-7's offline default and non-starting inventory/compilation preserve those lanes.
- Existing Renovate validation pins `renovate@44.226.2`, while the scheduled bot uses `renovatebot/github-action@v46.3.13` without an explicit runtime pin. AD-8 and Deferred correctly require proving runtime alignment rather than assuming action/validator versions match.
- Latest directions are preserved: one dynamically expanded generic CI job per selected app, contributor-owned local execution environments, independent app-owned fixtures and no cross-app dependency graph or integration guarantee.

No source or spine edits made by this reviewer. No runtime tests executed for this documentation reconciliation.
