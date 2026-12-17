# Mosaic — 领域基线（DOMAIN-MODEL）

> 本文是实体、命名、状态约束和 SQLite / PostgreSQL 跨库规则的唯一事实源。
> 表结构以 `database/migrations/2026_12_17_000010_mosaic_baseline.go` 为准。开发库用 `migrate:fresh` 重建，不为已删除的版本表、快照表、证据链表或资料版本表保留兼容。

## 1. 建模规则

1. 分开 Mission（目标）、MissionRun（一次运行）、WorkItem（节点）、Execution（一次模型尝试）、Artifact（交付物）。
2. `domain/` 只有实体、状态规则、错误和仓储接口，不导入框架、HTTP 或数据库驱动。
3. 租户资源带不可变 `organization_id`。查询和更新使用服务端 `TenantContext`，不接受客户端传入的组织 ID。
4. 状态变更必须同时通过 `domain/mission/state.go` 的迁移表，以及仓储层 `UPDATE ... WHERE organization_id = ? AND id = ? AND status = ?` 且 `rows_affected == 1`。Handler 不得直接改 `status`。
5. 禁止 `missions.mode`。任务形态由 `team_id`（可空）和工作流阶段执行者表达。

## 2. 命名

- 表名小写蛇形复数，列名小写蛇形。时间列以 `_at` 结尾，UTC。
- 状态是 `status` 字符串，不用数据库 `ENUM`。
- 主键是应用生成的 `<prefix>_<26 位 ULID>`。
- 智能体的 ID 前缀是 `agt_`。表名是 `agents`。指向智能体的列是 `agent_id`、`lead_agent_id`、`default_agent_id`。
- 工作流执行者 `executor_kind` 取 `agent` 或 `team`。单智能体工单的 `step` 是 `agent`。团队内部步骤是 `dispatch`、`advice`、`ruling`、`execute`。审批步骤是 `approval`。

## 3. 实体

| 实体 | 表 | 前缀 | 说明 |
|---|---|---|---|
| User | `users` | `usr_` | 账号。`locale` 仅 `zh-CN` / `en-US`；`timezone` 为 IANA 名，默认 `UTC`；`appearance` 为 `auto` / `light` / `dark` |
| Organization | `organizations` | `org_` | 租户边界 |
| OrganizationMember | `organization_members` | `mem_` | `owner` / `admin` / `member` / `viewer` |
| Workspace | `workspaces` | `ws_` | 项目与智能体团队的容器 |
| Project | `projects` | `prj_` | `status`（`active` / `archived`）。归档后不可新建任务 |
| Document | `documents` | `doc_` | 项目资料当前正文。`archived_at` 为空表示有效。没有资料版本表 |
| ProjectRepo | `project_repos` | `rep_` | 项目仓库 |
| DeployCredential | `deploy_credentials` | `dk_` | SSH Deploy Key 元数据。私钥只进 `secrets` |
| Artifact | `artifacts` | `art_` | 交付物，含 `content_sha256` |
| ModelProvider | `model_providers` | `mpv_` | 组织级模型配置。响应不带密钥明文 |
| Agent | `agents` | `agt_` | live 配置：名称、说明、`instructions`、模型、`capabilities_json`、`policies_json`、`status`、可选 `seed_key`。没有 `agent_versions` |
| Team | `teams` | `tm_` | 智能体团队。`members_json` 与 `lead_agent_id`。没有 `team_versions` |
| WorkflowTemplate | `workflow_templates` | `wft_` | live `stages_json`。没有 `workflow_versions` |
| Mission | `missions` | `msn_` | 目标。`team_id`、`default_agent_id` 可空 |
| MissionContextRef | `mission_context_refs` | `mcr_` | 草稿期引用的 Document 或 Artifact，`usage=context` |
| MissionRelationship | `mission_relationships` | `msr_` | 首版只写 `derived_from` |
| MissionRun | `mission_runs` | `run_` | 一次运行。`goal` 与 `background` 可在暂停后更新 |
| RunSpec | `run_specs` | `rsp_` | 提交时冻结的外层阶段图、计划、策略上限和当时复制的资料正文。Append-Only。不冻结智能体或团队正文 |
| RunControl | `run_controls` | 主键即 `mission_run_id` | durable workflow id 与暂停点 |
| WorkItem | `work_items` | `wi_` | 外层或团队内部节点 |
| Execution | `executions` | `exe_` | 一次模型尝试 |
| Approval | `approvals` | `apr_` | 人工审批。通过或驳回，不在这里修订目标 |
| Secret | `secrets` | `sec_` | 密文凭据 |
| UsageRecord | `usage_records` | `usg_` | Token 与费用，金额用整数微美元 |
| Quota | `quotas` | `qta_` | 组织配额 |
| Event | `events` | `evt_` | 产品与流转事件，带 `request_id` |
| AuditLog | `audit_logs` | `aud_` | 安全与审批审计。Append-Only，带 `request_id` |
| WebhookEndpoint | `webhook_endpoints` | `whk_` | 出站 Webhook |

