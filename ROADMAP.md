# Mosaic — 实施路线图与验收门禁（ROADMAP）

> 文档版本：v0.2（可执行基线）  
> 交付约束：**单人 + Coding Agent，8–12 周交付完整 M0–M5（V1.0）**  
> 权威边界：本文档是 Mosaic **Pre-M0 Spike 闸门、阶段排期、关键技术前置、里程碑准出标准、测试策略与风险触发器** 的唯一事实源（SSOT）。  
> 关联文档：验收标准编号见 `PRD.md §9`；数据与状态机规范见 `DOMAIN-MODEL.md`；架构与退路蓝图见 `ARCHITECTURE.md`；执行规范见 `AGENTS.md`。

---

## 1. 总体节奏总览（8–12 周）

```text
[x] Week 0 (3–5d) │ Pre-M0: Laravel Go 技术 Spike 闸门 + 签字 ADR-010（决定推进或切退路）
[x] Week 1        │ M0: 工程底座（脚手架 + 四层 Port+Adapter + CI 依赖门禁 + SQLite 跑通）
[x] Week 2        │ M1: Identity & Tenancy（多租户 + Auto-Provision 幂等 + API 约定 + Secret DTO + Append-Only 基线）
[x] Week 3–4      │ M2: Agent 基础 + Quick Ask 零门槛默认入口（单 Agent Loop + 工具与策略）
[x] Week 5        │ M2.5: Research 单 Agent 垂直切片 ★ 首个真实可演示产品闭环（≤3步出报告 + 双快照校验 + 三埋点）
[x] Week 6–7      │ M3: Team 与协作编排 + 合入 SQLite/PG 双库 CI 矩阵（Planner/DAG/CAS 状态机/Orchestrator/Durable WF）
[x] Week 8–9      │ M4: 交付、可靠性与治理（Artifact/Approval/Lease 崩溃恢复/幂等重试/Quota/只读巡检限流）
[x] Week 10–12    │ M5: 业务场景验证与 V1.0 收敛（多 Agent Demo A + Demo C + 全量 V1.0 AC 冻结发布）
[x] V1.1          │ Content 场景（AC-12b：向导/preset；文章 Markdown + 标题备选 + 引用 + 人工审批）
[x] V1.1          │ Development 只读 Patch（Demo B / AC-12c；向导/preset）
[x] V1.2 (4w)     │ 可控配置与生产可用性（L3 版本编辑 + 实时执行流 + RBAC 管理 + 沙箱受控测试执行 + 全量回归）
[x] V1.3 (3–4w)   │ 真实外部集成与执行引擎增强（MCP ToolProvider + 自定义 Team Mission + 沙箱测试接入 + Webhook/重试）
[x] 编排中心     │ 侧栏「编排」二级（Agents/Teams/Workflows/仓库）；向导=目标→项目→工作流→开始；project-repos + archive；仍不做拖拽编辑器
[x] 编排 UX      │ Tools 只读目录 + Agent `allowed_tools` 勾选；Workflow 阶段名预设 + 上下箭头排序（无拖拽画布）
[x] V1.4-C       │ 阶段 C 产品打磨（多仓语义 / 模型目录 / 发版 UX / Workspace 表单）已落地
[x] V1.4-B       │ 阶段 B：SSH Deploy Key + 全链路 clone/探测 + `ai/task-*` 受控 push 已落地（审计 §5.6）；仍不做自动 PR
[x] V1.5         │ 结构收敛（Port 化、巡检/克隆回收 Job 化、`stage_role`、真 DAG、孤儿 run 修复）
[x] V1.6         │ Project 工作台（AC-15）与上下文继承（AC-16 ~ AC-20）
[x] V1.7         │ 中 / 英双语（AC-21）、执行者收敛与智能体团队团长派活（AC-22）
[x] 阶段暂停/修订 │ 阶段暂停、追问、重做与终止（§3.13，2026-12-16）
[x] V1.8         │ 下一里程碑：`document_versions`、上下文选择器规模化、用户级 `timezone` 偏好（§3.14）
```

> **核心策略**：第 5 周（M2.5）即交付可用产品闭环，避免走到第 10 周仍无端到端产物；双库 CI 后移至 M3 准入门禁，不拖慢 M0–M2 单人起盘节奏。

> **进度注（2026-12-16）**：V1.4-C/B、V1.5（§3.8）、V1.6（§3.9）、V1.7（§3.10）与阶段暂停/修订/终止（§3.13）均已落地；官方 Agent Skills（含 `upgrading-laravel-go`）已补回，完整性巡检改用独立只读连接（`ARCHITECTURE.md §7.2`）。下一里程碑 **V1.8** 已实现于 §3.14（待发布）。仍不做自动 PR / 可视化 Workflow 拖拽编辑器。

---

## 2. Pre-M0：Laravel Go 技术 Spike 闸门（Week 0，3–5 天）— ✅ 已通过（2026-12-11）

> **闸门状态**：**PASSED（ADR-010 已签字生效，正式解锁 M0）**。详细实测数据与工程约束见 `ARCHITECTURE.md` ADR-010。

### 2.1 六项必验验证清单与实测结论

| 编号 | 验证项 | 通过标准 | 实测结论（2026-12-11） |
|---|---|---|---|
| SP-1 | Go 工具链与脚手架 | 安装匹配版本 Go（1.27+）并成功初始化、编译、本地启动 | **PASS**（`go1.27.4` + `go.laravel.com v0.3.0`，零 CGO，单二进制自带完整 CLI） |
| SP-2 | SQLite 手切与配置 | 成功切至 SQLite；验证 WAL、FK、`busy_timeout=5000` 及触发器迁移 | **PASS**（`db/sqlite` 自动开启 WAL/FK/`busy_timeout=5000`；复合外键与 Append-Only 触发器均准确拦截） |
| SP-3 | Queue 重试机制 | Database Queue 投递、退避重试、超限落 `failed_jobs` | **PASS**（3 次重试任务第 3 次成功；2 次必败任务入 `failed_jobs`） |
| SP-4 | Durable Workflow 跨进程恢复 | 第 1 步后强杀 Worker，重启后从断点恢复且不重跑已完成步 | **PASS**（Worker 1 强杀后 Worker 2 续跑 `step-two`，`step-one` 仅执行 1 次） |
| SP-5 | Inertia + Vue 3 + TS 闭环 | Vue 3 替换默认 React、`vue-tsc`、Vite 构建与前后端协议闭环 | **PASS**（`vue-tsc` 0 错、`vp build` 432ms、Go Feature 测试验证 HTML 资产与 JSON 访问全绿） |
| SP-6 | SQLite 并发基准测试 | 10 并发混合读写 1000 ops，测量锁等待 P95（阈值 ≤ 200ms） | **PASS**（0 错误 / 0 BUSY；`MaxConn=1` 时 `747 ops/s`、`all_p95=38.29ms`、`write_max=79.63ms`） |

### 2.2 写死退路触发器（不可讨价还价）

满足以下任一条件，**立即切换至 `ARCHITECTURE.md §3.3` 定义的退路架构**（`net/http` + SQLite 直写 + 轮询工作流 + Vue 3 SPA），止损不内耗：
1. **SP-1 ~ SP-5 任一必验项在 5 天内无法跑通**（或存在框架级阻塞 Bug 无官方修复）；
2. **项目开发期间升级 Laravel Go（如 v0.4）引入的 Breaking Changes 修复预估超过 3 人日**。

产出物：完成 `ADR-010` 实测结论签字，锁定最终框架版本或退路选型。

---

## 3. 分阶段实施计划（M0 → M5）

### M0：工程底座（Week 1）— ✅ 已完成（`fe4b341`）

**目标**：最小可运行、可部署、带架构护栏的工程骨架。

**核心任务**：
- [x] 固定框架与 Go 版本，按 `ARCHITECTURE.md §2` 建立模块化目录骨架；
- [x] 实现四大基础 Port + Adapter 骨架（ORM / Migration / Queue / Inertia）；
- [x] 配置 SQLite 连接基线（WAL + FK + `busy_timeout >= 5000ms`）；
- [x] 配置结构化日志与 `X-Request-ID` 中间件；
- [x] 建立 CI 流水线：单元测试 + SQLite 迁移测试 + **`domain/`/`application/` 零框架 import 静态门禁**；
- [x] 完成最小单机部署脚本（Web + Worker 双进程）。

