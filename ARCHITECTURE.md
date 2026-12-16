# Mosaic — 技术架构与治理规范（ARCHITECTURE）

> 文档版本：v0.2（可执行基线）  
> 权威边界：本文档是 Mosaic **技术选型、模块化单体边界、Laravel Go 隔离适配与退路方案、执行引擎架构、多租户运行时、API 约定、安全治理及 ADR** 的唯一事实源（SSOT）。  
> 关联文档：产品与验收见 `PRD.md`；实体/状态机/跨库规范见 `DOMAIN-MODEL.md`；排期与 Spike 闸门见 `ROADMAP.md`；Coding Agent 门禁见 `AGENTS.md`。

---

## 1. 技术选型基线

| 层级 | V1.0 默认选型 | 说明与约束 |
|---|---|---|
| 后端语言 | **Go（>= 1.27，依 Laravel Go 最低要求在 Spike 验证）** | 固定 toolchain 版本 |
| Web 框架 | **Laravel Go（固定版本，当前 v0.3.x Beta）** | **必须通过 Pre-M0 Spike 闸门（ADR-010）与四层 Port+Adapter 隔离** |
| 前端集成 | Inertia + Vue 3 + TypeScript | SSR 非必需；管理与执行页走 Inertia，异步/外部交互走 `/api/v1` |
| 默认数据库 | **SQLite**（WAL + FK + `busy_timeout >= 5000ms`） | V1.0 自部署默认；遵循 `DOMAIN-MODEL.md §7` 跨库规范 |
| 目标云端数据库 | **PostgreSQL** | 混合部署/云端 SaaS 目标库；M3 起进入 CI 双库测试矩阵 |
| Queue / Durable Workflow | Laravel Go Database Queue & Workflow | 经 Port+Adapter 与 Mosaic 业务 Workflow 解耦 |
| 文件存储 | Local Storage（`ArtifactStorage` 接口抽象） | 按租户路径隔离，后续无痛扩展 S3 兼容存储 |
| LLM 接入 | HTTP `ModelProvider` Adapter | 首批 OpenAI 兼容协议 + Anthropic + Mock（测试用） |
| 可观测性 | Structured Logging（JSON + `request_id`）+ OpenTelemetry 埋点预留 | 严禁打印 Secret 明文 |
| 部署形态 | 单机 Web + Worker 双进程（自部署） / 横向扩展 Worker（云端 SaaS 就绪） | 共享代码库与存储 |

---

## 2. 模块化单体与目录结构

MVP 坚持**模块化单体**，不拆分微服务。逻辑划分 10 个高内聚业务模块：

```text
Mosaic Monolith
  ├── identity      (账号、认证、首登自动置备)
  ├── tenancy       (Organization、Workspace、Membership、RBAC、TenantContext)
  ├── project       (Project、Document、ProjectRepo)
  ├── agent         (Agent、AgentVersion、ModelProvider、ToolPermission)
  ├── team          (Team、TeamVersion、TeamMember)
  ├── workflow      (WorkflowTemplate、WorkflowVersion、DAG 定义与校验)
  ├── mission       (Mission、MissionRun、WorkItem、Approval)
  ├── execution     (Execution、Agent Runtime、Orchestrator、Lease/Recovery)
  ├── artifact      (Artifact 元数据、ArtifactStorage、SHA-256)
  └── governance    (Secret、AuditLog、Event、UsageRecord、Quota、IntegrityCheck)
```

### 2.1 建议逻辑目录结构

先通过 Laravel Go 官方脚手架生成项目，再按实际脚手架目录映射如下分层（不违背脚手架入口约定，但严格维持依赖方向）：

```text
mosaic/
├── domain/                 # 【零框架依赖】纯领域实体、状态机、错误、Port 接口
│   ├── agent/ tenancy/ team/ workflow/ mission/ runtime/ vcs/ governance/ shared/
│   （逻辑模块划分见 §2；物理包按当前实现收敛，不单独建空壳包）
│
├── application/            # 【零框架依赖】UseCase / Application Service / DTO / 事务编排 Port
│   ├── identity/ tenancy/ agent/ orchestrator/ mission/ governance/ localization/ system/ ports/
│
├── runtime/                # 内置 Agent Loop（不直接依赖 Web 框架）
│   ├── loop/               # NativeRuntime Agent Loop
│   ├── policy/             # PolicyEngine
│   └── tools/              # 内置工具（文档/沙箱/HTTP/Artifact）
│
├── providers/              # 外部 Provider 实现（四类正交边界按接口隔离）
│   ├── llm/                # ModelProvider + ModelCatalog
│   ├── mcp/                # ToolProvider（HTTP JSON-RPC）
│   ├── storage/            # ArtifactStorage（Local / 未来 S3）
│   ├── vcs/                # RepoProvider / CloneReclaimer
│   └── webhook/            # WebhookSender
│   （ExecutionHarness 仅保留 domain 接口边界，不新增进程式实现）
│
├── adapters/               # 【框架隔离层】Laravel Go 的四个 Port Adapter
│   ├── orm/                # Repository 实现 + CAS 更新 + 跨库方言封装
│   ├── migration/          # Migration 包装 + SQLite/PG 触发器分支
│   ├── queue/              # Queue & Durable Workflow 适配
│   └── inertia/            # HTTP Handlers、中间件、Inertia 响应与 /api/v1 序列化
│
├── database/migrations/    # 数据库迁移脚本
├── resources/js/           # Vue 3 + TypeScript 前端
├── storage/                # 本地 Artifact 与运行时文件
├── tests/                  # 单元、集成、双库与 E2E 测试
└── docs / 根目录五大权威文档
```

---

## 3. Laravel Go 风险防线：四层 Port+Adapter 与退路架构

Laravel Go 当前处于 Beta（v0.3.x），minor 版本存在 Breaking Changes，最低要求 Go 1.27+，默认偏向 PostgreSQL。为防止框架震荡拖垮核心业务，强制执行三道防线：

### 3.1 四大 Port + Adapter 隔离边界

以下四类框架能力**严禁**被 `domain/` 或 `application/` 直接调用，必须通过 `domain/` 或 `application/` 定义的最小 Port 接口，在 `adapters/` 中实现：

| 边界 | Port 抽象（位于 `domain/` 或 `application/`） | Adapter 实现（位于 `adapters/`） |
|---|---|---|
| **1. ORM / 数据访问** | `Repository` 接口、`TxManager` 事务接口、显式 CAS 更新方法 | `adapters/orm`：封装 Laravel Go ORM / `database/sql`，完成实体与存储模型转换 |
| **2. Migration** | 迁移规范遵循 `DOMAIN-MODEL.md §7`（含触发器声明契约） | `adapters/migration`：隔离框架 Schema Builder 与 SQLite/PG 触发器方言 |
| **3. Queue & Durable Workflow** | `JobDispatcher`、`WorkflowEnginePort`（启动/恢复/发审批信号/取消） | `adapters/queue`：对接 Laravel Go Database Queue 与 Durable Workflow |
| **4. Inertia / HTTP 呈现** | `Application Service` 只收发纯净 Command/Query/DTO | `adapters/inertia`：处理路由、鉴权中间件、Inertia Page Props 与 `/api/v1` JSON 信封 |

### 3.2 依赖方向与 CI 静态门禁

