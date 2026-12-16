# Mosaic — 领域模型、状态机与跨库数据基线（DOMAIN-MODEL）

> 文档版本：v0.2（可执行基线）  
> 权威边界：本文档是 Mosaic **领域实体、命名与 ID 前缀规范、核心不变式、显式状态迁移矩阵、双快照/Append-Only/SHA-256 模型，以及 SQLite ↔ PostgreSQL 跨库兼容规范** 的唯一事实源（SSOT）。  
> 关联文档：产品边界见 `PRD.md`；系统分层与 Port+Adapter 边界见 `ARCHITECTURE.md`；演进顺序见 `ROADMAP.md`；代码红线见 `AGENTS.md`。

---

## 1. 领域建模原则

1. **五层执行链路分离**：严格区分目标（`Mission`）、一次执行过程（`MissionRun`）、具体任务节点（`WorkItem`）、单次 Agent 尝试（`Execution`）与交付成果（`Artifact`），禁止字段耦合或合并表。
2. **领域层纯净**：`domain/` 包仅包含纯 Go 值对象、实体、状态机规则、领域错误与仓储 Port 接口，**严禁导入任何 Laravel Go ORM、HTTP 或数据库驱动类型**。
3. **租户隔离内生**：所有租户资源实体均携带不可变 `organization_id`，由服务端从 `TenantContext` 注入。
4. **状态双闸门**：一切核心状态流转必须同时通过**领域层显式迁移矩阵**与**存储层 CAS 条件更新**。

---

## 2. 统一术语、命名规范与 ID 前缀基线

### 2.1 命名约定

- **表名**：小写蛇形复数（如 `mission_runs`、`work_items`、`agent_versions`）。
- **列名**：小写蛇形单数（如 `organization_id`、`created_at`、`payload_hash`）。
- **时间字段**：统一使用 `_at` 后缀，UTC RFC3339 毫秒级精度（`2026-12-11T09:30:00.000Z`）。
- **状态字段**：统一命名为 `status`，使用小写蛇形字符串常量（如 `waiting_approval`），不使用数据库 `ENUM`。
- **主键**：应用层生成的 **带前缀 ULID**（格式：`<prefix>_<26位ULID>`），具备字典序时间单调性、不依赖数据库自增序列，且日志排查一眼识别实体类型。
- **交付物文件名（`Artifact.name`）**：由工具层统一派生，规则 `report-{YYYYmmdd_HHiiss}-<主题段名>.md`（Code Patch 场景为 `patch-…-<段名>.patch`/`.diff`）。时间戳取服务端本地时间；`<主题段名>` 取 Mission 标题按 `：:，,、;；/|（(【[` 切出的首段，去除文件系统非法字符、截 16 字符、空则回退「报告」。模型给出的 `name` 只决定类型与扩展名，不决定最终文件名。
- **读模型标签**：`artifacts` 列表视图附带 `mission_title` / `project_name`（JOIN 派生，非存储列），仅供界面展示溯源，不参与任何一致性校验。
- **项目生命周期（`projects.status`）**：`active` / `archived`。归档保留全部历史与证据（可读可下载）但拒绝新建任务（`shared.ErrStateConflict`）；删除仅当项目无任何 `missions`/`documents`/`artifacts`/`project_repos` 引用（D1），且 bootstrap 默认项目只可归档、不可删除。工作区仅 `name` 可改。
- **用户级 locale（`users.locale`，V1.7）**：`TEXT NOT NULL DEFAULT 'zh-CN'`；仅允许精确的 `zh-CN` / `en-US`（trim 后空串回退 `zh-CN`，不做大小写折叠）。归属用户账号，不进入组织/租户设置；`GET/PATCH /api/v1/auth/me/preferences` 仅操作会话用户。
- **用户级时区（`users.timezone`，V1.8）**：`TEXT NOT NULL DEFAULT 'UTC'`；IANA 时区名（由 Go `time.LoadLocation` 校验，二进制内嵌 `time/tzdata`；trim 后空串回退 `UTC`）。归属用户账号，经同一 preferences 接口只读写会话用户；服务端存储/哈希/审计时间仍为 UTC，仅前端展示按该时区转换。
- **用户级外观（`users.appearance`，V1.8 改进）**：`TEXT NOT NULL DEFAULT 'auto'`；仅允许 `auto` / `light` / `dark`（trim + 小写归一，空串回退 `auto`；`auto` 跟随系统）。归属用户账号，经同一 preferences 接口只读写会话用户，跨浏览器/设备生效；`localStorage['mosaic-theme']` 仅作为游客首屏兜底缓存。
- **文档版本与归档（`documents.archived_at` / `document_versions`，V1.8）**：`documents` 保存当前最新内容与 `archived_at`（NULL=active；`DELETE /api/v1/documents/{document}` 改为归档）；每次新建或内容修改在同一事务向 `document_versions`（Append-Only）追加不可变快照（`version_number` 从 1 递增，含 `title`/`content`/`content_sha256`/`created_by_user_id`）。归档后列表/检索默认隐藏（`include_archived=1` 可显式查看归档资料及历史版本）且不可用于新上下文引用，但版本历史仍可读；已冻结 Run Manifest 不受影响。
- **系统种子键（`seed_key`，V1.7）**：`agents`、`teams`、`workflow_templates` 各增可空 `seed_key TEXT` 与部分唯一索引 `(organization_id, seed_key) WHERE seed_key IS NOT NULL`（组织内共享，用户自建资源为 `NULL`）。系统置备先按 `seed_key` 复用（含已归档行），未命中则在 `seed_key IS NULL` 行中按系统已知名（英文原名 / zh-CN / en-US）打键复用（active 优先、同状态最小 id，不改名），均未命中才插入当前 locale 新行；`instructions` 与 `stages_json` 不翻译、不参与 `seed_key`。

