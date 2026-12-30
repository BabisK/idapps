---
type: story
title: Native Go launcher and catalogue
risk: low
hitl: false
---

# Native Go launcher and catalogue

## Description

**Problem:** Shell wrappers cannot deliver consistent native Windows/Linux/macOS invocation or catalogue-only updates.

**Approach:** Implement the approved native-launcher spec and every companion in `context`; those files, their linked schema, and their complete example catalogue are the detailed contract. Preserve all 22 application behaviors and replace the existing wrappers.

## Requirements

**Execution:**
- [x] `go.mod`, `go.sum`, `main.go`, `cmd/` — establish the native entry point, version, dispatch and platform builds.
- [x] `catalogue.json`, `catalogue.schema.json`, `internal/catalogue/` — publish the approved data/schema and implement strict structural, semantic and version validation.
- [x] `internal/storage/`, `internal/update/` — implement OS paths, durable identity/locks, HTTPS pinned-commit fetching, journalled reconciliation and fault recovery.
- [x] `internal/engine/` — implement local Docker API selection, command streaming, TTY handling, service ownership/lifecycle and recorded-resource recovery.
- [x] `internal/*/*_test.go`, `cmd/*_test.go` — cover catalogue, paths, updates, failures, dispatch, fake Docker API, streams, lifecycle and platform-specific behavior; the coverage is not exhaustive, as recorded below.
- [x] `.github/workflows/`, `renovate.json` — add CI/release builds, checksums and Windows executable verification; defer WinGet distribution and macOS signing/notarization; discover embedded images using JSONata.
- [x] `README.md`, `AGENTS.md`, root wrappers, `lib/`, `powershell/` — document migration and remove superseded app scripts and wrapper-specific tests.
- [x] `_bmad-output/specs/spec-native-launcher/` — retain approved specification and decision log alongside implementation.

**Acceptance Criteria:**
- Given a supported system, when a user downloads a release and runs `idapps update`, then every catalogue app has a native link and direct dispatch works without Docker CLI.
- Given invalid input, an interrupted update or foreign resources, when reconciliation or lifecycle runs, then no unrelated file, container or volume is changed and recovery is actionable.
- Given a valid app, when its command or service executes via the local Engine API, then its approved settings, arguments, streams, exit status and lifecycle match the companions.
- Given a catalogue-only change, when the user updates, then additions, removals and image changes apply without a binary rebuild or service restart.
- Given release verification, when the approved platform matrix and native macOS checks run, then results and unavailable prerequisites are recorded accurately.

- **Acceptance assessment (2026-11-12, commit `b8ad8c0fb7ee6a295221fef1bba01eca2e00594b`):**
  - Installation and dispatch: native CI and offline executable/update tests cover installed links and direct dispatch; downloaded release assets have not been verified.
  - Safety and recovery: automated tests cover invalid catalogues, transaction failures, ownership checks and preservation of foreign paths/resources. They do not establish every crash or interference scenario on every platform.
  - Runtime and lifecycle: fake-engine tests cover the catalogue's command and service requests, arguments, streams, exit status and lifecycle; Redis lifecycle also passed against local Docker Desktop on Linux/WSL2 and Windows. Full real-engine and image coverage remains open; the PostgreSQL username issue is deferred as agreed.
  - Catalogue-only changes: update tests cover additions, removals, changed images, unchanged launcher and retained service records; they do not establish every real-engine combination.
  - Release/platform evidence: all five targets built locally with `CGO_ENABLED=0` and their locally generated checksums verified. Hosted native checks and remaining release, platform and manual verification gaps are recorded below and in `../../docs/verification.md`.
- At that commit, `go test -race ./...` and `go vet ./...` passed with network module lookups disabled. The cached-image Redis integration scenario passed on Ubuntu 26.04.1 under WSL2 with Docker Desktop Engine 29.9.3/API 1.56. Cross-compilation and checksums do not establish native execution or published-asset integrity.
- Hosted native launcher and fake-API checks passed on Ubuntu 26.04 amd64/arm64, Windows amd64 and macOS arm64 in [run 43247514060](https://github.com/eumorphon/idapps/actions/runs/43247514060). The offline Go suite, race-enabled engine suite and vet have also passed locally; real Docker Redis lifecycle checks passed on Windows and Linux/WSL2 with Docker Desktop. See `../../docs/verification.md` for dates, versions and limits.
- **Remaining gaps:** Real Docker on native Ubuntu amd64/arm64 and Apple-silicon macOS; Windows ARM64 preview; execution of all catalogue images on both Linux-container architectures; complete native terminal, stream, mount and recovery coverage; and downloaded release-asset verification. Manual checks remain outstanding when suitable environments and images become available.
- **Known deferred items:** PostgreSQL host-user lookup will be handled in a separate spec; Renovate's JSONata digest-first combined update limitation is accepted for now; WinGet distribution and Apple Developer signing/notarization are deferred. Real Docker behavior when SIGINT races with an in-flight start is recorded in `deferred-work.md`.

## References

- build plan — `_bmad-output/backlog/story-native-launcher-plan.md`
- launcher contract — `_bmad-output/specs/spec-native-launcher/SPEC.md`