- **依赖方向**：`adapters/` → `application/` → `domain/`；`providers/` → `domain/`（通过 Port 接口）；`runtime/` → `domain/` + `providers/`（通过接口）。
- **硬性禁令**：
  - `domain/**` 与 `application/**` 的任何 `.go` 文件中，**禁止 import 任何 Laravel Go 框架包、HTTP 框架包或具体 SQL 驱动包**。
  - `application/**` **禁止 import `mosaic/providers/**`**：外部系统（VCS / Webhook / 模型目录）一律经 §3.4 的 Port 注入，不得直调具体实现。
  - `application/**` **禁止 import `os/exec` 与 `path/filepath`**：进程执行与文件系统布局属基础设施关注点，只允许出现在 `adapters/` 或 `providers/`；`os` 仅允许用于读取环境配置。
  - `domain/**` 额外**禁止 import `mosaic/application/**`**（不得反向依赖）。
- **CI 门禁**：`go run ./scripts/archcheck` 校验上述全部禁令，配合 `gofmt -l` 洁净检查；任一违规立即阻断合并。

### 3.3 写死退路架构（Fallback Plan）

触发条件定义在 `ROADMAP.md §2`（Pre-M0 Spike 任一必验项失败，或后续 Laravel Go v0.4 升级 Breaking 修复预估 > 3 人日）。

一旦触发退路，**`domain/`、`application/`、`runtime/`、`providers/` 零改动**，仅替换 `adapters/`：
- **HTTP & 路由**：标准库 `net/http`（Go 1.22+ 增强 ServeMux）+ 轻量中间件；
- **数据库与迁移**：标准库 `database/sql` + SQLite 驱动（`modernc.org/sqlite` 或 `mattn/go-sqlite3`）+ `pgx`（PG）+ 纯 SQL 迁移工具（如 `goose`）；
- **Queue & Workflow**：基于同一数据库的轻量轮询 Worker + Execution Lease 表 + 显式状态机推进；
- **前端**：Vue 3 + TypeScript + Vite SPA 直接消费 `/api/v1` JSON 接口（不再依赖 Inertia 协议）。

---

### 3.4 外部系统 Port（`application/` 禁止直引 `providers/`）

§3.3 退路的前提是「触发退路时 `application/` 零改动」。若 `application/` 直接调用 `providers/*` 的具体函数，则（a）替换外部系统必须改应用层，（b）应用服务无法脱离真实文件系统与网络做单测。因此以下能力一律经 `domain/` 中的最小 Port 注入，实现在 `providers/*`，由 `services/services.go` 组合根装配：

| Port（接口所在包） | 最小方法集 | 实现 |
|---|---|---|
| `domain/vcs.RepoProvider` | `IsSSHURL` / `NormalizeSSHURL` / `NormalizeHTTPSURL` / `HostPort` / `GenerateDeployKey` / `Probe` / `CloneSSH` / `CloneHTTPS` / `IsCloned` / `Push` / `RunDir` / `RepoDir` / `MarkPrimary` | `providers/vcs` |
| `domain/agent.ModelCatalog` | `ListModels(ctx, cfg, apiKey)` | `providers/llm` |
| `domain/governance.WebhookSender` | `ValidatePublicURL(rawURL, allowPrivate)` / `Dispatch(ctx, endpointURL, secretPlain, event, idempotencyKey string, body []byte, allowPrivate bool) error` | `providers/webhook` |

约束细则：

- Port 接口及其参数/返回值类型（`vcs.DeployKey`、`vcs.PushOptions`、`governance.WebhookEndpointSpec` 等）**只能**定义在 `domain/`：`providers/` 的依赖方向只允许指向 `domain/`，不得反向 import `application/`。
- 环境开关（`MOSAIC_ALLOW_FILE_GIT`、`MOSAIC_ALLOW_PRIVATE_WEBHOOK`）保留在 `providers/*` 内部读取；`application/` 只传业务标志位（如 `allowPrivate`），不感知 env。
- 克隆目录布局（`storage/clones/<workspace>/<project>/<run>/<repo>`）属 VCS 关注点，由 `RepoProvider.RunDir/RepoDir/MarkPrimary` 提供；`application/` 不得用 `path/filepath` 自行拼接。
- 过渡约定：`providers/vcs` 保留包级函数（供 provider 自身测试），同时提供满足 Port 的 `Provider` 实现；禁止在 `application/` 重新引入包级调用。


## 4. Agent Runtime 与四类 Provider 边界

### 4.1 内置 NativeRuntime Agent Loop

MVP 采用内置 `NativeRuntime`，核心执行流：

```text
ExecutionInput (含 AgentVersion 快照 + TenantContext)
  ↓
AgentResolver (冻结版本校验) → ContextBuilder (上下文/文档/历史摘要)
  ↓
ExecutionLoop (护栏检查：循环次数/Token/超时/取消)
  ├── ModelGateway → ModelProvider.Generate()
  ├── Final Answer → OutputProcessor → ExecutionRecorder (写终态 + 哈希链)
  └── Tool Call
        ↓
      PolicyEngine (租户+Agent权限+参数Schema+是否需HumanGate)
        ↓ (拒绝则拦截并记录，绝不执行)
      ToolRegistry → Tool.Execute()
        ↓
      Append Result → 回到 ExecutionLoop
```

### 4.2 Agent Loop 安全护栏（必选）

每次 `Execution` 必须由服务端强制注入并执行以下硬上限：
- `max_iterations`（最大循环步数）
- `max_tokens`（单次最大 Token 消耗）
- `max_duration`（单次最大执行时长，context deadline）
- `max_tool_calls`（最大工具调用次数）
- `PolicyEngine` 权限与 JSON Schema 参数校验（模型输出永远不可信）
- 外部可触发 `Cancel(ctx, executionID)` 协作式取消

### 4.3 四类正交 Provider 边界

严禁将以下四类能力混成一个大接口：

| Provider 类型 | 职责 | V1.0 状态 |
|---|---|---|
| `ModelProvider` | 调用大模型生成文本与 Tool Calls | **实现**：OpenAI 兼容、Anthropic、Mock |
| `ExecutionHarness` | 外部 Agent 执行环境（OpenCode / Codex / Claude Code） | **接口已落地**；唯一实现是 `NativeRuntime`，不启动外部进程 |
| `ToolProvider` | 外部工具源（含 MCP） | **V1.3 已实现** `providers/mcp` HTTP JSON-RPC 客户端（`tools/list` / `tools/call`）；内置工具仍为默认实现；**不**嵌入进程式 MCP SDK、**不**启动外部 Harness |
| `VCSProvider` | 代码仓访问 | **V1.1+ 克隆**；**V1.4-B** 以 SSH Deploy Key 为主路径（可受信私网），受控 `push` 仅约定分支；仍禁自动 PR / force push。**Port**：`domain/vcs.RepoProvider`（V1.5-S1 起，见 §3.4） |

### 4.3a 阶段语义：`stage_role` 而非阶段名（P2-2）

- `StageSpec.stage_role` 是执行语义的**唯一**来源，贯通 `stages_json` → `PlanNode.role` → `work_items.stage_role` → 执行器分派；
- 执行器禁止再以 `switch stage_name` 决定行为：改名 ≠ 改语义；
- 历史数据用迁移回填（`report/writing/develop/test` 按名映射），空 role 才走名称回退，且该回退不用于新版本；
- Human Gate 以 `requires_approval` 判定，不再依赖 `human_approval` 这个字面量。

