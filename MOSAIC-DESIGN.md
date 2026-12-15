# Mosaic — AI Collaboration Platform

> **归档**：本文是 v0.1 历史初稿，不是权威文档。与 `PRD.md`、`DOMAIN-MODEL.md`、`ARCHITECTURE.md`、`ROADMAP.md`、`AGENTS.md` 冲突时，以那五份为准。

> 项目总体设计文档  
> 版本：v0.1  
> 状态：历史初稿（已被上述五份 SSOT 取代）  
> 项目代号：Mosaic  
> 文档性质：背景材料，不新增规则  
> 技术路线：Laravel Go + SQLite + Inertia + Vue 3 + TypeScript

---

## 1. 项目概述

### 1.1 项目定位

Mosaic 是一个面向个人、团队和组织的通用 AI 协作平台。

它不是简单的 AI Chat 界面，也不是单纯的 Agent 管理工具，而是一个能够组织人类、AI Agent、工具和工作流，共同完成复杂任务的协作系统。

用户可以在 Mosaic 中：

- 创建项目，组织工作上下文和资料。
- 创建 AI 团队，配置不同角色和能力的 Agent。
- 发起 Mission，描述希望完成的目标。
- 由 Planner 将目标拆解为可执行任务。
- 由 Orchestrator 调度不同 Agent 协作。
- 在必要环节由人类参与决策和审批。
- 最终形成可追溯、可复用的工作成果。

核心目标：

**让用户从直接操作 AI，转变为管理一支能够协作完成工作的 AI 团队。**

### 1.2 产品愿景

Mosaic 希望建立一套通用的 AI 工作组织模型。

传统软件通常围绕用户操作设计：

`User → Interface → Function → Result`

Mosaic 更关注工作如何被组织和完成：

`Human → Mission → Team → Agent → Execution → Artifact`

其中：

- 人类负责定义目标、提供上下文、制定边界和进行关键决策。
- AI Agent 负责理解任务、执行工作和交付成果。
- Team 负责组织不同能力的 Agent。
- Workflow 负责约束协作过程。
- Orchestrator 负责调度和控制执行。
- Artifact 负责沉淀最终成果。

### 1.3 设计原则

| 原则 | 具体要求 |
|---|---|
| 简单优先 | MVP 不引入非必要的重型依赖 |
| 架构先行 | 先确定领域边界、接口和核心数据模型 |
| 可逐步实现 | 预留扩展点，但不提前实现所有扩展 |
| 人类参与 | 重要决策、权限和不可逆操作保留人工控制 |
| 可追溯 | 任务、执行、模型调用和产物均有记录 |
| 可恢复 | 长时间任务支持暂停、重试和恢复 |
| 多租户 | 从第一版建立组织级数据隔离 |
| 数据库可迁移 | SQLite 起步，支持迁移至 PostgreSQL |
| Agent 可替换 | 模型、工具和执行引擎不与业务领域绑定 |
| 文档克制 | 文档服务于开发和维护，不追求数量 |

---

## 2. 产品结构

### 2.1 核心业务对象

Mosaic 的核心业务链路：

`Organization → Workspace → Project → Mission → MissionRun → WorkItem → Execution → Artifact`

Team 和 Workflow 为 Mission 提供协作能力。

各对象职责如下：

| 对象 | 职责 |
|---|---|
| Organization | 组织、租户和权限边界 |
| Workspace | 工作空间，组织项目和团队 |
| Project | 工作上下文、资料和成果的容器 |
| Team | 多个 Agent 的协作组织 |
| Agent | 具体执行工作的智能体 |
| Workflow | 定义协作流程和约束 |
| Mission | 用户希望完成的目标 |
| MissionRun | Mission 的一次实际执行 |
| WorkItem | 一项具体工作任务 |
| Execution | Agent 对 WorkItem 的一次执行尝试 |
| Artifact | 执行产生的文档、代码、报告等成果 |

需要特别区分：

- Mission 是目标，不等于一次执行。
- MissionRun 是目标的一次执行过程。
- WorkItem 是任务，不等于 Agent 的一次运行。
- Execution 是一次执行尝试，一个 WorkItem 可以有多次 Execution。
- Artifact 是独立的成果对象，不应只是 Execution 表中的一个文本字段。

### 2.2 用户使用流程

典型使用流程：

1. 用户注册并创建 Organization。
2. 创建 Workspace。
3. 创建 Project，填写项目背景和上下文。
4. 创建或选择一个 Team。
5. 配置 Team 中的 Agent。
6. 选择 Workflow 模板。
7. 创建 Mission，描述目标。
8. Planner 根据目标生成任务计划。
9. Orchestrator 验证计划并启动执行。
10. Agent 通过模型和工具完成任务。
11. 需要人工决策时进入 Approval 状态。
12. 执行完成后生成 Artifact。
13. 用户查看、下载、修改或再次使用成果。

### 2.3 首批业务场景

首批支持三类场景。

#### Research：研究与调研

示例：

用户提出：

> 调研目前主流的开源 AI Agent 记忆系统，比较架构、特点和适用场景，最终生成一份技术选型报告。

Agent Team：

- Planner：拆解调研目标。
- Researcher：收集资料。
- Analyst：分析和比较。
- Writer：生成报告。
- Reviewer：检查完整性和质量。

典型流程：

`Planning → Research → Analysis → Report → Review → Human Approval`

最终产物：

- Markdown 报告。
- 参考资料列表。
- 研究结论。
- 可追溯的执行记录。

#### Content：内容生产

示例：

用户提出：

> 围绕 AI 编程工具的发展，生成一篇适合技术公众号发布的文章。

Agent Team：

- Planner：明确主题和内容结构。
- Researcher：收集素材。
- Writer：生成初稿。
- Editor：润色和调整。
- Reviewer：审核。