**准出验收**：
- [x] 本地一键启动 Web、Worker 与 Vue 前端；
- [x] SQLite 初始迁移可重复执行；
- [x] CI 静态依赖门禁可准确拦截向 `domain/` 引入框架类型的违规提交。

---

### M1：Identity & Tenancy + 治理地基（Week 2）— ✅ 已完成（`91eea54`）

**目标**：多用户、多租户隔离、首登零配置置备与 API/安全契约全部就位。

**核心任务**：
- [x] 实现 `User`、`Organization`、`OrganizationMember`、`Workspace` 与 4 级 RBAC；
- [x] 实现 `TenantContext` 中间件、服务端强制注入 `organization_id` 与租户复合外键约束；
- [x] **【技术前置 1】Auto-Provision 幂等**：实现 `user_bootstrap_states` 唯一约束 + 单事务自动置备 Default Org / Workspace / Project / Team / 1 Agent（含并发注册幂等测试）；
- [x] 落地 `/api/v1` 统一响应信封 `{code, message, data, request_id}`、错误码分段、游标分页与 `Idempotency-Key` 中间件；
- [x] 实现 `Secret` AES-256-GCM 加密存储与**白名单 DTO 响应**（满足 `AC-14`）；
- [x] 实现 `Event` 与 `AuditLog` 分离落库，并在 `audit_logs` 落地 **SQLite Append-Only 触发器**。

**准出验收**：
- [x] `AC-01`（跨租户读写与关联均被拒绝）通过集成测试；
- [x] `AC-14`（Secret 列表/详情无明文、无裸模型回显）通过断言测试；
- [x] 并发 10 次触发首登置备，数据库中仅生成 1 套默认实体；
- [x] 对 `audit_logs` 执行 `UPDATE`/`DELETE` 被 SQLite 触发器拦截报错。

---

### M2：Agent 基础与 Quick Ask 入口（Week 3–4）— ✅ 已完成（`5be1bf9`）

**目标**：单 Agent 稳定调用模型与受控工具，首页默认态 Quick Ask 可用。

**核心任务**：
- [x] 实现 `ModelProvider`（OpenAI 兼容、Anthropic、Mock 测试驱动）与 `UsageRecord` 计量；
- [x] 实现 `Agent`、`AgentVersion`（Append-Only 触发器保护）；
- [x] 实现 `ToolRegistry`、`PolicyEngine` 与 MVP 内置工具（项目文档读取/搜索、沙箱文件、受控 HTTP GET、Markdown Artifact 生成）；
- [x] 实现 `NativeRuntime` Agent Loop（最大循环、Token 上限、超时、取消、Execution 记录）；
- [x] 实现首页默认态 **Quick Ask（快速提问，零卡）**：无 Team 绑定（`team_id = NULL`，严禁新增 `Mission.mode`），复用单 Agent Runtime 异步执行并展示结果。

**准出验收**：
- [x] `AC-02`（无权限工具被 `PolicyEngine` 拦截）通过正/负面测试；
- [x] `AC-03`（单 Agent Tool Use Loop + Quick Ask 正常运行，超时与循环上限生效）通过测试；
- [x] 修改 Agent 指令产生新 `AgentVersion`，历史 `Execution` 仍指向旧版本。

---

### M2.5：Research 单 Agent 垂直切片（Week 5）★ 里程碑检查点 — ✅ 已完成（`f3d8495`）

**目标**：**跳过 Team / Orchestrator / Durable Workflow**，提前跑通从“首登 → 调研报告交付 → 完整性验证”的真实产品闭环。

**核心任务**：
- [x] 上线 Research 场景能力（Quick Ask / 向导 / research preset）；
- [x] 串联 M1 自动置备默认实体 + M2 单 Research Agent，支持提交真实调研 Mission，异步产出 Markdown `Artifact`（含 `LocalStorageAdapter` 租户目录隔离与内容 SHA-256）；
- [x] **【技术前置 2】双快照 + SHA-256 闭环初版**：落地 `run_snapshots` 与 `evidence_ledger`（规范化 Canonical JSON + 按 `mission_run_id` 分片哈希链 + Append-Only 触发器），前端 Artifact/Mission 页展示“完整性校验通过”徽章；
- [x] **【技术前置 3】三埋点落地**：`mission_intent`、`mission_submit`、`artifact_view` 写入 **`events` 表**（非 `audit_logs`）并携带 `request_id`。

**准出验收**：
- [x] **核心产品体验指标**：全新用户打开系统 → 产出并下载第一份真实 Markdown 调研报告，**前置配置 = 0，操作步数 ≤ 3 步**；
- [x] 篡改测试：直接修改本地 Artifact 文件或试图修改证据表，完整性校验能准确报出异常或被触发器阻断；
- [x] 埋点检查：3 个事件准确落入 `events` 表且关联 `request_id`，`audit_logs` 无污染。

---

### M3：Team 与多 Agent 协作编排 + 双库 CI 合入（Week 6–7）— ✅ 已完成（`3dce4df`）

**目标**：支持多 Agent 按 DAG 协作完成 Mission，并打通 PostgreSQL 兼容测试矩阵。

**核心任务**：
- [x] **【双库 CI 门禁合入】**：在 CI 中正式启用 `SQLite + PostgreSQL` 双库测试矩阵（验证全量 Migration、复合外键、两套 Append-Only 触发器与核心集成测试，满足 `AC-13`）；
- [x] 实现 `Team`、`TeamVersion`、`TeamMember`、`WorkflowTemplate`、`WorkflowVersion`（全部加 Append-Only 触发器）；
- [x] 实现 `Mission`、`MissionRun`、`WorkItem` **显式状态迁移矩阵 + 存储层 CAS 更新**（含 `WaitingApproval → Completed`，全套负面状态测试与并发 CAS 竞争测试）；
- [x] 实现 `Planner` Agent 与 DAG 验证器（无环检测、必需阶段、权限与配额预检）；
- [x] 实现 `Orchestrator`、Queue Worker（SQLite 阶段并发 = 1）与 Durable Workflow Adapter（与业务 Workflow 严格解耦）。

**准出验收**：
- [x] `AC-04`（Planner 生成合法 DAG，非法/成环计划被拦截）通过；
- [x] `AC-05`（至少 3 个 Agent 按 DAG 依赖顺序协作完成 Mission）通过；
- [x] `AC-13`（SQLite 与 PostgreSQL 双库 CI 全绿）通过；
- [x] 非法状态迁移与并发状态覆盖在单测/集成测试中 100% 被拒。

---

### M4：交付、可靠性与治理（Week 8–9）— ✅ 已完成（`1a722dc`）

**目标**：执行引擎具备崩溃恢复、幂等重试、人工审批与完整成本/完整性治理。

**核心任务**：
- [x] 实现 `Approval`（Human Gate）暂停、批准（含末节点直达 `completed`）与驳回流转；
- [x] 实现 `Execution Lease`、Worker 崩溃恢复机制与 `Cancellation` 协作取消；
- [x] 实现 `RetryPolicy` 与外部副作用确定性 `idempotency_key` 防重放；
- [x] 实现完整 `Artifact` 列表/预览/鉴权下载/来源追溯；
- [x] 实现 `Quota` 成本与调用配额检查（单 Mission 最大成本、日额度、并发上限）；
- [x] 实现**只读完整性巡检 Job（限流批处理）**与按需单 Run 校验 API（`integrity_check_runs`）。

**准出验收**：
- [x] `AC-06`（人工审批暂停、恢复与终结）通过；
- [x] `AC-07`（配置修改不影响历史 + 双快照/Append-Only/SHA-256 巡检通过）通过；
- [x] `AC-08` & `Demo C`（人为 `kill -9` Worker 后重启自动恢复）通过；
- [x] `AC-09`（重试不重复产生不可逆副作用）通过；
- [x] `AC-10`（Token/费用统计与限额拦截）与 `AC-11`（Artifact 鉴权下载与 SHA-256 校验）通过。

---

### M5：业务场景验证与 V1.0 收敛（Week 10–12）— ✅ 已完成（`f798c93`）