### 4.3b 阶段依赖与就绪调度（P2-1）

- `StageSpec.depends_on` 引用同一 `WorkflowVersion` 内的阶段名。整份版本都没写该字段时，生成器把节点连到上一个非审批阶段，既有线性预设不变。任一阶段写了依赖后，空列表是根节点，非空列表只连到点名的阶段。
- **阶段执行者**：非人工审批阶段的 `executor_kind` 为 `agent`（`agent_id`）或 `team`（`team_id`）。人工审批阶段两者都不填。不再按职责或阶段名匹配，也不再 `idx % len` 轮转。
- **团队节点**：`TeamVersion.lead_agent_id` 指向一名启用成员。外层计划先冻结一张团长工单。团长经 `AgentRuntime` 返回 JSON；编排器校验后把子工单写入同一 Run，并把下游依赖改到收尾工单。子工单开跑前，内部计划写入 `evidence_ledger`（`team_plan`），不回写 `run_snapshots`。Durable Workflow 每完成一张工单从数据库重读未完成节点。
- Durable Workflow 仍是单个 worker：按依赖领取就绪 WorkItem。一个分支失败只阻塞它的下游，不取消无关兄弟；汇聚节点等全部依赖 `succeeded`。不在 SQLite 写池 = 1 上改成多 worker 真并行。
- `workflows.Start` 发生在建 Run 的事务提交之后。`Start` 返回错误时，该 Run 从 `queued` CAS 到 `failed`。`Start` 已成功则不改状态。

### 4.3c 阶段暂停、修订与终止（2026-12-16 决策）

- `StageSpec.pause_after` 缺省为 false，表示做完自动继续。编辑器里新加的阶段默认勾选（提交 `true`）。已发布版本和预设不写该字段，行为与今天相同。人工审批阶段不使用它。通过 / 驳回仍走 Human Gate；驳回继续把整次运行判失败。
- 停点是「这一外层阶段的工作做完」，不是外层工单刚变成 `succeeded`。单智能体阶段看该工单；团队阶段看收尾 `synthesis` 成功。团队内部工单不逐步暂停。单 worker 上暂停会停整次运行。
- 命中停点时不把下游从 `pending` 解锁为 `ready`（没有退回边）。运行进入已有的 `paused`。继续后再解锁依赖已满足的下游。令牌是显式字符串 `pause:<run_id>:<work_item_id>`，写在 `run_controls` 之后才 `WaitFor`。恢复后用新的步骤名从数据库重读当前轮工单，不复用 journal 里冻住的待办列表。
- 追问和重做都新建工单，不复用 `succeeded` 终态。新工单带 `round` 与 `supersedes_work_item_id`，`node_key` 加轮次后缀。旧工单状态不变。修订说明写入 Append-Only 的 `run_revisions`，不改 `Mission.Goal`，不回写 `run_snapshots`。证据类型 `run_revision`。同一次运行的 `redo` 最多 3 条。补丁只取当前轮、且没有被取代的那一份。
- 终止作用在整次运行，按钮可以出现在每个节点上。`queued` / `running` / `waiting_approval` / `paused` 都可取消。已完成工单和证据保留。暂停中的终止必须 `Resume` 令牌并取消 Durable Workflow，避免 `WaitFor` 永久挂起。完整性校验把 `paused` 与 `running`、`waiting_approval` 一样视为产物尚未封存。


### 4.4 MVP 内置工具集

所有内置工具必须显式声明：`name`、`description`、`input_schema`、`required_permission`、`timeout`、`has_side_effect`、`requires_approval`。
- 项目文档读取与搜索（只读）
- 项目受控工作区文件读（`project.file.read`，路径限制在当前租户与项目的 `files/` 目录；不做任意写）
- 受控 HTTP GET 检索（带 SSRF 内网地址阻断与超时限制）
- Markdown Artifact 创建工具（自动计算内容 SHA-256 并登记）
- 受控沙箱测试执行（`sandbox.test.run`：白名单命令、隔离目录、超时强杀、密钥环境变量擦除）
- MCP 发现工具（经 `ToolProvider` 命名空间 `mcp.{server}.{tool}`，仍须写入 Agent `allowed_tools`）

---

## 5. Orchestrator 与两种 Workflow 解耦

### 5.1 固定模板 + 动态规划

- **`WorkflowTemplate`**：定义必需阶段、阶段约束、是否需要人工审批。
- **外层流程**由用户固定编排。**团队节点的 Planner** 是该团队的团长：根据本次目标、上游产出和成员名单生成候选子 DAG，或拒绝派发。
- **`Orchestrator`**：**绝对控制中心**，负责：
  1. 校验 Planner 产出的 DAG（无环检测、必需阶段完整、引用 Agent 权限合法、预估并发/成本未超限）；
  2. 将合法 `MissionPlan` 冻结为快照（`run_snapshots`），拆出 `WorkItem`；
  3. 仅调度上游依赖全部 `succeeded` 的 `WorkItem`；
  4. 签发 `Execution Lease`、控制并发、按 `RetryPolicy` 重试、处理 `Human Gate` 挂起与恢复、处理取消与异常恢复。
- **Orchestrator 明确不做**：不自行推理业务内容、不绕过 `AgentRuntime` 调模型、不绕过 `PolicyEngine` 授权。

### 5.2 两种 Workflow 的边界

1. **Mosaic 业务 Workflow**（位于 `domain/workflow` & `application/mission`）：定义业务阶段、DAG、审批规则、状态迁移矩阵。
2. **Laravel Go Durable Workflow**（位于 `adapters/queue`）：仅负责跨请求、跨进程崩溃的持久化调度与唤醒。
- 业务状态真相永远保存在 Mosaic 自己的数据库表（`mission_runs` / `work_items` / `executions` / `approvals`）中，由 CAS 状态机守护；Durable Workflow 仅作为执行驱动引擎，确保未来可随时替换为轮询状态机而不伤业务。

### 5.3 可靠性与副作用幂等策略

系统不幻想外部 HTTP/LLM API 的“绝对恰好执行一次”，而是采用工程可验证的可靠性机制：
- **内部状态**：所有状态流转使用存储层 CAS 保证幂等。
- **Execution Lease**：Worker 领取任务时写入 `lease_owner` + `lease_expires_at`；进程崩溃后租约过期，由恢复调度器重新安全接管。
- **外部副作用**：带副作用的工具调用必须由 Orchestrator 分配确定性 `idempotency_key`（如 `exe_<id>_call_<seq>`），调用前先查调用日志，已确认成功则跳过重放；不可逆操作前置 `Approval` 人工闸门。

---

## 6. 多租户运行时、文件存储与数据库演进

### 6.1 运行时多租户隔离

统一租户上下文：

```go
type TenantContext struct {
    OrganizationID string
    WorkspaceID    string
    UserID         string
    UserLocale     string // trusted, from users.locale; empty/unknown falls back to zh-CN
    Role           string // owner | admin | member | viewer
    RequestID      string
}
```

强制执行规则：
1. `TenantContext` 仅由认证与租户校验中间件构建，**绝不信任客户端参数传入的 `organization_id`**。
2. 所有 Repository 方法签名强制要求 `TenantContext`（或显式 `orgID` 校验参数），所有查询与更新 SQL 必须附带 `organization_id = ?`。
3. 队列任务 Payload 必须携带 `organization_id` 与 `request_id`；Worker 消费时必须重建并重新校验 `TenantContext`。
4. 文件访问不暴露静态目录，必须先经过业务权限校验，再由应用流式输出。

