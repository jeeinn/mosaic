# Mosaic — 产品需求文档（PRD）

> 文档版本：v0.2（可执行基线）  
> 状态：已拍板冻结（基于 `MOSAIC-DESIGN.md` v0.1 与首轮项目评估修订）  
> 权威边界：本文档是 Mosaic **产品定位、用户路径、功能范围、验收标准与不做清单** 的唯一事实源（SSOT）。  
> 关联文档：领域实体与状态机见 `DOMAIN-MODEL.md`；技术架构与 API 约定见 `ARCHITECTURE.md`；里程碑排期见 `ROADMAP.md`；研发红线见 `AGENTS.md`。

---

## 1. 产品拍板基线（V1.0 冻结前提）

| 决策维度 | V1.0 冻结结论 | 对产品与架构的约束 |
|---|---|---|
| 第一优先级用户 | **个人开发者 / 小团队（≤10 人）** | 首登必须零配置快速开干，同时原生支持小团队共享 Project、Team、Agent 与 Artifact |
| 部署与分发形态 | **自部署开源 + 同步准备云端 SaaS 运营能力（Hybrid）** | V1.0 默认 SQLite 单机自部署开箱即用；底层前置多租户隔离、配额计量与 PG 迁移能力，为云端 SaaS 托管做好准备（MVP 不做商业化计费与云运营后台） |
| 核心差异化钩子 | **配置+执行双快照 + Append-Only + SHA-256 完整性校验** | 不仅“能追溯”，而且提供不可篡改、可独立验证的执行与产物证据链（数据模型见 `DOMAIN-MODEL.md §6`） |
| 时间与人力预算 | **单人 + Coding Agent，8–12 周交付完整 M0–M5** | 严格控制范围；M2 后强制插入 M2.5 Research 垂直切片提前验证产品闭环；V1.0 聚焦单场景深度交付 |

---

## 2. 产品定位与愿景

### 2.1 项目定位

Mosaic 是一个面向个人开发者与小团队的通用 **AI Collaboration Platform（AI 协作平台）**。

它不是普通的 AI Chat 壳子，也不是仅服务于代码生成的单点工具，而是一个能够组织人类、AI Agent、工具与工作流，在**可控、可恢复、可验证**的过程中共同交付工作成果的协作系统。

核心目标：

> **让用户从直接操作 AI，转变为管理一支能够协作完成工作的 AI 智能体团队，并交付可独立验证的工作成果。**

### 2.2 核心工作模型

传统软件围绕交互操作组织：`User → Interface → Function → Result`。  
Mosaic 围绕目标与交付组织：

```text
Human → Mission → MissionRun → WorkItem → Execution → Artifact
                     ↑
             Team + Workflow + Policy
```

各角色分工：
- **人类**：定义目标、提供背景上下文、制定权限边界、在关键节点审批决策。
- **AI Agent**：在受控权限下理解任务、调用模型与工具、交付阶段成果。
- **Team & Workflow**：组织多 Agent 协作分工与流程约束。
- **Orchestrator**：验证计划、调度依赖、控制并发与重试恢复。
- **Artifact & 证据链**：沉淀可下载、可复用、可做 SHA-256 完整性校验的最终成果。

---

## 3. 目标用户与分层上手路径（L0–L3）

> **设计红线**：彻底废弃旧版 13 步全必填线性流程，避免用户尚未产出任何价值即被配置劝退。

Mosaic 将全部配置按使用频率与作用域划分为 **四层（L0–L3）**，默认采用**极短路径**：

| 层级 | 作用域 | 包含配置 | 新用户默认状态（零门槛机制） |
|---|---|---|---|
| **L0 全局** | 实例 / 个人账户 | 用户账号、默认模型提供商 Key | 首次登录引导或一键配置 1 个 Model Provider Key 即可开干（本地调试支持 Mock Provider） |
| **L1 组织** | Organization / Workspace | 成员与 RBAC、默认 Workspace、配额、审计设置 | **首登自动置备** 默认组织（`{用户名}的组织`）+ 默认工作区（`默认工作区`）；名称/说明随注册 locale 生成（首期 zh-CN / en-US） |
| **L2 项目与智能体团队** | Project / Team / Agent / Workflow | 项目背景资料、多 Agent 智能体团队、自定义 Workflow 模板 | **首登自动置备** 默认项目（`默认调研项目`）+ 默认调研智能体团队 + `1 个内置默认智能体`；名称/说明随注册 locale 生成，语言切换不重命名已置备实体 |
| **L3 任务** | Mission / MissionRun | 用户目标描述、附加输入、人工审批决策 | **用户唯一必填层**：Quick Ask 或「新建任务」向导提交目标 |

