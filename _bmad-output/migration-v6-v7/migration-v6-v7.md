---
type: migration
title: Migrate IDApps artifacts to BMAD v7
status: draft
created: 2026-12-30
---

# Migrate IDApps artifacts to BMAD v7

## Proposed scope and decisions

- Use one `initiative-idapps` in `_bmad-output`, tracked in the IDApps repository. The configured repository topology is `monorepo`. Confirm that all source artifacts are in this repository and that no separate store or workspace is wanted.
- Preserve the PowerShell build record as `in-review`. Confirm whether to carry it forward now or finish the review first.
- Retain the existing ready-for-dev catalogue e2e story 6 plan, which has concrete acceptance criteria and an accompanying blocked preflight report. Confirm this exception to the usual v7 practice of folding unstarted plans into their entries.
- Use `.v6-v7-migration-backup-20261230-1051/` as the original snapshot. Recursive comparisons against `_bmad/` and `_bmad-output/` passed at creation. Its `.gitignore` excludes the snapshot from Git.
- Follow the migration guide's scoped Conventional Commits for the BMAD baseline and migration steps. Review the baseline's staged paths before committing. Exclude unrelated changes and backups.

## Source inventory and destinations

The verified backup contains the complete source inventory. The matching v6 signals are the dated architecture folder and three `specs/spec-*/SPEC.md` files. There is no `epics.md` or `sprint-status.yaml`. The catalogue e2e spec is the only one with `stories.yaml` and numbered build records.

| Source relative to `_bmad-output` | Proposed destination |
| --- | --- |
| `planning-artifacts/architecture/architecture-idapps-2026-11-13/` | Move the directory, memlog and all seven review files to `initiative-idapps/architecture-idapps-2026-11-13/`. Rename the main document to `architecture-idapps-2026-11-13.md` and repair paths. |
| `specs/spec-native-launcher/` | Keep the approved standalone contract and all companions in place as source material for the initiative. `AGENTS.md` points to this directory. |
| `specs/spec-powershell-commands/` | Keep the standalone contract and memlog in place as source material for the PowerShell backlog ticket. The native launcher contract refers to its `SPEC.md`. |
| `specs/spec-catalogue-e2e/` | Create `initiative-idapps/tickets/epic-catalogue-e2e/`. Convert the capability contract and the 31 story entries, preserve the six build records, move the related companions, validation, memlog and breakdown proposal with the epic, and archive the original `SPEC.md` and `stories.yaml` unchanged in `initiative-idapps/archive-v6/spec-catalogue-e2e/`. |
| `implementation-artifacts/deferred-work.md` | Preserve unchanged at `initiative-idapps/deferred-work.md` for triage. |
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
| 6 | Run scoped suites and aggregate fresh complete results | `ready-for-dev` plan, pending approval |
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
| `story-powershell-commands` | `in-review`, pending approval |
| `story-remove-dead-code` | `done` |
| `story-renovate-category-grouping` | `done` |
| `story-zip-catalogue-updates` | `done` |

Preserve the evidenced baseline revisions. The inventory found no baseline field for catalogue e2e story 6, cancellation, dead-code removal, or Renovate category grouping. Check their build records for an explicitly recorded equivalent before reporting the gaps.

## Path and configuration changes

- Tracked code, tests, scripts and CI search found no consumers of the proposed moved paths. `AGENTS.md:18` points agents to the native launcher contract, which this plan keeps at its existing path. Keeping the standalone specs in their original `SPEC.md` form also avoids having the v7 folding tool treat them as pre-release ticket spec folders.
- Rewrite live references inside the artifact store and resolve existing relative links from the new paths. Verification will distinguish existing dangling paths from changes introduced by the migration. Keep archived sources intact.
- Record `active_initiative = "initiative-idapps"` in `_bmad/custom/config.user.toml`. Keep the existing output folder and repository topology.
- Run the approved BMAD v6 cleanup for `modules.bmm.planning_artifacts`, `modules.bmm.implementation_artifacts`, and `modules.bmm.project_knowledge` after the artifact work. The cleanup report found no legacy files or unused customizations.

## Verification

Pending plan approval. Record each item from `.agents/skills/bmod-method/migration-1.toml` here before marking the migration done. Verify the complete inventory, Git moves, document integrity, ticket resolution and counts, status and baseline preservation, criteria for each story, requirement coverage, links, external readers, configuration, and backup exclusion. Recheck the v7 preview migration's detection rules afterward.
