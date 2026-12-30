---
type: migration
title: Migrate IDApps artifacts to BMAD v7
status: done
created: 2026-12-30
---

# Migrate IDApps artifacts to BMAD v7

## Approved scope and decisions

- Use one `initiative-idapps` in `_bmad-output`, tracked in the IDApps repository. The approved scope covers the three inventoried source folders in this repository and keeps the configured `monorepo` topology.
- Carry the PowerShell build record forward with its `in-review` status.
- Retain the catalogue e2e story 6 plan as `ready-for-dev` so its existing acceptance criteria and blocked preflight evidence remain available.
- Use `.v6-v7-migration-backup-20261230-1051/` as the original snapshot. Recursive comparisons against `_bmad/` and `_bmad-output/` passed at creation. Its `.gitignore` excludes the snapshot from Git.
- Follow the migration guide's scoped Conventional Commits for the BMAD baseline and migration steps. Review the baseline's staged paths before committing. Exclude unrelated changes and backups.

## Source inventory and destinations

The verified backup contains the complete source inventory. The matching v6 signals are the dated architecture folder and three `specs/spec-*/SPEC.md` files. There is no `epics.md` or `sprint-status.yaml`. The catalogue e2e spec is the only one with `stories.yaml` and numbered build records.

| Source relative to `_bmad-output` | Proposed destination |
| --- | --- |
| `planning-artifacts/architecture/architecture-idapps-2026-11-13/` | Move the directory, memlog and all seven review files to `initiative-idapps/architecture-idapps-2026-11-13/`. Rename the main document to `architecture-idapps-2026-11-13.md` and repair paths. |
| `specs/spec-native-launcher/` | Keep the approved standalone contract and all companions in place as source material for the initiative. `AGENTS.md` points to this directory. |
| `specs/spec-powershell-commands/` | Keep the standalone contract and memlog in place as source material for the PowerShell backlog ticket. The native launcher contract refers to its `SPEC.md`. |
| `specs/spec-catalogue-e2e/` | Create `initiative-idapps/tickets/epic-catalogue-e2e/`. Convert the capability contract and the 31 story entries, preserve the six build records, and move the related companions, validation and memlog with the epic. Keep `story-breakdown-proposal.md` under the epic's `evidence/` folder so BMAD does not discover it as a ticket. Archive the original `SPEC.md` and `stories.yaml` unchanged in `initiative-idapps/archive-v6/spec-catalogue-e2e/`. |
| `implementation-artifacts/deferred-work.md` | Preserve at `initiative-idapps/deferred-work.md` for triage and update its reference to the cancellation build plan. |
| `implementation-artifacts/bmad-build-auto-result-catalogue-e2e-preflight.md` | Preserve unchanged with the catalogue e2e epic as verification evidence. |
| Seven `implementation-artifacts/spec-*.md` build records | Convert to seven standalone `backlog/` tickets and move each record beside its ticket as a plan. The table below records statuses. |

Create the `initiative-idapps` envelope from the launcher contract, with References to architecture and the two standalone specs. Give the catalogue e2e epic `in-progress` status based on its five completed entries and remaining work. It will be the initiative's sole epic. Create `archive/` with `.gitkeep` if empty. No other external artifact locations have been identified.

### Catalogue e2e entries

Keep the original numeric IDs and `v6_key`, plus the source order and full acceptance criteria. Convert capability references to the epic's requirement IDs in live files and preserve evidence for explicit prerequisites. A `done_checkpoint` setting is a checkpoint preference rather than a completion status.

| ID | Title | Proposed build record |
| --- | --- | --- |
| 1 | Define versioned execution plan and result contracts | `done` plan |
| 2 | Activate and invoke the exact checkout candidate | `done` plan |
| 3 | Provide safe generic fixture and resource lifecycle helpers | `done` plan |
| 4 | Validate catalogue coverage and exact app labels offline | `done` plan |
| 5 | Plan affected apps from complete changes | `done` plan |
| 6 | Run scoped suites and aggregate fresh complete results | `ready-for-dev` plan |
| 7 | Add the seeded psql reference suite | Entry only |
| 8 | Add the stateful AWS Emulator reference suite | Entry only |
| 9 | Add the postgres service suite | Entry only |
| 10 | Add the pg_dump command suite | Entry only |
| 11 | Add the mysql-server service suite | Entry only |
| 12 | Add the mariadb-server service suite | Entry only |
| 13 | Add the mysql command suite | Entry only |
| 14 | Add the mysqldump command suite | Entry only |
| 15 | Add the redis service suite | Entry only |
| 16 | Add the redis-cli command suite | Entry only |
| 17 | Add the redis-stack service suite | Entry only |
| 18 | Add the etcd service suite | Entry only |
| 19 | Add the etcdctl command suite | Entry only |
| 20 | Add the memcached service suite | Entry only |
| 21 | Add the nats-server service suite | Entry only |
| 22 | Add the nats command suite | Entry only |
| 23 | Add the pgadmin4 service suite | Entry only |
| 24 | Add the phpmyadmin service suite | Entry only |
| 25 | Add the go command suite | Entry only |
| 26 | Add the helm command suite | Entry only |
| 27 | Add the helmfile command suite | Entry only |
| 28 | Add the kubectl command suite | Entry only |
| 29 | Wire the dynamic per-app CI lane and stable gate | Entry only |
| 30 | Separate catalogue image proposals and verify Renovate behavior | Entry only |
| 31 | Complete acceptance evidence and required-check verification | Entry only |

