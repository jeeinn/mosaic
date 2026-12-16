# Mosaic — Coding Agent 开发规范（AGENTS.md）

> 文档版本：v0.2（可执行基线）  
> 适用对象：在 `mosaic` 仓库中协作的所有 Coding Agent 与人类开发者。  
> 核心原则：**Coding Agent 负责高质量实现与验证，严禁擅自更改已冻结的产品边界、领域不变式与架构决策。**

---

## 1. 权威文档索引与单一事实源（SSOT）纪律

修改任何需求、模型、架构或排期前，必须先查阅对应唯一事实源，**严禁在多份文档中复制粘贴相同规则**：

| 文档 | 唯一负责范围（SSOT） | 触发同步更新的场景 |
|---|---|---|
| `PRD.md` | 产品目标、L0–L3 上手、Quick Ask、向导/preset 场景能力、Demo A/B/C、AC 矩阵、埋点语义、不做清单 | 调整用户路径、验收条件或版本范围时 |
| `DOMAIN-MODEL.md` | 实体与 ID 前缀、禁增 `Mission.mode`、`Event` vs `AuditLog`、状态迁移矩阵与 CAS、双快照/Append-Only/SHA-256、SQLite↔PG 跨库规范、凭据白名单 DTO | 新增/修改表结构、状态边、哈希规范或 DTO 契约时 |
| `ARCHITECTURE.md` | 模块边界、四大 Port+Adapter、退路架构、Agent Runtime & 四类 Provider、Orchestrator、API 约定（`/api/v1`）、部署拓扑、ADR-001~011 | 变更模块依赖、接口信封/错误码、运行参数或新增 ADR 时 |
| `ROADMAP.md` | Pre-M0 Spike 闸门、M0→M5 阶段排期、M2.5 垂直切片、双库 CI 接入节点、测试矩阵 | 里程碑验收变更、Spike 结论落地或排期调整时 |
| `AGENTS.md`（本文件） | 开发红线、开工流程、CI 静态门禁、Agent Skills 索引、任务单模板与提交自检 | 新增架构红线或工程流程约束时 |

> `MOSAIC-DESIGN.md` 为 v0.1 历史初稿，仅供参考背景；当其与上述五份 v0.2 权威文档冲突时，**一律以上述五份文档为准**。

---

## Skills（按需加载 `.agents/skills/`）

处理对应领域任务时加载 `.agents/skills/` 下的相关 Skill。项目架构红线与 SSOT 文档（本文件 §3 及第 1 节五份权威文档）始终优先于 Skill 中的通用脚手架示例；官方脚手架 Skill 恢复自 `laravel/go@v0.3.0`：

- `writing-laravel-go-apps` — 定位版本匹配的框架文档、应用结构、资源 Handler、Action 函数与 Go 风格。
- `database-and-models` — Models、查询、关系、forward-only 迁移、schema builder 与 factories。
- `validation-and-input` — 类型化请求体（`r.Validate`）、查询结构体（`r.Query`）、`validation.For` 规则与自定义规则。
- `auth-and-authorization` — Session/请求认证、`models.CurrentUser`、`auth.Ability` 策略与权限检查。
- `queues-and-workflows` — 队列任务、durable workflows、事件、监听器与定时任务。
- `testing-laravel-go-apps` — 编写 feature 测试、数据库/工厂/seeder 准备、子系统 fake 与直接测试任务及定时逻辑。
- `inertia-frontend` — 构建 Inertia v3 + React + TypeScript 页面、表单、shared props 与 Vite Plus 资产（Mosaic 前端实际为 Vue 3，按项目现有栈实现）。
- `upgrading-laravel-go` — 升级 `go.laravel.com` 到最新版本并按模块内 `docs/upgrade.md` 应用变更；触发退路条件时遵守 `ROADMAP.md §2` 与 `ARCHITECTURE.md §3.3` 止损条款。
- `mosaic-ui-e2e-testing` — Mosaic 分支 E2E / UI / ADR 一致性测试流程与报告规范（见 §2.4）。

---

## 2. 开工强制流程（禁止跳步）