### 3.1 首登自动置备（Auto-Provision）产品要求

1. 新用户完成注册并首次登录时，系统在后台**幂等**自动创建：
   - 1 个默认 `Organization`（当前用户为 `Owner`）
   - 1 个默认 `Workspace`
   - 1 个默认 `Project`
   - 1 个默认 `Team` 与至少 1 个可用的内置通用 `Agent`（含默认 `AgentVersion`）
   - 上述默认实体的名称/说明随注册 locale 生成（首期 zh-CN 默认 / en-US），语言切换不重命名已置备实体。
2. 置备过程必须幂等（唯一约束 + 事务，见 `DOMAIN-MODEL.md §4.3`），并发请求绝不能产生重复的默认实体。
3. 新用户从打开首页到产出首份调研报告，**前置配置步骤 = 0（模型 Key 已就绪前提下），操作步数 ≤ 3 步**：
   - 第 1 步：在首页 **Quick Ask** 输入目标，或打开「新建任务」向导；
   - 第 2 步：向导内选 Project / Workflow 并提交（Quick Ask 则直接提交）；
   - 第 3 步：查看并下载生成的 Markdown Artifact 报告。

---

## 4. 首页入口、场景策略与页面结构

### 4.1 首页双态入口

首页（`Home`，路由 `/`）是用户进入 Mosaic 的主工作台，采用极简双区结构：

1. **顶部默认态：Quick Ask（快速提问，零卡）**
   - 首页默认聚焦的零门槛输入框，不作为独立场景模板展示。
   - 适用于单轮或轻量任务（检索、问答、简短整理、单步工具调用）。
   - **技术复用要求**：直接复用 M2 单 Agent `NativeRuntime`，落库为标准 `Mission` / `MissionRun` / `Execution`（`team_id` 为空，跳过 Team 编排与 Planner，见 `DOMAIN-MODEL.md §4.1`），同样享受策略检查与双快照记录。
2. **新建任务：结构化向导（极简三步 + 目标）**
   - 固定路径：**目标** → **选 Project** → **选 Workflow** → **开始**。
   - VCS 仓挂在 Project 上（`project_repos`）；向导只展示已绑定仓库数量摘要，不内联登记仓。
   - 向导内**不**新建/编辑 Agent、Team、Workflow、仓库；缺配置时只链到对应编排页或工作区。
- **术语**：`Team` 是**智能体团队**（Agent Team），由多个 Agent 组成，不是注册账号用户组建的人类团队；组织成员/账号仍称“成员/用户”。中文界面统一使用“智能体团队”。
   - 提交主路径：`POST /api/v1/team-missions`（`project_id` + `workflow_template_id` + `goal`；`team_id` 可选——有覆盖工作流 Agent 的 Team 则绑定，否则 `team_id=NULL` 走独立 Agent）。
   - 首页 **Quick Ask** 一框保留（零门槛，不经向导）。场景 preset API（research/content/development）可保留兼容/测试；UI 主路径不再依赖向导内模板卡。

### 4.2 场景能力与编排配置

| 场景 | 开放版本 | 优先级 | 范围说明 |
|---|---|---|---|
| **Quick Ask（快速提问）** | V1.0（首页默认输入态） | P0 | 复用单 Agent Runtime，零配置即问即答 |
| **Research（研究与调研）** | **V1.0** | **P0** | 经向导选 Workflow / 或兼容 `POST /api/v1/research/*`；M2.5 单 Agent 切片 + M5 多 Agent Team |
| **Content（内容生产）** | **V1.1 已开放** | P1 | 经向导或兼容 `POST /api/v1/content/team-missions`；5-Agent 产物为文章 Markdown |
| **Development（软件研发）** | **V1.1 已开放；V1.4-B 扩展写回** | P2 | 经向导或兼容 `POST /api/v1/development/team-missions`；`kind=development` + `>=1` 仓 → 只读克隆 → `change.patch` → Human Approval。V1.4-B 允许 SSH Deploy Key 与 `ai/task-*` 受控 push（禁 force）；仍不做远端 PR / 自动 rebase / 任意分支写入 |