### 6.2 文件存储抽象（`ArtifactStorage`）

```go
type ArtifactStorage interface {
    Put(ctx context.Context, key string, data io.Reader) (sha256Hex string, size int64, err error)
    Get(ctx context.Context, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, key string) error
}
```

租户物理路径隔离：
```text
organizations/{organization_id}/workspaces/{workspace_id}/projects/{project_id}/artifacts/{artifact_id}/{filename}
```
V1.0 使用 `LocalStorageAdapter`，流式写入同时计算 SHA-256；云端 SaaS 阶段无缝切换 `S3StorageAdapter`。

### 6.3 SQLite 运行基线与切 PostgreSQL 量化触发器

V1.0 自部署默认使用 SQLite，必须配置：
- `PRAGMA journal_mode = WAL;`（`go.laravel.com/db/sqlite` 自动启用）
- `PRAGMA foreign_keys = ON;`（`go.laravel.com/db/sqlite` 自动启用）
- `PRAGMA busy_timeout = 5000;`（≥ 5000ms，`go.laravel.com/db/sqlite` 自动启用）
- **写连接池 `DB_MAX_CONNECTIONS = 1`**（ADR-010 SP-6 实测表明，Go 单写连接池可将 10 并发下写长尾 `write_max` 从 `2963.96ms` 降至 `79.63ms` 且吞吐提升 2.5 倍至 `747 ops/s`；只读巡检走独立只读连接）
- **Worker 并发度 = 1**（`queue:work --concurrency=1`，框架默认值即为 `1`）
- 禁止将 `.sqlite` 文件放置于 NFS/SMB 等网络共享文件系统。

**切换 PostgreSQL 的硬性触发条件**（满足任一条即切 PG）：
1. Pre-M0 Spike 或运行期压测中，**10 并发混合读写下 SQLite 锁等待 P95 > 200ms**；
2. 进入**云端 SaaS 多租户托管部署**，需要横向扩展多个并发 Worker 进程或多实例 Web 节点。

### 6.4 SQLite → PostgreSQL 正式迁移步骤

1. 暂停写入流量与后台 Worker；
2. 完整备份 SQLite 文件与本地 Artifact 存储；
3. 在 PostgreSQL 目标库执行完整 Schema Migration（含复合外键与 Append-Only 触发器）；
4. 执行跨库导出与类型转换导入工具；
5. 校验：全表行数一致、复合外键无孤儿记录、抽样及全量运行只读完整性巡检校验 SHA-256 哈希链通过；
6. 切流量观察并保留 SQLite 冷备份直至确认稳定。

---

## 7. 安全治理、完整性巡检与配额体系

### 7.1 Secret 加密与零泄露防线

- 模型 API Key 及外部凭据采用 **AEAD 对称加密（AES-256-GCM）** 存储，主密钥来自环境变量/KMS（支持密钥版本 `key_version` 轮换）。
- 结构化日志组件注册敏感字段脱敏器，屏蔽 `api_key`、`authorization`、`secret`、`token` 等键。
- 所有对外查询严格通过白名单 DTO（见 `DOMAIN-MODEL.md §4.4`）。

### 7.2 只读完整性巡检 Job（限流设计）

为支撑“配置+执行双快照 + Append-Only + SHA-256”的核心差异化承诺，同时避免在 SQLite 下阻塞正常业务写入：
- 提供**按需单 Run 校验 API**（实时重算单个 `MissionRun` 的 `evidence_ledger` 哈希链与关联 `Artifact` 文件 SHA-256，毫秒级返回校验报告）。
- 提供**只读巡检**（后台 Job + 轮询，V1.5-S3）：
  - `POST /api/v1/integrity-checks` 只做权限校验、参数归一化、落 `queued` 记录并投递 Job，返回 **`202 {check_id, status}`**，不再在请求内扫描；
  - `GET /api/v1/integrity-checks/{id}` 轮询状态与进度（`checked_runs` / `verified_runs` / `tampered_runs` / `scan_cursor`）；
  - 状态机：`queued → running → completed | tampered | failed | aborted`；`aborted` 表示触及 `max_duration_ms` 上限（默认 300000ms，硬上限 1800000ms），已扫描量照常落库；
  - 批次限流：每批 ≤ 50 条 `MissionRun`，批间 `sleep_ms` 默认 200ms；
  - 进度按批幂等 upsert 到 `integrity_check_runs`（`ON CONFLICT(id) DO UPDATE`），结束时写汇总结果；发现篡改立即写入高优先级 `AuditLog` 与告警事件（`integrity.tampering_detected`）；
  - 只读扫描使用独立具名连接 `integrity_read`（`adapters/orm.IntegrityReadContext`）：SQLite 使用独立只读连接池（`_query_only=1` + `PRAGMA query_only = ON`，连接级拒绝写入；框架 SQLite 驱动的 plain filename DSN 会忽略 URI `mode=ro`，故以驱动级只读 PRAGMA 兜底），PostgreSQL 使用独立连接池并在每条连接执行 `SET default_transaction_read_only = on`。巡检进度与结果写入 `integrity_check_runs` 仍走默认连接；`APP_ENV=testing` 或 `sqlite::memory:` 下为共享 `RefreshDatabase` 测试事务回退默认连接。

### 7.3 只读克隆目录回收 Job（V1.5-S4）

`storage/clones/<workspace>/<project>/<run>/<repo>/` 是 Development 场景的临时工作区，长期累积会撑爆磁盘，且与「凭据不落盘」互补（P1-4）。回收必须是**保守删除**，宁可少删不可误删：

- **触发**：`POST /api/v1/maintenance/clone-gc`（需 `CanManageMembers`），只校验参数并投递 Job，返回 `202 {dispatched, dry_run, retention_hours, keep_per_project}`；请求内不做文件遍历。
- **Job**：`mosaic.clone_gc`（注册于 `jobs.All`，`Tries=1`、`Timeout=10m`），租户上下文随 payload 还原。
- **删除判定（全部满足才删）**：
  1. 目录形如 `<ws>/<prj>/<run>` 且 `ws` 属于当前租户（`ListWorkspaces` 白名单），符号链接与越界路径一律跳过；
  2. 对应 `MissionRun` 处于终态（`completed｜failed｜cancelled`）——`queued｜running｜waiting_approval｜paused` 永不删除；
  3. 同一 `project` 内保留最近 `keep_per_project`（默认 20，按目录 mtime）个 run 目录，其余才进入候选；
  4. 候选目录 mtime 早于 `retention_hours`（默认 168h）。
- **dry_run**：默认 `false`；为 `true` 时只统计不删除，用于首次上线核对。
- **审计**：`clones.reclaimed`（`scanned/eligible/deleted/kept_active/kept_recent/bytes_freed`）；单目录失败记 `clones.reclaim_failed` 并继续，不中断整批。
- **Port**：`vcs.CloneReclaimer`（`ScanClones` / `RemoveClone`），实现位于 `providers/vcs`；`application/` 不得自行 `os.RemoveAll` 或拼接路径。

### 7.4 成本与配额控制

