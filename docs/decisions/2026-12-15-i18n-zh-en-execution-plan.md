# 中 / 英双语执行方案（首期）

- **日期**：2026-12-15（v3：游客语言、组织级共享、`seed_key` 打键与 locale 白名单已定）
- **性质**：一次性执行方案记录——**非 SSOT，不新增权威规则**。产品/领域/架构/排期口径仍以 `PRD.md`、`DOMAIN-MODEL.md`、`ARCHITECTURE.md`、`ROADMAP.md`、`AGENTS.md` 五份文档为准。
- **输入**：UI 中文展示对齐复查截图、种子数据写入路径核对（`application/identity/service.go`、`adapters/orm/tenancy_repo.go`、`application/orchestrator/*_preset.go`）、前端注入点核对（`resources/js/lib/types.ts`、`resources/views/app.html`、`bootstrap/app.go`、`adapters/inertia/*`）、评审反馈与范围批准。
- **前提**：UI 文案对齐改动已于提交 `acc40e2` 合入 `main`；本方案自此基线执行，分支 `feat/i18n-zh-en`。
- **范围批准（2026-12-15）**：`PRD.md §10` 第 7 条已修订，将 **zh-CN / en-US 双语界面**从“不做多语言国际化界面”禁令中 carve out；验收条目 **AC-21** 已登记于 `PRD.md §9`；排期入口见 `ROADMAP.md §3.10`（V1.7）。

---

## 0. 执行摘要

| 决策 | 内容 |
|---|---|
| 语言范围 | 首期仅 **简体中文（zh-CN，默认）/ 英文（en-US）** |
| 默认语言 | `zh-CN` |
| 语言偏好归属 | **用户级设置**，存储在 `users.locale`，随账号跨设备一致；**不属于组织/工作区/租户设置**。后续用户侧偏好（如时区 `timezone`）复用同一“用户级偏好”归属与 `GET/PATCH /api/v1/auth/me/preferences` 概念，不放进组织设置 |
| 注册 locale | `POST /api/v1/auth/register` 增加可选 `locale`（默认 `zh-CN`，白名单校验）；注册页提供语言选择；`Register` **先确定并写入 locale，再执行 `EnsureAutoProvision`**，置备种子按该 locale 生成 |
| 语言切换语义 | **不重命名已置备的默认实体与 preset 实体**。置备时按当时 locale 固化名称/说明；之后切换语言只影响 UI 文案、后端响应 `message`、日期/数字格式与新置备实体的语言。避免改写用户可见数据、名称唯一约束冲突与按名称查重失效 |
| 提交拆分 | **阶段 1（默认种子名中文化）**、**阶段 2A（后端双语基础）**、**阶段 2B（前端双语界面与切换）** 三次独立提交 |
| 存量迁移 | **不改名、不改用户内容**。阶段 2A 只对名称仍为系统已知默认名/preset 名的行写入 `seed_key`（见 §3.3）。改过名的行不认、不改 |
| 用户自建内容 | 不翻译、不改写：项目名/说明、文档正文、任务目标、自定义 Agent/Team/Workflow 名称与说明 |
| 哈希相关字段 | 不翻译：`agent_versions.instructions`、`workflow_versions.stages_json`。原因：保持默认 Agent 提示词语义与阶段名作为稳定标识，避免改变执行行为与既有测试基线；既有 Append-Only 行禁止修改。**新建种子**若内容不同会按新内容计算新哈希，历史证据链不受影响（但本方案不翻译这两类字段） |
| preset 本地化 | **完整本地化 preset 元数据**（TeamName/TeamDescription/WorkflowName/WorkflowDesc/AgentNote/角色 Name/Agent Description），并把查重键从名称改为稳定标识 `seed_key`（见 §3.3）；`instructions` 与 `stages_json` 不动 |
| 后端 `message` | **纳入范围**：`/api/v1` 响应信封的 `message`（含错误与业务提示）按请求 locale 由服务端字典生成；`code`、HTTP 状态码、`request_id`、错误码分段契约不变 |
| 首期不做 | 语言路由前缀（`/zh/`、`/en/`）、机器翻译、其他语言、浏览器自动语言探测（游客界面与未登录 API `message` 一律 zh-CN，不读 `Accept-Language`）、审计 action / 事件机器标识翻译、用户自建内容翻译 |
| 文档联动 | 范围变更已落 `PRD.md §10.7`、`PRD.md §9 AC-21`、`ROADMAP.md §3.10`；实现阶段按 §6 同步 `DOMAIN-MODEL.md`、`ARCHITECTURE.md`、`PRD.md §L1/L2`、`CHANGELOG.md` |