1. **Pre-M0 闸门优先**：在 `ADR-010`（Laravel Go 技术 Spike 结论）签字落盘前，禁止编写正式业务模块代码。
2. **先验框架真实 API，不凭记忆写代码**：
   - 使用固定版本的 Laravel Go 官方脚手架初始化项目（`laravel new mosaic --go`）；
   - 先阅读生成的目录结构、官方生成的指引与项目 Skills，阅读当前版本官方文档；
   - **禁止**把 PHP Laravel 或旧版本 Go 框架的习惯直接套用到当前项目。
3. **每次开工前读齐上下文**：读完当前任务所属里程碑（`ROADMAP.md`）、涉及实体与状态边（`DOMAIN-MODEL.md`）以及接口规范（`ARCHITECTURE.md`）后再动手。
4. **测试任务走专用 Skill**：执行分支测试 / UI 点击 / 流程与 ADR 一致性核验 / 输出测试报告时，先加载项目 Skill `mosaic-ui-e2e-testing`（`.agents/skills/`，遵循 Laravel Go 脚手架约定），按其流程 migrate → 常驻服务 → 自动化 → E2E → UI → ADR 核对执行；报告只写入 `docs/audits/`，遵守 §6 禁膨胀。该 Skill 的操作细节不入本文件。

---

## 3. 十大不可违背的架构红线（CI 与 Review 硬门禁）

任何代码提交若触犯以下任一条，**必须直接拒绝并返工**：

1. **红线 1 — 领域与应用层零框架依赖**  
   `domain/**` 与 `application/**` 严禁 `import` 任何 Laravel Go 框架包、Web 路由包或具体 SQL 驱动。一切框架能力必须经由 `adapters/{orm,migration,queue,inertia}` 四个 Port+Adapter 访问（由 CI `go list` 脚本强制检查）。

2. **红线 2 — 严禁新增 `Mission.mode` 字段**  
   禁止在数据库表、领域实体或 DTO 中添加 `Mission.mode`。任务形态必须通过 `team_id`（`NULL` 表示单 Agent/无团队绑定）+ `project.kind` + 关联 `project_repos` 数量表达（见 `DOMAIN-MODEL.md §4.1`）。

3. **红线 3 — 状态流转双闸门（显式矩阵 + 存储层 CAS）**  
   禁止在 HTTP Handler 中直接修改实体 `status`。所有状态变更必须经过领域层显式迁移表校验，并在 Repository 使用 `UPDATE ... WHERE organization_id = ? AND id = ? AND status = ?` 且校验 `rows_affected == 1`（见 `DOMAIN-MODEL.md §5`）。

4. **红线 4 — 多租户零信任隔离**  
   禁止接收客户端传入的 `organization_id` 作为归属依据；所有业务查询/更新/文件下载/队列任务消费必须经由可信 `TenantContext` 校验 `organization_id`。

5. **红线 5 — 凭据响应强制白名单 DTO，零明文泄露**  
   禁止直接序列化 `Secret` 或 `ModelProvider` 数据库模型返回前端；必须使用显式白名单 DTO（仅含 `secret_id`、掩码预览、状态等，见 `DOMAIN-MODEL.md §4.4`）；严禁在日志、错误栈、Event 或快照中打印任何明文密钥。

6. **红线 6 — Append-Only 与 SHA-256 不可绕过**  
   禁止为 `agent_versions`、`team_versions`、`workflow_versions`、`run_snapshots`、`evidence_ledger`、`audit_logs` 编写任何 `UPDATE` 或 `DELETE` 业务代码；迁移必须附带数据库级 Append-Only 触发器；哈希计算必须使用 Canonical JSON（见 `DOMAIN-MODEL.md §6`）。

7. **红线 7 — 跨库兼容十条禁令**  
   严禁使用 SQLite 独有语法、`SELECT FOR UPDATE`、数据库原生 `ENUM`、浮点数存费用、数据库自增 ID 或依赖 SQLite 宽松类型转换（完整十条见 `DOMAIN-MODEL.md §7.2`）。

8. **红线 8 — `Event` 与 `AuditLog` 不混用**  
   系统流转与产品埋点（`mission_intent`、`mission_submit`、`artifact_view`）写入 `events` 表；安全/权限/凭据/审批敏感记录写入 `audit_logs` 表；两者均必须携带 `request_id`。

