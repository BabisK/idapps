---
type: bug
title: Handle cancellation while starting a command container
risk: low
hitl: false
---

# Handle cancellation while starting a command container

## Description

**Problem:** Cancellation while Docker processes a command container start can bypass SIGINT, intermittently failing the cancellation test.

**Approach:** Attempt to interrupt the owned container on cancellation during start, preserve forced cleanup and cancellation status, and add deterministic offline coverage for that timing.

</frozen-after-approval>

## Requirements

- Reproduced the original failure on the ninth repeated run of the existing test.
- Attempt SIGINT with an independent timeout if container start returns after cancellation, and preserve forced cleanup. Added scenarios for cancellation during a pending start response and after the start response has been processed.
- The full offline Go suite and race-enabled engine suite passed; both cancellation scenarios passed 100 consecutive runs.

## References

- build plan — `_bmad-output/backlog/bug-cancel-command-start-plan.md`
