---
type: story
title: Independent app catalogue descriptors
risk: low
hitl: false
---

# Independent app catalogue descriptors

## Description

**Problem:** A single catalogue file makes app definitions harder to maintain independently and increases contribution conflicts.

**Approach:** Store each app in its own directory under a catalogue tree, download that tree on update, and assemble and validate the same catalogue state as today.

## Requirements

**Execution:**
- [x] `catalogue/`, `catalogue.json` — split every existing app into its own directory with a JSON descriptor; retain catalogue metadata and reproducibly generate the root compatibility aggregate.
- [x] `internal/catalogue/`, `tools/` — implement shared tree assembly and deterministic generation, checking malformed JSON, names, limits and cross-app validation; add behavior tests including parity with the current catalogue.
- [x] `internal/update/fetch.go`, `internal/update/fetch_test.go`, `cmd/root_test.go` — fetch complete pinned tree and assemble it; test errors, pinning, and transactional preservation.
- [x] `renovate.json`, `.github/workflows/go.yml`, `README.md`, `AGENTS.md` — adapt automation and contributor guidance, including compatibility generation.

**Acceptance Criteria:**
- Given the current catalogue, when generated from app directories, then the same app definitions and metadata pass existing semantic and release compatibility checks.
- Given an app contribution, when its descriptor is added and the aggregate regenerated, then validation and image automation recognize it independently.
- Given an active generation, when update encounters an invalid or incomplete tree, then the active generation and user resources remain unchanged.

**Commands:**
- `go test ./...` — all applicable tests pass.
- `go run ./tools/catalogue-compat` — generated aggregate is fresh and compatible with supported releases.

## References

- build plan — `_bmad-output/backlog/story-per-app-catalogue-plan.md`