### 2.2 核心实体术语与 ID 前缀表

| 领域模块 | 实体名 | 表名 | ID 前缀 | 职责定义 |
|---|---|---|---|---|
| Identity & Tenancy | `User` | `users` | `usr_` | 平台登录账号（含 `locale`：`zh-CN` / `en-US`；`timezone`：IANA 时区名，默认 `UTC`；`appearance`：`auto` / `light` / `dark`，默认 `auto`） |
| Identity & Tenancy | `Organization` | `organizations` | `org_` | 租户、隔离与配额主边界 |
| Identity & Tenancy | `OrganizationMember` | `organization_members` | `mem_` | 用户在组织中的角色成员关系 |
| Identity & Tenancy | `Workspace` | `workspaces` | `ws_` | 组织内的项目与智能体团队容器 |
| Project & Knowledge | `Project` | `projects` | `prj_` | 工作上下文、资料与成果容器（含 `kind`） |
| Project & Knowledge | `Document` | `documents` | `doc_` | 项目参考资料与文本上下文的当前头（含 `archived_at` 归档/软删时间） |
| Project & Knowledge | `DocumentVersion` | `document_versions` | `dvr_` | 文档不可变版本快照（Append-Only；`version_number` 从 1 递增） |
| Project & Knowledge | `ProjectRepo` | `project_repos` | `rep_` | 项目关联代码仓（V1.4-B 主路径为 SSH URL）；可选 `deploy_credential_id`；历史 `secret_id` HTTPS 只读可暂存 |
| Project & Knowledge | `DeployCredential` | `deploy_credentials` | `dk_` | 项目/工作区作用域 SSH Deploy Key 元数据（公钥可展示；私钥经 `secret_id` 密存） |
| Project & Knowledge | `Artifact` | `artifacts` | `art_` | 独立可追溯的交付成果对象 |
| Agent & Capability | `ModelProvider` | `model_providers` | `mpv_` | 组织级模型提供商配置 |
| Agent & Capability | `Agent` | `agents` | `agt_` | 智能体逻辑标识（`status`: `active` / `archived`；可选 `seed_key` 标识系统预设） |
| Agent & Capability | `AgentVersion` | `agent_versions` | `agv_` | 不可变的 Agent 配置快照（指令 / `model_provider_id`+`model_name` / 策略）；同名模型靠 Provider 区分网关 |
| Agent & Capability | `ToolPermission` | `tool_permissions` | `tpm_` | Agent/策略级工具授权声明 |
| Team & Workflow | `Team` | `teams` | `tm_` | 智能体团队（Agent Team，非注册用户团队）：可复用 Agent 组合，可作为工作流阶段执行者（`status`: `active` / `archived`；可选 `seed_key`） |
| Team & Workflow | `TeamVersion` | `team_versions` | `tmv_` | 不可变成员快照，含 `lead_agent_id`（必须是启用成员）。职责标签供团长派活，不用于阶段名匹配 |
| Team & Workflow | `WorkflowTemplate` | `workflow_templates` | `wft_` | 协作流程模板定义（`status`: `active` / `archived`；可选 `seed_key`） |
| Team & Workflow | `WorkflowVersion` | `workflow_versions` | `wfv_` | 不可变的 Workflow 模板快照 |
| Mission & Execution | `Mission` | `missions` | `msn_` | 用户提交的目标定义 |
| Mission & Execution | `MissionContextRef` | `mission_context_refs` | `mcr_` | 草稿期可选的 Document / Artifact 引用；`usage` 首版只写 `context` |
| Mission & Execution | `MissionRelationship` | `mission_relationships` | `msr_` | 任务关系；首版只写 `derived_from` |
| Mission & Execution | `RunContextManifest` | `run_context_manifests` | `rcm_` | 一次 Run 冻结的上下文正文与哈希（Append-Only） |
| Mission & Execution | `MissionRun` | `mission_runs` | `run_` | Mission 的一次实际运行实例（绑定四版本快照） |
| Mission & Execution | `RunSnapshot` | `run_snapshots` | `snp_` | 配置快照根节点与 `config_snapshot_hash`（Append-Only） |
| Mission & Execution | `EvidenceEntry` | `evidence_ledger` | `evd_` | 按 `mission_run_id` 分片的 SHA-256 证据链节点（Append-Only） |
| Mission & Execution | `WorkItem` | `work_items` | `wi_` | MissionRun DAG 中的具体工作任务节点 |
| Mission & Execution | `Execution` | `executions` | `exe_` | Agent 对 WorkItem 的一次实际执行尝试 |
| Mission & Execution | `Approval` | `approvals` | `apr_` | Human Gate 人工审批记录 |
| Mission & Execution | `RunControl` | `run_controls` | 无独立前缀（主键 `mission_run_id`） | 每次 Run 的 durable workflow id、停点工单与暂停令牌（可变控制态） |
| Mission & Execution | `RunRevision` | `run_revisions` | `rvr_` | Append-Only 修订说明（`followup` / `redo`），不改 Goal 与快照 |
| Platform & Governance | `Secret` | `secrets` | `sec_` | 加密存储的凭据（API Key 等） |
| Platform & Governance | `UsageRecord` | `usage_records` | `usg_` | 模型调用 Token 与费用记录 |
| Platform & Governance | `Quota` | `quotas` | `qta_` | 组织/项目级资源与成本配额 |
| Platform & Governance | `Event` | `events` | `evt_` | 系统状态变化与产品行为事件 |
| Platform & Governance | `AuditLog` | `audit_logs` | `aud_` | 安全与管理操作不可变审计记录 |
| Platform & Governance | `IntegrityCheckRun` | `integrity_check_runs` | `chk_` | 只读完整性巡检任务记录 |
| Platform & Governance | `WebhookEndpoint` | `webhook_endpoints` | `whk_` | 组织级出站 Webhook（事件订阅 + Secret 签名） |

