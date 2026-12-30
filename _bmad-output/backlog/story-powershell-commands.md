---
type: story
title: PowerShell command compatibility
risk: low
hitl: false
---

# PowerShell command compatibility

## Description

**Problem:** The Docker-backed commands currently require a POSIX shell, so Windows PowerShell users cannot invoke them naturally.

**Approach:** Provide Windows PowerShell 5 and newer entry points for every existing wrapper, retaining names, service behavior and existing command precedence. The complete approved requirements are in `_bmad-output/specs/spec-powershell-commands/SPEC.md`.

## Requirements

**Execution:**
- [x] `powershell/` — implement one explicit-path entry point per root wrapper and shared dispatch with Windows-compatible Docker invocation; keep pin definitions sourced from existing scripts.
- [x] `powershell/` — preserve the individual service and client options, mounts, working directories, lifecycle and logging; provide safe command resolution setup.
- [x] `tests/` — add meaningful automated checks for command coverage, Docker calls, argument boundaries, collisions, Docker failures and lifecycle safety; exercise the matrix on available Windows runners.
- [x] `README.md` — document PowerShell installation, precedence and explicit paths, prerequisites, networking and limitations.
- [x] `_bmad-output/specs/spec-powershell-commands/` — retain the approved spec and its decision log alongside implementation.

**Acceptance Criteria:**
- Given setup on supported Windows, when each existing command is invoked, then it resolves to its Docker-backed equivalent unless a pre-existing command wins; direct script paths remain usable.
- Given a running IDApps service on a supported Docker configuration, when its client uses documented local settings, then the client connects.
- Given PowerShell 5.1 and a supported PowerShell 7 release, when validation runs, then versions and outcomes are recorded and untested supported configurations are disclosed.
- Given existing POSIX usage, when the change is applied, then its behavior is unchanged.

Run automated PowerShell tests on Windows PowerShell 5.1 and PowerShell 7 and check representative real Docker client/service connectivity. Verify shell wrapper behavior is unchanged. Record any environment-limited checks explicitly.

## References

- build plan — `_bmad-output/backlog/story-powershell-commands-plan.md`
- PowerShell contract — `_bmad-output/specs/spec-powershell-commands/SPEC.md`
