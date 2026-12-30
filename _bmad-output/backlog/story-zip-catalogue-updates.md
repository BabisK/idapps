---
type: story
title: Download catalogue as a repository archive
risk: low
hitl: false
---

# Download catalogue as a repository archive

## Description

**Problem:** Cross-app conflicts should be caught in repository checks before merging, and the launcher currently fetches individual files and serializes them into a combined catalogue.

**Approach:** Verify catalogue conflicts in pull-request CI. Download a complete GitHub repository ZIP for each update, extract the catalogue from it, and load individual descriptors without creating a combined catalogue document for new generations.

## Requirements

**Execution:**
- [x] `internal/catalogue/` — validate metadata and individual descriptors from a complete tree, building an in-memory collection without producing combined JSON; retain legacy parsing for old caches and compatibility tooling.
- [x] `internal/update/fetch.go` — download a bounded ZIP pinned to the resolved commit, safely select the complete catalogue subtree and reject malformed or ambiguous archives; add meaningful archive, pinning and failure tests.
- [x] `internal/update/state.go` — cache and verify complete new archive generations atomically, support old `.json` generations and journals, and maintain link and resource safeguards; test corruption and rollback.
- [x] `tools/catalogue-compat/`, `.github/workflows/go.yml` — ensure PR checks report and reject cross-app conflicts; test both container and volume collisions.
- [x] `cmd/root_test.go`, `README.md`, `docs/verification.md` — update end-to-end mocks and documentation for ZIP downloads and generation handling.

**Acceptance Criteria:**
- Given a valid repository ZIP, when an update runs, then all existing apps are available with unchanged definitions and no combined catalogue is written for the new generation.
- Given an app conflict, when repository validation runs in a PR, then the check fails before merge.

**Commands:**
- `go test ./...` — all applicable tests pass.
- `go run ./tools/catalogue-compat` — repository catalogue and supported release parsers pass.

## References

- build plan — `_bmad-output/backlog/story-zip-catalogue-updates-plan.md`