---

## 1. 问题界定与产品语义

### 1.1 截图暴露的问题

编排页的「智能体 / 团队」页标题与侧栏已中文化（`acc40e2`），但列表项仍是英文种子名与说明：

- `Default Research Agent` / `Auto-provisioned default agent for Quick Ask and Research missions.`
- `Default Research Team` / `Auto-provisioned default team.`
- `Default Workspace`、`Default Research Project`、`Default Research Flow`
- 顶栏组织名 `<用户名>'s Organization`

这些不是 UI 文案，而是**首登自动置备写入数据库的实体名称/说明**，源头在后端（`application/identity/service.go:150,167,176,201,223,295`）。同类问题还存在于 preset 置备路径（`application/orchestrator/*_preset.go`）以及后端 API 返回的英文 `message`。

### 1.2 关于“存量迁移”的澄清

前次方案中的“存量条件迁移”指：在种子逻辑改动**之前**已注册的用户，其库内已落英文默认名；若要让他们也看到中文，需要按 `user_bootstrap_states` 的默认实体 ID 做一次条件 `UPDATE`。

**本方案决定不做**，依据用户确认：

1. 当前无实际用户（仅为本地验证注册的测试账号），没有需要照顾的存量群体；
2. 这些英文默认名是**系统自动置备的种子数据**，不是用户自己产生的信息；
3. 新代码上线后新注册用户按注册 locale 直接得到对应语言种子名，即可满足产品目标。

因此阶段 1 只改**种子生成逻辑**，不写任何数据迁移脚本。本地测试账号保留旧英文默认名属于已接受结果，验收须用新注册账号。

### 1.3 可改与不可改的字段边界

| 类别 | 字段 | 存储位置 | 是否可翻译 |
|---|---|---|---|
| 实体名称/说明 | `organizations.name`、`workspaces.name`、`projects.name/description`、`agents.name/description`、`teams.name/description`、`workflow_templates.name/description` | 业务主表 | **可**，不进版本表、不进哈希；置备时按 locale 固化，切换语言不回溯改名 |
| 智能体指令 | `agent_versions.instructions` | Append-Only 版本表 | **不可**，保持提示词语义与哈希稳定 |
| 工作流阶段 | `workflow_versions.stages_json` 中的 `name` | Append-Only 版本表 | **不可**，阶段名是 `depends_on` 与分派标识；UI 展示名在前端按 `stage_role`/已知名称映射 |
| 机器标识 | 工具名、权限串、`kind`/`status` 原始值、审计 action、事件类型、错误 `code` | 各表 / 日志 / 信封 | **不可**，API 与审计契约 |
| API 用户可见消息 | `/api/v1` 信封 `message`、前端 toast/错误提示 | 服务端字典 + 前端字典 | **可**，按 locale 生成；`code` 不变 |
| UI 展示文案 | Vue/TS 中的中文/英文字符串 | 前端 | **可**，阶段 2B 改为 `t(key)` |
| 用户自建内容 | 项目/文档/任务目标/自定义 Agent/Team/Workflow 等用户输入 | 业务主表 | **不可**，不翻译、不改写 |

### 1.4 关键产品语义（已确认）

1. **用户级偏好**：语言归属用户账号而非组织/租户。`GET/PATCH /api/v1/auth/me/preferences` 挂在用户级鉴权（`RequireAuthMiddleware`）下，用户 ID 只来自会话，不接收客户端传入的 `user_id`/`organization_id`，不走 `TenantContextMiddleware`。未来用户侧时区等偏好沿用同一归属与接口命名；字段增长时再决定加列或独立用户偏好表，不提前抽象。
2. **注册即确定语言**：注册页可选语言，随注册请求提交 `locale`；后端 `Register` 校验后写入 `users.locale`，再以该 locale 置备默认实体。先 trim：空或纯空白视为未传，用 `zh-CN`；必须精确等于 `zh-CN` 或 `en-US`，`fr-FR`、`en-us` 等大小写不符或白名单外的值返回参数错误。不做大小写折叠。
3. **切换语言不改名**：已置备的默认实体（组织、工作区、项目、默认 Agent/Team/Workflow）与已创建的 preset 实体保持原语言名称；语言切换只改变界面、后端消息、日期数字格式与之后**首次置备**的 preset/实体语言。切换语言后已存在的 preset 通过 `seed_key` 复用，不重复创建另一语言版本。
4. **游客一律 zh-CN**：登录页、注册页、错误页与未登录 API `message` 默认 zh-CN，不读 `Accept-Language`。注册页提供语言选择并即时切换表单语言；该选择只随注册请求体提交。已登录用户按 `users.locale` 渲染。
5. **偏好持久化**：切换语言调用偏好接口后整页刷新（或 Inertia reload），刷新与重新登录后保持；后端每请求从会话用户加载最新 `users.locale`，无需重登。