`project_teams` 把项目和智能体团队做成多对多。`user_bootstrap_states` 保证首登置备幂等。

不存在、也不再创建：`agent_versions`、`team_versions`、`workflow_versions`、`run_snapshots`、`evidence_ledger`、`document_versions`、`run_revisions`。

## 4. 工作流不变式

- 非审批阶段必须二选一：`executor_kind=agent` 且 `agent_id` 指向本租户 active Agent，或 `executor_kind=team` 且 `team_id` 指向本租户 active 智能体团队并有团长。
- 审批阶段 `requires_approval=true`（或历史阶段名 `human_approval` / `approval`），不填执行者。
- `depends_on` 只引用同一模板里的阶段名。整份模板都没写依赖时，按顺序串成链。写了依赖之后，空列表表示根节点。成环和悬空依赖拒绝提交。
- 走到节点时按 ID 读当前智能体或团队。提交后不改外层阶段名单。
- `pause_after` 的阶段完成后，Run 进入 `paused`。`RevisePausedRun` 只在这个状态接受新目标或追加背景，并为当前节点开新一轮。
- 审批把 Run 带入 `waiting_approval`。决策是通过、驳回或取消，不改 `goal` / `background`。

Mission 状态：`draft`、`ready`、`running`、`waiting_approval`、`paused`、`completed`、`failed`、`cancelled`。

MissionRun 状态：`queued`、`planning`、`running`、`waiting_approval`、`paused`、`completed`、`failed`、`cancelled`。

完整迁移边在 `domain/mission/state.go`。改边时同时改该文件和调用它的仓储 CAS。终态 `completed` 与 `cancelled` 不能再迁出。`failed` 的 Mission 只可以回到 `running`。`paused` 只可以回到 `running` 或 `cancelled`。

## 5. 哈希与审计

- `run_specs` 与 `audit_logs` 有数据库级 Append-Only 触发器。业务代码不 UPDATE、不 DELETE 这两张表。
- Artifact 保存内容的 SHA-256。不维护按 run 递增的证据链。
- `events` 记产品行为。`audit_logs` 记审批、凭据和权限。两者都带 `request_id`，不混用。
- 日志、事件、错误和快照里不出现密钥明文。凭据 API 只用白名单 DTO。

## 6. 跨库规则

逻辑类型在应用层决定，不依赖某一种数据库的宽松转换。

| 逻辑类型 | 应用层 | SQLite | PostgreSQL |
|---|---|---|---|
| ID | `string` | `TEXT` | `TEXT` |
| 时间 | `time.Time` UTC | `TEXT` RFC3339 毫秒 | `TIMESTAMPTZ` |
| 布尔 | `bool` | `INTEGER` 0/1 | `BOOLEAN` |
| JSON 载荷 | 结构体 | `TEXT` | `JSONB` |
| 计数与金额 | `int64` | `INTEGER` | `BIGINT` |
| 状态 | `string` | `TEXT` | `TEXT` |

禁止：SQLite 专有语法和 `rowid` 业务依赖；把 FTS5 或 SQLite JSON 函数当成核心查询；`SELECT FOR UPDATE`；PostgreSQL 数组、`LATERAL`、`DISTINCT ON`；在领域层调用 `datetime('now')` 或 `NOW()`；把字符串写入整型列；迁移里写不能按驱动分支同时支持两种库的方言；用 JSON 代替外键；把驱动类型或 ORM Model 返回给业务层。

租户父表使用 `UNIQUE (organization_id, id)`。子表用复合外键引用它。费用不用浮点数。