---

## 3. 六大领域模块与核心关系

### 3.1 领域模块划分

1. **Identity & Tenancy**：`User`、`Organization`、`OrganizationMember`（Role: `owner`/`admin`/`member`/`viewer`）、`Workspace`、`UserBootstrapState`（自动置备幂等锚点）。
2. **Project & Knowledge**：`Project`、`Document`、`ProjectRepo`、`Artifact`。
3. **Agent & Capability**：`Agent`、`AgentVersion`、`ModelProvider`、`Tool`（代码注册表 + 权限配置）、`ToolPermission`。
4. **Team & Workflow**：`Team`、`TeamVersion`、`TeamMember`、`WorkflowTemplate`、`WorkflowVersion`。
5. **Mission & Execution**：`Mission`、`MissionRun`、`WorkItem`、`Execution`、`Approval`。
6. **Platform & Governance**：`Secret`、`UsageRecord`、`Quota`、`Event`、`AuditLog`、`IntegrityCheckRun`、`WebhookEndpoint`。

### 3.2 核心实体关系拓扑

```text
Organization (org_)
  ├── OrganizationMember (mem_) ── User (usr_)
  ├── WebhookEndpoint (whk_) ── Secret (sec_)
  ├── ModelProvider (mpv_) ── Secret (sec_)
  ├── Agent (agt_) ── AgentVersion (agv_) [Append-Only]
  ├── WorkflowTemplate (wft_) ── WorkflowVersion (wfv_) [Append-Only]
  ├── Quota (qta_) / UsageRecord (usg_) / AuditLog (aud_) [Append-Only] / Event (evt_)
  └── Workspace (ws_)
        ├── Team (tm_) ── TeamVersion (tmv_) [Append-Only]
        │                  └── TeamMember ── AgentVersion (agv_)
        └── Project (prj_) [kind: general | research | content | development]
              ├── Document (doc_)
              ├── ProjectRepo (rep_) [0..N, 只读]
              └── Mission (msn_) [team_id 可空, 禁止 mode 字段]
                    └── MissionRun (run_) [冻结四版本快照 + 哈希链根]
                          ├── WorkItem (wi_) [DAG 节点, 依赖列表]
                          │     └── Execution (exe_) [终态不可变 + 哈希链节点]
                          ├── Approval (apr_) [Append-Only 决策记录]
                          └── Artifact (art_) [内容 SHA-256 + 追溯来源]
```

> 说明：`Team` 与 `Project` 通过中间关联表 `project_teams(organization_id, project_id, team_id)` 支持多对多复用。

---

## 4. 关键业务建模红线与不变式

### 4.1 禁令：严禁新增 `Mission.mode` 字段

为避免模式枚举膨胀和条件分支污染（历史项目教训），**严禁在 `missions` 表或 `Mission` 领域实体中新增 `mode` 字段**（如 `chat`/`solo`/`team`/`dev`）。

不同任务形态必须由**正交业务属性组合**表达：

| 运行形态 | `mission.team_id` | `project.kind` | `project_repos` 数量 | 执行路径 |
|---|---|---|---|---|
| **Quick Ask（快速提问）** | `NULL`（业务语义等价 `team_id=0`，无智能体团队绑定） | `general` / 任意 | `0` | 直连单 Agent `NativeRuntime`（跳过 Planner/Orchestrator） |
| **M2.5 单 Agent Research 切片** | `NULL`（指定 `default_agent_id`） | `research` | `0` | 单 Research Agent + 工具，生成 Markdown Artifact |
| **多 Agent 协作 Mission** | 非空 `tm_...` | `research` / `content` | `0` | Planner 生成 DAG → Orchestrator 调度多 Agent |
| **Development 只读 Patch（V1.1）** | 非空 `tm_...`（或单 Agent） | `development` | `>= 1` | 只读克隆**项目已登记**仓库 → 本地生成 Patch Artifact → 人工审批 |

> 注：因主键采用带前缀字符串 ULID，`team_id` 外键列允许为 `NULL` 表示“无 Team 绑定”（与评估建议中的 `team_id=0` 语义完全一致，同时满足 SQLite/PostgreSQL 外键约束，无需伪造 `id='0'` 的脏记录）。

### 4.1a 编排配置与发起路径