---

## 2. 阶段 1：默认种子名中文化（提交 1）

**目标**：新注册用户的默认实体名称与说明以中文呈现；不触碰哈希字段、不写数据迁移、不改 preset、不改前端。

**涉及模块**：`application/localization/`（新增纯 Go 种子字典，阶段 1 仅 zh-CN）、`application/identity/service.go`、`tests/feature/v14_first_run_workflow_test.go`。

**不可越界边界**：不改 `domain/` 与 `application/` 的框架/基础设施依赖（红线 1）；不改任何 `*_versions` 写入内容；不改 API 契约；不改数据库迁移；不引入前端依赖；不本地化 preset（阶段 2A 处理）。

### 2.1 变更清单

1. 新增 `application/localization/seed.go`（纯函数，零框架/基础设施依赖，可通过 `scripts/archcheck`）：返回默认置备文案——组织名后缀、工作区名、项目名/说明、智能体名/说明、团队名/说明、工作流名/说明。阶段 1 只提供 `zh-CN`，接口按 `locale` 设计以便阶段 2A 增加 `en-US`；不放在 `domain/i18n`（默认种子文案属于应用层展示内容，不是领域不变量）。
2. `application/identity/service.go`：`EnsureAutoProvision` 与 `defaultWorkflowSeed` 从字典取 name/description；阶段 1 默认 `zh-CN`。函数签名增加 `locale` 参数或由调用方传递，以不破坏现有调用点为准；`defaultWorkflowSeed` 同步用于新用户与登录回填（`service.go:127,240`）。
3. `tests/feature/v14_first_run_workflow_test.go:139`：回填断言由 `Default Research Flow` 改为 `默认调研流程`；补充新注册用户中文默认实体名的正向断言。
4. 文档联动：`PRD.md §L1/L2` 中默认实体名称表述、`CHANGELOG.md` Unreleased 条目。
5. 已知边界：阶段 1 尚未引入 `seed_key`，`EnsureDefaultWorkflowTemplate` 仍按 active 数量 + 同名查重（`adapters/orm/tenancy_repo.go:234`）。旧英文默认流程若被归档，登录会再插一条中文流程。该洞不在阶段 1 修；阶段 2A 按 §3.3 打上 `seed_key` 后不再插入。用户把该流程改过名时，阶段 2A 也认不出，仍可能再插一条。

### 2.2 中文文案建议

| 原值 | 中文 |
|---|---|
| `{user}'s Organization` | `{user}的组织` |
| `Default Workspace` | 默认工作区 |
| `Default Research Project` | 默认调研项目 |
| `Auto-provisioned project for zero-config Research and Quick Ask.` | 自动创建，用于零配置调研与快速提问。 |
| `Default Research Agent` | 默认调研智能体 |
| `Auto-provisioned default agent for Quick Ask and Research missions.` | 自动创建，用于快速提问和调研任务。 |
| `Default Research Team` | 默认调研团队 |
| `Auto-provisioned default team.` | 自动创建的默认团队。 |
| `Default Research Flow` | 默认调研流程 |
| `Auto-provisioned zero-config flow: planning -> research -> report -> human approval.` | 自动创建的零配置流程：规划 → 调研 → 报告 → 人工确认。 |

`planning` / `research` / `report` / `human_approval` 的**展示名**在阶段 2B 通过前端映射中文化，数据层 `stages_json` 不动。

### 2.3 验收标准与测试

- 新注册账号：侧栏、编排三页、工作区、顶栏组织名均显示中文默认名。
- `agent_versions` / `workflow_versions` 的 `payload_hash` 与改动前同构（仅主表 name/description 变化，版本表字段未变）。
- 正向测试：新用户默认实体名/说明为中文；回填流程生成中文默认流程。
- 负面/回归测试：既有 Append-Only 触发器与双快照哈希断言不回归；`scripts/archcheck` 0 违规；SQLite 全量 + PostgreSQL 双库矩阵全绿；`vue-tsc --noEmit`、`vp build` 通过（阶段 1 无前端改动，作为基线门禁）。