最终产物：

- 文章 Markdown。
- 标题备选。
- 素材和引用记录。

#### Development：软件研发

示例：

用户提出：

> 为当前项目增加用户登录功能，包含接口、页面和测试。

Agent Team：

- Planner：分析需求并拆分任务。
- Developer：实现代码。
- Tester：执行测试。
- Reviewer：审查代码。
- Release Agent：准备交付。

最终产物：

- 代码变更。
- 测试结果。
- Patch 或 Pull Request。
- 变更说明。

Development 是重要场景，但不应该成为整个系统的唯一设计中心。

---

## 3. 用户、组织与多租户体系

### 3.1 组织结构

从第一版开始支持多用户和小团队。

采用以下层级：

```text
Platform
  ├── User A
  ├── User B
  └── Organization
        ├── Membership
        ├── Workspace
        │     ├── Project
        │     └── Team
        ├── Workspace
        │     ├── Project
        │     └── Team
        └── Organization Agents
```

基本规则：

- 一个 User 可以加入多个 Organization。
- 一个 Organization 可以拥有多个 Workspace。
- 一个 Workspace 可以拥有多个 Project 和 Team。
- Project 可以引用一个或多个 Team。
- Team 可以被多个 Project 复用。
- Agent 可以属于 Organization，也可以是平台提供的公共 Agent。
- Organization 是数据隔离和资源配额的主要边界。

### 3.2 用户角色

MVP 使用简单 RBAC：

| 角色 | 权限 |
|---|---|
| Owner | 组织全部管理权限 |
| Admin | 成员、Workspace 和资源管理 |
| Member | 创建和执行授权范围内的任务 |
| Viewer | 只读访问 |

后续可以扩展到项目级和资源级权限。

### 3.3 多租户隔离

采用：

**Shared Database + Shared Schema + organization_id**

第一阶段使用 SQLite，未来使用 PostgreSQL，但租户模型保持一致。

所有租户资源表都应具有 `organization_id`。

基本要求：

1. 查询必须在可信 TenantContext 下执行。
2. 创建资源时由服务端注入 organization_id。
3. 不接受客户端任意指定 organization_id。
4. 修改、删除和关联资源时必须校验所属 Organization。
5. 跨租户资源引用必须被拒绝。
6. 队列任务必须携带 organization_id。
7. Worker 执行时必须重新恢复和校验租户上下文。
8. 文件访问必须先进行资源权限校验。

建议统一上下文：

```go
type TenantContext struct {
    OrganizationID string
    WorkspaceID    string
    UserID          string
    RequestID       string
}
```

TenantContext 由认证和租户选择中间件构建。

业务 Handler 不应该自行拼接租户 ID。

### 3.4 租户隔离的数据库约束

对于租户资源，建议采用复合唯一约束和复合外键。

例如：

```sql
CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,

    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, workspace_id)
        REFERENCES workspaces (organization_id, id)
);
```

实际迁移时需要根据 Laravel Go Schema Builder 的 API 调整。

目标是：

即使应用层出现错误，也尽可能通过数据库约束阻止跨租户关联。

PostgreSQL RLS 可以作为后续纵深防御，不是 MVP 必需条件。

---

## 4. Agent 系统设计

### 4.1 Agent 定义

Agent 是具备特定身份、指令、模型和工具权限的工作执行单元。

Agent 不应被设计为固定角色枚举。

例如：

- Researcher
- Writer
- Analyst
- Developer
- Reviewer
- Planner

这些只是不同的 Agent 配置，而不是不同的 Runtime 实现。

Agent 由以下部分构成：

```text
Agent
  ├── Identity
  ├── Instructions
  ├── Model
  ├── Capabilities
  └── Policies
```

字段含义：

| 部分 | 说明 |
|---|---|
| Identity | 名称、描述、角色 |
| Instructions | 系统提示词和工作要求 |
| Model | 模型提供商、模型名称、参数 |
| Capabilities | 声明自身具备的能力 |
| Policies | 实际允许使用的工具、权限和限制 |

注意：

Agent 声明自己拥有某项能力，不意味着它真的拥有该权限。

实际工具调用必须经过后端 Policy Engine。

### 4.2 Agent Runtime

MVP 使用内置 Agent Loop。

核心执行逻辑：

```text
Input
  ↓
Context Builder
  ↓
Model Gateway
  ↓
Model Response
  ├── Final Answer
  └── Tool Call
         ↓
     Policy Engine
         ↓
      Tool Registry
         ↓
      Tool Execute
         ↓
     Append Result
         ↓
      Model Again
```

核心模块：

| 模块 | 职责 |
|---|---|
| AgentResolver | 加载 Agent 配置和版本 |
| ContextBuilder | 组织上下文 |
| ModelGateway | 调用模型 |
| ToolRegistry | 注册和发现工具 |
| PolicyEngine | 权限和策略检查 |
| ExecutionLoop | 管理 Agent Loop |
| ExecutionRecorder | 记录过程和调用 |
| OutputProcessor | 处理最终输出 |

接口草案：

```go
type AgentRuntime interface {
    Execute(
        ctx context.Context,
        input ExecutionInput,
    ) (*ExecutionResult, error)

    Cancel(
        ctx context.Context,
        executionID string,
    ) error
}
```

具体接口以 Laravel Go 项目实际代码风格为准。

### 4.3 Agent Loop 限制

必须具备：

- 最大循环次数。
- 最大 Token 消耗。
- 最大执行时间。
- 最大工具调用次数。
- 工具权限校验。
- 工具参数校验。
- 超时和错误处理。
- 取消执行。
- 执行过程记录。

模型输出不能直接绕过后端权限系统执行工具。

### 4.4 模型提供商

模型提供商与 Agent Runtime 分离。