- **`deploy_credentials`**：归属 Organization；`scope_type`=`project`|`workspace` + `scope_id`。公钥/指纹可 API 返回；私钥仅存 `secrets`（`provider_type=ssh_deploy_key`）。解析优先级：仓绑定 `deploy_credential_id` → Project 默认钥 → Workspace 默认钥。
- **`project_repos`**：归属 Project；经 `GET/POST/DELETE /api/v1/project-repos` 管理。**V1.4-B 新登记**须为 SSH URL（`git@host:path` / `ssh://git@host[:port]/path`），可绑定 `deploy_credential_id`；允许已登记仓的私网主机。历史 `secret_id` HTTPS 只读可暂存。快照/Event 至多记录 id，禁止密文。不做 Agent↔Repo ACL。
- **多仓执行语义（Development）**：列表按 `id ASC` 稳定排序。执行时按序克隆**全部**已登记仓到 `storage/clones/{workspace}/{project}/{run}/{repo_id}/`；**第一项 = primary**（`sandbox.test.run` 默认 cwd）；每仓解析 DeployCredential（SSH）或回退历史 HTTPS `secret_id`；任一仓克隆失败则该 WorkItem 失败。受控 push 仅 `ai/task-*` 分支。不做并行分仓、跨仓统一 diff、Agent↔Repo ACL、自动 PR。
- **归档**：Agent / Team / WorkflowTemplate 的产品「删除」= `status=archived`；列表与向导下拉仅显 `active`；版本表仍 Append-Only（禁止物理删 version 行）。
- **Project 工作台（V1.6-A）**：`projects.name` / `projects.description` 可经 `PATCH /api/v1/projects/{project}` 修改（`kind` 创建后不可变）；任务/交付物/资料的 `project_id` 过滤是查询参数，不新增实体或关联表。
- **任务补挂项目（V1.6 收官）**：`missions.project_id` 可经 `PATCH /api/v1/missions/{mission}` 显式改挂到正确项目（Quick Ask 未指定项目时落默认项目，创建路径总会带项目；「未归属」仅为防御态）。前置：目标 Project 同租户存在；任务**没有**上下文引用、**没有** `derived_from` 关系（任一方向）。有 Run 时同事务把其 `artifacts.project_id` 随迁（产物证据哈希不含 `project_id`，历史证据链不受影响）；冻结清单不改。不支持"取消挂接"（`project_id` 不允许清空）。
- **结构化发起**：`POST /api/v1/team-missions` 以 `project_id` + `workflow_template_id` + `goal` 为主；可选 `execute_now`（默认 `true`）。`false` 时仅建 `ready` Mission（持久化 `workflow_template_id`），不建 Run；`POST /api/v1/missions/{id}/execute` 再建 Run 并启动。`team_id` 可空：它只表示任务关联的智能体团队，不要求覆盖每个单智能体阶段。阶段执行者写在 `StageSpec` 上。preset 任务仍绑定智能体团队，外层流程是一个团队节点加人工确认。Development preset 入参为 `project_id`（+ topic），拒绝裸 `repo_url` 成功路径；`<1` 仓则明确错误。旧 preset 工作流若还是钉死 Agent 的阶段链，预设置备会追加新版本，不回写。
- **StageSpec**：`name` / **`executor_kind`**（`agent`｜`team`）/ **`agent_id`** / **`team_id`** / **`stage_role`** / **`depends_on`** / `requires_approval`。非人工审批阶段二选一：`agent` 必须指向同租户 active Agent，`team` 必须指向同租户 active Team 且其当前版本有团长。人工审批阶段不绑定执行者。不再按职责或阶段名匹配，也不再 `idx % len`。`depends_on` 是同一版本内的阶段名；整份版本都没写 `depends_on` 时，每个节点依赖上一个非审批阶段；任一阶段写了 `depends_on` 后，空列表为无上游根节点，非空列表只连点名阶段。成环与悬空依赖由既有 DAG 校验拒绝。
- **配置快照 `schema_version`（P2-1 起为 1）**：新 Run 的配置根载荷必须带 `schema_version=1`、既有四段配置引用、`plan_snapshot`，以及 `context.manifest_hash`（尚无上下文时为空字符串）。缺 `schema_version` 的历史快照视为版本 0，完整性校验不重算其哈希。V1.6-B 只填写 `manifest_hash`，不改变载荷形状。Manifest 正文落独立 Append-Only 表 `run_context_manifests`（见 §6.1a），不写入 `evidence_ledger`。
- **`stage_role`（V1.5 / P2-2，显式语义，禁止再靠阶段名猜）**：取值 `planning｜research｜report｜writing｜develop｜test｜review｜other`，落 `workflow_versions.stages_json` 与 `work_items.stage_role`。执行器按 **role** 决定特殊行为（`report/writing` 的提示前缀、`develop/test` 的仓库克隆与 `sandbox.test.run` 工作目录）；`stage_name` 仅作展示，用户可任意重命名而不改变行为。
- **兼容与回退**：`stage_role` 为空时按旧规则从 `stage_name`（`report`/`writing`/`develop`/`test`）推断，仅用于历史版本；新建/改版工作流必须显式写入 role。`human_approval` 阶段以 `requires_approval=true` 为准，名称判断仅为兼容。
- **智能体团队节点**：`Team` 不是注册账号用户团队。团队版本记录 `lead_agent_id`。团队节点先跑团长；通过校验的子工单带 `parent_node_key`，收尾工单依赖全部出口。内部计划以 `team_plan` 证据冻结，不回写 Append-Only 的 `run_snapshots`。成员之间不通信。
- **阶段暂停与修订（2026-12-16）**：`StageSpec.pause_after` 缺省 false（自动继续）。停点用 `running → paused`，继续用 `paused → running`，不复用审批表。`work_items.round` 从 1 起，`supersedes_work_item_id` 指向被取代的工单；`succeeded` 不回退。`run_controls` 保存 `durable_workflow_id`、`pause_work_item_id`、`pause_token`。`run_revisions` Append-Only，记录 `followup` / `redo` 说明；同一 Run 的 `redo` 最多 3 条。终止走已有 `cancelled`，并结束挂起的工作流。