---

## 3. 阶段 2A：后端双语基础（提交 2）

**目标**：建立用户级 locale 与偏好接口、注册 locale、后端 `message` 国际化、完整 preset 本地化与稳定 `seed_key` 查重、Inertia 共享 prop 与根模板注入；不替换前端 UI 文案。

**涉及模块**：
- 迁移：`database/migrations/`（新增迁移文件并在 `database/migrations/migrations.go` 注册；`adapters/migration/` 仅保留触发器辅助，不放列迁移）
- 领域：`domain/tenancy/`（`User.Locale`、locale 白名单校验、`TenantContext.UserLocale`、仓储接口）、`domain/agent/`、`domain/team/`、`domain/workflow/`（`SeedKey` 字段）
- 应用：`application/localization/`（zh/en 种子 + preset 文案 + 后端消息字典）、`application/identity/`（注册 locale、偏好读写、种子生成）、`application/orchestrator/`（preset 完整本地化 + `seed_key` 查重）
- 适配器与组合根：`adapters/orm/tenancy_repo.go`（`userRow`/`UserRepository` 读写 locale + `UpdateLocale`）、`adapters/orm/agent_repo.go`、`adapters/orm/team_workflow_repo.go`（`seed_key` 读写与按 key 查询）、`adapters/inertia/`（偏好接口、注册字段、共享 props、错误信封本地化）、`models/user.go`（`Locale` 字段）、`bootstrap/app.go`（`share` 注入 locale 与根模板 ViewData）
- 测试与文档：`tests/feature/`、`PRD.md`、`DOMAIN-MODEL.md`、`ARCHITECTURE.md`、`CHANGELOG.md`

**不可越界边界**：不改 `/api/v1` 响应信封结构与错误码分段；不引入路由前缀；不为语言偏好新增独立服务或重型依赖；不改 `*_versions` 表结构与内容；不修改用户自建资源（`seed_key` 为 NULL 的资源不受影响）。

### 3.1 用户级偏好与 `users.locale`

1. 新增迁移 `2026_12_15_000170_add_user_locale.go`：`users` 表新增 `locale TEXT NOT NULL DEFAULT 'zh-CN'`，SQLite / PostgreSQL 双库兼容（参照 `2026_12_15_000160_add_project_status.go` 的方言分支），存量行由默认值回填。并在 `database/migrations/migrations.go` 的 `All` 注册。
2. `domain/tenancy`：`User` 增 `Locale string`；提供 locale 白名单（仅精确的 `zh-CN` / `en-US`）与默认值函数。先 trim：空或纯空白 → `zh-CN`；白名单外（含 `fr-FR` 与 `en-us` 这类大小写不符）→ 参数错误。不做大小写折叠。`UserRepository` 增 `UpdateLocale(ctx, userID, locale, updatedAt)`（或等价方法），只允许更新当前会话用户。`models.User` 增 `Locale`，认证每请求 `model.Find` 自动读到最新值；`adapters/inertia/handlers.go` 的 Register/Login 手工构造 `models.User` 时同步带上 `Locale`。
3. 用户级 API（挂在 `RequireAuthMiddleware`，不走租户中间件，遵循现有信封）：
   - `GET /api/v1/auth/me/preferences` → `data: { "locale": "zh-CN" }`（预留未来字段如 `timezone` 扩展，不在本期落库）
   - `PATCH /api/v1/auth/me/preferences`，body `{ "locale": "en-US" }`；校验白名单，非法值返回 `CodeInvalidParam` 对应错误（message 已本地化）；成功返回更新后的偏好。
   - `GET /api/v1/auth/me` 与 `AuthResult.user` 增加 `locale` 字段（契约同步写入 `ARCHITECTURE.md` / `DOMAIN-MODEL.md`）。
4. `adapters/inertia/handlers.go` 的 `pageProps` 注入 `locale`；`bootstrap/app.go` 的 `share` 为**所有 Inertia 页面**（含 `Auth/Login`、`Auth/Register`、`Error`）提供共享 prop `locale`；`resources/js/lib/types.ts` 的 `AppPageProps` 增加 `locale`（阶段 2B 消费）。

### 3.2 注册 locale