建议抽象：

```go
type ModelProvider interface {
    Generate(
        ctx context.Context,
        request ModelRequest,
    ) (*ModelResponse, error)
}
```

首批支持：

- OpenAI 兼容接口。
- Anthropic。
- 后续可增加其他兼容接口。

模型 API Key 加密存储。

前端只能查看配置状态，不能再次读取完整密钥。

### 4.5 Tool 系统

MVP 内置少量工具：

- 文件读取。
- 文件写入。
- 搜索项目资料。
- HTTP 请求。
- Markdown Artifact 创建。
- 项目资源查询。

工具必须声明：

- 名称。
- 描述。
- 输入 Schema。
- 权限要求。
- 执行超时。
- 是否具有副作用。
- 是否需要人工审批。

后续扩展 MCP Tool Provider。

### 4.6 外部 Harness

内置 Agent Loop 是默认 Runtime。

未来可以通过 Harness Adapter 接入：

- OpenCode。
- Codex。
- Claude Code。
- 其他外部 Agent 执行环境。

需要区分四类 Provider：

| 类型 | 负责什么 |
|---|---|
| Model Provider | 提供模型能力 |
| Execution Harness | 提供 Agent 执行环境 |
| Tool Provider | 提供外部工具 |
| VCS Provider | 提供代码仓库能力 |

不要将这四类抽象混合成一个接口。

MVP 只需要 NativeRuntime，外部 Harness 先保留扩展边界。

---

## 5. Team 与 Workflow

### 5.1 Team

Team 是一组 Agent 的协作组织。

示例：

```yaml
name: research-team

members:
  - agent: planner
    responsibility: planning

  - agent: researcher
    responsibility: research

  - agent: analyst
    responsibility: analysis

  - agent: writer
    responsibility: writing

  - agent: reviewer
    responsibility: review
```

Team 应支持：

- Agent 成员配置。
- Agent 职责。
- 默认协作流程。
- 成员启用和禁用。
- 配置版本。

Team 不负责执行任务。

实际执行由 Orchestrator 调度。

### 5.2 Workflow

采用：

**固定模板 + 动态规划。**

WorkflowTemplate 负责约束，Planner Agent 负责规划，Orchestrator 负责执行。

三个概念：

| 概念 | 职责 |
|---|---|
| WorkflowTemplate | 定义流程模板和约束 |
| MissionPlan | 当前 Mission 的动态执行计划 |
| Orchestrator | 验证、调度和管理执行 |

例如 Research 模板：

```text
Planning
   ↓
Research
   ↓
Analysis
   ↓
Report
   ↓
Review
   ↓
Human Approval
```

Planner 根据具体目标生成 WorkItems 和依赖关系。

Orchestrator 负责检查：

- 任务是否符合模板。
- Agent 是否具备相应权限。
- 是否缺少必需阶段。
- 是否存在循环依赖。
- 是否超过并发限制。
- 是否超过成本限制。
- 是否需要人工审批。

Planner 不能直接启动任意工具或绕过 Orchestrator。

### 5.3 DAG 任务模型

MissionPlan 采用有向无环图 DAG。

示例：

```text
          Planning
          /      \
   Research A   Research B
          \      /
           Analysis
              |
            Report
              |
            Review
```

每个 WorkItem 具有：

- ID。
- 标题。
- 描述。
- Agent 引用。
- 依赖项。
- 输入资源。
- 输出要求。
- 优先级。
- 执行策略。

Orchestrator 只调度依赖已经满足的 WorkItem。

### 5.4 Workflow 版本快照

Agent、Team 和 Workflow 配置均需要版本化。

每次 MissionRun 创建时保存：

- WorkflowVersion。
- TeamVersion。
- AgentVersion。
- MissionPlan Snapshot。
- 关键运行参数。

历史执行不能因为后来修改 Agent 配置而发生变化。

### 5.5 两种 Workflow 的边界

必须区分：

1. Mosaic 业务 Workflow：协作阶段、任务依赖、Agent 分配和审批规则。
2. Laravel Go Durable Workflow：跨请求、进程和部署周期的持久化执行。

业务 Workflow 不直接依赖 Laravel Go 的 Workflow API。

通过 Application Service 和适配层连接两者。

这样未来即使替换 Durable Workflow 实现，也不会改变 Mosaic 的业务领域模型。

---

## 6. Mission 与执行引擎

### 6.1 Mission 生命周期

建议状态：

```text
Draft
  ↓
Ready
  ↓
Running
  ├── WaitingApproval
  ├── Paused
  ├── Failed
  └── Completed
```

其他终态：

- Cancelled。

具体状态迁移必须通过领域服务校验，不能让 Handler 任意修改状态字段。

### 6.2 WorkItem 生命周期

```text
Pending
  ↓
Ready
  ↓
Running
  ├── Succeeded
  ├── Failed
  ├── Blocked
  └── Cancelled
```

一个 WorkItem 可以对应多次 Execution。

例如：

```text
WorkItem: Generate Report
  ├── Execution 1: Failed
  ├── Execution 2: Failed
  └── Execution 3: Succeeded
```

### 6.3 Execution 生命周期

Execution 表示一次具体的 Agent 执行尝试。

需要记录：

- Agent Version。
- Model Provider。
- Model Name。
- Prompt Snapshot 或可追溯版本。
- 输入上下文引用。
- Token 消耗。
- 工具调用。
- 执行日志。
- 开始和结束时间。
- 错误信息。
- 输出结果。

Execution 与 WorkItem 分离，便于重试和分析。

### 6.4 Orchestrator

Orchestrator 是系统执行控制中心。

职责：

- 验证 MissionPlan。
- 生成和调度 WorkItem。
- 检查依赖。
- 控制并发。
- 管理 Execution。
- 处理失败和重试。
- 管理人工审批。
- 处理取消和恢复。
- 记录状态变化。