**目标**：用真实业务 Demo 验证通用协作架构，冻结并发布 Mosaic V1.0。

**核心任务**：
- [x] 完整跑通 **Demo A（Research 多 Agent 智能体团队：Planner → Researcher → Analyst → Writer → Reviewer → Human Approval → Markdown Artifact）**；
- [x] 复测 **Demo C（异常恢复）** 与完整 E2E 回归；
- [x] 执行一次真实的 **SQLite → PostgreSQL 数据迁移演练**（验证 `ARCHITECTURE.md §6.4` 全流程与迁移后 SHA-256 巡检全绿）；
- [x] 完善自部署配置（`deploy/Dockerfile`、`deploy/docker-compose.yml`、`.env.example`）与 V1.0 发布检查。

**V1.0 发布门禁（全部满足方可冻结发布）**：
- [x] `AC-01` ~ `AC-11`、`AC-12a`、`AC-13`、`AC-14` **100% 通过**；
- [x] `Demo A` 与 `Demo C` 端到端自动化验证通过；
- [x] 无 P0/P1 安全或数据隔离缺陷。

> **V1.0 交付验收记录（2026-12-11 · 全部通过）**：
> - `scripts/archcheck`：`domain/` 与 `application/` 全部 16 个包 0 框架依赖违规；
> - SQLite & PostgreSQL 17 双库全量回归：15/15 集成测试全绿（覆盖 `AC-01`~`AC-11`、`AC-12a`、`AC-13`、`AC-14`、`Demo A` 5-Agent + 人工审批、`Demo C` 租约崩溃恢复与副作用幂等）；
> - 真实 SQLite → PostgreSQL 17 迁移演练（`scripts/migrate-sqlite-to-pg`）：32 张表、57 条完整 Demo A 业务与证据链记录 100% 迁移校验通过，切库后 PostgreSQL 实时重算 8 节点 SHA-256 证据链与 Artifact 文件哈希 `verified=true`；
> - 前端 Vue 3 + TypeScript + Vite Plus：`vue-tsc --noEmit` 0 错误，`vp build` 通过。

**V1.1 候选演进（待后续 Agent 接力推进）**：
- [x] `AC-12b`：Content 能力经向导或 **content preset API**。零配置 5-Agent（Planner / Researcher / Writer / Editor / Reviewer）→ Human Approval → `article.md`。接口 `POST /api/v1/content/team-missions`。
- [x] `AC-12c` & `Demo B`：Development 经向导或 **development preset API**。只读克隆 → Planner / Developer / Tester / Reviewer → `change.patch` → Human Approval。仍不做远端 PR / 写入 deploy key / 自动 rebase。接口 `POST /api/v1/development/team-missions`。
- [x] Provider 边界已落地：`VCSProvider` 只读克隆、`ExecutionHarness` 仅 `NativeRuntime`、`ToolProvider` 仅内置工具。不启动 MCP 进程、外部 Harness 可执行文件或云端多实例。
- [x] Development 任务落在 `project.kind = development` 且 `project_repos >= 1`，不新增 `Mission.mode`。默认 Research 项目保持不变。
- [x] 项目资料：首页可维护 `documents`，检索限定在当前租户与项目内（`PRD.md` §6.3）。
- [x] `project.file.read` 只读沙箱；设置页只读展示成员、配额、审计，以及 Agent / Team 列表。
- [x] Workflow 模板只读：`GET /api/v1/workflows/{id}/versions` 展示阶段名，无拖拽编辑器。
- [x] Agent 版本只读：展开后可见指令、模型与 `allowed_tools`。
- [x] Team 职责只读：`GET /api/v1/teams/{id}/versions` 展示职责与 Agent。
- [x] 执行详情展示四份快照标识：WorkflowVersion、TeamVersion、AgentVersion、Plan `config_snapshot_hash`。

---

## 3.5 V1.2 演进规划：可控配置与生产可用性（4 周）— ✅ 已完成（SemVer `v0.2.0`）

> **规划目标**：在严守 `AGENTS.md` 十大架构红线（Append-Only 不可变、多租户零信任、无 `Mission.mode`、无重型基础设施）的前提下，将 Mosaic 从“预设场景 + 只读目录”升级为**用户可自定义 Agent / Team / Workflow 版本、具备实时可观测性与租户成员管理的生产可用版本**。  
> **代码版本对应**：本阶段按 SemVer 规划为 `v0.2.0`（文档里程碑仍标注为 `V1.2`）。

### 阶段排期与任务清单

| 周期 | 任务编号 | 任务名称 | 核心交付内容 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 1** | **V1.2-T1** | **Agent / Team / Workflow 可控版本编辑（L3 解锁）** | 开放创建并发布新版本的 API 与前端表单（Agent 指令/模型/`allowed_tools`、Team 角色成员映射、Workflow 阶段顺序）；仍不做可视化拖拽编辑器。 | 1. 严守 Append-Only：编辑只产生新 `*_version`，历史 `MissionRun` 与 `Execution` 仍绑定旧版本；<br>2. 负面测试：跨租户编辑拒绝、`allowed_tools` 越权校验、非法 DAG/空阶段拦截。 |
| **Week 1–2** | **V1.2-T2** | **实时执行流（SSE / 增量轮询）与 Mission 详情增强** | 提供租户鉴权的 MissionRun 实时状态流（SSE 或轻量化增量轮询），在前端实时展示 WorkItem 进度、Tool 调用摘要、失败原因与受控重试/取消入口。 | 1. 严守请求与执行隔离（红线 9），不阻塞 SQLite 写入；<br>2. 负面测试：跨租户订阅拒绝、取消/重试遵循状态机 + CAS。 |
| **Week 2** | **V1.2-T3** | **租户成员与 4 级 RBAC 管理闭环** | 开放组织成员邀请/移除、角色变更（Owner / Admin / Member / Viewer）的 `/api/v1` 接口与设置页交互；所有敏感操作落 `audit_logs` 并携带 `request_id`。 | 1. 保留至少 1 名 Owner 的保护不变式；<br>2. 负面测试：Viewer/Member 越权操作 403、跨租户成员操作拒绝、审计日志 Append-Only 验证。 |
| **Week 3** | **V1.2-T4** | **外部 Provider 能力扩展（二选一，开工前确认）** | **选项 A**：接入受 `PolicyEngine` 管控的 **MCP ToolProvider**（白名单工具 + 超时/配额护栏）；<br>**选项 B**：增强 **Development 沙箱受控测试执行**（隔离目录 + 命令白名单 + 超时强杀）。 | 1. 仍保持 Provider 接口隔离，不污染 `domain/` 与 `application/`；<br>2. 负面测试：未授权工具/命令拦截、超时与取消生效、无明文密钥泄露。 |
| **Week 4** | **V1.2-T5** | **V1.2 双库回归与文档同步** | 在 SQLite + PostgreSQL 双库跑通全量单元/集成测试与前端 `vue-tsc` + `vp build`；同步更新 `PRD.md`、`DOMAIN-MODEL.md`、`ARCHITECTURE.md` 与 `CHANGELOG.md`。 | 1. `scripts/archcheck` 0 违规；<br>2. SQLite & PostgreSQL 双库测试 100% 通过；<br>3. 达到发布 `v0.2.0` 准出条件。 |

### V1.2 明确边界（继续不做）
- 仍不做远端 `git push` / 自动 PR / deploy key / 自动 rebase；
- 仍不做可视化 Workflow 拖拽编辑器；
- 仍不引入 Redis、Kafka、向量数据库或自动支付计费系统。

---

## 3.6 V1.3 演进规划：真实外部集成与执行引擎增强（3–4 周）— ✅ 已完成（SemVer `v0.3.0`）

> **规划目标**：在保持 `domain/` 与 `application/` 零框架/零外部协议依赖的前提下，通过 `ToolProvider` 接入标准 MCP 工具、打通自定义 Team Mission 编排闭环、将 `sandbox.test.run` 接入 Development 流程，并补齐组织级 Webhook 通知与失败重试能力。  
> **代码版本对应**：本阶段按 SemVer 规划为 `v0.3.0`。