1. `application/identity.RegisterInput` 增加 `Locale string`；`Register` 按 §3.1 的 trim + 白名单处理 locale，写入 `tenancy.User.Locale` 与 `users.locale`，再调用 `EnsureAutoProvision(ctx, user)`；种子文案按 `user.Locale` 生成。
2. `POST /api/v1/auth/register` 请求体增加可选 `locale`；`adapters/inertia` 的 Register handler 解析并传递；错误 message 按请求 locale 本地化。注册页语言选择在阶段 2B 接入。
3. `EnsureAutoProvision` 回填路径（已有 bootstrap 用户）使用 `user.Locale` 生成默认工作流种子。
4. 登录返回与后续请求的 locale 均来自 `users.locale`；切换语言后重新登录保持。

### 3.3 种子与 preset 完整本地化 + 稳定 `seed_key`

1. `application/localization` 扩展 `zh-CN` / `en-US` 字典：
   - 默认置备实体文案（阶段 1 已有 zh-CN，补 en-US 与按 locale 选择）；
   - **全部 preset 元数据**：`TeamName`、`TeamDescription`、`WorkflowName`、`WorkflowDesc`、`AgentNote`、各角色 `Name`、生成的角色 `Description`（三个场景：research / content / development）。
   - `presetRole.Instructions` 与 `StageSpec.Name`（进入 `instructions` / `stages_json`）**不翻译**；阶段名展示由阶段 2B 前端映射。
2. 新增迁移 `2026_12_15_000180_add_seed_keys.go`（文件名序号按实际顺延，双库兼容）：
   - `agents`、`teams`、`workflow_templates` 各增可空列 `seed_key TEXT`；
   - 三者的部分唯一索引都是 `(organization_id, seed_key)`，条件 `seed_key IS NOT NULL`。Agent、Team、Workflow 都是组织级共享资产，全组织一份；`teams.workspace_id` 只表示创建时所在工作区，不进入唯一索引，查找也不按它过滤。用户自建资源保持 `NULL`；
   - 稳定键命名：默认工作流 `bootstrap:default_research_flow`；preset 使用 `preset:<scene>:team`、`preset:<scene>:workflow`、`preset:<scene>:agent:<role>`（如 `preset:research:agent:planner`）。
   - 迁移本身不回填。打键发生在下面的查找路径，只写 `seed_key`，不改名称、说明或状态。
3. 查重与打键是同一条规则（组织内，含已归档行）：
   - 已有该 `seed_key`：直接复用，不插入；
   - 否则在 `seed_key IS NULL` 的行里，找名称精确等于该键的系统已知名（英文原名，或阶段 1/2A 字典中的 zh-CN、en-US 名）。命中则把 `seed_key` 写到其中一行再复用：优先 `active`，同状态取 `id` 最小的一行。不改名；
   - 都没有才插入当前 locale 的新行，并写上 `seed_key`。名称正好等于系统已知名的用户自建行会被打键并复用，因为只能靠名字辨认。`workflow_templates` 的 `UNIQUE (organization_id, name)` 只在插入名已被另一条已打过键的行占用时冲突，此时返回明确错误，不改那一行的键；
   - 仅 `EnsureDefaultWorkflowTemplate` 多一步：前两步都未命中，且该组织已有任意 `active` 流程时 no-op，不注入默认流程。这一步不再挡住打键——已有的「Default Research Flow」或「默认调研流程」会先被打上键。preset 不使用这一步；
   - `agents` / `teams` 没有 `(organization_id, name)` 唯一约束。缺键又对不上已知名时会多插入一条，不会因为同名而失败。`ensurePresetTeam` 继续按组织列出后用 `seed_key` 复用，不按 `workspace_id` 过滤。
   - 置备时从可信 `TenantContext.UserLocale`（由中间件从当前用户填充，缺失/非法回退 `zh-CN`）取语言生成名称/说明；`instructions` 与 `stages_json` 仍使用现有英文常量。用户改过名的系统行不在已知名清单里，认不出；默认流程在「无 active 流程」时仍可能再插一条。
4. `DOMAIN-MODEL.md` 同步 `users.locale`、`agents/teams/workflow_templates.seed_key` 及唯一索引约定；`ARCHITECTURE.md` 同步 `TenantContext.UserLocale` 与 preset 置备口径。

### 3.4 后端 `message` 国际化

