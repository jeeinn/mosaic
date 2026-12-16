# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

> Note: Code release versions (SemVer) and product/design milestone labels (`V1.0` / `V1.1` / `V1.2` / `V1.3` in `PRD.md` & `ROADMAP.md`) are versioned independently.

## [Unreleased]

### Added

- **Stage pause, revise, and cancel (decision 2026-12-16)**: outer stages may set `pause_after` (default off, so existing flows keep auto-advancing). A pause waits until the stage's work is actually finished — the single-agent item, or the team synthesis item — and does not unlock downstream until the user continues. Follow-ups and redos create a new work-item round instead of reusing a succeeded item. `redo` is capped at 3 per run. Any node can cancel the whole run, including a run parked on `WaitFor`.
- **Agent team nodes dispatch through a lead**: a workflow stage is either one agent or one agent team. The team stores a lead, not an internal workflow. When the stage runs, the lead returns a decline or a DAG of at most 8 member tasks; the orchestrator validates and freezes child work items before they run. Members see only their brief, and the lead's closing step may only assemble member outputs. Preset scenes are one team stage plus human approval.
- **i18n frontend (stage 2B)**: lightweight typed i18n dictionary (`resources/js/lib/i18n/`, en-US as the base/default catalog with semantic English keys, zh-CN extending it with fallback to en-US, `t()` with params, locale-aware date/number formatting); all UI copy across pages, components, layout and composables converted to `t()`; Settings gains a language section calling `PATCH /api/v1/auth/me/preferences` and reloading; Register gains a language selector submitting `locale`; root `<html lang>` stays in sync.
- **i18n backend foundation (stage 2A)**: `users.locale` (user-scoped `zh-CN`/`en-US`, exact allowlist) with `GET/PATCH /api/v1/auth/me/preferences`; registration accepts optional `locale` and provisions default seeds in that language; `agents`/`teams`/`workflow_templates` gain nullable `seed_key` with partial unique `(organization_id, seed_key)` indexes, preset metadata is fully localized, and legacy known-name rows are stamped/reused without renaming; all `/api/v1` envelope `message` values come from the server message catalog (guests fixed `zh-CN`, no `Accept-Language`); Inertia shared `locale` prop and root `<html lang>`/`<title>` follow the stored locale.
- **i18n seed copy (stage 1)**: newly registered accounts get Chinese auto-provisioned default entity names/descriptions (`默认工作区`, `默认调研项目`, `默认调研智能体`, `默认调研智能体团队`, `默认调研流程`, `<用户名>的组织`). Only main-table name/description change; `agent_versions`/`workflow_versions` payload hashes stay unchanged. Bilingual UI and backend messages follow in stages 2A/2B (PRD AC-21, ROADMAP §3.10).
- **V1.4 Stage C**: Multi-repo Development clones (`.../{run}/{repo_id}/`, primary = first by id); `GET /api/v1/model-providers/{id}/models`; Agent/Team/Workflow publish on dedicated pages; Workspace list + create modals.
- **V1.4 Stage B (landed, 2026-12-14)**: SSH Deploy Key (`deploy_credentials`, private key only in `secrets`), SSH clone/probe, and controlled `git push` to `ai/task-*` after a `completed` run with a real `change.patch`. No auto-PR, no force push. Live check: audit §5.6.
- **V1.5 S1–S4 (landed, 2026-12-14)**: `application/` talks to VCS, webhooks, and the model catalog through domain Ports; `archcheck` rejects `providers`, `os/exec`, and `path/filepath` there. Integrity inspection and clone-directory GC are background jobs (`202` + poll), not request-path scans.
- **V1.5 P2-2 (landed, 2026-12-14)**: `stage_role` is the source of stage semantics (`stages_json` → plan → `work_items.stage_role`). Renaming a stage does not change dispatch. Human Gate keys off `requires_approval`.
- **V1.5 P2-1 (landed, 2026-12-15)**: workflow stages may declare `depends_on` (same-version stage names). A version with no dependencies keeps the legacy linear chain; once any stage declares one, an empty list is a parallel root. Agent matching falls back `agent_id` → responsibility → stage name and fails the plan when nothing matches (the `idx % len(enabled)` rotation is gone). The durable workflow still runs on a single worker, dispatching ready work items in dependency order: a failed branch blocks only its dependents, and join nodes wait for every dependency.
- **P2-3 (landed, 2026-12-15)**: if `workflows.Start` fails after the run row is committed, the run is CAS'd `queued → failed` instead of being orphaned. Config snapshots now carry `schema_version: 1` plus an empty `context.manifest_hash` (older snapshots count as version 0 and are not rehashed).
- **AC-19 (landed, 2026-12-15)**: Save a run's text artifact as a project document, and pre-check those artifacts when continuing from that mission. Empty project overview explains the next step. No new tables.
- **Artifact naming & provenance (2026-12-15)**: artifact filenames are derived at the tool layer as `report-{YYYYmmdd_HHiiss}-<主题段名>.md` (`patch-…` for diffs) instead of trusting the model's name; artifact lists carry `mission_title`/`project_name` labels; the artifacts library renders Markdown previews (PRD §4.3). Rejection messages for empty/oversized/binary artifacts are now distinct.
- **AC-20 (landed, 2026-12-15)**: workspaces are renameable; projects gain `status` (active/archived) with archive/unarchive (history stays readable, new missions rejected) and delete-only-while-empty (default project is archive-only). Unified toast + dialog primitives (reka-ui) replace ad-hoc inline messages.
- **V1.6-B (landed, 2026-12-15)**: Optional mission context refs (`document` / `artifact`) freeze into an append-only run manifest. The executor appends that text to the prompt. `derived_from` records "continue from this mission" and can be removed before the first run. Snapshot shape stays `schema_version` 1.
- **V1.6 hardening (landed, 2026-12-15)**: run detail shows the frozen context sources; mission detail manages draft context (remove refs / source mission) until the first run; documents gain PATCH and DELETE (frozen manifests keep their own copy); project overview stats count by status totals instead of the current page; artifact rows link to download.
- **Real-model baseline (2026-12-15)**: a full research run on Sensenova `sensenova-6.8-flash-lite` verified context injection, manifest freezing, artifacts and the approval gate end to end. The default LLM HTTP timeout rises from 45s to 120s - real gateways needed the headroom.
- **Mission reassignment (V1.6 closeout, 2026-12-15)**: `PATCH /api/v1/missions/{mission}` moves a mission to another project - the re-home for missions filed under the default project. Artifacts follow in the same transaction; missions with context refs or derived_from links (either side) are refused, and the detail-page control hides itself accordingly.
- **UI closeout (landed, 2026-12-14)**: cancel-run asks for confirmation (U-10); each model provider has a connection test (U-13); a single org/workspace header is plain text (U-14).
- **Private HTTPS read-only clone**: `project_repos.secret_id` binds org Secret for ephemeral authenticated clone. New write-back is the Stage B SSH path above; historical HTTPS tokens stay read-only.
- **Telemetry rename**: `mission_intent` replaces `scene_card_click`; `mission_submit.entry_source` is `quick_ask` \| `wizard` \| `preset`.
- **V1.3 UI surfaces**: Settings「Webhook / MCP」子页（Webhook Secret/端点 CRUD）；Run 详情失败 WorkItem「受控重试」；MCP ToolProvider 只读接入说明。