- 每次 LLM 响应后立即落库 `UsageRecord`（`input_tokens`、`output_tokens`、`cost_micro_usd`）。
- 调度与 Loop 启动前检查组织级/任务级 `Quota`（日调用上限、并发上限、单 Mission 最大费用），超限直接拒绝或安全终止并记录原因。

---

## 8. API 与前后端接口约定

### 8.1 路由分工

- **Inertia 页面路由**（`/`、`/missions/{id}`、`/artifacts`、`/workspace`、`/orchestration/*`、`/settings`、`/preferences` 等）：用于页面首屏导航与服务端 Props 渲染。
- **版本化 JSON API**（前缀 **`/api/v1`**）：用于异步动作（Quick Ask 提交、Mission 控制、Approval 审批、完整性校验触发、轮询/流式状态拉取、编排配置、未来外部集成与退路 SPA 复用）。

### 8.2 统一 JSON 响应信封

所有 `/api/v1/*` 响应均遵循统一结构：

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "request_id": "req_01J..."
}
```

- 成功：`code = 0`，HTTP 状态码使用语义化 `200`/`201`/`202`。
- 失败：`code != 0`，`data` 可选包含字段级 `details`，HTTP 状态码与错误分段对齐。
- **`message` 本地化（V1.7）**：信封 `message` 由服务端 `application/localization` 字典按请求 locale 生成；`code`、HTTP 状态码、`request_id` 与错误码分段保持不变。locale 解析顺序：已认证请求取 `users.locale`；注册请求取 body 中合法 `locale`；其他未登录请求固定 `zh-CN`（不读 `Accept-Language`）。`PATCH /api/v1/auth/me/preferences` 成功响应使用更新后的 locale。`domain/application` 可通过 `shared.MessageError`（sentinel + 消息 key + 参数）提供本地化细节，否则按 sentinel 输出通用本地化消息；日志/审计保留原始诊断且不翻译。

### 8.3 错误码分段规范

| 错误码区间 | HTTP 状态码 | 含义 | 示例 |
|---|---|---|---|
| `0` | `200/201/202` | 成功 | 正常响应 |
| `10000–19999` | `401 / 403` | 认证与鉴权错误 | `10001` 未登录、`10003` RBAC 权限不足、`10004` 跨租户越权 |
| `20000–29999` | `400 / 409 / 422` | 参数校验与领域状态机错误 | `20001` 参数非法、`20010` 非法状态迁移、`20011` CAS 并发冲突、`20012` DAG 成环 |
| `30000–39999` | `404 / 409` | 资源不存在或幂等冲突 | `30001` 资源未找到、`30002` 幂等键参数不一致 |
| `40000–49999` | `429 / 402` | 配额超限与限流 | `40001` 触发单 Mission 成本上限、`40002` 触发日调用额度、`40003` 巡检限流 |
| `50000–59999` | `500 / 502 / 504` | 系统内部、执行运行时与上游模型错误 | `50001` 内部错误、`50010` 上游 LLM 超时、`50020` 完整性校验异常 |

### 8.4 分页与过滤约定

分页按接口类型区分，不强行统一为单一形态：
- **游标分页**（标准结构 `{ "items": [...], "next_cursor": "...", "has_more": true }`）：审计日志等只追加长列表使用 `cursor`（上一页末项 ID，可选）、`limit`（默认 `20`，最大 `100`）；`sort` 仅在支持排序的接口生效。
- **页码分页**：任务列表 `GET /api/v1/missions` 使用 `page` / `page_size`（兼容别名 `limit`），并支持 `status` / `q` / `project_id` 过滤（见 §8.6、§8.7）。
- **简单截断列表**：`GET /api/v1/artifacts`、`GET /api/v1/documents` 等既有列表使用 `limit` 限制返回数量，响应沿用各接口既有形状，不强制游标。

### 8.5 幂等键与请求追踪约定

1. **`X-Request-ID`**：
   - 客户端可透传或由服务端入口中间件生成（`req_<ULID>`）；
   - 自动注入 `TenantContext`、所有响应头与响应体 `request_id`、结构化日志、队列任务上下文、`Event`（含三埋点）与 `AuditLog`。
2. **`Idempotency-Key`**：
   - 所有创建类与触发副作用的写接口（发起 Mission、提交 Approval、创建 Secret、触发巡检）支持请求头 `Idempotency-Key`；
   - 按 `(organization_id, endpoint, idempotency_key)` 持久化结果（TTL 24 小时），相同键重复请求返回原结果，载荷哈希不一致则返回 `30002`。
3. **活动租户上下文**：
   - 客户端可在请求头携带 `X-Organization-ID` / `X-Workspace-ID`；未携带时回退 session（`active_organization_id` / `active_workspace_id`）。
   - `PUT /api/v1/active-context`（需登录）校验成员身份后写入上述 session 键，供整页刷新与后续 API 复用；`TenantContext` 仍仅由服务端中间件构建，不信任客户端伪造的跨租户身份。

### 8.6 编排中心相关 API（增量）

Inertia 页面：`/orchestration` → `/orchestration/agents`；另有 `/orchestration/teams`、`/orchestration/workflows`、`/orchestration/repos`。工作区页不再承载 Agent/Team/Workflow 编辑。中文界面中 Team 统一称“智能体团队”（Agent Team），不是注册账号用户团队；路由与实体名 `Team` 保持不变。

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` / `POST` | `/api/v1/project-repos` | 按 `project_id` 列表 / 登记 SSH `clone_url`（可选 `deploy_credential_id`；历史 `secret_id` 可暂存） |
| `POST` | `/api/v1/project-repos/{repo}/probe` | SSH `ls-remote` 可用性探测 |
| `GET` / `POST` | `/api/v1/deploy-credentials` | 列表 / 生成项目或工作区 SSH Deploy Key（仅返回公钥） |
| `POST` | `/api/v1/deploy-credentials/{id}/revoke` | 吊销 Deploy Key（CAS `active→revoked`，并吊销关联 Secret） |
| `POST` | `/api/v1/mission-runs/{run}/vcs-push` | 对 primary 仓创建 `ai/task-*` 分支并受控 push |
| `DELETE` | `/api/v1/project-repos/{repo}` | 删除仓库登记 |
| `GET` | `/api/v1/tools` | 内建工具只读目录（Agent `allowed_tools` 勾选；不含用户自建 Tool） |
| `POST` | `/api/v1/agents/{agent}/archive` | Agent 归档（`status=archived`） |
| `POST` | `/api/v1/teams/{team}/archive` | Team 归档 |
| `POST` | `/api/v1/workflows/{workflow}/archive` | WorkflowTemplate 归档 |
| `GET` | `/api/v1/missions` | 任务分页列表：`page`/`page_size`/`q`（标题·目标）/`status`；含 project/workflow、`can_execute` |
| `POST` | `/api/v1/missions/{id}/execute` | 对 `ready`/`draft` 且尚无 Run 的任务启动首个 MissionRun |
| `POST` | `/api/v1/team-missions` | 主发起路径：`project_id` + `workflow_template_id` + `goal`；`execute_now` 默认 true |
| `POST` | `/api/v1/mission-runs/{run}/continue` | 继续 `paused` 的运行（`paused→running`），解锁依赖已满足的下游 |
| `POST` | `/api/v1/mission-runs/{run}/revise` | 暂停中追加 `followup` / `redo` 轮次工单；写入 Append-Only `run_revisions`；`redo` 每 Run 最多 3 次，超限 409 |
| `POST` | `/api/v1/development/team-missions` | Development：`project_id` + `topic`；仓由项目带出；拒绝裸 `repo_url` |
| `PATCH` | `/api/v1/missions/{mission}` | 补挂/改挂项目：body `{project_id}`，仅此一字段；需 `CanWriteResources`；任务无上下文引用且无 `derived_from`（任一方向）才允许；有 Run 时产物 `project_id` 同事务随迁 |