1. `application/localization` 提供后端消息字典（zh-CN / en-US）与 `Message(locale, key, args)`；键稳定、缺失时回退 `zh-CN`，再回退 key。`scripts/archcheck` 需保持 0 违规（纯 Go、零框架/驱动依赖）。
2. 所有 `/api/v1` 响应信封 `message`（成功、业务提示、错误）统一由服务端字典生成；`code`、HTTP 状态码、错误码分段、`request_id` 保持现有契约不变（`ARCHITECTURE.md §8.2/§8.3` 只补充“message 按 locale 本地化”说明）。
3. 错误传递改造：
   - `domain/application` 错误通过稳定的消息 key + 参数（typed error 或等价机制）表达，不再把裸英文 `err.Error()` 直接作为用户可见 `message`；
   - `adapters/inertia/envelope.go` 的 `Fail` / `MapDomainError` 统一翻译 key，并按 `MapDomainError` 的 sentinel 分支输出本地化通用消息；
   - `adapters/inertia/*.go` 中所有 `Fail(...)` 硬编码英文消息替换为消息 key（含 auth、tenancy、orchestrator、governance、agent_mission 等 handler）；`details` 中字段名/机器值不变；
   - 日志、审计、错误栈保留原始诊断信息（不得含明文密钥），不做用户面翻译；审计 action / 事件类型机器标识不翻译。
4. locale 解析优先级（不读 `Accept-Language`，与 `PRD.md` §10 第 7 条一致）：
   - 已认证请求：`users.locale`（会话用户最新值）；
   - 注册请求：body 中的 `locale` 按 §3.1 处理（trim 后空或纯空白 → `zh-CN`；精确白名单外 → 参数错误），合法值用于该次响应与置备；
   - 其他未登录请求：固定 `zh-CN`；
   - `PATCH /api/v1/auth/me/preferences` 成功响应使用更新后的 locale。
5. 前端后续直接展示 `json.message`（已是当前语言），不再需要按错误码硬编码英文/中文兜底；客户端字典保留通用网络错误文案。

### 3.5 Inertia 根模板与 `<html lang>`

1. `bootstrap/app.go` 的 `share(r)` 返回共享 prop `locale`（已登录取 `users.locale`，游客默认 `zh-CN`），覆盖 `Auth/Login`、`Auth/Register`、`Error` 等直出页面；`pageProps` 同步保留 `locale`。
2. 根模板 `resources/views/app.html`：`<html lang>` 与 `<title>` 通过 `inertia.ViewData(r, "locale", locale)` 写入 `Root.Data` 后渲染（模板使用 `{{.Data.locale}}` / `{{.Data.title}}`，带默认值 `zh-CN` 与本地化标题），不依赖客户端 props 首屏回填。`resources/views` 通过 `//go:embed` 嵌入二进制，修改模板需重新构建 Go 产物。
3. 前端在语言切换后同步 `document.documentElement.lang`（阶段 2B）。

### 3.6 验收标准与测试（阶段 2A）

- 正向：注册带 `locale: "en-US"` 的新用户，默认实体与 preset（首次使用）名称为英文；带 `zh-CN` 为中文；`GET/PATCH /api/v1/auth/me/preferences` 读写成功且跨请求/重新登录保持；API 错误在两种 locale 下返回对应语言 `message`，`code` 不变；同一组织切换语言后再次发起同一 preset 任务复用原 Team/Workflow/Agent（不重复创建）；`EnsureDefaultWorkflowTemplate` 按 `seed_key` 幂等回填。
- 负面/边界测试：`locale` 空串或纯空白变为 `zh-CN`；`fr-FR` 与 `en-us` 返回参数错误（不折叠大小写）；未登录访问偏好接口 401；用户 A 不能修改用户 B 的偏好（请求体伪造 `user_id` 被忽略/拒绝）；未登录接口 `message` 固定 zh-CN，请求头 `Accept-Language: en` 不改变语言；已归档且未改名的英文默认流程被打上 `bootstrap:default_research_flow` 后不再插入第二条；已改名的归档默认流程仍可能再插入；组织内已有其他 active 流程、且没有已知默认名时不注入默认流程；既有 Append-Only 触发器与哈希校验不回归；`users.locale` 与 `seed_key` 迁移在 SQLite 与 PostgreSQL 双库通过；`scripts/archcheck` 0 违规。
- 既有测试适配：`tests/feature/v13_development_sandbox_test.go:87,99` 依赖英文 preset 名 `Development Tester`，默认 zh-CN 用户置备后应改为中文断言或按 `seed_key` 断言；其余 preset 相关测试一并排查。
- 文档：`DOMAIN-MODEL.md`、`ARCHITECTURE.md`、`CHANGELOG.md` 同步完成。