## [0.3.0] - 2026-12-13

Product milestone **V1.3**: MCP ToolProvider, custom Team Mission, Development sandbox integration, organization webhooks, and controlled WorkItem retry.

### Added

- **MCP HTTP ToolProvider (V1.3-T1)**:
  - `providers/mcp` JSON-RPC 2.0 HTTP client implementing `ToolProvider` (`tools/list` discovery + `tools/call` proxy) with PolicyEngine allow-list, timeout, response size cap, and SSRF guards; tools namespaced as `mcp.{server}.{tool}`.
- **Custom L3 Team Mission Closed Loop (V1.3-T2)**:
  - Workbench entry reusing `POST /api/v1/team-missions` to start missions from user-edited Agent / Team / WorkflowTemplate versions; cyclic candidate plans rejected with 422; cross-tenant team/workflow references denied.
- **Development Sandbox Integration (V1.3-T3)**:
  - Durable read-only clones under `storage/clones/...` and `sandbox.test.run` wired into the Development Tester stage (still no remote `git push` / auto-PR).
- **Organization Webhooks & Controlled WorkItem Retry (V1.3-T4)**:
  - `webhook_endpoints` + HMAC-SHA256 signed deliveries (`X-Mosaic-Signature` / timestamp / idempotency key) for `mission_run.completed|failed|waiting_approval|cancelled`; secrets via whitelist DTO.
  - `POST /api/v1/work-items/{id}/retry` for `failed→ready` with CAS + `work_item.retried` audit; run may resume `failed→running`.
- **Live HTTP regression script**: `scripts/live-e2e-v13.ps1` for local Web + worker smoke of V1.2/V1.3 paths.

## [0.2.0] - 2026-12-13

Product milestone **V1.2**: controllable L3 version editing, live run stream, org member RBAC, and sandbox test tool.

### Added

- **Controlled Append-Only Version Editing (V1.2-T1)**:
  - `PUT /api/v1/teams/{team}` and `PUT /api/v1/workflows/{workflow}` endpoints appending immutable `TeamVersion` / `WorkflowVersion` snapshots with Canonical JSON `payload_hash` and non-empty stage/member validation.
  - L3 version editing forms in `Overview.vue` for publishing new Agent (instructions, model, `allowed_tools`), Team (member roles), and Workflow (stages & approval gates) versions.
- **Incremental MissionRun Stream & Run Controls (V1.2-T2)**:
  - `GET /api/v1/mission-runs/{run}/stream?since=<cursor>` lightweight incremental polling API that skips full integrity hash recomputation during active runs and short-circuits unchanged responses (`changed: false`).
  - Frontend live stream polling, cooperative cancel button (`POST /api/v1/mission-runs/{run}/cancel`), and failure/abort reason banner.