> **一致性声明**：上述版本边界与第 8 节 Demo 验收、第 9 节 AC-12 拆分对齐。配置一律在编排页完成；**首页仅 Quick Ask + 向导**（不做多场景入口铺开）。

### 4.3 产品主导航与核心页面

主导航结构（可折叠侧栏；小屏为抽屉）：

```text
Mosaic
  ├── Home（/：Quick Ask + 新建任务向导入口 + 最近 Mission）
  ├── Missions（/missions、/missions/{id}：列表、发起、执行详情与审批）
  ├── Artifacts（/artifacts：成果库、预览、下载与 SHA-256 校验状态）
  ├── Workspace（/workspace：Workspace / Project / 项目资料）
  ├── 编排（/orchestration：二级 Agents · 智能体团队 · Workflows · 仓库）
  ├── Settings（/settings：模型提供商、Secret、成员邀请与 RBAC、Webhook、巡检、语言）
  └── 用户菜单（侧栏左下角用户信息点击弹出：偏好设置 /preferences（时区、外观）、登出）
```

核心页面清单（MVP）：
1. 登录与注册（首登触发自动置备）。
2. Organization / Workspace 切换器（顶栏组件；`PUT /api/v1/active-context` 写入 session，非强制独立拦截页）。
3. **Home 首页**（Quick Ask + 新建任务向导 + 最近任务）。
4. **Mission 执行详情页**（核心页面，见 4.4）。
5. **Artifact 详情与证据校验视图**（Markdown 渲染、下载、关联快照版本号与 SHA-256 完整性校验结果）。
6. **Approval 审批抽屉/页面**（展示待审批动作、关联产物预览、批准/驳回及意见）。
7. Project 列表与详情（背景上下文与文档管理；仓库在编排 · 仓库登记）。
8. **编排中心**：Agent / 智能体团队（Team）/ Workflow 创建与发版。团队编辑指定团长，不编辑内部流程。工作流阶段选择单智能体或智能体团队；人工审批阶段不绑定执行者。仓库按 Project 登记；内建配置「删除」= 归档（`status=archived`）。列表页只展示存量；「添加」与列表分离（Agent / 智能体团队 / 仓库用弹层，Workflow 用 `/orchestration/workflows/new` 独立页）。
9. Organization 设置（Model Providers、Secrets 掩码管理、成员 RBAC、配额与只读审计日志）。

> **UI 进度（2026-12-14，V1.4-B 后补注）**：主导航含顶层「编排」二级导航；工作区仅 Workspace / Project / 资料。新建任务向导收成 目标→项目→工作流→开始。编排四页统一「列表 + 添加」：轻量表单弹层、Workflow 独立新建页。Agents 页 Tools 只读目录 + `allowed_tools` 勾选；Workflow 阶段名预设 + 上下箭头排序。**仍不做可视化 Workflow 拖拽编辑器**。**V1.4-B 已落地**：SSH Deploy Key（私钥密存 `secrets`）+ 全链路 clone/探测 + `ai/task-*` 受控 push（审批通过且含 `change.patch`，禁 force / 任意分支）；**仍不做自动 PR**；历史 HTTPS 只读 `project_repos.secret_id` 保留兼容。
### 4.4 Mission 执行详情页核心展示

MVP 不做复杂拖拽式可视化 Workflow 编辑器，统一用**清晰的状态时间线 + 阶段/任务列表**呈现：
- Mission 目标、当前状态与整体进度；
- 绑定的四版本快照标识（WorkflowVersion / TeamVersion / AgentVersion / Plan Snapshot Hash）；
- Workflow 阶段与 DAG WorkItem 列表（依赖关系与各节点状态）；
- 每次 Execution 的明细（模型、Token、费用、工具调用记录、日志与错误信息）；
- 人工审批入口（`WaitingApproval` 状态高亮提醒）；
- 生成的 Artifact 列表及 SHA-256 校验徽章。

---

## 5. 业务场景规格

### 5.1 Research：研究与调研（V1.0 P0 核心场景）