Orchestrator 不负责：

- 自己推理任务内容。
- 自己生成业务报告。
- 自己决定任意工具权限。
- 自己绕过 Agent Runtime 执行模型。

### 6.5 可靠性机制

必须预留：

| 机制 | 作用 |
|---|---|
| Dependency DAG | 任务依赖 |
| Dispatch Policy | 调度策略 |
| Concurrency Limit | 并发限制 |
| Execution Lease | 防止重复领取 |
| Retry Policy | 重试策略 |
| Cancellation | 取消执行 |
| Human Gate | 人工审批 |
| Recovery | 故障恢复 |
| Compensation | 必要时补偿外部副作用 |

不能承诺外部 API 的绝对“恰好执行一次”。

正确做法是：

- 内部状态更新尽可能幂等。
- 外部副作用使用幂等键。
- 保存调用记录。
- 明确哪些操作可重试。
- 对不可逆操作要求审批或人工确认。

---

## 7. Artifact 与知识管理

### 7.1 Artifact

Artifact 是 Mosaic 的成果管理对象。

首批支持：

- Markdown。
- Text。
- JSON。
- Code Patch。
- 图片和附件。
- 后续扩展其他文件类型。

Artifact 至少包含：

```text
Artifact
  ├── ID
  ├── OrganizationID
  ├── ProjectID
  ├── MissionRunID
  ├── ExecutionID
  ├── Name
  ├── Type
  ├── MIMEType
  ├── StoragePath
  ├── Hash
  ├── Version
  ├── Visibility
  └── CreatedAt
```

Artifact 必须能够追溯来源。

用户可以查看、下载和管理成果。

### 7.2 文件存储

MVP 使用本地文件存储。

通过 Storage Adapter 抽象：

```go
type ArtifactStorage interface {
    Put(ctx context.Context, key string, data io.Reader) error
    Get(ctx context.Context, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, key string) error
}
```

后续支持 S3 兼容存储。

文件路径按租户和工作空间隔离：

```text
organizations/
  {organization_id}/
    workspaces/
      {workspace_id}/
        projects/
          {project_id}/
            artifacts/
```

文件访问必须先鉴权，不能直接暴露可猜测的本地文件路径。

### 7.3 Knowledge

Project 可以保存：

- 项目背景。
- 业务资料。
- 参考文档。
- 历史 Artifact。
- 用户提供的上下文。

MVP 优先实现基础文档管理和全文检索。

暂不引入向量数据库。

后续通过 Knowledge Provider 扩展：

- 全文搜索。
- 向量检索。
- 外部知识库。
- 其他记忆系统。

MVP 不重新实现复杂的长期记忆引擎。

---

## 8. 数据模型

### 8.1 领域模块

建议划分为六个领域模块：

#### Identity & Tenancy

- User
- Organization
- Membership
- Workspace
- Invitation
- Role

#### Project & Knowledge

- Project
- Document
- KnowledgeSource
- Artifact
- Resource

#### Agent & Capability

- Agent
- AgentVersion
- ModelProvider
- Tool
- ToolPermission
- Policy

#### Team & Workflow

- Team
- TeamVersion
- TeamMember
- WorkflowTemplate
- WorkflowVersion

#### Mission & Execution

- Mission
- MissionRun
- WorkflowRun
- WorkItem
- Execution
- Approval

#### Platform & Governance

- Event
- AuditLog
- UsageRecord
- Quota
- Secret
- Integration

### 8.2 MVP 核心表

第一阶段优先建立：

```text
users
organizations
organization_members
workspaces
projects

agents
agent_versions
model_providers

tools
tool_permissions

teams
team_versions
team_members

workflow_templates
workflow_versions

missions
mission_runs
work_items
executions
approvals

artifacts
documents

usage_records
audit_logs
events
secrets
```

不要求第一天实现全部表。

按照 M0-M5 逐步创建。

### 8.3 核心关系

```text
Organization
  ├── OrganizationMember
  └── Workspace
        ├── Project
        │     ├── Mission
        │     │     └── MissionRun
        │     │           ├── WorkItem
        │     │           │     └── Execution
        │     │           └── Artifact
        │     └── Document
        └── Team
              └── TeamMember
                    └── Agent
```

Team 和 Project 可以通过关联关系实现多对多。

Agent 和 Workflow 使用版本快照，避免历史执行受到配置变更影响。

### 8.4 数据类型规范

为 SQLite → PostgreSQL 迁移制定统一规则：

| 数据 | 应用层规范 | SQLite | PostgreSQL |
|---|---|---|---|
| ID | UUID/ULID 字符串 | TEXT | UUID 或 TEXT |
| 时间 | UTC 时间 | TEXT | TIMESTAMPTZ |
| 布尔值 | bool | INTEGER | BOOLEAN |
| JSON | 结构化对象 | TEXT/JSON | JSONB 或 JSON |
| Token 数量 | int64 | INTEGER | BIGINT |
| 货币金额 | 最小单位整数 | INTEGER | BIGINT |
| 状态 | 字符串常量 | TEXT | TEXT |

具体要求：

- 不使用 SQLite 特有的数据类型作为领域约束。
- 不使用浮点数存储费用。
- 不使用数据库 ENUM 作为核心状态管理方式。
- JSON 字段不承担关键关联关系。
- 关键关系必须有独立外键。
- 时间统一采用 UTC。
- 数据库 ID 不依赖数据库自增序列。

### 8.5 SQLite 兼容性规则

SQLite 是 MVP 默认数据库，但必须遵守以下限制：