- **JSON 列消费**：`tool_calls_json` / `payload_json` / 快照类列在跨库（SQLite TEXT vs PG JSONB）回读时空白可能不同；**禁止**把 DB 原文当字符串参与哈希/幂等/测试断言，须先 `json.Unmarshal`（或 Canonical JSON）再比较。框架表 `sessions` / `jobs` / `cache` / `workflow_*` 由 Laravel Go 管理：`sessions.user_id` 必须为 TEXT（与 `usr_` ULID 对齐）；其余框架表类型豁免业务十条禁令但不得被业务代码依赖其方言特性。

### 4.2 `Event` 与 `AuditLog` 严格边界

| 维度 | `Event`（`events` 表） | `AuditLog`（`audit_logs` 表） |
|---|---|---|
| 核心语义 | 系统状态变化、异步流转信号、**产品行为埋点** | **谁在何时对何种敏感资源做了何种操作及结果** |
| 典型记录 | `mission.started`、`work_item.succeeded`、**`mission_intent`、`mission_submit`、`artifact_view`** | 登录/退出、成员权限变更、Secret 创建/轮换/撤销、Approval 审批决定、跨租户拒绝、Quota 变更 |
| 不可变保护 | 只追加写入（推荐），允许按保留策略归档 | **强制 Append-Only（数据库触发器硬拒绝 UPDATE/DELETE）** |
| 必填上下文 | `organization_id`, `event_type`, `actor_user_id`(可空), `request_id`, `payload_json`, `occurred_at` | `organization_id`, `actor_user_id`, `action`, `target_type`, `target_id`, `result`, `request_id`, `payload_hash`, `created_at` |

### 4.3 Auto-Provision（首登自动置备）幂等约束

为防止新用户首次登录时的并发请求（如前端同时触发多个接口或重复回调）产生两套默认实体：

1. 建立幂等锚点表 `user_bootstrap_states`：
   - 主键：`user_id TEXT PRIMARY KEY`（唯一约束保证同一用户至多初始化一次）；
   - 记录 `default_organization_id`、`default_workspace_id`、`default_project_id`、`default_team_id`、`default_agent_id`、`bootstrapped_at`。
2. 置备逻辑必须在**单个数据库事务**内执行：先尝试插入 `user_bootstrap_states(user_id, ...)`（或查重 + 唯一冲突捕获），冲突时直接回滚并返回已存在的默认实体 ID 集合。
3. 默认实体名称/说明按注册时的 `users.locale` 生成（zh-CN 默认 / en-US）；**语言切换不重命名已置备实体**。默认流程种子写入 `seed_key = 'bootstrap:default_research_flow'`，回填按“已有 seed_key → 已知名打键 → 存在 active 流程则 no-op → 插入”顺序幂等执行；preset 种子使用 `preset:<scene>:team|workflow|agent:<role>` 稳定键并遵循同一打键规则（含已归档行，不改名）。

### 4.4 凭据响应白名单 DTO 契约

针对 `Secret` 与 `ModelProvider` 的一切对外读取/列表/创建响应：

- **禁止**直接将数据库 Model、ORM Struct 或 `auth_config` JSON 序列化为 HTTP/Inertia 响应。
- **强制**经过显式白名单 DTO（如 `SecretSummaryDTO`），仅允许包含以下字段：
  - `secret_id`（`sec_...`）
  - `name`
  - `scope`（`organization`）
  - `provider_type`（如 `openai`、`anthropic`）
  - `masked_preview`（固定掩码规则，如前 3 后 4，其余 `***`，总长短于 10 则全掩码 `***`）
  - `status`（`active` / `revoked`）
  - `created_at` / `updated_at`
- 严禁返回明文密钥、密文原文、加密 IV/Nonce 或完整密钥哈希。

---

## 5. 显式状态迁移矩阵与双闸门契约

### 5.1 双闸门不变量（领域层 + 存储层）

1. **领域层闸门**：每个状态实体在 `domain/` 中定义纯函数 `CanTransition(from, to) bool` 与迁移表，**未在下列矩阵显式列出的任何迁移边一律返回领域错误 `ErrInvalidStateTransition`**。HTTP Handler 严禁直接给 `.Status` 赋值落库。
2. **存储层 CAS 闸门**：Repository 执行状态变更时，**必须使用条件更新（Compare-And-Swap）**：
   ```sql
   UPDATE mission_runs
   SET status = ?, version = version + 1, updated_at = ?
   WHERE organization_id = ? AND id = ? AND status = ?;
   ```
   更新后必须校验 `rows_affected == 1`。若 `rows_affected == 0`，统一返回领域错误 `ErrStateConflict`（表明并发已被他人修改或前置状态不匹配），绝不静默覆盖。