- **典型用户目标**：“调研目前主流的开源 AI Agent 记忆系统，比较架构、特点和适用场景，最终生成一份技术选型报告。”
- **两阶段演进**：
  - **M2.5 垂直切片**：单 Research Agent + 基础工具，0 前置配置、≤3 步产出可下载 Markdown 报告并落库配置/执行双快照。
  - **M5 完整版**：多 Agent Team（Planner / Researcher / Analyst / Writer / Reviewer）由团长按成员名单动态派活（内部子 DAG）；预设外层流程已按 V1.7 收敛为一个团队节点 + Human Approval（不再固定 6 个外层阶段）。
- **交付产物**：Markdown 报告 Artifact、参考资料与引用来源、结构化研究结论、不可篡改的执行与审批证据链。

### 5.2 Content：内容生产（V1.1 P1）

- **典型用户目标**：“围绕 AI 编程工具的发展，生成一篇适合技术公众号发布的文章。”
- **Agent Team**：Planner、Researcher、Writer、Editor、Reviewer。
- **交付产物**：文章 Markdown、标题备选、素材与引用记录。
- **交付路径**：新建任务向导（项目 + Content 类 Workflow）或兼容 `POST /api/v1/content/team-missions` → 团队节点（团长派活，Writer 落盘 `article.md`）→ Human Approval → 下载与 SHA-256 校验。

### 5.3 Development：软件研发（V1.1 P2，严格收敛）

- **典型用户目标**：“分析指定仓库模块，为当前项目生成增加某功能的补丁与测试代码。”
- **严格范围边界**：
  1. 只读克隆目标 Git 仓库并在隔离工作区执行（V1.4-B 主路径为 SSH URL + Deploy Key 私钥密存 `secrets`；历史 HTTPS 只读 `secret_id` 暂存兼容）；任务执行阶段不写远端；
  2. 团队节点由团长派活（Planner / Developer / Tester / Reviewer 等），在隔离本地工作区生成代码变更与测试结果；外层流程为团队节点 + Human Approval；
  3. 输出标准 **Code Patch（`.diff` / `.patch`）Artifact** 与变更说明；
  4. 进入 **Human Approval** 人工审查，审批通过后可下载 Patch 本地应用，或经受控接口 `POST /api/v1/mission-runs/{run}/vcs-push` 推送到约定分支前缀 `ai/task-*`（仅 `completed` 且含真实 `change.patch`，禁 force / 任意分支覆盖）。
- **明确排除**：不自动创建或更新 PR、不做自动 rebase 与 PR head 复用、不提供 force push 或任意分支写入、不生成任务级独立写入凭据（写回复用组织 DeployCredential）。
- **交付路径**：项目登记仓库（SSH URL + 可选 `deploy_credential_id`；历史 `secret_id` 兼容）→ `POST /api/v1/development/team-missions`（`project_id` + topic）→ Worker 只读克隆（运行时解密凭据，**不**写入任务快照/Event）→ 团队节点产出 `change.patch` → Human Approval → 下载本地应用或受控 push `ai/task-*`。

---

## 6. 核心功能与治理需求

### 6.1 多用户、组织与 RBAC

- 支持单用户加入多个 Organization；Organization 下可设多个 Workspace；Workspace 组织 Project 与智能体团队（Team）；智能体团队可跨 Project 复用。**Team 是智能体团队（Agent Team），不是注册账号用户组成的团队**；组织成员由 `OrganizationMember` 表达。
- MVP 提供 4 级组织 RBAC：`Owner`（全部权限）、`Admin`（成员/Workspace/资源管理）、`Member`（在授权范围内发起与执行 Mission）、`Viewer`（只读查看与下载允许的 Artifact）。
- 租户数据严格按 `organization_id` 隔离，禁止任何跨租户读取或关联引用。

### 6.2 Agent、工具权限与人工审批