1. 不依赖 SQLite 独有 SQL 语法。
2. 不把 FTS5 作为唯一检索实现。
3. 不依赖 SQLite 独有 JSON 查询行为。
4. 不依赖 `SELECT FOR UPDATE`。
5. 不依赖 PostgreSQL 专有数组类型。
6. 不在领域逻辑中使用数据库特有函数。
7. 不依赖 SQLite 的宽松类型转换行为。
8. 迁移必须能够在 SQLite 和 PostgreSQL 上执行。
9. 所有租户外键约束必须经过两种数据库测试。
10. 业务服务不能直接暴露底层数据库类型。

对于 SQLite：

- 开启 WAL 模式。
- 开启外键约束。
- 配置合理的 busy timeout。
- 初期控制 Worker 并发。
- 避免多个高写入进程竞争同一数据库文件。
- 不将 SQLite 数据库文件放在不适合文件锁的网络共享文件系统上。

SQLite 适合 MVP、个人部署和低并发使用，但不能将它视为高并发多租户生产环境的最终方案。

### 8.6 数据访问层

建议采用轻量 Repository / Query Service。

不需要为每张表创建大量抽象。

主要目标是隔离：

- 租户查询。
- 复杂关联。
- 事务。
- 数据库差异。
- 业务领域逻辑。

领域层不直接依赖 Laravel Go ORM 类型。

Application Service 可以使用框架提供的数据库能力，但应避免让框架类型向领域层扩散。

---

## 9. SQLite 到 PostgreSQL 的迁移策略

### 9.1 迁移目标

第一阶段：

```text
Mosaic Application
       |
       v
Database Adapter
       |
       v
SQLite
```

未来：

```text
Mosaic Application
       |
       v
Database Adapter
       |
       +------ SQLite
       |
       +------ PostgreSQL
```

业务领域逻辑保持不变。

### 9.2 第一阶段必须做的事情

- 使用统一 Schema Migration。
- 使用跨数据库兼容的数据类型。
- 使用应用层 UUID/ULID。
- 使用统一时间格式。
- 不依赖 SQLite 特有 SQL。
- 不在业务层编写数据库专用逻辑。
- 建立 SQLite 和 PostgreSQL 双数据库 CI 测试。

### 9.3 迁移验证

从 M0 开始就加入 PostgreSQL 兼容测试。

建议 CI：

```text
Test Matrix
  ├── SQLite
  │     ├── Migration
  │     ├── Unit Tests
  │     └── Integration Tests
  │
  └── PostgreSQL
        ├── Migration
        ├── Unit Tests
        └── Integration Tests
```

不能等到真正迁移时才发现兼容性问题。

### 9.4 正式迁移步骤

未来迁移 PostgreSQL 时：

1. 暂停写入和后台任务。
2. 备份 SQLite 数据库和文件存储。
3. 在 PostgreSQL 创建目标 Schema。
4. 执行完整迁移。
5. 导出并转换 SQLite 数据。
6. 导入 PostgreSQL。
7. 校验记录数量、外键、租户关联和关键 Hash。
8. 执行业务一致性测试。
9. 切换应用数据库配置。
10. 观察运行情况。
11. 保留 SQLite 备份，直到确认迁移成功。

数据库切换不是简单修改 `.env` 就能保证完成。

必须有一次真实的迁移演练。

---

## 10. 技术架构

### 10.1 技术选型

| 层级 | 技术 |
|---|---|
| 后端语言 | Go |
| Web 框架 | Laravel Go |
| Web Server | Go net/http |
| 前端集成 | Inertia |
| 前端框架 | Vue 3 |
| 前端语言 | TypeScript |
| 数据库 | SQLite |
| 目标数据库 | PostgreSQL |
| ORM / Migration | Laravel Go 内置能力 |
| Queue | Laravel Go Database Queue |
| Durable Workflow | Laravel Go Workflow |
| 文件存储 | Local Storage |
| LLM | HTTP Provider Adapter |
| 日志 | Structured Logging |
| 监控 | OpenTelemetry |
| 部署 | 单机 Web + Worker |

Laravel Go 已提供数据库迁移、SQLite/PostgreSQL Schema 支持、队列和 Durable Workflow 等能力。项目应优先使用框架原生能力，而不是重复造轮子。

但 Laravel Go 当前仍处于 Beta 阶段，因此：

- 固定框架版本。
- 阅读当前版本官方文档。
- 使用官方脚手架生成初始项目。
- 先验证数据库、队列和 Workflow 的真实 API。
- 不凭经验假设目录结构或接口名称。
- 升级前检查兼容性和迁移说明。

### 10.2 模块化单体

MVP 不采用微服务。

采用模块化单体：

```text
Mosaic
  ├── Identity
  ├── Tenancy
  ├── Project
  ├── Agent
  ├── Team
  ├── Workflow
  ├── Mission
  ├── Execution
  ├── Artifact
  └── Governance
```

模块之间通过明确的 Application Service 和领域接口协作。

不允许出现大量跨模块直接修改内部数据的情况。

### 10.3 建议目录结构

先由 Laravel Go 官方 CLI 生成项目，再在其实际结构基础上组织业务代码。

建议的逻辑结构：

```text
mosaic/
├── bootstrap/
├── routes/
├── handlers/
├── models/
├── services/
│
├── domain/
│   ├── identity/
│   ├── tenancy/
│   ├── project/
│   ├── agent/
│   ├── team/
│   ├── workflow/
│   ├── mission/
│   ├── execution/
│   ├── artifact/
│   └── governance/
│
├── application/
│   ├── identity/
│   ├── project/
│   ├── mission/
│   └── execution/
│
├── runtime/
│   ├── loop/
│   ├── context/
│   ├── tools/
│   ├── policy/
│   └── recorder/
│
├── providers/
│   ├── llm/
│   ├── harness/
│   ├── storage/
│   └── vcs/
│
├── jobs/
├── workflows/
├── events/
├── listeners/
├── commands/
│
├── database/
│   ├── migrations/
│   ├── seeders/
│   └── factories/
│
├── resources/
│   └── js/
│
├── storage/
├── tests/
│
├── .agents/
│   └── skills/
│
├── AGENTS.md
├── ARCHITECTURE.md
├── DOMAIN-MODEL.md
├── ROADMAP.md
├── PRD.md
└── go.mod
```