### 5.2 `Mission` 状态迁移矩阵

| 当前状态 (`from`) | 允许目标状态 (`to`) | 触发条件 / 说明 |
|---|---|---|
| `draft` | `ready` | 校验必填目标与上下文通过 |
| `draft` | `cancelled` | 用户放弃草稿 |
| `ready` | `running` | 启动首个 `MissionRun` |
| `ready` | `cancelled` | 启动前用户取消 |
| `running` | `waiting_approval` | 命中 Human Gate 节点，暂停等待人工决策 |
| `running` | `paused` | 用户手动暂停或系统限流挂起 |
| `running` | `completed` | 全部必选阶段与产物交付完成 |
| `running` | `failed` | 不可恢复错误或超配额/重试耗尽 |
| `running` | `cancelled` | 用户主动取消 |
| `waiting_approval` | `running` | 人工批准，后续仍有未执行阶段需继续推进 |
| `waiting_approval` | **`completed`** | **人工批准的是最终交付审批门（Human Gate 为末节点），直接完结** |
| `waiting_approval` | `failed` | 人工驳回且无自动返工路径，或审批超时失败 |
| `waiting_approval` | `cancelled` | 审批等待期间用户取消 Mission |
| `paused` | `running` | 用户恢复执行 |
| `paused` | `cancelled` | 暂停期间用户取消 |
| `failed` | `running` | 发起新的重试 `MissionRun` |
| `completed` / `cancelled` | *（终态，无出边）* | 禁止任何迁移 |

### 5.3 `MissionRun` 状态迁移矩阵

| 当前状态 (`from`) | 允许目标状态 (`to`) | 说明 |
|---|---|---|
| `queued` | `planning`, `running`, `cancelled`, `failed` | Quick Ask / 单 Agent 可直接 `queued → running`；多 Agent 经 `planning` |
| `planning` | `running`, `failed`, `cancelled` | Planner 生成合法 DAG 并通过 Orchestrator 验证后入 `running` |
| `running` | `waiting_approval`, `paused`, `completed`, `failed`, `cancelled` | 正常执行推进 |
| `waiting_approval` | `running`, **`completed`**, `failed`, `cancelled` | 与 `Mission` 保持一致，显式支持末节点审批直达 `completed` |
| `paused` | `running`, `cancelled` | 暂停恢复或取消 |
| `failed` | `running` | **人工受控 WorkItem 重试（V1.3-T4）**：仅经显式 API 拉回 `running` 以重试失败节点；整单重开仍应新建 `MissionRun` |
| `completed` / `cancelled` | *（终态，无出边）* | 禁止任何迁移 |

### 5.4 `WorkItem` 状态迁移矩阵

| 当前状态 (`from`) | 允许目标状态 (`to`) | 说明 |
|---|---|---|
| `pending` | `ready`, `blocked`, `cancelled` | 所有上游 DAG 依赖满足后入 `ready`；上游失败入 `blocked` |
| `ready` | `running`, `blocked`, `cancelled` | Orchestrator 签发 Execution Lease 后入 `running` |
| `running` | `succeeded`, `failed`, `ready`, `cancelled` | 可重试失败且未耗尽配额时经策略回退 `ready` 安排下一次 `Execution`；耗尽则入 `failed` |
| `blocked` | `ready`, `cancelled` | 上游修复/重试成功后可解除阻塞 |
| `failed` | `ready` | **人工受控重试（V1.3-T4）**：仅允许经显式 API 回到 `ready` 并创建**新** `Execution`；禁止改写已 seal 的历史 Execution |
| `succeeded` / `cancelled` | *（终态，无出边）* | 禁止复用终态节点 |

### 5.5 `Execution` 状态迁移矩阵

| 当前状态 (`from`) | 允许目标状态 (`to`) | 说明 |
|---|---|---|
| `leased` | `running`, `failed`, `cancelled` | Worker 领取租约并开始执行 |
| `running` | `succeeded`, `failed`, `timed_out`, `cancelled` | 到达终态时计算并写入执行快照 `payload_hash` |
| `succeeded` / `failed` / `timed_out` / `cancelled` | *（终态，不可变）* | 终态后受 Append-Only 约束保护，禁止任何二次修改 |

### 5.6 `Approval` 状态迁移矩阵

| 当前状态 (`from`) | 允许目标状态 (`to`) | 说明 |
|---|---|---|
| `pending` | `approved`, `rejected`, `expired`, `cancelled` | 决策落库后记录审批人、时间、关联快照哈希与 `payload_hash`，进入终态不可再改 |

---

## 6. 双快照、Append-Only 与 SHA-256 完整性模型

> 本节为 Mosaic 核心差异化能力（配置+执行双快照 + Append-Only + SHA-256）的权威数据契约。

### 6.1 配置快照（四版本冻结）

每次创建 `MissionRun` 时，系统必须在启动前冻结并持久化以下四份不可变快照引用与完整内容哈希，确保未来修改配置绝不影响历史记录：

1. **`workflow_version_id`**（`wfv_`）+ `workflow_snapshot_hash`
2. **`team_version_id`**（`tmv_`，单 Agent 模式可为 `NULL`）+ `team_snapshot_hash`
3. **`agent_version_ids`**（参与的所有 `agv_` 集合，含 Instructions / Model / Policies）+ `agents_snapshot_hash`
4. **`mission_plan_snapshot`**（经 Orchestrator 验证通过的 DAG JSON 与运行参数限制，如 max_tokens / max_cost / timeout）+ `plan_snapshot_hash`