---

## 4. 阶段 2B：前端双语界面与切换（提交 3）

**目标**：用户可在中/英之间切换，UI 全量文案按当前 locale 呈现；设置页提供语言区块；注册页提供语言选择。

**涉及模块**：`resources/js/lib/i18n/`（新增）、`resources/js/lib/types.ts`、`resources/js/lib/labels.ts`、`resources/js/pages/**`、`resources/js/components/**`、`resources/js/layouts/AppShell.vue`、`resources/js/composables/**`、`resources/js/pages/Settings/Index.vue`、`resources/js/pages/Auth/Register.vue`、`resources/js/pages/Auth/Login.vue`、`resources/js/pages/Error.vue`。

**不可越界边界**：不引入 `vue-i18n` 或其他重型依赖；不改 API 契约与后端字典职责；不翻译用户自建内容；不为语言切换引入路由前缀。

### 4.1 实现要点

1. 新增 `resources/js/lib/i18n/`：`zh-CN.ts`、`en-US.ts`、`index.ts`。轻量字典 + `t(key, params?)` + 响应式 `locale` 状态；**`en-US.ts` 为基准/默认字典与 key 源（语义化英文 key）**，`zh-CN.ts` 以 `Partial<Record<MessageKey, string>>` 扩展外围语言，缺失 key 回退 `en-US` 或 key；不引入 `vue-i18n`。初始化读取根模板 `<html lang>`，游客默认 `zh-CN`；切换时调用偏好接口并整页刷新（或 Inertia reload），刷新后更新 `document.documentElement.lang`。
2. 全量文案替换范围（实测 `resources/js` 含中文的 **25 个文件、约 626 行 / 447 条去重中文文案**，不是早期估计的约 80 处）：
   - 页面：`pages/**` 全部含文案页面（Home、Missions、Artifacts、Workspace、Projects、Orchestration、Settings、Auth、Error）；
   - 组件与布局：`components/MissionRunDetail.vue`、`NewMissionWizard.vue`、`ConfirmDialog.vue`、`ResourceCreateModal.vue`、`components/ui/AppModal.vue`、`layouts/AppShell.vue`；
   - 逻辑与标签：`composables/useTenant.ts`、`lib/labels.ts`；状态标签/阶段展示名在 `MissionRunDetail.vue`、`Missions/Index.vue`、`Missions/Show.vue`、`Projects/Show.vue` 重复定义，统一收口到字典/共享映射；`kindLabel`/`kindText` 并入 `t()`；
   - 日期/数字格式化统一按当前 locale：替换 `Repos.vue:66` 写死的 `'zh-CN'` 与 `Missions/Index.vue:80` 的默认 locale，提供共享 formatter。
3. 设置页新增「语言 / Language」区块（中文 / English），切换调用 `PATCH /api/v1/auth/me/preferences`，成功刷新页面，失败显示本地化错误；当前语言从共享 prop 读取。
4. 注册页新增语言选择（中文 / English），选择后切换表单文案并在注册请求中提交 `locale`；登录页/游客页初始默认 `zh-CN`（不做浏览器自动探测）。
5. 后端 `message` 已由服务端按 locale 返回，前端直接展示 `json.message`；客户端字典只保留通用兜底（网络异常、未知错误）与 UI 静态文案。

### 4.2 验收标准与测试

- 默认进入为简体中文；设置页切至 English 后，导航、页面标题、按钮、空态、状态/阶段筛选、`kind` 展示、Auth/Error 页全部为英文；刷新与重新登录后偏好保持；`<html lang>` 同步为 `en-US`。
- 注册页选择 English 注册的新用户：注册页与登录后 UI 为英文，自动置备默认实体与首次使用的 preset 为英文；选择中文注册为中文。
- 已登录用户切换语言：UI、后端错误 message、日期/数字格式切换；已置备实体名称不变（不重命名）；之后首次使用的新 preset 按新语言创建；再次切换回原语言不产生重复 preset。
- 用户自建内容不随语言切换改变。
- `vue-tsc --noEmit`、`vp build`、`scripts/archcheck` 0 违规、SQLite + PostgreSQL 双库测试全绿；前端新增关键文案/切换测试（至少覆盖字典 key 完整性类型检查与语言切换后的展示断言）。