这是业务逻辑组织建议，不是对 Laravel Go 官方脚手架的目录承诺。

实际开发时，以当前版本生成的项目结构为准。

### 10.4 请求与执行隔离

HTTP 请求只负责：

- 接收用户输入。
- 校验参数。
- 鉴权。
- 创建 Mission。
- 提交执行任务。
- 返回 MissionRun ID。

不要在 HTTP Handler 内直接执行长时间 Agent 任务。

执行过程由 Queue Worker 和 Durable Workflow 负责。

### 10.5 部署结构

MVP 可以部署在一台服务器：

```text
             Reverse Proxy
                   |
                   v
             Mosaic Web
                   |
          -------------------
          |        |        |
        SQLite   Storage   LLM API
                   ^
                   |
              Mosaic Worker
                   |
          Agent Runtime / Jobs
```

Web 和 Worker 可以是两个独立进程，但共享应用代码和数据库。

未来可以横向扩展 Worker。

---

## 11. 安全与治理

### 11.1 权限控制

必须区分：

- 用户权限。
- Organization 权限。
- Project 权限。
- Agent 工具权限。
- 外部集成权限。

Agent 不能因为提示词要求，就获得额外权限。

### 11.2 Secret 管理

模型 API Key 和其他凭证：

- 加密存储。
- 不记录在普通日志中。
- 不通过 API 返回完整密钥。
- 按 Organization 隔离。
- 支持替换和撤销。

### 11.3 审计日志

AuditLog 记录：

- 谁执行了操作。
- 操作对象。
- 操作类型。
- 操作时间。
- 操作结果。
- 请求来源和关联 ID。

Event 与 AuditLog 不可互相替代。

Event 表示系统状态变化。

AuditLog 表示谁在什么时候做了什么。

### 11.4 成本和配额

从 MVP 预留：

- Agent 最大并发。
- Mission 最大并发。
- 每日模型调用额度。
- Token 消耗。
- 费用统计。
- 存储空间。
- 单次 Mission 最大成本。
- 最大执行时间。

MVP 不做复杂的自动计费系统，但必须能够记录和限制消耗。

---

## 12. 前端设计

### 12.1 产品导航

建议主导航：

```text
Mosaic
  ├── Overview
  ├── Workspaces
  │     ├── Projects
  │     └── Teams
  ├── Missions
  ├── Agents
  ├── Artifacts
  └── Settings
```

### 12.2 核心页面

MVP 页面：

1. 登录与注册。
2. Organization 选择。
3. Workspace 首页。
4. Project 列表。
5. Project 详情。
6. Team 管理。
7. Agent 配置。
8. Workflow 模板选择。
9. Mission 创建。
10. Mission 执行详情。
11. Execution 过程查看。
12. Approval 审批。
13. Artifact 查看和下载。
14. Organization 设置。

### 12.3 Mission 执行详情

这是 Mosaic 最重要的页面之一。

建议展示：

- Mission 目标。
- 当前状态。
- 执行进度。
- Workflow 阶段。
- WorkItem 列表。
- Agent 执行状态。
- Token 和费用。
- 运行日志。
- Artifact。
- 人工审批入口。

MVP 不需要复杂的可视化工作流编辑器。

先用清晰的列表、状态和时间线呈现执行过程。

---

## 13. MVP 里程碑

采用六个阶段。

### M0：工程底座

目标：项目能够运行和部署。

任务：

- 使用 Laravel Go 创建项目。
- 固定框架版本。
- 配置 Go 工具链。
- 配置 Vue 3 + TypeScript + Inertia。
- 配置 SQLite。
- 建立数据库迁移机制。
- 建立 PostgreSQL 兼容测试环境。
- 配置 CI。
- 建立基础日志。
- 建立项目文档。
- 完成最小部署。

验收：

- 本地可以启动。
- 可以执行数据库迁移。
- 可以访问前端页面。
- CI 可以运行。
- SQLite 和 PostgreSQL 都能执行初始迁移。

### M1：Identity & Tenancy

目标：多用户和多租户基础可用。

任务：

- User。
- Organization。
- Membership。
- Workspace。
- 基础 RBAC。
- TenantContext。
- 租户隔离中间件。
- 租户数据访问约束。
- 基础审计日志。

验收：

- 用户可以注册和登录。
- 用户可以创建 Organization。
- 用户可以加入多个 Organization。
- 可以创建 Workspace。
- A Organization 无法读取 B Organization 的数据。
- 跨租户关联被拒绝。

### M2：Agent 基础

目标：单 Agent 能够独立完成工作。

任务：

- ModelProvider。
- Agent。
- AgentVersion。
- ToolRegistry。
- PolicyEngine。
- NativeRuntime。
- Agent Loop。
- Execution。
- UsageRecord。

验收：

- 用户可以配置模型。
- 用户可以创建 Agent。
- Agent 可以调用模型。
- Agent 可以调用允许的工具。
- Agent 可以处理 Tool Call。
- 执行过程能够记录。
- 超时和最大循环次数生效。
- 无权限工具无法调用。

### M3：Team 与协作编排

目标：多个 Agent 能够完成一项 Mission。

任务：

- Team。
- TeamVersion。
- TeamMember。
- WorkflowTemplate。
- WorkflowVersion。
- Planner。
- Mission。
- MissionRun。
- WorkItem。
- DAG 验证。
- Orchestrator。
- Queue Worker。
- Durable Workflow 适配。