上述四项合成为 `MissionRun` 的 **配置根哈希 `config_snapshot_hash`**（`run_snapshots` 表，Append-Only）。自 P2-1 起，参与哈希的 Canonical JSON 另含 `schema_version`（新 Run 为 `1`）与 `context.manifest_hash`。无引用时哈希为空字符串。有引用时，V1.6-B 把该字符串设为 `run_context_manifests.manifest_hash`，不改变载荷形状。历史行没有这两个字段，按版本 0 原样校验。

### 6.1a 上下文引用与 Run 清单（V1.6-B）

- **来源只有两类**：`document`、`artifact`。引用必须属于同一 Organization，且与 Mission 同一个 Project。
- **`mission_context_refs`**：Mission 还没有任何 MissionRun 时可以增删。出现 Run 之后拒绝增删。`usage` 只写 `context`。`source_hash` 对 Document 可空（正文在冻结时读取）；Artifact 记录其已有 `content_sha256`。
- **`mission_relationships`**：`relation_type` 只写 `derived_from`（`source_mission_id` 是被延续的任务，`target_mission_id` 是新任务）。同一套两段式：目标 Mission 尚无 Run 时可删。不驱动执行，也不叫 `depends_on`。
- **`run_context_manifests`**：Append-Only。正文是 Canonical JSON：`documents[]` 含当时的 `id/title/content/content_sha256`，`artifacts[]` 只含 `id/name/content_sha256`。`manifest_hash` 是这份正文的 SHA-256。不把正文写入 `evidence_ledger`。之后修改 Document 不影响已写入的清单。
- **交付物存成资料（AC-19）**：复制 Artifact 当时的 UTF-8 正文，新建一条同项目 `documents` 行并写入 version 1（V1.8 起）。不改已有快照。
- **文档版本与归档（V1.8 / §6.1b）**：修改资料只追加版本；删除资料 = 归档（列表隐藏、版本历史仍可读），冻结 Manifest 不受影响。

### 6.1b 文档版本与资料归档（V1.8）

- **当前头与归档**：`documents` 保存最新 `title`/`content` 与 `archived_at`（可空）；`DELETE /api/v1/documents/{document}` 语义为归档（设置 `archived_at`），不再物理删除当前资料行。归档后资料列表/检索默认隐藏（`GET /api/v1/documents` 仅在显式 `include_archived=1` 时包含归档资料并返回 `archived_at`，供 UI 查看历史版本；上下文选择器不传该参数，仍排除归档）、不可新增为草稿上下文引用；`GET/PATCH` 当前资料返回 404。
- **不可变版本**：`document_versions` 记录 `id`（`dvr_`）、`organization_id`、`document_id`、`project_id`、`version_number`、`title`、`content`、`content_sha256`、`created_by_user_id`、`created_at`；`UNIQUE (organization_id, id)` 与 `UNIQUE (organization_id, document_id, version_number)`，复合外键指向 `documents (organization_id, id)`；挂 SQLite/PG Append-Only 触发器（§6.3）。
- **写入规则**：新建资料（含「交付物存成资料」）写 `version_number=1`；`PATCH` 更新在同一事务追加 `version_number+1`；版本列表/详情仍按租户隔离读取，归档资料可读历史版本。
- **迁移回填**：存量 `documents` 按当时 `title`/`content` 回填 version 1，`content_sha256 = SHA256(content)`；历史行无创建者记录，`created_by_user_id` 回填空字符串。历史 Run 的 `run_context_manifests` 保持不变。

### 6.2 执行快照与 Run 内局部哈希链

为了既保证防篡改可验证性，又避免在 SQLite 单写者场景下出现全局单链锁竞争，哈希链按 **`mission_run_id` 分片** 构建：

- **创世节点（Seq = 0）**：`run_snapshots` 记录（`prev_hash = "0000...0000"`，`payload_hash = SHA256(canonical_config_snapshot)`）。
- **链式证据节点（`evidence_ledger` 表，按 `(mission_run_id, seq)` 唯一递增）**：
  - 每当以下关键事实定稿落库时，追加一条不可变证据记录：
    1. `Execution` 到达终态（包含 `execution_id`、AgentVersion、Model、输入上下文引用、工具调用摘要、Token/费用、终态结果）；
    2. `Approval` 产生决策（包含 `approval_id`、审批人、决策、备注）；
    3. `Artifact` 创建完成（包含 `artifact_id`、`storage_path`、文件字节流 **`content_sha256`**）。
  - 链哈希计算公式：
    ```text
    payload_hash = SHA256(CanonicalJSON(record_payload))
    chain_hash   = SHA256(prev_chain_hash + "|" + payload_hash)
    ```
- **Canonical JSON 规范化规则**：
  - UTF-8 编码、无 BOM；
  - 所有 JSON Object 键按 Unicode 码点升序递归排列；
  - 去除一切非字符串内的多余空白字符；
  - 时间戳统一为 UTC RFC3339 毫秒格式（`Z` 结尾）；
  - 金额与计数统一为整数（禁用浮点精度漂移）。

### 6.3 数据库层 Append-Only 触发器保护