---

## 5. 风险与注意事项

1. **哈希完整性**：任何对既有 Append-Only 版本行的修改都会破坏历史快照与证据链（红线 6）。本方案只改主表 name/description 与 UI/消息文案，不改 `agent_versions.instructions`、`workflow_versions.stages_json`；新种子产生新哈希不影响历史。表述上不再称“翻译新种子会破坏历史证据链”。
2. **Append-Only 红线**：`agent_versions`、`team_versions`、`workflow_versions` 只增不改；主表 name/description 与新增 `seed_key` 不在版本表，可安全写入（`seed_key` 仅置备时写入，不参与哈希）。
3. **稳定键查重**：Agent、Team、Workflow 的 `seed_key` 唯一索引都是 `(organization_id, seed_key)`。查找先按键，再按系统已知名打键（不改名），最后才插入。默认流程在两者都未命中且已有其他 active 流程时 no-op。迁移需双库兼容，并验证部分唯一索引在 SQLite / PostgreSQL 均允许多个 NULL。
4. **语言切换不改名**：产品语义已定，不提供批量重命名已有默认/preset 实体的能力；若未来需要，另立任务评估（需处理名称唯一约束、用户改名冲突与 preset 查重）。
5. **后端消息改造面**：`adapters/inertia` 多个 handler 存在硬编码英文 `Fail` 消息，需系统排查并全部 key 化；测试覆盖 zh/en 两语言，以及未登录固定 zh-CN（忽略 `Accept-Language`）；日志与审计不翻译且不得泄露密钥。
6. **文档漂移**：阶段 1/2A/2B 按 §6 同步 SSOT；本方案文档自身不成为新的权威来源。
7. **本地测试账号**：`ui-audit-2026@mosaic.dev` 的旧英文默认名会在下次置备时被打上 `seed_key`，名称保持英文。改过名的行不会被认领。验收仍用新注册账号覆盖中/英两种置备。
8. **根模板嵌入**：`resources/views` 通过 `//go:embed` 打包，修改 `app.html` 需重建 Go 产物；Inertia 局部访问不重渲染根模板，切换语言采用整页刷新确保 `<html lang>` 与首屏一致。

---

## 6. 文档联动清单

| 阶段 | 文档 | 内容 |
|---|---|---|
| 已批准（2026-12-15） | `PRD.md §10` 第 7 条 | carve out zh-CN / en-US 双语界面；保留其余不做项 |
| 已批准（2026-12-15） | `PRD.md §9` AC-21 | 双语范围、偏好归属、注册 locale、切换不改名、后端 message、preset 完整本地化验收 |
| 已批准（2026-12-15） | `ROADMAP.md §3.10` | V1.7 范围、三阶段依赖与边界 |
| 阶段 1 | `PRD.md §L1/L2`、`CHANGELOG.md` | 默认实体名称中文表述、Unreleased 条目 |
| 阶段 2A | `DOMAIN-MODEL.md` | `users.locale`、`agents/teams/workflow_templates.seed_key` 与唯一索引、User/偏好契约 |
| 阶段 2A | `ARCHITECTURE.md` | `GET/PATCH /api/v1/auth/me/preferences`、`/auth/me` locale 字段、信封 `message` 本地化、Inertia 共享 prop/根模板 ViewData、`TenantContext.UserLocale` |
| 阶段 2A/2B | `CHANGELOG.md` | Unreleased 对应条目；PRD 如产品表述变化同步 |
| 阶段 2B | `PRD.md`（如有表述变化） | 保持与 AC-21 一致 |

---

## 7. 提交计划

| 提交 | 内容 | 基线 |
|---|---|---|
| 1 | 阶段 1：默认种子名中文化（zh-CN，仅 bootstrap 默认实体）+ 测试断言更新 + PRD L1/L2/CHANGELOG | `main`（含 `acc40e2`） |
| 2 | 阶段 2A：`users.locale` + 用户级偏好接口 + 注册 locale + 后端 `message` 国际化 + preset 完整本地化 + `seed_key` 查重 + Inertia 注入 + 测试与 SSOT 文档 | 提交 1 |
| 3 | 阶段 2B：前端双语字典 + 全量 UI 文案 `t()` + 设置页语言切换 + 注册页语言选择 + 前端测试/构建门禁 | 提交 2 |

三次提交均在本地 `feat/i18n-zh-en` 分支上完成；是否推送远端 / 开 PR 另行确认。
