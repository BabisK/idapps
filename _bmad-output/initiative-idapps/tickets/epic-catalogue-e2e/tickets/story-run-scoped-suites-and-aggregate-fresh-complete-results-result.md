---
title: "Supervised scoped catalogue execution"
ticket: "6"
status: built
interactive: true
review: medium
baseline_revision: "433f7a407194255723f98f41e913c6f2dc1c9f00"
---

Implemented on `feat/catalogue-e2e-runner`, preserving the existing gate,
coverage and planning changes. The supplied snapshot's actual implementation
baseline is `f70ac0f75c51647d5d0f2765cb6e3f8c93f16a03`; the earlier planning
baseline above is preserved. Runtime acceptance and delivery remain pending.

The parent now retains acquisition and cleanup authority, executes only sealed
selected apps, reconciles attempts with full discovery and fresh final reports,
and publishes sanitized app-keyed v1 evidence without overwrite. Canonical Go
execution, local one/all commands and existing-plan consumption share this
runner. Aggregation requires independently current identity and external job
outcomes. Production launcher/catalogue behavior and v1 fields are unchanged.

## Verification & AC Proof

| ID | Implementation (file:line) | Executed Test / Command | Observed Result |
| --- | --- | --- | --- |
| Scoped success | `internal/e2e/runner.go:37`, `catalogue_suite.go:21` | Synthetic `RunCatalogue`, runner/gate subprocess and canonical Go cases | NOT VERIFIED: activation fails on this sandbox's empty `/etc/machine-id`; fresh complete execution requires CI |
| Local/CI parity | `internal/e2e/runner.go:37`, `tools/catalogue-run/main.go` | Command and runner-preflight tests | Passing focused checks; positive subprocess parity remains NOT VERIFIED |
| Identity/prerequisites | `internal/e2e/gate.go:11`, `runner.go:37` | Current-identity, seal, selection and five prerequisite mutations | Passing focused checks before Docker |
| Fixture/launcher evidence | `internal/e2e/broker.go:49`, `suite_context.go:111` | Real private-socket seed/readiness round trips with fake Engine transport | Passing; parent retains fixture evidence and cleanup authority |
| Failed/hidden execution | `internal/e2e/results.go:53` | Skip, retry, missing/duplicate event, hook failure and location mutations | Passing focused checks |
| Interrupted child | `internal/e2e/runner.go:300`, `broker.go:49` | Broker callback timeout/drain and independent cleanup; synthetic child crash case | Broker checks pass; full child crash and cancellation acceptance NOT VERIFIED due host identity |
| Cleanup failure | `internal/e2e/runner.go:300`, `gate.go:11` | Independent cleanup-status rejection and broker cleanup cases | Focused checks pass; production cleanup implementation reused |
| Report/transport failure | `internal/e2e/broker_protocol.go`, `results.go:190` | Wrong capability, missing final report, duplicate attempt and no-overwrite publication | Passing focused checks; bounded framing/body quotas implemented |
| Aggregate rejection | `internal/e2e/gate.go:11`, `tools/catalogue-gate/main.go` | Missing/duplicate/stale/wrong candidate, unsuccessful job/scenario/cleanup and cancelled external execution cases | Passing focused checks |
| Validated empty | `internal/e2e/gate.go:11` | Empty plan with passed planning/prerequisites and explicit `not_run` execution; command empty-directory case | Passing focused checks without Docker |
| Expected nonzero app operation | `internal/e2e/gate.go:11`, `broker.go` | Complete result with asserted nonzero status; ignored fixture setup failure | Passing focused checks; real captured-child status case awaits CI |
| Full inventory before Docker | `internal/e2e/coverage.go`, `planning.go:26` | Coverage/bootstrap discovery matrix | 35 runtime/coverage/bootstrap cases passed; unrelated fixtures remain offline |
| Catalogue compatibility | Catalogue unchanged | `go run ./tools/catalogue-compat` | Passed |
| Native compilation | Shared support and both commands | `GOOS=windows GOARCH=amd64 go build -buildvcs=false ./internal/e2e ./tools/catalogue-run ./tools/catalogue-gate` | Passed; no Windows Docker runtime claim |
| Repository verification | All packages | `go test -count=1 ./...` | NOT VERIFIED in supplied sandbox: empty host identity, runtime symlinks inside snapshot inputs; see task evidence |
| Race verification | Broker/callback/evidence paths | `go test -race -count=1 ...` | NOT VERIFIED: CGO is disabled and no C compiler is installed |

## Review

Independent medium two-pass review covered every changed/untracked source,
adjacent test, both commands, documentation, crossing contracts and direct
dependencies, followed by the approved plan and companions. No assigned file
was unreadable. The reviewer found one P2 cancellation gap: cancellation during
the final fresh-context cleanup could still return success. The runner now
checks the caller context after cleanup, before publication and before return.
A fake-engine DELETE-triggered cancellation regression was added. Its full
runtime path remains NOT VERIFIED here because session initialization cannot
establish host identity. No finding was rejected. Focused post-review checks
pass; CI must validate full execution before delivery or merge.

## Bounds

- This story adds no real app suite, catalogue CI lane or branch-rule change.
- All 22 real suites remain missing and must not be hidden with placeholders.
- Contributors continue to own their host/VM environments.
- Private broker inputs are limited to 16 MiB per body, 64 MiB total, 4,096
  requests and eight concurrent handlers. Cleanup phases use fresh contexts.
- No production resource defaults, Docker resources or user-owned files changed.