| 周期 | 任务编号 | 任务名称 | 核心交付内容 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 1** | **V1.3-T1** ✅ | **MCP ToolProvider 接入** | 基于 `ToolProvider` 接口实现标准 MCP JSON-RPC 2.0 HTTP 客户端，自动发现 `tools/list` 并代理 `tools/call`，全程受 `PolicyEngine` 白名单、超时与 SSRF 护栏管控。 | 1. 零第三方重型 SDK，不污染 `domain/` 与 `application/`；<br>2. 负面测试：未授权工具被 `PolicyEngine` 拦截、内网 SSRF 地址拒绝、超时中断与错误透传。 |
| **Week 1–2** | **V1.3-T2** ✅ | **自定义 Team Mission 编排闭环** | 支持用户基于 L3 编辑的自定义 Agent + Team + WorkflowTemplate 直接发起 Mission，复用 `POST /api/v1/team-missions` 与 Planner DAG 校验。 | 1. 严禁新增 `Mission.mode`；<br>2. 负面测试：跨租户 Team/Workflow 引用拒绝、非法 DAG 拦截。 |
| **Week 2–3** | **V1.3-T3** ✅ | **Development 场景接入 `sandbox.test.run`** | 将 `sandbox.test.run` 接入 Development 智能体团队 Tester 阶段：develop 阶段持久化只读克隆到 `storage/clones/...`，test 阶段在隔离目录内运行白名单测试。 | 1. 零密钥透传、超时强杀；<br>2. 仍不做远端 `git push` / 自动 PR。 |
| **Week 3–4** | **V1.3-T4** ✅ | **Webhook 通知与失败 WorkItem 受控重试** | 组织级 Webhook（HMAC-SHA256 + 幂等键）在 `completed`/`failed`/`waiting_approval`/`cancelled` 时投递；`POST /api/v1/work-items/{id}/retry` 支持 `failed→ready` 受控重试并续跑后续节点。 | 1. 回调密钥走 `Secret` 白名单 DTO；<br>2. 重试遵循状态机 + CAS；跨租户拒绝。 |

### V1.3 明确边界（继续不做）
- 仍不做远端 `git push` / 自动 PR / deploy key / 自动 rebase；
- 仍不做可视化 Workflow 拖拽编辑器；
- 仍不引入 Redis、Kafka、向量数据库或自动支付计费系统；
- 不启动外部 Agent Harness 进程；MCP 仅通过 HTTP JSON-RPC `ToolProvider` 适配，不嵌入进程式 MCP SDK。

---

## 3.7 V1.4 演进规划：产品打磨 → 研发写回（分期）— ✅ 阶段 C 与阶段 B 均已落地

> **规划目标**：先收口多仓与模型/编排 UX 体验（**阶段 C**，不触碰 Git 写红线）；再单独立项研发写回闭环（**阶段 B**，开工前必须改 SSOT）。  
> **代码版本对应**：阶段 C 收口规划 SemVer `v0.4.0`；阶段 B 同版或升 `v0.5.0` 于发版时裁定。  
> **本议题（③-D）范围**：两阶段与闸门已写清。阶段 B 闸门已过，B1–B3 已落地（审计 §5.6）。自动 PR、force push 与任意分支写入仍然禁止。阶段 C 业务实现见总览 V1.4-C。

### 阶段 C：产品打磨包（约 1–2 周，不改红线 10）— ✅ 已完成

| 周期 | 任务编号 | 任务名称 | 核心交付内容 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 1** | **V1.4-C1** ✅ | **多仓 Project 语义** | 明确 `project_repos` N≥1 时 Development 克隆/执行顺序或并行与产物聚合规则，写入 `DOMAIN-MODEL.md` 并实现最小一致行为 | 1 仓回归 + N 仓约定行为；跨租户 repo/secret 拒绝不变 |
| **Week 1** | **V1.4-C2** ✅ | **Provider 模型目录** | 按网关拉取可选模型列表；Agent 绑定可选用列表，失败回退手填 `model_name` | 无网关/API 失败可手填；响应与日志无明文密钥 |
| **Week 1–2** | **V1.4-C3** ✅ | **发版 UX 对齐** | Agent/Team/Workflow 发版从行内展开改为与编排一致的独立页 | 与 ConfirmDialog / 列表+创建模式一致；`vue-tsc` 绿 |
| **Week 2** | **V1.4-C4** ✅ | **Workspace 表单统一** | 工作区页改为列表 + 添加模态（对齐编排资源页） | 创建/切换/权限负面路径不回归 |

### 阶段 B：SSH 写回闭环 — ✅ 已落地（审计 §5.6）

| 周期 | 任务编号 | 任务名称 | 核心交付 |
|---|---|---|---|
| **Week 1** | **V1.4-B1** ✅ | **DeployCredential** | `deploy_credentials` + 私钥密存 `secrets`；project/workspace 作用域；公钥展示 |
| **Week 1** | **V1.4-B2** ✅ | **全链路 SSH** | 新仓仅 SSH URL；探测 `ls-remote`；develop/test 用 SSH clone（受信私网） |
| **Week 1–2** | **V1.4-B3** ✅ | **受控 push** | `ai/task-*` + Human Gate（仅 `completed`）+ 应用 `change.patch`；禁 force/覆盖；空提交拒绝；审计/脱敏；不做自动 PR。真机见审计 §5.6 |

### V1.4 明确边界（继续不做）
- 仍不做自动 PR / 自动 rebase / force push / 任意分支写入；
- 仍不做可视化 Workflow 拖拽编辑器；
- 仍不引入 Redis、Kafka、向量数据库或自动支付计费系统；
- 不恢复首页多场景入口卡。

---

## 3.8 V1.5 演进规划：结构收敛（Port 化 → 后台巡检 + 目录回收）— ✅ S1/S2/S3/S4 完成

> **规划目标**：修复审计发现的「声明已隔离、实现仍穿透」问题，让 `application/` 真正零基础设施依赖，从而可脱离真实文件系统/网络做单测；并把同步巡检移出请求链路。  
> **约束**：不改任何业务语义、不改 API 契约、不改红线 10；每个任务必须带回归测试并保持双库矩阵绿。

### 阶段 S1：外部系统 Port 化 — ✅ 已完成（ADR-012）

| 周期 | 任务编号 | 任务名称 | 核心交付 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 1** | **V1.5-S1** ✅ | **VCS / Webhook / 模型目录 Port 化** | `domain/vcs.RepoProvider`、`domain/governance.WebhookSender`、`domain/agent.ModelCatalog` 接口落地；`providers/*` 提供实现；`services/services.go` 组合根注入；`application/` 全部改为接口调用（含克隆目录布局 `RunDir/RepoDir/MarkPrimary` 与 `IsCloned`） | 1) `application/**` 零 `mosaic/providers` 引用；2) 现有 SQLite + PG 双库 `tests/feature` 全绿；3) 新增应用层单测：用 fake `RepoProvider` 覆盖「无仓库 / SSH 缺密钥 / 克隆失败 / push 前置校验」四条分支 |
| **Week 1** | **V1.5-S2** ✅ | **archcheck 扩展** | `scripts/archcheck` 新增 `application` 禁止 `mosaic/providers`、`os/exec`、`path/filepath`；保留既有框架/SQL 驱动禁令 | `go run ./scripts/archcheck` 在这些违规出现时非零退出；CI 调用不变 |
> **S4 落地记录（2026-12-14）**：`domain/vcs.CloneReclaimer`（`ScanClones`/`RemoveClone`）由 `providers/vcs.Reclaimer` 实现，`RemoveClone` 二次校验「严格三级路径 + 拒绝 `..` + 拒绝符号链接中间层」；策略抽成**纯函数** `planCloneGC`（无 IO/时钟，可穷举单测）；`POST /api/v1/maintenance/clone-gc` → `202`，Job `mosaic.clone_gc`（已登记 `jobs.All`，`Tries=1`）。真机双向验证：过期终态目录被删（`deleted=1, bytes_freed=10`，`kept_foreign=9` 证明租户白名单生效）；把活跃 run 摆成最旧目录后 `kept_active=1, deleted=0`，证明状态保护独立生效。

