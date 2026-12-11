# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

> Note: Code release versions (SemVer) and product/design milestone labels (`V1.0` / `V1.1` / `V1.2` in `PRD.md` & `ROADMAP.md`) are versioned independently.

## [Unreleased]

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
  - Dual-snapshot + `run_snapshots` / `evidence_ledger` Canonical JSON SHA-256 hash chain with Append-Only database triggers and product telemetry (`scene_card_click`, `mission_submit`, `artifact_view`).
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

[Unreleased]: https://github.com/jeeinn/mosaic/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/jeeinn/mosaic/releases/tag/v0.1.0
