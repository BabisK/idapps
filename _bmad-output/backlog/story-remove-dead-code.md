---
type: story
title: Remove unused catalogue code
risk: low
hitl: false
---

# Remove unused catalogue code

## Description

**Problem:** The repository contains data and branches no longer used after the catalogue update changes.

**Approach:** Remove proven unused functionality while preserving validation, catalogue behavior and platform-specific code.

</frozen-after-approval>

## Requirements

- `internal/update/fetch.go`: `Generation.Catalogue` is only read by a test; retain archive validation and remove the unused result. The expanded-size check after the overflow-safe pre-addition guard is unreachable.
- `internal/catalogue/catalogue.go`: `Catalogue.SchemaVersion` and `Catalogue.MinimumLauncherVersion` have no consumers; validate the minimum directly without retaining metadata in the result.
- `internal/update/fetch_test.go`: assert the fetched archive is valid without relying on an unused result field. Run the catalogue and update tests and the full suite if feasible.
- The workflow files, Renovate manager and BMAD artifacts remain referenced or document historical contracts; do not remove them.

## References

- build plan — `_bmad-output/backlog/story-remove-dead-code-plan.md`