> **S4 契约（2026-12-14，先文档后实现）**：接口 `POST /api/v1/maintenance/clone-gc` 返回 `202 {dispatched, dry_run, retention_hours, keep_per_project}`；Job `mosaic.clone_gc`；删除判定四条见 `ARCHITECTURE.md §7.3`；Port `vcs.CloneReclaimer`。

> **S3 落地记录（2026-12-14）**：`POST /api/v1/integrity-checks` → `202 {check_id,status}`，请求内只做校验/落 `queued`/投递 `mosaic.integrity_inspection` Job（已登记进 `jobs.All`）；Worker 按批 `ON CONFLICT(id) DO UPDATE` 写进度，`max_duration_ms` 触顶写 `aborted`；`GET /integrity-checks/{id}` 轮询。迁移 `000130` 增 `max_duration_ms`、`scan_cursor` 与 `(organization_id,status)` 索引。实测（database queue + Worker）：POST 202 → 1s `running/checked=2/cursor 前移` → 2s `completed/checked=3`。测试：新增 `v15_integrity_job_test.go`（投递+轮询、`max_duration_ms=1` → `aborted`、未知 id → 404），M4/M5 旧同步断言迁移为 202+轮询。

> **S3 契约（2026-12-14，先文档后实现）**：`POST /api/v1/integrity-checks` 返回 `202 {check_id, status}`；`GET /api/v1/integrity-checks/{id}` 轮询；状态机见 `ARCHITECTURE.md §7.2`；表增列 `max_duration_ms`、`scan_cursor`（迁移 000130）。

> **S1/S2 落地记录（2026-12-14）**：`domain/vcs.RepoProvider`（含 `RunDir/RepoDir/MarkPrimary/IsCloned`）、`domain/agent.ModelCatalog`、`domain/governance.WebhookSender` 已落地；实现分别位于 `providers/vcs|llm|webhook`，由 `services/services.go` 注入；`application/` 已零 `mosaic/providers` 引用，`os/exec`、`path/filepath` 亦清零（`os` 仅剩 env 读取且已迁入 provider）。`archcheck` 新增 application 专属三条禁令并补单测；`application/tenancy` 首次拥有 5 个无基础设施单测（fake `RepoProvider`）。双库 `tests/feature` 全绿。

| **Week 2** | **V1.5-S3** ✅ | **巡检 Job 化**（P1-7 完整版） | `POST /integrity-checks` → `202 {check_id,status}`（只校验/落库/投递）；Worker 执行 + 按批 upsert 进度；新增 `max_duration_ms`（默认 300000，硬上限 1800000）与 `GET /integrity-checks/{id}`；状态 `queued→running→completed|tampered|failed|aborted` | 请求不再同步扫描；`max_duration_ms` 触顶 → `aborted` 且已检查数落库；轮询可读到进度；SQLite + PG 双库绿 |
| **Week 2** | **V1.5-S4** ✅ | **克隆目录回收** | `POST /api/v1/maintenance/clone-gc` → `202`（参数校验 + 投递）；Job `mosaic.clone_gc`；`vcs.CloneReclaimer` Port（`ScanClones`/`RemoveClone`）；保留策略见 `ARCHITECTURE.md §7.3`：仅终态 run、每 project 保留最近 `keep_per_project`、mtime 早于 `retention_hours`、`dry_run` 可预演 | 1) 运行中/待审批 run 的目录**永不删除**；2) `dry_run` 不产生删除；3) 越界路径与符号链接跳过；4) 审计含 `deleted/kept_active/kept_recent/bytes_freed`；5) SQLite + PG 双库绿 |

### 阶段 P2：产品表达力（P2-1/P2-2）

| 周期 | 任务编号 | 任务名称 | 核心交付 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 3** | **V1.5-P2-2** ✅ | **`stage_role` 显式语义** | `StageSpec.stage_role`（`planning｜research｜report｜writing｜develop｜test｜review｜other`）贯通 `stages_json → PlanNode.role → work_items.stage_role`；执行器改按 role 分派；迁移回填历史行；Human Gate 改认 `requires_approval` | 1) 改名阶段（如 `test`→`验证`）行为不变；2) 历史数据回填后行为不变；3) 空 role 回退有单测；4) 双库绿 |
| **Week 4** | **V1.5-P2-1** ✅ | **Planner 真 DAG** | `StageSpec.depends_on`（空则保持「依赖上一非审批阶段」）；按依赖生成分支；去掉 `idx % len(enabled)`，匹配失败即报错；单 worker 按就绪领取（失败不误杀兄弟，汇聚等齐） | 新能力：显式依赖、分支、错配报错、就绪调度。回归：上游未成功已阻断、汇聚、`plan_snapshot` 已含 DAG、租约崩溃恢复不新做。新快照 `schema_version=1` 且 `context.manifest_hash` 为空串；旧快照缺字段视为版本 0 |

> **P2-2 落地记录（2026-12-14）**：契约先行（提交 `600979d`：`DOMAIN-MODEL §4.1a`、`ARCHITECTURE §4.3a`、ROADMAP P2 表）；实现 `691925a`。`StageSpec.stage_role`（8 类）贯通 `stages_json → PlanNode.role → work_items.stage_role`，执行器按 role 分派而非匹配阶段名；Human Gate 改认 `requires_approval`，改名阶段不改变行为。迁移 `000140` 增列并从 `stage_name` 回填历史行，空 role 由 `domain/workflow.ResolveStageRole` 回退。测试：`domain/workflow/stage_role_test.go`、`application/orchestrator/plan_role_test.go`、`tests/feature/v15_stage_role_test.go`；SQLite 全量 + PG16 `tests/feature -count=1` 双库绿；`archcheck` 0 违规；`vue-tsc` / `vp build` 通过。
>
> **P2-1 / P2-3 落地记录（2026-12-15）**：`StageSpec.depends_on` 贯通 `stages_json → PlanNode.DependsOn → WorkItem.depends_on_json`。整份版本都没写依赖时保持线性链（上一非审批阶段）；任一阶段写了依赖，空列表即根节点可并行，非空列表只连点名阶段。Agent 匹配当时按 `agent_id` → 职责 → 阶段名三级回退，仍无匹配即计划失败，删除 `idx % len(enabled)` 轮转（**后续 V1.7 §3.11 已改为显式 `agent_id` / `team_id`，移除职责与阶段名回退**）。调度仍单 worker：`PartitionReady` 按就绪领取，失败分支只阻塞其下游（兄弟继续、汇聚等齐），`stepFailure` 只记首个失败。P2-3：`workflows.Start` 失败时 Run 经 CAS `queued→failed`（`failQueuedRun`，两处调用点），不再留孤儿 run。快照定稿 `schema_version=1`（含空 `context.manifest_hash`，缺字段的历史快照视为版本 0 不重算）；Manifest 正文已落独立 Append-Only 表 `run_context_manifests`（裁决 §8，V1.6-B 落地）。契约先行（`ARCHITECTURE §4.3b`、`DOMAIN-MODEL §4.1/§6.1`）同批落地。测试：`domain/workflow/schedule_test.go`、`application/orchestrator/{plan_role_test,start_failure_test}.go`、`tests/feature/v15_dag_test.go`（并行汇聚、失败不误杀兄弟）+ 改名阶段回归；SQLite 全量 + PG16 `tests/feature -count=1` 双库绿；`archcheck` 0 违规；`vue-tsc` 0 错。
>
> **UI 收尾落地记录（2026-12-14）**：U-10「取消执行」降级为弱化的虚线下划线文本并加二次确认（`ConfirmDialog`，取消→保留执行、确认→`POST /cancel`）；U-13 Settings 为每个模型提供商加「测试连接」，调用 `/model-providers/{id}/models` 并回显可用模型数或失败原因；U-14 单组织/单工作区时顶栏下拉折叠为纯文本。真机 CDP DOM 断言三项全通过。**P2-1 前置**：`stage_role` 已稳定，下一步可直接基于 role + 显式 `depends_on` 构造真 DAG。

### V1.5 明确边界（继续不做）
- 不做 `providers/` 内部架构重写（仅抽 Port，不改协议实现）；
- 不为 `adapters/` 增加新框架能力；
- 不引入依赖注入框架（保持组合根手工装配）。