- Agent 为配置驱动（非硬编码角色枚举），包含 Identity、Instructions、Model、Capabilities、Policies 五部分。
- **权限零信任**：Agent 声明的能力不等于实际权限；每次 Tool Call 必须经由后端 `PolicyEngine` 校验，模型提示词无法绕过权限控制。
- **Human Gate**：对不可逆操作或 Workflow 约定的审批阶段，Mission 暂停进入 `WaitingApproval`，等待人工批准或驳回后继续流转或终止。
- **阶段执行者（单智能体或智能体团队）**：非人工审批阶段必须显式选择一种执行者。`executor_kind=agent` 时绑定已有 active Agent；`executor_kind=team` 时绑定已有 active 智能体团队。不支持按职责或阶段名回退。人工审批阶段不绑定执行者。
- **团长派活**：智能体团队不保存内部流程。轮到团队节点时，该版本的团长读任务目标、上游产出和成员名单，返回拒绝或一份最多 8 个节点的任务图。编排器只校验（成员、无环、团长不自派）并冻结子工单。成员只看到自己的任务说明；收尾工单只能汇编成员产出。运行中不增删节点，失败不重规划。见 `ROADMAP.md §3.12`。

### 6.3 Artifact 与轻量 Knowledge

- MVP 支持 Artifact 类型：`Markdown`、`Text`、`JSON`、`Code Patch`、图片与常见附件。所有 Artifact 必须记录来源（`organization_id` / `project_id` / `mission_run_id` / `execution_id`）及内容 SHA-256。文件名统一为 `report-{YYYYmmdd_HHiiss}-<主题段名>.md`（Code Patch 为 `patch-…-<段名>.patch`），界面展示任务/项目来源标识；Markdown 预览渲染而非源码直出。
- Project 支持上传与维护背景资料、参考文档与历史 Artifact；MVP 仅提供基础文档管理与基础全文搜索，不引入向量数据库或复杂长期记忆引擎。V1.8 起资料保留不可变版本历史（`document_versions`），删除资料为归档（默认列表隐藏、版本历史仍可读；资料页/工作区可勾选「显示已归档」查看归档资料及其历史），已冻结的 Run 上下文清单不受影响。

### 6.4 差异化能力：可验证双快照与完整性校验

- **历史不可变**：修改 Agent、Team 或 Workflow 配置仅生成新版本，绝不影响历史 `MissionRun` 的展示与回溯。
- **不可篡改与可校验**：核心配置快照、执行记录、审批决策与审计日志遵循 Append-Only 保护并生成规范化 JSON 的 SHA-256 哈希链；用户可在任务或产物页面查看“完整性校验状态”，系统提供限流的只读巡检能力验证链路与文件哈希未被篡改。

### 6.5 成本与配额

- 记录每次模型调用的 Token 消耗与费用（整数最小货币单位）。
- 支持配置基础安全阀：单次 Mission 最大成本、单次 Execution 最大循环次数 / Token / 执行时间、Agent 与 Mission 最大并发、每日模型调用限额。
- 为未来云端 SaaS 预留租户级配额表与计量口径，MVP 不做自动计费与支付。

---

## 7. 产品埋点规范

为验证新用户零配置上手路径与结构化发起转化，MVP 必须落地以下 3 个核心埋点：

| 事件名 | 触发时机 | 必备属性 | 存储归属 |
|---|---|---|---|
| `mission_intent` | 结构化发起意图（向导确认或兼容 preset API） | `scene_type` (`research`\|`content`\|`development`\|`custom`), `organization_id`, `user_id`, `request_id` | **`events` 表** |
| `mission_submit` | 用户提交 Quick Ask / 向导 / preset Mission | `entry_source` (`quick_ask` \| `wizard` \| `preset`), `mission_id`, `has_team`, `organization_id`, `user_id`, `request_id` | **`events` 表** |
| `artifact_view` | 用户打开或下载 Artifact 详情 | `artifact_id`, `artifact_type`, `action` (`view` \| `download`), `organization_id`, `user_id`, `request_id` | **`events` 表** |

> **强制约束**：上述埋点属于业务/产品事件，**必须写入 `Event`（`events` 表）而非 `AuditLog`**，并纳入全局 `X-Request-ID` 链路规范（见 `DOMAIN-MODEL.md §4.2`，`ARCHITECTURE.md §8.5`）。禁止写入已废弃事件名或 `entry_source` 值。

---

## 8. Demo 验收场景

### Demo A：Research 场景闭环（V1.0 P0，核心必过）— ✅ 已完成

> **起步路径**：Quick Ask 或新建任务向导 / 兼容 research preset API。