验收：

- 可以创建 Team。
- 可以配置多个 Agent。
- 可以创建 Mission。
- Planner 可以生成任务计划。
- Orchestrator 能够验证 DAG。
- 多个 Agent 能够按依赖顺序执行。
- Mission 状态能够正确变化。

### M4：交付与治理

目标：执行过程可靠、可恢复、可追溯。

任务：

- Artifact。
- Approval。
- Human Gate。
- Retry Policy。
- Cancellation。
- Recovery。
- Execution Lease。
- AuditLog。
- Token 和费用统计。
- Quota。
- Secret 加密存储。

验收：

- Mission 可以暂停等待审批。
- 审批后可以继续执行。
- Worker 崩溃后可以恢复。
- 重试不会重复产生已确认的不可逆副作用。
- Artifact 可以查看和下载。
- 执行过程可以追溯。
- 可以限制模型消耗。

### M5：业务场景验证

目标：通过真实业务 Demo 验证通用架构。

优先级：

1. Research。
2. Content。
3. Development。

完成后评估：

- 是否需要更多 Tool Provider。
- 是否需要 MCP。
- 是否需要外部 Harness。
- 是否需要知识检索增强。
- 是否需要更复杂的工作流编辑能力。

这些能力应根据实际场景决定，不预先全部实现。

---

## 14. Demo 验收标准

### Demo A：Research

<目标：验证通用 Agent 团队协作能力>

流程：

1. 创建 Project。
2. 创建 Research Team。
3. 配置 Planner、Researcher、Analyst、Writer、Reviewer。
4. 创建调研 Mission。
5. Planner 生成任务计划。
6. Orchestrator 验证并启动。
7. Researcher 收集资料。
8. Analyst 分析资料。
9. Writer 生成报告。
10. Reviewer 检查报告。
11. 用户审批。
12. 生成 Markdown Artifact。

这是 MVP 的核心 Demo，必须完成。

### Demo B：Development

<目标：验证开发类任务能力>

流程：

1. 关联 Git 仓库。
2. 读取项目代码。
3. Planner 拆分任务。
4. Developer 执行代码修改。
5. Tester 执行测试。
6. Reviewer 审查代码。
7. 生成 Patch 或 PR。
8. 人工审批。

### Demo C：异常恢复

<目标：验证执行引擎可靠性>

流程：

1. 启动 Mission。
2. Worker 执行任务。
3. 人为终止 Worker。
4. 重启 Worker。
5. 系统恢复执行。
6. 检查状态和副作用。
7. 确认没有重复产生不应重复的外部操作。

### 14.1 核心验收清单

| 编号 | 验收要求 | 优先级 |
|---|---|---|
| AC-01 | A 租户不能访问 B 租户资源 | P0 |
| AC-02 | Agent 无权限时不能调用工具 | P0 |
| AC-03 | 单 Agent Tool Use Loop 正常运行 | P0 |
| AC-04 | Planner 能生成合法 DAG | P0 |
| AC-05 | 至少三个 Agent 能够协作 | P0 |
| AC-06 | 人工审批能够暂停和恢复执行 | P0 |
| AC-07 | Agent 配置修改不影响历史执行 | P0 |
| AC-08 | Worker 重启后能够恢复任务 | P0 |
| AC-09 | 重试不重复产生不可逆副作用 | P0 |
| AC-10 | 可以统计和限制模型消耗 | P1 |
| AC-11 | Artifact 可以查看、下载和追溯 | P0 |
| AC-12 | Research、Content、Development 场景通过验证 | P1 |
| AC-13 | SQLite 和 PostgreSQL 双数据库测试通过 | P0 |

其中 AC-01、AC-02、AC-06、AC-08 不允许妥协。

---

## 15. MVP 明确不做

为了控制复杂度，第一阶段明确不实现：

- Agent 市场。
- 第三方 Agent 分发。
- 复杂插件市场。
- 多种数据库隔离模式。
- Kubernetes。
- Kafka、NATS 等消息中间件。
- Redis，除非真实需求证明必要。
- 向量数据库。
- 自研模型网关。
- 全面接入多个外部 Harness。
- 复杂可视化 Workflow 编辑器。
- 自动支付和计费系统。
- 移动端应用。
- 多语言界面。
- 复杂组织级审批系统。
- 完整的长期记忆引擎。

这些不是永久禁止，而是当前阶段不应该承担的复杂度。

---

## 16. 测试策略

### 16.1 单元测试

覆盖：

- Mission 状态迁移。
- WorkItem 状态迁移。
- DAG 合法性。
- PolicyEngine。
- Agent Loop。
- Quota。
- Retry Policy。
- 租户权限规则。

### 16.2 集成测试

覆盖：

- 数据库迁移。
- 多租户隔离。
- Agent 调用模型。
- Tool Call。
- Queue Dispatch。
- Durable Workflow。
- Artifact 存储。
- Approval 暂停和恢复。

### 16.3 双数据库测试

SQLite 是默认开发环境。

PostgreSQL 是兼容性测试环境。

重要的数据访问和迁移测试必须在两种数据库上执行。

不能只因为 SQLite 测试通过，就认为未来 PostgreSQL 一定兼容。

### 16.4 端到端测试

至少覆盖：

- 注册和登录。
- 创建 Organization。
- 创建 Project。
- 配置 Agent。
- 创建 Team。
- 发起 Mission。
- 执行 Agent。
- 人工审批。
- 查看 Artifact。

---

## 17. Coding Agent 开发规范

### 17.1 总体原则

Mosaic 会大量使用 Coding Agent 辅助开发。

但不能让 Agent 自行决定整个项目的架构方向。

Coding Agent 必须遵守：