### 8.7 Project 工作台 API（V1.6-A 增量）

Inertia 页面：`/projects/{project}`（概览 / 任务 / 资料三 Tab）。仓库与设置不设 Tab，分别跳转 `/orchestration/repos` 与 `/settings`。页面数据由前端用下列过滤接口组合，**不做概览聚合端点**（避免并行事实源；性能需要时再按裁决 §3 设计位补）。

| 方法 | 路径 | 说明 |
|---|---|---|
| `PATCH` | `/api/v1/projects/{project}` | 仅改 `name` / `description`（`kind` 创建后不可变）；需 `CanManageMembers`；跨租户拒绝 |
| `GET` | `/api/v1/missions?project_id=` | 任务列表新增可选过滤（与现有 `status`/`q`/分页参数叠加） |
| `GET` | `/api/v1/artifacts?project_id=` | 交付物列表新增可选过滤（与现有 `limit` 叠加） |

`GET /api/v1/documents?project_id=&q=&include_archived=` 已存在：默认排除归档资料；显式传 `include_archived=1` 时包含归档资料并返回 `archived_at`，供资料页/工作区「显示已归档」查看版本历史（仍受租户/项目隔离与 `q` 过滤）。上下文选择器不传该参数。V1.6 列表增量均零新表、零迁移。

### 8.8 用户级偏好与本地化约定（V1.7 增量，V1.8 扩展时区与外观）

- `GET /api/v1/auth/me/preferences`（需登录，用户级 `RequireAuthMiddleware`，不走租户中间件）→ `data: { "locale": "zh-CN", "timezone": "UTC", "appearance": "auto" }`；`timezone` 为用户级 IANA 时区名，默认 `UTC`；`appearance` 为用户级外观取值 `auto | light | dark`，默认 `auto`。
- `PATCH /api/v1/auth/me/preferences`，body 可只传 `locale`、`timezone`、`appearance` 中的任意一个或多个（至少一个字段；未传字段保持原值，全空/缺字段返回 `CodeInvalidParam`）。`locale` trim 后空串回退 `zh-CN`，仅接受精确 `zh-CN` / `en-US`（`en-us`、`fr-FR` 返回 `CodeInvalidParam`）；`timezone` trim 后空串回退 `UTC`，需为合法 IANA 名称；`appearance` trim + 小写归一后空串回退 `auto`，仅接受 `auto` / `light` / `dark`；非法值返回 `CodeInvalidParam`。只更新会话用户；成功响应使用更新后的 locale。
- `POST /api/v1/auth/register` 请求体增加可选 `locale`（默认 `zh-CN`，同一校验规则），`users.timezone` 默认 `UTC`、`users.appearance` 默认 `auto`；`Register` 先确定并写入 `users.locale`，再按该 locale 置备默认实体。`GET /api/v1/auth/me` 与注册/登录返回的 `user` 包含 `locale`、`timezone` 与 `appearance`。
- Inertia：`bootstrap/app.go` 的 `share` 为所有页面（含 Auth/Error 游客页）注入共享 prop `locale`（游客默认 `zh-CN`）、`timezone`（游客/空值回退 `UTC`）与 `appearance`（游客默认 `auto`，登录用户由 `users.appearance` 解析）；`LocaleViewDataMiddleware` 在 Inertia 状态建立后通过 `inertia.ViewData` 写入根模板 `locale` / `title` / `appearance`（游客为空串，由前端回退本地缓存），`resources/views/app.html` 用其渲染 `<html lang>`、`<title>` 与首屏外观 class。
- 切换语言或时区调用偏好接口后整页刷新；外观在 `/preferences` 点击后即时应用并 PATCH 持久化到账户（失败回滚并 toast），后续页面/刷新按共享 prop `appearance` 同步。已置备的默认/preset 实体名称不重命名，新置备实体按当前 `TenantContext.UserLocale` 生成。服务端时间字段/存储/哈希仍为 UTC，前端 `formatDateTime` 按用户 `timezone` 转换展示。
- 前端入口：侧栏左下角用户信息点击弹出菜单（偏好设置 / 登出）；「偏好设置」为独立页面 `/preferences`（`Preferences/Index`，`requireUser`），仅包含时区与外观；`/settings` 保留组织级模型/治理/集成/巡检配置与语言切换，不再承载时区/外观。
- 前端字典（`resources/js/lib/i18n/`）：以 `en-US.ts` 为基准/默认字典与 key 源（语义化英文 key）；`zh-CN.ts` 扩展外围语言，缺失 key 回退英文；`t(key, params)` 与日期/数字 formatter 读取响应式 `locale` 与 `timezone`。