以下表受 **强 Append-Only** 约束，数据库迁移必须同步创建保护触发器：
- `agent_versions`、`team_versions`、`workflow_versions`、`document_versions`
- `run_snapshots`、`evidence_ledger`、`run_context_manifests`、`run_revisions`
- `audit_logs`

**SQLite 触发器模板**：
```sql
CREATE TRIGGER trg_<table>_no_update
BEFORE UPDATE ON <table>
BEGIN
    SELECT RAISE(ABORT, 'append_only_violation: update forbidden on <table>');
END;

CREATE TRIGGER trg_<table>_no_delete
BEFORE DELETE ON <table>
BEGIN
    SELECT RAISE(ABORT, 'append_only_violation: delete forbidden on <table>');
END;
```

**PostgreSQL 触发器要求**：在 PG 迁移中创建等效 `BEFORE UPDATE OR DELETE` 触发器函数，抛出异常 `append_only_violation`。

> 对于 `executions` 与 `approvals` 等有生命周期状态机但终态后不可改的表：状态流转通过 CAS 完成；一旦 `status` 进入终态（或独立字段 `sealed_at IS NOT NULL`），触发器同样拒绝后续任何 `UPDATE` / `DELETE`。

---

## 7. 跨数据库兼容规范（SQLite ↔ PostgreSQL 唯一事实源）

> 原 `MOSAIC-DESIGN.md` 中散落于 5 处的跨库兼容规则全部收拢于本节，其他文档一律引用本节。

### 7.1 统一数据类型映射表

| 逻辑类型 | Go 应用层类型 | SQLite 列类型 | PostgreSQL 列类型 | 说明 |
|---|---|---|---|---|
| 实体 ID | `string`（带前缀 ULID） | `TEXT` | `TEXT`（或 `VARCHAR(64)`） | 统一 `TEXT` 最简单且零转换成本，不使用自增 ID |
| UTC 时间 | `time.Time` (UTC) | `TEXT` (RFC3339 `.000Z`) | `TIMESTAMPTZ` | 写入前统一 `.UTC()`，字典序与时间序一致 |
| 布尔值 | `bool` | `INTEGER` (`0`/`1`) | `BOOLEAN` | ORM/Adapter 层统一转换 |
| 结构化 JSON | `[]byte` / 结构体 | `TEXT` | `JSONB` | 仅存扩展载荷与快照，不承担外键关联 |
| 计数 / Token | `int64` | `INTEGER` | `BIGINT` | 禁止使用 32 位整型存 Token |
| 货币金额 | `int64`（微美元 / 分） | `INTEGER` | `BIGINT` | **严禁使用浮点数存储费用** |
| 状态 / 枚举 | `string` 常量 | `TEXT` | `TEXT` | 不使用数据库原生 `ENUM` |
| SHA-256 哈希 | `string` (64 hex) | `TEXT` | `CHAR(64)` 或 `TEXT` | 小写十六进制字符串 |

### 7.2 SQL 编写十条硬禁止项

1. **禁止**依赖 SQLite 专有 SQL 语法（如 `INSERT OR REPLACE`、非标准 `GROUP BY` 省略列、`rowid` 业务依赖）。
2. **禁止**将 SQLite `FTS5` 作为唯一全文检索实现（MVP 基础检索使用标准 `LIKE` / 独立抽象 `KnowledgeSearcher` 接口，后续按后端替换）。
3. **禁止**依赖 SQLite 专有 JSON 函数（如 `json_extract` 差异行为）承担核心查询条件；需按列检索的字段必须显式建列与索引。
4. **禁止**依赖 `SELECT ... FOR UPDATE` 实现并发互斥（SQLite 不支持行级悲观锁；统一采用第 5.1 节的 CAS 乐观条件更新 + Execution Lease）。
5. **禁止**依赖 PostgreSQL 专有数组类型（`TEXT[]`）、`LATERAL` 或 `DISTINCT ON`。
6. **禁止**在 `domain/` 或业务逻辑中拼接数据库特有日期/字符串函数（如 `datetime('now')` / `NOW()` 混用）；时间戳统一由应用层 UTC 时钟注入。
7. **禁止**依赖 SQLite 宽松类型亲和性（如向整型列塞字符串）；所有类型校验必须在应用层与测试中严格断言。
8. **禁止**在迁移脚本中编写无法同时在 SQLite 与 PostgreSQL 上执行的方言 SQL（触发器差异必须通过 Migration Adapter 显式按驱动分支声明，且两套分支均须通过测试）。
9. **禁止**用 JSON 字段替代关键业务外键关联。
10. **禁止**业务服务直接返回或暴露底层数据库驱动类型或 ORM Model。

### 7.3 租户复合唯一与复合外键约束规范

所有租户核心表必须包含 `UNIQUE (organization_id, id)`，子表引用父表时采用复合外键，防止应用层漏校验导致跨租户关联：

```sql
CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'general',
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,

    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, workspace_id)
        REFERENCES workspaces (organization_id, id)
);
```

- **SQLite**：每次建立连接必须执行 `PRAGMA foreign_keys = ON;` 并在集成测试中断言跨租户插入被数据库拒绝。
- **PostgreSQL**：作为云端 SaaS 生产库时，复合外键保持一致；PostgreSQL Row-Level Security (RLS) 作为云端 SaaS 托管阶段的纵深防御层，不阻塞 V1.0 MVP。