### Standalone backlog

| Proposed ticket stem | Build status |
| --- | --- |
| `bug-cancel-command-start` | `done` |
| `story-native-launcher` | `done` |
| `story-per-app-catalogue` | `done` |
| `story-powershell-commands` | `in-review` |
| `story-remove-dead-code` | `done` |
| `story-renovate-category-grouping` | `done` |
| `story-zip-catalogue-updates` | `done` |

All evidenced baseline revisions resolve to Git commits. Catalogue e2e story 6 recorded its baseline in the plan body, so its v7 plan also carries that value in `baseline_revision`. The cancellation, dead-code removal, and Renovate category grouping records contain no evidenced baseline.

## Path and configuration changes

- Tracked code, tests, scripts and CI search found no consumers of the proposed moved paths. `AGENTS.md:18` points agents to the native launcher contract, which this plan keeps at its existing path. Keeping the standalone specs in their original `SPEC.md` form also avoids having the v7 folding tool treat them as pre-release ticket spec folders.
- Rewrite live references inside the artifact store and resolve existing relative links from the new paths. Verification will distinguish existing dangling paths from changes introduced by the migration. Keep archived sources intact.
- Record `active_initiative = "initiative-idapps"` in `_bmad/custom/config.user.toml`. Keep the existing output folder and repository topology.
- BMAD v6 cleanup removed `modules.bmm.planning_artifacts`, `modules.bmm.implementation_artifacts`, and `modules.bmm.project_knowledge`. The cleanup report found no legacy files or unused customizations. Its separate configuration snapshot is `.v6-v7-migration-backup-20261230-1059/`.

## Verification

All applicable checks from `.agents/skills/bmod-method/migration-1.toml` passed on 2026-12-30.

1. Accounted for all 42 files in the original output folder. The two standalone specs remain at their original paths as sources. The archived catalogue e2e `SPEC.md` and `stories.yaml` match the backup byte for byte.
2. The architecture directory kept its name and all nine files. Its main document matches the directory name. The initiative, backlog, and archive directories exist, and the empty archive has `.gitkeep`.
3. Retained the original dated architecture directory. No competing dated or numbered document versions were found.
4. `tickets.py status` resolved the active initiative and backlog. The initiative has 31 catalogue e2e entries, with five done, one ready for development, and 25 planned. The backlog has seven tickets, with six done and one in review. The script ran with the system PyYAML package after the sandbox could not resolve PyPI for `uv`'s isolated dependency install.
5. `tickets.py find` resolved all 31 catalogue e2e IDs and seven backlog stems. The six catalogue e2e plans and seven standalone plans join to the expected tickets. The other 25 entries have no plan file. The epic contains no story leaf files.
6. Compared stories 1–6 and each standalone plan to the corresponding original record by ID or full stem. Their acceptance conditions and outcomes match after link and capability-ID updates. Compared the 31 entry descriptions and verification text to their original YAML rows, with every original story description represented. Preserved explicit prerequisites from the accepted breakdown. Checkpoint stories retain their pause instructions and use BMAD's `hitl` flag to require human participation.
7. The catalogue e2e epic is `in-progress`, consistent with five completed entries and remaining work. BMAD reported no ordering conflicts or undeclared prerequisites.
8. All 13 plans retain their build type and status, including PowerShell `in-review` and catalogue e2e story 6 `ready-for-dev`. Verified each recorded baseline against Git. The three historical baseline gaps are listed above. There was no retrospective to move.
9. The epic covers initiative requirement `R7`. Its entries cover all eight epic requirement IDs. The source has no PRD coverage map. Launcher requirements `R1` through `R6` remain tied to the standalone native launcher contract.
10. The pre-release fold command reported no candidates and no problems. Neither retained standalone folder uses the pre-release `spec-<slug>.md` filename. Historical capability IDs remain in source records and the accepted proposal.
11. Checked live frontmatter paths, repository-relative references, and moved Markdown links. The original blocked preflight report retains its historical paths as evidence of that invocation. Archived and retained standalone source files remain byte-for-byte copies.
12. Rechecked tracked code, tests, scripts, and CI for readers of moved paths and found none. The existing `AGENTS.md` pointer resolves to the retained native launcher contract.
13. The personal config selects `initiative-idapps`, and BMAD resolves it without an explicit folder argument. The output folder remains `_bmad-output`.
14. Removed the three obsolete v6 keys after the moves. No other module configuration referenced a moved folder.
15. The store remains in the IDApps repository. The local BMAD startup check returned `action_needed: false`.
16. The original verified snapshot contains the pre-migration configuration and output files. Both backups are ignored by Git and absent from the index.
17. The approved scope, artifact destinations, retained files, baseline gaps, and verification results are recorded here. Rechecking the v7 preview migration found no containers using its earlier ticket layout.