- **Organization Member & 4-Level RBAC Management (V1.2-T3)**:
  - `PUT /api/v1/members/{member}` and `DELETE /api/v1/members/{member}` with strict 4-level RBAC, last-owner retention invariant, and transactional Append-Only `audit_logs` (`member.role_updated`, `member.removed`).
  - Settings page UI for inviting members, switching roles inline, and removing members.
- **Controlled Sandbox Test Execution Tool (V1.2-T4 Option B)**:
  - `sandbox.test.run` built-in tool (`runtime/tools/sandbox_exec.go`) supporting whitelisted test commands (`go test`/`go vet`, `npm test`, `pytest`) without shell interpretation, directory traversal protection, secret environment variable scrubbing, timeout enforcement, and 32KB output truncation.

## [0.1.0] - 2026-12-12

Initial public milestone release delivering the complete Mosaic MVP (`V1.0`, M0–M5) and `V1.1` scene & read-only workspace capabilities.

### Added

- **Engineering Foundation (M0)**:
  - Laravel Go `v0.3.0` + Vue 3 + Inertia + TypeScript (`vite-plus`) project scaffold.
  - Four hexagonal Port + Adapter boundaries (`orm`, `migration`, `queue`, `inertia`) with CI static architecture gate (`scripts/archcheck`) enforcing zero framework imports in `domain/` and `application/`.
  - SQLite WAL + foreign keys + `busy_timeout=5000` baseline, structured logging, `X-Request-ID` middleware, and single-host deployment assets (`deploy/Dockerfile`, `deploy/docker-compose.yml`).
- **Identity, Multi-Tenancy & Governance (M1)**:
  - `User`, `Organization`, `OrganizationMember`, `Workspace`, and 4-level RBAC with `TenantContext` enforcement and composite tenant foreign keys.
  - Idempotent first-login `Auto-Provision` (`user_bootstrap_states`) creating default org, workspace, project, team, and agent in a single transaction.
  - Unified `/api/v1` response envelope (`{code, message, data, request_id}`), cursor pagination, `Idempotency-Key` middleware, AES-256-GCM encrypted `Secret` storage with whitelist DTOs, and separated `events` vs Append-Only `audit_logs`.
- **Agent Runtime & Quick Ask (M2)**:
  - `ModelProvider` adapters (OpenAI-compatible, Anthropic, Mock) with integer minor-unit `UsageRecord` accounting.
  - Versioned `Agent` / `AgentVersion` (Append-Only), `ToolRegistry`, `PolicyEngine`, built-in tools, `NativeRuntime` tool-use loop with guardrails, and zero-config homepage Quick Ask (`team_id = NULL`, no `Mission.mode`).
- **Research Vertical Slice & Integrity Chain (M2.5)**:
  - Homepage Research scene card (`<= 3` steps, zero pre-configuration) delivering Markdown artifacts with tenant-isolated local storage and SHA-256 verification.
  - Dual-snapshot + `run_snapshots` / `evidence_ledger` Canonical JSON SHA-256 hash chain with Append-Only database triggers and product telemetry (`mission_intent`, `mission_submit`, `artifact_view`; `scene_card_click` deprecated).
- **Team Orchestration & Dual-DB Matrix (M3)**:
  - Versioned `Team`, `TeamVersion`, `WorkflowTemplate`, `WorkflowVersion`, Planner DAG validator, explicit state transition matrix with storage-layer CAS, and Durable Workflow `Orchestrator`.
  - SQLite + PostgreSQL dual-database CI test matrix (`AC-13`).
- **Reliability, Approvals & Quotas (M4)**:
  - Human Gate `Approval` pause/approve/reject flow (including `WaitingApproval -> Completed`).
  - `ExecutionLease` crash recovery, cooperative cancellation, deterministic side-effect idempotency keys, tenant/mission cost & call quotas, and rate-limited read-only integrity inspection (`integrity_check_runs`).
- **V1.0 Verification & Migration Drill (M5)**:
  - End-to-end 5-Agent Research Team (`Demo A`) and Worker crash recovery (`Demo C`) verification.
  - SQLite to PostgreSQL migration drill tool (`scripts/migrate-sqlite-to-pg`) with post-migration SHA-256 ledger verification.
- **V1.1 Scene Cards & Read-Only Workspace**:
  - Content scene card (`AC-12b`, 5-Agent team -> Human Approval -> `article.md`).
  - Development scene card (`AC-12c` / `Demo B`, public HTTPS read-only clone -> `change.patch` -> Human Approval, `project.kind = development`).
  - Four Provider boundaries (`ModelProvider`, `ToolProvider`, `VCSProvider`, `ExecutionHarness`).
  - Project knowledge documents management & tenant-scoped search, `project.file.read` sandbox tool, and read-only catalog views for members, quotas, audits, Agents, Teams, Workflows, and 4 snapshot hashes.

[Unreleased]: https://github.com/jeeinn/mosaic/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/jeeinn/mosaic/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/jeeinn/mosaic/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/jeeinn/mosaic/releases/tag/v0.1.0