资料管理补齐（V1.6/V1.8）：`PATCH /api/v1/documents/{document}`（改 `title`/`content`，同事务追加不可变版本）、`DELETE /api/v1/documents/{document}`（归档：设置 `archived_at`，列表/检索隐藏，版本历史仍可读）与版本查询：

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/v1/documents/{document}/versions` | 按租户返回该资料的版本列表（`items`，含 `version_number`/`title`/`content_sha256`/`created_by_user_id`/`created_at` 等）；归档资料仍可读 |
| `GET` | `/api/v1/documents/{document}/versions/{version}` | 返回单个历史版本（含正文）；跨租户/跨资料返回 404 |

资料是当前知识头，已冻结的 Run 清单持有自身副本，归档或修改资料不影响历史执行。

### 8.8b 前端主题与配色扩展约定（2026-12-15 增量）

没有语义 token，也没有逐页 `dark:` 变体。整站换肤靠**重映射调色板变量**：`resources/css/app.css` 在 `.dark` 作用域内改写 Tailwind v4 的 `--color-zinc-*` / `--color-white` / `--color-emerald-*` / `--color-red-*` / `--color-amber-*`，而所有工具类（`.bg-white`、`.text-zinc-900`、`.border-zinc-200`）都编译成 `var(--color-…)`，因此模板一行不改即完成明暗切换。**这条机制依赖“颜色只从调色板取”**：新增 UI 禁止写死色值（`style="background:#fff"`、`bg-[#ffffff]`、内联 SVG 里硬编码 fill 都会脱出主题，深色下变成白块）。

- 三态取值 `auto | light | dark`，默认 `auto`（跟随 `prefers-color-scheme`，系统切换时实时跟随）；账号级持久化在 `users.appearance`（经 `GET/PATCH /api/v1/auth/me/preferences`，跨浏览器/设备生效）；`localStorage['mosaic-theme']` 仅作为未登录页面的首屏兜底缓存。
- 唯一入口是 `resources/js/composables/useTheme.ts`（`themeMode` / `setThemeMode` / `syncThemeMode` / `initTheme`）；`resources/js/app.ts` 在建 Inertia 应用前调用 `initTheme()`；`AppShell` 监听共享 prop `appearance` 调用 `syncThemeMode`。控制入口在偏好设置页 `/preferences` 的「外观」区块。
- 防闪烁靠 `resources/views/app.html` `<head>` 内联脚本：在 CSS 之前优先读取服务端注入的 `appearance`（登录用户），未登录时读 `localStorage['mosaic-theme']` 兜底，决定是否给 `<html>` 加 `.dark` 并设 `color-scheme`。**存储 key 与默认值在 `app.html` 和 `useTheme.ts` 各写了一份，必须同步改**。`@custom-variant dark (&:where(.dark, .dark *))` 让 `dark:` 变体也按 class 判定，避免与媒体查询冲突。
- 透明度变体是显式例外：`bg-white/95`、`bg-zinc-900/40` 编译成字面 hex，不随变量翻转，已在 `app.css` 用 `.dark .xxx` 单独给出深色值。新增透明度工具类时必须同样补一条覆盖，否则深色下会露出浅色。
- 原生表单控件（`select` / `option` / `optgroup`）的浏览器默认弹层背景不跟随工具类变量；`app.css` 已在 `@layer base` 统一使用 `--color-white` / `--color-zinc-900` 设置背景与文字色，避免深色模式下白底白字或白底不可读。新增原生控件样式不得写死颜色。
- 强调色深色取值偏浅（`emerald-700`→`#34d399`、`red-700`→`#fca5a5`、`amber-800`→`#fcd34d`）。因此 600/700 只允许两种用法：浅色 tint 上的文字，或浅色底配深色文字（`bg-emerald-700 text-white` 反转后正好成立）。不要在深色语境里把 700 当“深色底 + 白字”使用。
- **新增一套配色（护眼、高对比等）要改四处，缺一不可**：① `app.css` 复制 `.dark` 变量块并换选择器（如 `.sepia`，相应补透明度覆盖）；② `useTheme.ts` 的 `ThemeMode` 联合类型与 `applyTheme` 的 class 切换（改成集合/映射，别写成 if-else 堆叠）；③ `app.html` 脚本的判定分支；④ 偏好设置页 `/preferences` 的 `appearanceOptions` 加一项并补 i18n key、同步 `domain/tenancy/appearance.go` 白名单与 `DOMAIN-MODEL.md`。漏 ④ 用户点不到/后端拒绝，漏 ③ 首屏会闪。
- 主题已绑定账号：`users.appearance` + `GET/PATCH /api/v1/auth/me/preferences` + Inertia 共享 prop `appearance`；`app.html` 登录后按服务端值渲染首屏，内联脚本仅对游客退化为本项目地缓存兜底。

### 8.9 上下文继承 API（V1.6-B 增量，V1.8 选择器增强）

执行器在拼提示词时附上该 Run 已冻结的清单节选（有长度上限）。计划生成器不读取上下文。向导里这一步可选，默认收起；界面只显示资料标题和交付物名称。

上下文选择器（V1.8）复用现有列表 API，不新增聚合端点：资料候选来自 `GET /api/v1/documents?project_id=&q=`（已排除归档资料），交付物候选来自 `GET /api/v1/artifacts?project_id=&limit=&q=`（`q` 按交付物名称或来源任务标题过滤）；搜索在服务端按 `q` 过滤，候选严格限定当前租户与当前项目；「最近使用」仅由前端 localStorage 按项目/用户记录选择历史，不作为事实源；「按任务分组」使用交付物读模型已有的 `mission_title` 标签；Token/配额提示由前端按资料正文长度或交付物 `size_bytes` 估算并在 UI 明确标注“估算”，不改变 `context_refs` 既有提交协议与后端冻结逻辑。

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/v1/team-missions` | 增加可选 `context_refs[]`（`source_type` + `source_id`）与 `derived_from_mission_id` |
| `GET` | `/api/v1/missions/{mission}/context` | 草稿引用、来源任务标题与 `has_derived_children`（改挂入口双向联动用） |
| `POST` | `/api/v1/missions/{mission}/context-refs` | 尚无 Run 时添加一条引用 |
| `DELETE` | `/api/v1/missions/{mission}/context-refs/{ref}` | 尚无 Run 时删除 |
| `DELETE` | `/api/v1/missions/{mission}/derived-from` | 尚无 Run 时删除 `derived_from` |

`GET /api/v1/mission-runs/{run}` 增加 `context.manifest_hash` 与来源标题。无引用时没有这份清单，哈希仍为空字符串。

### 8.10 成果回到下一轮（AC-19）

不新增表，不改 `schema_version`。系统不自动勾选历史资料。

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/v1/artifacts/{artifact}/save-as-document` | 把该交付物的当时正文复制成同项目的一条资料。仅接受 UTF-8 文本，超限或二进制拒绝。跨租户 404 |

「基于此任务继续」仍走现有向导：预填项目与 `derived_from`，并默认勾选这次 Run 的交付物，用户可取消。项目概览在没有任务且没有资料时，提示先写项目说明，或等报告完成后存成资料再继续。

### 8.11 产物命名与来源标识

交付物文件名由 `artifact.markdown.create` 工具层派生：`report-{YYYYmmdd_HHiiss}-<主题段名>.md`（patch 场景 `patch-…-<段名>.patch`），完整规则见 `DOMAIN-MODEL.md §2.1`。`GET /api/v1/artifacts` 附带 `mission_title` / `project_name` 读模型标签供界面溯源；成果库预览对 Markdown 渲染（非文本保留 `<pre>` 原文）。

### 8.12 工作区改名与项目归档/删除（AC-20）

| 方法 | 路径 | 说明 |
|---|---|---|
| `PATCH` | `/api/v1/workspaces/{workspace}` | 仅改 `name`，需 `CanManageMembers`，跨租户 404 |
| `POST` | `/api/v1/projects/{project}/archive` | 归档：历史与证据保留可读，新建任务被拒（409） |
| `POST` | `/api/v1/projects/{project}/unarchive` | 取消归档 |
| `DELETE` | `/api/v1/projects/{project}` | 仅空项目（零引用）可删；非空或默认项目 409，提示改用归档 |

归档项目在列表默认隐藏（可切「显示已归档」），概览页显示只读横幅并隐藏「新建任务」。

列表接口仅返回 `status=active` 的 Agent / Team / WorkflowTemplate。

---

## 9. 请求/执行隔离与部署拓扑

- **HTTP 请求隔离**：Web Handler 仅负责鉴权、参数校验、创建 `Mission`/`MissionRun`、投递任务并返回 `mission_run_id`（响应时间 < 300ms）；**严禁在 HTTP 请求协程内同步执行长时间 Agent Loop**。
- **V1.0 自部署单机拓扑**：
  ```text
  Reverse Proxy (Caddy/Nginx)
        │
        ▼
   Mosaic Web  ──┬──► SQLite (WAL, busy_timeout>=5000ms)
                 ├──► Local Artifact Storage (租户目录隔离)
                 └──► Model Providers (OpenAI / Anthropic)
        ▲
        │ (同机共享存储与 DB)
   Mosaic Worker (V1.0 SQLite 并发=1; 切 PG 后可横向扩展多实例)
  ```
- **云端 SaaS 演进拓扑**：将 SQLite 替换为 PostgreSQL、Local Storage 替换为 S3 兼容对象存储、横向扩展无状态 Web 与多副本 Worker，业务代码零重构。

---

## 10. 架构决策记录（ADR）

| ADR 编号 | 标题 | 决策结论 | 状态 |
|---|---|---|---|
| **ADR-001** | 项目定位 | 通用 AI Collaboration Platform，不局限于单一 AI 编程或聊天壳子 | 已确认 |
| **ADR-002** | 模块化单体 | MVP 采用模块化单体，不拆微服务，通过模块接口隔离内部状态 | 已确认 |
| **ADR-003** | 多租户前置 | 首版即建立多用户、`Organization`、`Workspace` 与 `organization_id` 隔离 | 已确认 |
| **ADR-004** | Agent Runtime | 以内置 `NativeRuntime` Agent Loop 为主，外部 Harness 仅保留接口边界 | 已确认 |
| **ADR-005** | Workflow 机制 | 采用“固定模板 + Planner 动态 DAG 规划”，由 Orchestrator 验证并调度 | 已确认 |
| **ADR-006** | 业务场景收敛 | 通用协作内核；**首页仅 Quick Ask + 新建任务向导**；Research / Content / Development 经编排 Workflow + 向导或 preset API 发起（非首页场景入口卡）；Development 只读 Patch（不含远端 PR） | **已修订（v0.2）** |
| **ADR-007** | 部署与分发形态 | **自部署开源优先 + 云端 SaaS 多租户架构就绪（Hybrid Ready）**：V1.0 默认 SQLite 单机自部署，底层前置多租户隔离、配额与 PG 兼容，MVP 不做云托管商业化运营与计费 | **已修订（v0.2）** |
| **ADR-008** | 数据库与演进 | SQLite 作为 V1.0 默认库（WAL/FK/`busy_timeout>=5000ms`/Worker=1），严格遵守 `DOMAIN-MODEL.md §7` 跨库规范；**双库 CI 于 M3 前合入**；满足 10 并发锁等待 P95 > 200ms 或云端多 Worker 部署时切换 PostgreSQL | **已修订（v0.2）** |
| **ADR-009** | Web 框架与隔离 | 首选 Laravel Go（固定版本），但必须通过 **ORM/Migration/Queue/Inertia 四层 Port+Adapter** 隔离且 `domain/`/`application/` 零框架依赖，并受 ADR-010 退路触发器约束 | **已修订（v0.2）** |
| **ADR-010** | Laravel Go Pre-M0 Spike 裁决 | **【已签字通过 · 2026-12-11】** 基于 `go1.27.4` + `go.laravel.com v0.3.0` 实测 **SP-1 ~ SP-6 全部通过**，准予进入 M0（详见下方 ADR-010 签字记录）；仍保留 **v0.4 Breaking 修复 >3 人日立即触发 §3.3 退路架构** 的硬性止损条款 | **已通过（签字生效）** |
| **ADR-011** | 可验证双快照与完整性链 | 采用四版本配置快照 + 按 `mission_run_id` 分片的 SHA-256 证据链 + 数据库层 Append-Only 触发器 + 限流只读巡检 Job，构成 Mosaic 核心差异化壁垒 | **新增（v0.2）** |
| **ADR-012** | 外部系统 Port 化与依赖门禁 | VCS / Webhook / 模型目录必须经 `domain/` 内 Port（`vcs.RepoProvider`、`governance.WebhookSender`、`agent.ModelCatalog`）注入，实现留在 `providers/*`；`application/` 禁止 import `mosaic/providers`、`os/exec`、`path/filepath`，由 `scripts/archcheck` 阻断合并。理由：§3.3 退路以「application 零改动」为前提，直引 providers 使该前提失效，并使应用层无法脱离真实文件系统/网络单测 | **新增（v0.5）** |

### ADR-010 签字记录（Pre-M0 Spike 实测结论 · 2026-12-11）

- **验证环境**：Windows amd64、`go1.27.4`、`Node v22.20.0`、`go.laravel.com v0.3.0`（固定版本）、纯 Go `modernc.org/sqlite v1.62.0`（零 CGO/GCC 依赖）。
- **六项必验实测数据**：
  1. **SP-1 工具链与脚手架（PASS）**：`laravel/go` v0.3.0 零改造编译通过，二进制自带完整 CLI（`migrate`、`queue:work`、`workflow:list/show`、`key:generate`），无需强依赖外部全局 `laravel` 安装器。
  2. **SP-2 SQLite 手切与约束（PASS）**：`go.laravel.com/db/sqlite` 自动开启 `journal_mode=wal`、`foreign_keys=1`、`busy_timeout=5000` 与 `BEGIN IMMEDIATE`；跨租户复合外键拒绝生效（`db.ForeignKeyViolation`, SQLite 787）；`BEFORE UPDATE`/`BEFORE DELETE` Append-Only 触发器准确抛出 `append_only_violation`（SQLite 1811）。
  3. **SP-3 Queue 重试与死信（PASS）**：SQLite `database` 驱动下 `queue.Options{Tries, Backoff}` 实测生效——3 次重试任务前 2 次退避失败、第 3 次成功；2 次必败任务耗尽后落入 `failed_jobs`（`pending_jobs=0, failed_jobs=1`）；注意尝试次数 API 为 `queue.AttemptOf(ctx).Number()`。
  4. **SP-4 Durable Workflow 跨进程强杀恢复（PASS）**：`workflow.CreateTables(ctx)` + `WORKFLOW_STORE=database` 下，Worker 1（PID 36868）执行 `step-one` 后遭 `Stop-Process -Force` 强杀，重启 Worker 2（PID 38068）从日志恢复，**未重跑 `step-one`**（`Tries=1`）并完成 `step-two`（PID 38068），输出 `"step1-ok+step2-ok"`。**实测注意**：`workflow.StartOnce` 幂等键仅作用于活跃 Run，终态后重调同 Key 会建新 Run，因此 `MissionRun` 幂等锚点必须由 Mosaic 领域库独立守护。
  5. **SP-5 Inertia + Vue 3 + TypeScript（PASS）**：虽然官方模板默认 React 19，切换至 `vue@3.5` + `@inertiajs/vue3@^3.8.0` + `@vitejs/plugin-vue` + `vue-tsc` + `vite-plus (vp build)` 顺畅通过：`vue-tsc --noEmit` 0 错、`vp build` 432ms 产出 `public/build/manifest.json`、Go 集成测试验证 HTML 资产注入、`data-page`、Inertia JSON 协议与 `/api/version` 全绿。
  6. **SP-6 SQLite 10 并发混合读写基准（PASS，阈值 P95 ≤ 200ms）**：10 并发 × 100 ops（40% Append-Only SHA-256 写入 + 30% CAS 更新 + 30% 读取，总 1000 ops）：
     - `DB_MAX_CONNECTIONS=10`：`errors=0, sqlite_busy=0`, `301.6 ops/s`, **`all_p95=12.38ms`**, `write_p95=14.79ms`, 但 `write_p99=682.88ms`, `write_max=2963.96ms`。
     - `DB_MAX_CONNECTIONS=1`：`errors=0, sqlite_busy=0`, **`747.1 ops/s`**, **`all_p95=38.29ms`**, **`write_p99=55.79ms`**, **`write_max=79.63ms`**（尾延迟降低 37 倍）。
- **最终裁决**：**继续采用 Laravel Go v0.3.0，正式解锁 M0**；严格执行四层 Port+Adapter 与 CI 静态依赖门禁，SQLite 写连接池锁定 `DB_MAX_CONNECTIONS=1`；若后续升级 `v0.4` 引入的 Breaking Changes 修复预估 > 3 人日，立即触发 §3.3 退路架构。