### 未排期（不单开里程碑）
- **U-15**：侧栏「编排」与折叠控件的图标体系统一。
- **U-16**：Workflows 空态说明阶段需要绑定执行者。
- **Playwright 截图**：长轮询页的视觉回归；当前以 DOM 断言为准（审计 §5.7 / §5.12）。

---

## 3.9 V1.6：Project 工作台与上下文继承 — ✅ 已完成（2026-12-15）

> **排期入口**：本节只定顺序与准出归属。砍留清单以 [docs/decisions/2026-12-14-v1.6-scope-decision.md](docs/decisions/2026-12-14-v1.6-scope-decision.md) 为准，该记录不是第六份 SSOT。设计提案 [docs/V1.6ProjectWorkspace&MissionContextContinuity.md](docs/V1.6ProjectWorkspace&MissionContextContinuity.md) 只作输入归档。

| 序 | 项 | 依赖 |
|---|---|---|
| 1 | **V1.5-P2-1** ✅ 真 DAG，同批 **P2-3**（`workflows.Start` 失败则 Run `queued→failed`） | 已落地（2026-12-15，见 §3.8 落地记录）。V1.6 产品面可开工 |
| 2 | **V1.6-A** ✅ Project 工作台（三 Tab，零新表） | 已落地（2026-12-15，见契约与 AC-15） |
| 3 | **V1.6-B** ✅ 上下文最小闭环 | 已落地（2026-12-15）。快照仍是 `schema_version=1`，只填写 `context.manifest_hash` |

Manifest 正文落 `run_context_manifests`（Append-Only），不写入 `evidence_ledger`。PRD 在 AC-15 之后续编为 **AC-16**、**AC-17**，不使用提案里的 `AC-16-*`。

> **V1.6-B 契约（2026-12-15，先文档后实现）**：表 `mission_context_refs`（`mcr_`，草稿可增删）、`mission_relationships`（`msr_`，只写 `derived_from`）、`run_context_manifests`（`rcm_`，Append-Only）。引用仅 `document` / `artifact`，且必须与 Mission 同项目。Run 创建时把 Document 当时正文和 Artifact 的 `id+SHA-256` 写入清单，`config` 载荷只填 `context.manifest_hash`。执行器把清单节选拼进提示词。向导步骤可选且默认收起。「基于此任务继续」是向导预填，不是新接口。验收：AC-16、AC-17。负面测试：跨项目/跨租户引用拒绝、已有 Run 后增删拒绝、改资料后历史哈希不变。
>
> **任务补挂契约（2026-12-15，V1.6 收官项）**：`PATCH /api/v1/missions/{mission}`，body 仅 `{project_id}`。规则：同租户目标 Project 必须存在；任务无上下文引用、无 `derived_from`（任一方向）才允许；有 Run 时同事务迁移其产物的 `project_id`；冻结清单不动；不允许清空。验收：AC-18。负面测试：带引用/带关系拒绝、跨租户拒绝、产物随迁断言。**已落地（2026-12-15）**：服务在 `orchestrator.UpdateMissionProject`（引用/关系双向门禁 + 事务随迁），任务详情「改项目/挂到项目」入口对上下文引用与 `derived_from`（任一方向，含父任务）联动显隐（`context.has_derived_children`）。事实口径：Quick Ask 未指定项目时落默认项目，创建路径总会带项目，「未归属」为防御态，实际动作是改挂归位。`TestV16MissionReassign{Project,Denied}` 双库绿。**裁决 §8 全部开放项至此关闭，V1.6 收官。**

> **成果回流契约（2026-12-15，AC-19）**：`POST /api/v1/artifacts/{artifact}/save-as-document` 把交付物正文复制为同项目资料（UTF-8，不建版本表）。「基于此任务继续」默认勾选该次 Run 的交付物，不勾选其他历史。空项目概览提示先写说明或从报告接着做。

> **工作区/项目管理契约（2026-12-15，AC-20）**：`PATCH /api/v1/workspaces/{workspace}` 仅改名；`POST /api/v1/projects/{project}/archive|unarchive` 切换 `projects.status`（归档拒新建任务，历史保留）；`DELETE /api/v1/projects/{project}` 仅零引用且非默认项目（409 提示归档）。验收：AC-20；负面测试：非空删除 409、默认项目删除 409、归档后提交任务 409、跨租户 404。

> **V1.6-A 契约（2026-12-15，先文档后实现）**：Inertia 页 `/projects/{project}` 三 Tab——**概览**（描述/类型/统计/最近任务/最近交付/项目内新建任务）、**任务**（复用 Missions 列表组件，按 `project_id` 过滤+分页+状态/关键词）、**资料**（复用 Documents CRUD，`project_id` 过滤已有）。**仓库与设置不做 Tab**，只留跳转（仓库登记在 `/orchestration/repos`）。API 增量三条：`PATCH /api/v1/projects/{project}`（仅 `name`/`description`，`kind` 不可改，需 `CanManageMembers`）；`GET /api/v1/missions?project_id=`、`GET /api/v1/artifacts?project_id=` 过滤参数（documents 已有）。**零新表、零迁移**。概览聚合端点不做（用过滤参数前端组合，裁决 §3 设计位）。验收：AC-15（PRD §9）；负面测试：跨租户 PATCH/GET 拒绝、`kind` 传入被忽略或拒绝、无权限 PATCH 拒绝。

---

## 3.10 V1.7：中 / 英双语（i18n）— ✅ 已完成（2026-12-15）

> **排期入口**：验收见 `PRD.md §9` AC-21；产品边界见 `PRD.md §10` 第 7 条（已批准 carve out zh-CN / en-US）。执行方案 [docs/decisions/2026-12-15-i18n-zh-en-execution-plan.md](docs/decisions/2026-12-15-i18n-zh-en-execution-plan.md) 仅作设计输入，不是 SSOT；表结构/接口口径分别以 `DOMAIN-MODEL.md` / `ARCHITECTURE.md` 为准。

| 序 | 项 | 依赖 |
|---|---|---|
| 1 | 阶段 1：默认置备种子名/说明中文化（zh-CN，仅主表 name/description） | 无；不写存量迁移；✅ 已落地（2026-12-15） |
| 2 | 阶段 2A：后端双语基础（`users.locale`、用户级偏好接口、注册 locale、后端 `message` 国际化、preset 完整本地化 + 稳定 `seed_key`） | 阶段 1；✅ 已落地（2026-12-15） |
| 3 | 阶段 2B：前端双语字典、全量 UI 文案 `t()`、设置页语言切换、注册页语言选择 | 阶段 2A；✅ 已落地（2026-12-15） |

> **范围与边界（2026-12-15 批准）**：首期仅 zh-CN（默认）/ en-US；语言偏好归属用户账号（非组织/租户设置，未来时区等用户级偏好复用同一归属与接口概念）；注册时可指定 locale，置备按当时 locale 固化，**语言切换不重命名已置备实体**；用户自建内容不翻译；`agent_versions.instructions` 与 `workflow_versions.stages_json` 不翻译；不做语言路由前缀、机器翻译、其他语言与审计/事件机器标识翻译。Agent、Team、Workflow 组织内共用一份，`seed_key` 唯一范围是 `(organization_id, seed_key)`。不改已有名称；阶段 2A 仅当名称仍是系统已知名时写入 `seed_key`。

---

## 3.11 工作流执行者收敛与智能体团队术语（V1.7 修订）— ✅ 已完成（2026-12-15）

> **依据**：PRD §6.2、AC-22；DOMAIN-MODEL §4.1a；ARCHITECTURE §4.3b。确认当前无真实用户，旧 preset/默认工作流版本依赖职责匹配，允许重建本地数据或发布新版本，不做 `workflow_versions` 回写（Append-Only）。

| 序 | 项 | 验收/边界 |
|---|---|---|
| 1 | 删除“按职责匹配”：非人工审批阶段必须显式选择已有 active Agent（`agent_id`）；人工审批阶段不绑定 Agent；Planner 只读 `agent_id`，删除职责/阶段名回退与 `idx % len` 轮转 | 缺 `agent_id` 创建/发布拒绝、计划失败；负面测试覆盖 |
| 2 | preset / 默认工作流置备时把解析出的 Agent ID 钉进 `stages_json`；旧本地数据允许重建或发布新版本 | preset 任务不再依赖职责匹配；测试覆盖 |
| 3 | 中文界面 Team 统一改称“智能体团队”（含 seed/preset 中文名、导航、页面、按钮、空态、确认文案）；代码/表/API `Team` 命名不变 | i18n 中文词典与 en-US 对应文案同步；`vue-tsc`/`vp build` 绿 |
| 4 | 文档与测试联动：PRD/ DOMAIN-MODEL / ARCHITECTURE / ROADMAP / CHANGELOG | 旧职责匹配测试改写为显式 `agent_id`；双库 CI 绿 |