- [x] **阶段 1（M2.5 单 Agent 切片）**：新用户注册首登（自动置备完成）→ Quick Ask 或 research preset 提交调研主题（≤3 步、前置配置=0）→ 单 Agent 执行 → 生成并查看/下载首份 Markdown Artifact，验证埋点写入 `events` 及配置/执行双快照 SHA-256 校验通过。
- [x] **阶段 2（M5 多 Agent 智能体团队完整版）**：经向导或 research team preset 使用多 Agent Research Team（Planner / Researcher / Analyst / Writer / Reviewer）→ Planner 生成 DAG → Orchestrator 调度 → Human Approval → 最终 Markdown 报告 Artifact，完整性校验通过。

### Demo B：Development 只读 Patch 场景（V1.1 P2，非 V1.0 阻塞项）— ✅ 已完成

- [x] 1. 关联只读 Git 仓库地址（可选绑定只读 Secret）→ 只读克隆代码到本地隔离工作区；
- [x] 2. Planner 拆解任务 → Developer 生成代码变更、Tester 审查补丁中的测试片段、Reviewer 审查；
- [x] 3. 生成本地 `.patch` Code Patch Artifact 与变更说明；
- [x] 4. 进入 Human Approval 人工审批 → 审批通过后由用户自行下载并在本地应用推送。

### Demo C：执行引擎异常恢复（V1.0 P0，核心必过）— ✅ 已完成

- [x] 1. 启动包含多步骤与外部/有副作用工具的 Mission；
- [x] 2. Worker 执行中途人为强制终止 Worker 进程（Pre-M0 SP-4 实测跨进程强杀恢复 + M4 Lease 过期恢复测试）；
- [x] 3. 重启 Worker，验证系统基于 Execution Lease 与持久化状态自动恢复任务；
- [x] 4. 检查数据库状态与外部调用记录，确认未重复产生已确认的不可逆副作用。

---

## 9. 核心验收清单（Acceptance Criteria）

