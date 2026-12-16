# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

> Note: Code release versions (SemVer) and product/design milestone labels (`V1.0` / `V1.1` / `V1.2` / `V1.3` in `PRD.md` & `ROADMAP.md`) are versioned independently.

## [Unreleased]

### Added

- **Document versions & archive (V1.8)**: append-only `document_versions` snapshots on document create/update and artifact-to-document save (legacy documents backfilled as version 1); `DELETE /api/v1/documents/{id}` now archives (hidden from lists/search/new context refs, history remains readable); version list/detail endpoints and UI history modal.
- **Context picker scale (V1.8)**: wizard context step adds debounced search across existing document/artifact list APIs (artifacts gain `q`), localStorage recent-use chips, artifact grouping by source mission, selected count and estimated token/quota hint; `context_refs` protocol unchanged.
- **User timezone preference (V1.8)**: `users.timezone` (IANA validated, default `UTC`) on `GET/PATCH /api/v1/auth/me/preferences` with partial updates; shared Inertia `timezone` prop, Settings timezone control, and timezone-aware date/time display while storage/hashes stay UTC.
- **User preferences page**: bottom-left sidebar user menu now opens a popup with Preferences and Log out; Preferences (`/preferences`) is a standalone page for timezone and account-level Appearance (`users.appearance`, values `auto`/`light`/`dark`, saved via `GET/PATCH /api/v1/auth/me/preferences` and applied for first paint from the server; `localStorage['mosaic-theme']` is only a guest fallback), while organization Settings keeps model/governance/integrations/integrity/language tabs.

### Fixed

- **V1.8 test follow-ups**: archive document action now uses a confirmation dialog with archive-specific copy and toast; project documents and workspace document lists add a "Show archived" toggle backed by `GET /api/v1/documents?include_archived=1` so archived documents' history stays reachable in the UI; project workbench and artifacts list now render timestamps via the user-timezone `formatDateTime` formatter (previously raw UTC).

## [0.4.0] - 2026-12-16

Product milestones **V1.4–V1.7** plus stage pause/revise/cancel. Run `go run . migrate` before upgrading.

### Added

- **Stage pause, revise & cancel**: stages can set `pause_after`; paused runs wait for `continue`; follow-up/redo create new work-item rounds (`redo` max 3); any node can cancel the whole run, including paused runs.
- **Team nodes & context continuity**: workflow stages bind one agent or one agent team (lead dispatches, orchestrator freezes member work); missions can reference project documents/artifacts frozen into append-only run manifests, continue via `derived_from`, save artifacts as documents, and reassign projects.
- **Project workspace & i18n**: Project page with Overview/Missions/Documents tabs; user-level `zh-CN`/`en-US` preference (`users.locale`, localized seeds/messages/UI, language switch) without renaming existing provisioned entities.
- **Development write-back**: SSH Deploy Keys, SSH clone/probe, and controlled `git push` to `ai/task-*` after a completed run with `change.patch`; multi-repo Development and provider model catalog.
- **Reliability & ops**: VCS/webhook/model-catalog Ports; background integrity inspection and clone GC jobs; explicit `stage_role` and `depends_on` DAG scheduling; orphan-run fix; dedicated read-only integrity inspection connection; official Laravel Go Agent Skills restored.

### Changed

- Workflow stages require explicit executors (`agent_id` / `team_id`); responsibility/stage-name fallback removed.
- Artifact filenames are derived server-side (`report-` / `patch-`); artifact lists include mission/project labels.
- Schema snapshots stay at `schema_version: 1`; new migrations apply with `go run . migrate`.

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

[Unreleased]: https://github.com/jeeinn/mosaic/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/jeeinn/mosaic/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/jeeinn/mosaic/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/jeeinn/mosaic/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/jeeinn/mosaic/releases/tag/v0.1.0