---

## 3.12 智能体团队节点由团长派活 — ✅ 已完成（2026-12-15）

> **依据**：PRD §6.2、AC-22；ARCHITECTURE §4.3b 与 §5.1。外层流程仍由用户固定。团队不存内部 DAG。

| 序 | 项 | 验收/边界 |
|---|---|---|
| 1 | 阶段执行者是单智能体或智能体团队；审批阶段两者都不绑 | 缺 `agent_id` / `team_id` 拒绝 |
| 2 | `TeamVersion.lead_agent_id` 必须是启用成员，并进入版本载荷哈希 | 旧版本没有团长时不能当团队节点 |
| 3 | 团长可拒绝派发；否则最多 8 个成员节点，编排器校验后冻结，收尾只汇编 | 非成员、成环、团长自派、缺产出均失败；不重规划 |
| 4 | 预设流程收成一个团队节点加人工确认 | research / content / development |

---

## 3.13 阶段暂停、修订与终止 — ✅ 已完成（2026-12-16）

> **决策留档**：见 `ARCHITECTURE.md` §4.3c、`DOMAIN-MODEL.md` §4.1a。先做暂停 / 继续 / 终止，再做追问与局部重做。

- `pause_after` 缺省自动继续；新阶段在编辑器里默认暂停。
- 团队停点在收尾工单，不在团长派活完成时。
- 追问与重做新建工单和轮次，不复用终态工单；`redo` 最多 3 次。
- 每个节点可终止整次运行。

---

## 3.14 V1.8：上下文深化与用户偏好扩展 — ✅ 已完成（2026-12-16，待发布）

> **范围确认（2026-12-16）**：将 V1.6 裁决推迟清单与 V1.7 i18n 用户偏好扩展点中的三项正式纳入下一里程碑：`document_versions`、上下文选择器规模化、用户级 `timezone` 偏好。按 T1 → T2 → T3 推进，每项先更新 `DOMAIN-MODEL.md` / `ARCHITECTURE.md` / `PRD.md` 契约再实现（先文档后实现）；仍严守 `AGENTS.md` §3 十大红线与 `PRD.md §10` 不做清单。
>
> **未纳入本里程碑的 V1.6 推迟位**（继续保留待评估，不阻塞本版）：`mission_relationships` 其它关系类型（`depends_on` / `related_to`）、`source_type` 扩展（mission / mission_run）、`usage` 多值、Project 默认 Team/Workflow 字段、概览聚合端点、Home 与项目概览职责边界、首登空态引导。需要时另立任务并先改 SSOT。

| 周期 | 任务编号 | 任务名称 | 核心交付内容 | 验收标准与必补测试 |
|---|---|---|---|---|
| **Week 1–2** | **V1.8-T1** | **Document 版本历史（`document_versions`）** | 先定契约：文档每次内容修改追加不可变版本（含正文与 SHA-256），提供历史列表/查看；上下文 Manifest 仍冻结当时正文，历史 Run 不受后续文档修改/删除影响；资料界面提供版本历史入口；版本表遵守 Append-Only（SQLite + PG 迁移均带触发器）。 | 1. 正向：修改资料生成新版本、历史版本可读可回放；AC-23；<br>2. 负面：跨租户读取版本拒绝、版本 UPDATE/DELETE 被触发器拒绝、既有冻结 Manifest 哈希不因资料再修改变化；<br>3. SQLite + PG 双库迁移与历史回归绿。 |
| **Week 2–3** | **V1.8-T2** | **上下文选择器规模化** | 向导上下文步骤支持按关键词搜索资料/交付物、最近使用、按任务分组与已选数量提示；勾选后展示 Token/配额提示（`PRD.md §6.5`）；候选严格限定当前租户与当前项目。 | 1. 正向：搜索/最近使用/分组/Token 提示可用，不改变既有 `context_refs` 提交协议；AC-24；<br>2. 负面：跨项目/跨租户候选不泄露、无权限过滤、已有 Run 后仍不可增删引用；<br>3. 前端 `vue-tsc` / 构建绿。 |
| **Week 3** | **V1.8-T3** | **用户级 `timezone` 偏好** | 先定契约（加列或独立偏好表二选一，记录于 `DOMAIN-MODEL.md` / `ARCHITECTURE.md`）：在现有 `GET/PATCH /api/v1/auth/me/preferences` 增加用户级 `timezone`（IANA 合法值校验与默认值），随账号跨设备保持；界面日期/时间按用户时区展示，不改写服务端 UTC 存储与既有接口时间字段。 | 1. 正向：偏好读写、跨请求/重登保持、非法时区拒绝；AC-25；<br>2. 负面：未登录 401、伪造 `user_id` 无效、`timezone` 不得改变事件/审计时间语义与哈希；<br>3. SQLite + PG 双库绿。 |

### 工作拆解与契约先决（2026-12-16）

> 排期与顺序：T1 → T2 → T3；T3 与 T1/T2 无代码依赖可并行。每项按「契约定稿 → 数据/领域 → 应用/API → 前端 → 测试/文档」工作包推进，先更新 `DOMAIN-MODEL.md` / `ARCHITECTURE.md` / `PRD.md` 再实现。

**已确认并落地的契约决策（T1.0 / T2.0 / T3.0，2026-12-16）**

- **T1.0 删除语义（已定稿 A）**：`documents` 采用归档/软删语义（新增可空 `archived_at`；`DELETE /api/v1/documents/{id}` 设置归档时间）：列表/检索默认隐藏（`include_archived=1` 可显式查看归档资料及历史）、不可新增为上下文引用，版本历史与已冻结 Run Manifest 仍可读；已同步 `DOMAIN-MODEL.md` / `ARCHITECTURE.md` / `PRD.md AC-23`。
- **T1.0 版本模型口径**：新建资料与「交付物存成资料」写 `version_number=1`；每次更新在同一事务追加 `version_number+1`（`title`/`content`/`content_sha256`/`created_by_user_id`）；迁移为存量 `documents` 回填 version 1；实体 ID 前缀 `dvr_`（已同步 `DOMAIN-MODEL.md §2.2`）；表挂 SQLite/PG Append-Only 触发器。
- **T2.0 选择器数据口径**：复用现有 `GET /api/v1/documents?project_id=&q=` 与 `GET /api/v1/artifacts?project_id=&limit=&q=`，不新增聚合端点；「最近使用」为前端 localStorage 按项目记录的选择历史；「按任务分组」使用交付物读模型已有的 `mission_title` 标签；Token/配额提示由前端按正文字符数或 `size_bytes` 除以 4 估算并明确标注“估算”；已写入 `ARCHITECTURE.md §8.9` / `PRD.md AC-24`，`context_refs` 提交协议不变。
- **T3.0 偏好存储口径**：在 `users` 增 `timezone TEXT NOT NULL DEFAULT 'UTC'`（与 `users.locale` 同构，复用 `GET/PATCH /api/v1/auth/me/preferences`），不建独立偏好表；PATCH 支持只传 `locale` 或只传 `timezone`（至少一字段，未传字段保持原值，空串回退默认值）；IANA 校验使用 Go `time.LoadLocation` 并在二进制内嵌 `time/tzdata`；服务端存储/哈希/审计时间保持 UTC，仅前端按用户时区展示；已写入 `DOMAIN-MODEL.md §2.1` / `ARCHITECTURE.md §8.8` / `PRD.md AC-25`。

**V1.8-T1 子任务（`document_versions`）**