| 编号 | 验收要求 | 交付版本 | 优先级 | 状态 | 备注 |
|---|---|---|---|---|---|
| **AC-01** | A 租户无法读取、修改或关联引用 B 租户的任何资源与文件 | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 含 API、Worker 与 Artifact 下载 |
| **AC-02** | Agent 无权限时无法调用工具，提示词无法绕过 `PolicyEngine` | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 含参数与策略负面测试 |
| **AC-03** | 单 Agent Tool Use Loop 及首页 Quick Ask 正常运行 | V1.0 | P0 | ✅ 已完成 | 超时、最大循环与 Token 限制生效 |
| **AC-04** | Planner 能生成合法 DAG，非法/成环计划被 Orchestrator 拦截 | V1.0 | P0 | ✅ 已完成 | 依赖校验全覆盖 |
| **AC-05** | 至少 3 个 Agent 能够按 DAG 依赖顺序协作完成一项 Mission | V1.0 | P0 | ✅ 已完成 | 多 Agent 协作闭环（已达 5 Agent） |
| **AC-06** | 人工审批能够暂停执行并在批准/驳回后正确流转或恢复 | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 含 `WaitingApproval → Completed` |
| **AC-07** | 修改 Agent/Team/Workflow 配置不影响历史执行；双快照 + Append-Only + SHA-256 校验通过 | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 含 DB 触发器拒改与只读巡检校验 |
| **AC-08** | Worker 崩溃重启后能够自动恢复未完成任务 | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 对应 Demo C |
| **AC-09** | 任务重试不会重复产生已确认的不可逆外部副作用 | V1.0 | P0 | ✅ 已完成 | 幂等键 + 调用记录保护 |
| **AC-10** | 能够准确统计模型 Token/费用，并触发限额保护 | V1.0 | P1 | ✅ 已完成 | 整数最小单位计费 |
| **AC-11** | Artifact 可查看、鉴权下载、追溯来源并校验内容 SHA-256 | V1.0 | P0 | ✅ 已完成 | 含租户路径隔离 |
| **AC-12a** | Research 场景通过验证（M2.5 零配置 ≤3 步首报告 + M5 多 Agent Demo A） | V1.0 | **P0** | ✅ 已完成 | V1.0 核心业务闭环 |
| **AC-12b** | Content 场景通过验证（向导或 content preset API） | V1.1 | P1 | ✅ 已完成 | 5-Agent 内容智能体团队 + `article.md`（标题备选 / 正文 / 引用）+ 人工审批 |
| **AC-12c** | Development 只读克隆 → 本地 Patch Artifact 场景通过验证（Demo B） | V1.1 | P2 | ✅ 已完成 | 公开 HTTPS 或绑定只读 Secret 的私仓只读克隆 + `change.patch`；不含远端 PR / push |
| **AC-13** | SQLite 与 PostgreSQL 双数据库迁移及核心集成测试全部通过 | V1.0（M3 起） | P0 | ✅ 已完成 | 保障混合部署与 PG 演进 |
| **AC-14** | 凭据接口严禁明文回显，仅返回白名单 DTO 字段 | V1.0 | **P0（不可妥协）** | ✅ 已完成 | 防范凭据泄露风险 |
| **AC-15** | Project 工作台（三 Tab）可用：概览（描述/统计/最近任务/最近交付/项目内新建）、任务（按项目过滤）、资料（按项目过滤）；仓库与设置为跳转链接；`PATCH /projects/{id}` 仅改名称与描述 | V1.6 | P1 | ✅ 已完成 | V1.6-A；零新表，验收口径见 `ROADMAP.md §3.9`；含跨租户/无权限/kind 不可变负面测试 |
| **AC-16** | 新建任务可显式引用本项目的资料或已有交付物；Run 冻结清单哈希；执行提示词带上冻结内容；尚无 Run 时可增删引用 | V1.6 | P1 | ✅ 已完成 | V1.6-B；来源仅 document / artifact；见 `ROADMAP.md §3.9` |
| **AC-17** | 「基于此任务继续」预填同一项目并写入 `derived_from`；不是新的任务类型；尚无 Run 时可删这层关系 | V1.6 | P1 | ✅ 已完成 | 不提供 `POST /missions/{id}/continue` |
| **AC-18** | 任务详情可把已有任务显式改挂到任一项目（Quick Ask 等创建路径总会带项目，本项解决挂错/挂默认后的归位）；有上下文引用或 `derived_from`（任一方向）时入口隐藏且接口拒绝；有产物时产物随任务迁移 | V1.6 | P2 | ✅ 已完成 | V1.6 收官项；`PATCH /api/v1/missions/{mission}`；负面测试含引用/关系（父子双向）/跨租户拒绝 |
| **AC-19** | 完成后可把该次交付物存成项目资料，或基于此任务继续并默认勾选这些交付物；空项目概览提示先写说明或从报告接着做 | V1.6 | P2 | ✅ 已完成 | 复制当时正文并写入资料 version 1（V1.8 起）；不自动勾选其他历史 |
| **AC-20** | 工作区可改名；项目可归档/取消归档（历史保留、拒新建任务）与删除（仅空项目与非默认项目，否则 409 提示归档）；归档项目默认隐藏并显示只读横幅 | V1.6 | P2 | ✅ 已完成 | `projects.status`（active/archived）；删除 D1 语义；负面测试含非空/默认/跨租户 |
| **AC-21** | 支持简体中文（zh-CN，默认）/ 英文（en-US）双语：语言偏好归属用户账号（`users.locale`，注册时可指定、设置页可切换、重新登录/跨设备保持）；UI 文案、后端响应 `message`、系统置备的默认与 preset 实体名称/说明按语言生成；语言切换不重命名已置备实体；用户自建内容、`instructions`、`stages_json` 与既有哈希不变 | V1.7 | P1 | ✅ 已完成 | 见 `ROADMAP.md §3.10`；执行方案 `docs/decisions/2026-12-15-i18n-zh-en-execution-plan.md`；负面测试含非法 locale、未登录/越权偏好修改；跨语言重复 preset 不新建（复用原实体）；SQLite + PG 双库绿 |
| **AC-22** | 工作流阶段执行者是单智能体或智能体团队：单智能体阶段钉 `agent_id`，团队阶段钉 `team_id`；团长按本次上游派活或拒绝，编排器校验后冻结子工单；成员不看团长全文，收尾缺成员产出则失败 | V1.7 修订 | P1 | ✅ 已完成 | 见 `ROADMAP.md §3.12`；负面测试：缺执行者、拒绝派发、非成员、成环、超过 8 节点、团长自派、收尾缺产出 |
| **AC-23** | 文档支持不可变版本历史（`document_versions`）：修改资料经 `PATCH` 追加新版本（新建/交付物转资料写 version 1），历史版本可读可回放；删除资料为归档（默认列表隐藏、版本历史仍可读；勾选「显示已归档」可在界面查看归档资料历史）；冻结的 Run 上下文 Manifest 不受后续文档修改/归档影响 | V1.8 | P1 | ✅ 已完成 | 见 `ROADMAP.md §3.14` T1；`GET /documents/{document}/versions` 与 `.../versions/{version}`；`GET /documents?include_archived=1`；负面测试含跨租户拒绝、Append-Only 触发器拒改 |
| **AC-24** | 上下文选择器支持搜索、最近使用、按任务分组与 Token/配额提示，复用现有文档/交付物列表 API，候选严格限定当前项目与当前租户，不改变既有 `context_refs` 提交协议 | V1.8 | P1 | ✅ 已完成 | 见 `ROADMAP.md §3.14` T2；最近使用为前端本地记录，Token 为前端估算并标注；负面测试含跨项目/跨租户候选不泄露 |
| **AC-25** | 用户级偏好（`users.locale`、`users.timezone`、`users.appearance`）跨设备保持：`timezone` 为 IANA 合法值、默认 `UTC`，`appearance` 为 `auto`/`light`/`dark`、默认 `auto`；通过现有偏好接口读写，`PATCH` 可只改任一字段；界面按用户时区展示，不影响服务端 UTC 存储与既有哈希/事件时间语义；外观登录后首屏按账户值渲染 | V1.8 | P1 | ✅ 已完成 | 见 `ROADMAP.md §3.14` T3；负面测试含非法时区/外观、未登录/跨用户隔离 |