- 当前版本 Laravel Go 官方文档。
- 项目 AGENTS.md。
- ARCHITECTURE.md。
- DOMAIN-MODEL.md。
- ROADMAP.md。
- 已确认的 ADR。

### 17.2 开工流程

第一步：

```bash
laravel new mosaic --go
```

然后：

1. 检查生成的项目结构。
2. 阅读官方生成的 AGENTS.md。
3. 阅读项目自带的 Agent Skills。
4. 阅读当前框架版本文档。
5. 验证 SQLite 和 PostgreSQL 连接。
6. 验证 Migration。
7. 验证 Queue。
8. 验证 Durable Workflow。
9. 验证 Inertia + Vue。
10. 再开始实现业务模块。

不要先根据其他语言版本的 Laravel 经验写代码。

### 17.3 开发任务规范

每个开发任务应包含：

- 目标。
- 背景。
- 涉及模块。
- 不允许修改的边界。
- 验收标准。
- 测试要求。
- 文档更新要求。

Coding Agent 不应在没有必要的情况下：

- 创建大量抽象接口。
- 引入重型依赖。
- 重写已有模块。
- 修改已确认的架构决策。
- 为尚未实现的功能创建复杂框架。
- 无限制扩充文档。

### 17.4 文档维护

文档不是越多越好。

维护以下权威文档：

| 文档 | 作用 |
|---|---|
| PRD.md | 产品需求和边界 |
| ARCHITECTURE.md | 技术架构和模块边界 |
| DOMAIN-MODEL.md | 领域模型和状态机 |
| ROADMAP.md | 开发阶段和任务 |
| AGENTS.md | Coding Agent 开发规范 |
| ADR/ | 重要架构决策记录 |

每次修改必须更新相关权威文档。

不要在多个文档中复制相同内容。

---

## 18. 架构决策记录（ADR）

以下为当前已经确定的决策。

### ADR-001：项目定位

决定：通用 AI Collaboration Platform。

理由：

避免将系统限制在 AI 编程工具或单一业务场景。

### ADR-002：模块化单体

决定：MVP 使用模块化单体，不采用微服务。

理由：

降低部署、调试和维护成本，先验证领域模型和核心工作流。

### ADR-003：多租户

决定：从第一版支持多用户、Organization 和 Workspace。

理由：

未来产品面向团队和组织，不能在单用户架构上反复改造。

### ADR-004：Agent Runtime

决定：内置 Native Agent Loop 为主，外部 Harness 为扩展。

理由：

核心执行逻辑必须由 Mosaic 掌握，同时允许未来接入成熟执行环境。

### ADR-005：Workflow

决定：固定模板 + 动态规划。

理由：

完全固定流程缺少灵活性，完全自由规划又难以控制可靠性和成本。

### ADR-006：业务场景

决定：通用 AI 团队，首批覆盖 Research、Content、Development。

理由：

三个场景能够验证同一套 Agent 协作内核。

### ADR-007：部署形态

决定：从第一版考虑云端多租户。

理由：

避免只针对本地单用户运行环境设计核心数据结构。

### ADR-008：数据库

决定：SQLite 作为 MVP 默认数据库，支持迁移到 PostgreSQL。

理由：

降低早期开发和部署成本，同时保留未来多用户、多 Worker 和云端部署能力。

约束：

- 从第一天执行 PostgreSQL 兼容测试。
- 不依赖 SQLite 独有能力。
- 关键数据关系由数据库约束保护。
- 正式迁移前必须进行数据迁移演练。

### ADR-009：框架

决定：使用 Laravel Go。

理由：

利用其 Go 生态中的 Web、ORM、Queue、Durable Workflow 和 Inertia 能力，减少基础设施重复建设。

约束：

框架仍处于 Beta 阶段，固定版本，优先遵循官方文档和生成项目中的 Skills。

---

## 19. 项目完成标准

Mosaic 的 MVP 不是一个简单的 Agent Chat Demo。

至少需要具备以下能力：

1. 多用户和多租户。
2. Project 和 Team 管理。
3. Agent 配置和模型接入。
4. Tool Registry 和权限控制。
5. Agent Loop。
6. Workflow 模板。
7. Planner 动态任务规划。
8. Orchestrator 执行调度。
9. 多 Agent 协作。
10. Mission 生命周期管理。
11. Human Approval。
12. Durable Execution。
13. Worker 故障恢复。
14. Artifact 交付。
15. Usage 和 Audit。
16. Research 场景完整 Demo。
17. SQLite 与 PostgreSQL 兼容测试。

最终验收不是看系统有多少个 Agent，也不是看 UI 有多少功能。

而是：

**用户能否提出一个真实目标，Mosaic 能否组织合适的 AI 团队，在可控、可追溯、可恢复的执行过程中完成工作，并交付可信的成果。**

---

## 20. 后续实施顺序

建议按照以下顺序启动项目：

```text
Step 1
  Laravel Go 项目初始化
       |
       v
Step 2
  SQLite + PostgreSQL 兼容底座
       |
       v
Step 3
  Identity & Tenancy
       |
       v
Step 4
  Agent + Model + Tool Runtime
       |
       v
Step 5
  Team + Workflow + Planner
       |
       v
Step 6
  Mission + Orchestrator
       |
       v
Step 7
  Durable Execution + Approval
       |
       v
Step 8
  Artifact + Usage + Audit
       |
       v
Step 9
  Research Demo
       |
       v
Step 10
  Content / Development Demo
```

**第一阶段不要急着实现完整 AI 团队。**

先把工程底座、多租户隔离和数据库兼容性做好；然后让一个 Agent 能稳定地调用模型和工具；再逐步扩展到多个 Agent 的协作。

这是 Mosaic 最稳妥的实现路径。

---

*文档结束。*  
*Mosaic v0.1 — Architecture Baseline*