- [x] **T1.0 契约定稿**：`DOMAIN-MODEL.md`（§2.2 实体/前缀、新增 §6.1b 文档版本与删除语义、§6.3 Append-Only 清单）、`ARCHITECTURE.md`（版本 API：`GET /api/v1/documents/{document}/versions`、`GET /api/v1/documents/{document}/versions/{version}`；`PATCH` 响应版本号口径）、`PRD.md AC-23`。
- [x] **T1.1 迁移 / 领域 / 仓储**：新增迁移（SQLite/PG 兼容：建表、存量 version 1 回填、Append-Only 触发器）；`domain/mission` 增 `DocumentVersion` 与 Repository 接口；`adapters/orm/mission_repo.go` 实现；`CreateDocument`、`UpdateDocument`、`SaveArtifactAsDocument` 事务内写入版本；删除按 T1.0 方案调整。
- [x] **T1.2 应用 / API / 测试**：`application/mission/service.go` 版本列表/详情与租户校验；`adapters/inertia` handler 与 `routes/api.go`；feature 测试覆盖版本递增、历史回放、跨租户拒绝、触发器拒改、冻结 Manifest 哈希不变；PostgreSQL 双库迁移由 CI 矩阵验证。
- [x] **T1.3 前端版本历史**：`resources/js/pages/Projects/Show.vue` 与 `resources/js/pages/Workspace/Index.vue` 资料列表增加「历史」入口/弹窗（版本列表、历史正文查看、当前版本标记）；沿用 `ResourceCreateModal` / `ConfirmDialog` / toast / i18n key（`en-US.ts` 基准、`zh-CN.ts` 补充）；`vue-tsc` 与构建通过。

**V1.8-T2 子任务（上下文选择器规模化）**

- [x] **T2.0 契约与交互口径**：定稿候选来源（复用现有列表 API，不新增聚合端点）、最近使用/按任务分组数据来源、Token 估算与配额提示口径、空态/加载状态；同步 `ARCHITECTURE.md` / `PRD.md AC-24`。
- [x] **T2.1 后端列表增强（按 T2.0 结论）**：为 `GET /api/v1/artifacts` 增加可选 `q` 过滤（按交付物名称或来源任务标题），文档列表沿用已有 `q`，不新增聚合端点；保持既有响应形状与跨租户/跨项目过滤；补齐负向 feature 测试。
- [x] **T2.2 前端向导改造**：`resources/js/components/NewMissionWizard.vue` 上下文区增加搜索（防抖）、最近使用区、按任务分组、已选数量与 Token/配额提示；保持 `context_refs` 提交格式与预设预选行为；补齐 en-US / zh-CN 文案与空态/键盘可用性。
- [x] **T2.3 测试与回归**：AC-16/AC-17 既有 feature 回归（尚无 Run 可增删、已有 Run 后拒绝）；跨项目/跨租户候选过滤测试；前端 `vue-tsc` / 构建绿；更新 `PRD.md` / `CHANGELOG.md`。

**V1.8-T3 子任务（用户级 `timezone` 偏好）**

- [x] **T3.0 契约定稿**：按推荐方案落 `DOMAIN-MODEL.md`（`users.timezone`、IANA 校验、默认 `UTC`）、`ARCHITECTURE.md §8.8`（preferences 部分更新语义、Inertia 共享 prop `timezone`）、`PRD.md AC-25`。
- [x] **T3.1 数据 / 领域 / API**：迁移 `users.timezone`（SQLite/PG 含默认值回填）；`domain/tenancy` 校验与默认值函数、`UserRepository.UpdatePreferences`；`models/user.go`、`adapters/orm/tenancy_repo.go`、`application/identity` 偏好读写、`adapters/inertia/handlers.go`、`routes/api.go`；`bootstrap/app.go` 共享 prop 与根模板；补齐非法时区、跨用户隔离、未登录 401、哈希/审计 UTC 不变等测试。
- [x] **T3.2 前端偏好与时间展示**：`resources/js/pages/Settings/Index.vue` 增加时区设置（与语言同区，保存调用同一 preferences 接口并刷新）；`resources/js/lib/types.ts` 增加 `timezone` 与共享 prop；`resources/js/lib/i18n/index.ts` 的 `formatDateTime` 支持用户时区参数，所有日期展示统一走该 formatter（含 `Missions/Index.vue`、`Orchestration/Repos.vue`）；补齐 en-US / zh-CN 文案。（2026-12-16 改进：时区与外观迁至独立偏好设置页 `/preferences`，入口为侧栏左下角用户菜单，Settings 不再承载时区/外观；外观由 `users.appearance` 存入账户并跨浏览器生效，`localStorage['mosaic-theme']` 仅作游客首屏兜底。）
- [x] **T3.3 测试与文档收口**：偏好读写/跨请求/重登保持/非法值/越权负向测试；SQLite 全量测试已通过（PostgreSQL 双库由 CI 矩阵验证）；`vue-tsc` / 构建已通过；同步 `CHANGELOG.md` 与 ROADMAP 完成记录。

**里程碑收口门禁**：三条工作线全部完成后跑 `go run ./scripts/archcheck`、`go vet ./...`、`go test ./...`（SQLite）、PostgreSQL 双库矩阵与 `npm run types:check`；更新 `AC-23 ~ AC-25` 状态与 `CHANGELOG.md`；未纳入本里程碑的推迟位保持登记不擅自实现。

---

## 4. 测试策略与质量门禁

| 测试层级 | 覆盖重点 | 强制要求 |
|---|---|---|
| **单元测试** | 领域状态机（含每条非法迁移边负面测试）、DAG 成环校验、`PolicyEngine` 权限矩阵、Agent Loop 护栏、Canonical JSON 与 SHA-256 算法、Quota 计算、白名单 DTO 转换 | 每次提交必跑，纯内存零外部依赖 |
| **集成测试** | 数据库迁移、复合外键跨租户拒绝、**存储层 CAS 并发竞争测试**、**Append-Only 触发器拒改测试**、Auto-Provision 并发幂等、ModelProvider(Mock) + Tool Call、Queue/Workflow 恢复、Artifact 租户鉴权下载、限流巡检 Job | M1 起每次 PR 必跑（SQLite） |
| **双库矩阵测试** | 在 SQLite 与 PostgreSQL 上并行跑通全量 Migration、租户约束、触发器与核心 Repository 集成测试 | **M3 起强制纳入 CI 合并门禁** |
| **端到端测试（E2E）** | 新用户首登自动置备 → Quick Ask → Research（M2.5 单 Agent & M5 多 Agent，向导/preset）→ 人工审批 → Artifact 下载与完整性校验 → Worker 崩溃恢复 | M2.5、M4、M5 里程碑必跑 |
| **实机 HTTP 回归（可选）** | 对本地 Web + `queue:work` 跑 `scripts/live-e2e-v13.ps1`（V1.2/V1.3：版本编辑、stream、RBAC、自定义 Team Mission、Webhook HMAC、WorkItem retry、Development sandbox）、`scripts/live-e2e-v14-vcs-push.ps1`（V1.4-B 受控 push）与 `scripts/test-stage-pause-e2e.ps1`（阶段暂停/修订/终止） | V1.3/V1.4-B/阶段暂停收口与发版前建议跑；需 `MOSAIC_ALLOW_FILE_GIT=1` / `MOSAIC_ALLOW_PRIVATE_WEBHOOK=1`（仅本地） |

---

## 5. 风险台账与触发应对

| 风险 | 概率 | 量化触发条件 | 应对动作 |
|---|---|---|---|
| Laravel Go Beta 不稳定 / API 剧变 | 高 | Pre-M0 任一必验失败，或 v0.4 升级修复 > 3 人日 | 立即启用 `ARCHITECTURE.md §3.3` 退路架构（业务层零改动） |
| SQLite 高并发写锁阻塞 | 中 | Spike 或运行期 10 并发锁等待 P95 > 200ms | 保持 Worker 并发=1 + 巡检只读限流；超阈值直接按演练流程切 PostgreSQL |
| 单人开发范围蔓延导致延期 | 高 | 任何非 V1.0 需求试图插入 M0–M5 | 严格以 `PRD.md §10` 不做清单与 V1.0/V1.1 分界拦回；保 M2.5 第 5 周先交付闭环 |
| 多文档漂移导致 Coding Agent 迷失 | 中 | 代码与文档表述出现分歧 | 严守 `AGENTS.md` 单一事实源联动规则，改设计必同步更新唯一归属文档 |