---

## 10. MVP（V1.0）明确不做清单

为了保证单人 + Coding Agent 在 8–12 周内稳定交付，V1.0 明确**不做**以下内容（非永久禁止，而是当前阶段不承担其复杂度）：

1. **远端 Git 写入边界（V1.4-B）**：**允许**产品生成 SSH Deploy Key（公钥展示、私钥密存）、SSH 登记仓库、探测可用性、clone，以及向约定分支（`ai/task-*`）受控 `push`（禁 force）。**仍不做**：自动创建/更新 PR、自动 rebase、任意分支写入。历史 HTTPS 只读 Token 可暂存兼容；新仓主路径为 SSH。明文私钥/Token 不得进入快照/日志。
2. **不做多场景首页铺开**：首页仅 Quick Ask + 新建任务入口；场景能力经编排配置的 Workflow / Project（向导或 preset API）发起，禁止再堆首页场景入口卡。
3. **不做复杂可视化 Workflow 拖拽编辑器**：编排页仅提供阶段列表表单与列表/时间线视图；解除拖拽禁令须单独立里程碑改 SSOT。
4. **不做重型基础设施**：不引入 Kubernetes、Kafka、NATS、向量数据库；无真实压测证据前不引入 Redis。
5. **不做多种数据库隔离模式**：仅采用 Shared Database + Shared Schema + `organization_id`（PG RLS 留作云端 SaaS 阶段纵深防御）。
6. **不做云端商业化与企业级合规运营**：不做自动支付/账单/计费网关、不做云托管多区域运营后台、不做 SSO/SAML 或复杂多级企业审批流。
7. **不做生态市场与独立移动端应用**：不做 Agent 市场、第三方插件分发平台、原生移动 App。**V1.7 起**允许 **简体中文（zh-CN，默认）/ 英文（en-US）** 双语界面与用户级语言偏好（见 AC-21、`ROADMAP.md §3.10`）；仍不做其他语言、机器翻译、语言路由前缀（`/zh/`、`/en/`）与浏览器自动语言探测。允许响应式 Web（侧栏在小屏变为抽屉）查看与发起任务。
8. **不做外部 Harness 全面接入与自研模型网关**：仅内置 `NativeRuntime` 与轻量 HTTP `ModelProvider`。`ExecutionHarness` 仍不启动外部进程。`VCSProvider` 支持只读克隆与 V1.4-B 受控 push（仅约定 `ai/task-*` 分支，禁 force），并经 `domain/vcs.RepoProvider` Port 注入。**V1.3 起**允许经 `ToolProvider` 接入 **HTTP JSON-RPC MCP**（PolicyEngine + SSRF 护栏）；仍不嵌入进程式 MCP SDK、不做自研模型网关。
9. **不做完整长期记忆引擎**：仅做 Project 基础文档管理与基础检索。