9. **红线 9 — 请求与执行严格隔离**  
   禁止在 HTTP / Inertia Handler 中同步运行 Agent Loop 或长耗时工具；Web 请求仅负责校验、建单与投递异步执行。

10. **红线 10 — 严守 MVP 不做清单**  
    未经明确批准，禁止顺手实现或引入：自动 PR / 自动 rebase、Redis、Kafka、向量数据库、可视化 Workflow 拖拽编辑器、支付计费系统。**V1.4-B 允许**：产品生成仓级/工作区级 **SSH Deploy Key**（`deploy_credentials`，私钥仅密存于 `secrets`）；`project_repos` 以 SSH URL 登记；受控 `git push` **仅**约定分支前缀（如 `ai/task-*`），禁止 `--force`。仍禁止任意分支写入与自动开 PR。禁止把私钥/Token 明文写入快照、Event、日志或错误栈。历史 HTTPS 只读 Token（`project_repos.secret_id`）可暂存兼容。V1.1 Content/Development 能力已交付，不在此禁令内。

---

## 4. 标准开发任务单（Task Spec）格式

向 Coding Agent 下发或拆解开发任务时，任务描述应包含以下 7 要素：

```markdown
### Task: <简明任务名>
- **所属里程碑**：M0 / M1 / M2 / M2.5 / M3 / M4 / M5（对照 ROADMAP.md）
- **目标**：本次要交付的具体能力（1–2 句话）
- **涉及模块**：仅列出允许改动的目录/包
- **不可越界边界**：明确禁止修改的模块、表或架构约束
- **验收标准**：可量化验证的行为及对应 AC 编号（如 AC-01、AC-06）
- **必须补充的测试**：正向测试 + 负面测试（非法状态边 / 跨租户拒绝 / 无权限工具 / CAS 冲突等）
- **文档联动**：是否需更新 5 份权威文档中的某一份（若无需更新请写“无”）
```

---

## 5. 代码提交与验证自检清单

Coding Agent 在宣告任一任务完成前，必须逐项自检并通过本地/CI 测试：

- [ ] **架构门禁**：`domain/` 与 `application/` 无任何框架包 import；未绕过 Port+Adapter。
- [ ] **租户隔离**：所有新增查询与更新均带 `organization_id` 条件，已补跨租户越权负面测试。
- [ ] **状态机**：所有状态变更均走领域迁移矩阵 + 存储层 CAS，已补非法迁移边负面测试与并发 CAS 测试。
- [ ] **安全与脱敏**：凭据接口已走白名单 DTO，日志无明文密钥，`/api/v1` 响应符合 `{code, message, data, request_id}` 信封与错误码分段。
- [ ] **快照与不可变**：涉及版本/证据/审计的表已附带 SQLite（及 M3+ PostgreSQL）Append-Only 触发器，Canonical JSON 哈希确定性已单测。
- [ ] **幂等与并发**：首登置备、外部副作用与关键写接口已考虑并发幂等；SQLite 模式下无长事务阻塞写入（巡检已限流）。
- [ ] **跨库兼容**：未引入 `DOMAIN-MODEL.md §7.2` 禁止的任何方言 SQL；M3 起 SQLite + PostgreSQL 双库测试全绿。
- [ ] **单一事实源**：若改动了接口、表或边界，已同步更新对应唯一权威文档，未制造文档漂移。

---

## 6. 明确禁止的 Coding Agent 反模式

- **禁止过度抽象**：不为只有单一实现的小工具提前造多层 Factory/Registry/泛型框架。
- **禁止静默修改 ADR**：发现框架或技术障碍时，必须停下汇报并提出 ADR 修订建议（特别是触发 ADR-010 退路条件时），不得偷偷换型。
- **禁止吞错与假通过**：禁止用空 `catch`/忽略 `rows_affected`/跳过失败用例来凑绿灯。
- **禁止无限制膨胀文档**：严禁为每个子模块新建零散 Markdown 文档，一切权威说明归入现有五份文档与 `ADR`。
- **禁止破坏既有变更**：不擅自回滚或重写范围外的现有模块代码。
