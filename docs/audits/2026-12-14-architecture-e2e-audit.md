# Mosaic 架构审查 + 全链路 E2E 实测报告

> 日期：2026-12-14 · 审查对象：`X:/mosaic` @ `a84ae70`（main，工作区干净）
> 环境：Windows / Go 1.27.4 / Node 22.23.4 / Docker 29.8.2 / `gitea/gitea:1.22` / `postgres:16-alpine`
> 范围：SSOT 五文档一致性、分层与红线、跨库兼容、写回链路（V1.4-B）、真实 HTTP 端到端、Worker 恢复、双库运行时。

---

## 0. 结论摘要

代码质量与工程纪律整体处于高水准：编译/vet/archcheck/单元+集成测试（SQLite 全绿）、前端 `vue-tsc` + 构建、Append-Only 触发器、双快照哈希链、租户隔离都在实测中真实生效。**问题集中在「声明已闭环、实质未闭环」的三处**：

| 等级 | 问题 | 实证 |
|---|---|---|
| **P0-1** | **PostgreSQL 运行时不可用**：`sessions.user_id` 为 `bigint`，与 `usr_<ULID>` 文本主键冲突，注册/登录直接 500 | PG 运行时 `register` → `SQLSTATE 22P02`；改用 `SESSION_DRIVER=memory` 后同一套流程 20/20 通过，故障点唯一 |
| **P0-2** | **受控 push 可绕过人工审批**：`PushMissionBranch` 只校验 `CanWriteResources`，不校验审批状态 | live E2E 在 run `waiting_approval` 状态下成功推送 `ai/task-*` |
| **P1-3** | **写回内容为空**：Agent 产物 `change.patch` 未应用到克隆工作区，`--allow-empty` 掩盖了「推了个空提交」 | Gitea `compare/main...ai/task-*` → `files: []`、`commits: 1` |

另有 5 个 P1（凭据落盘、应用层穿透 providers、JSON 跨库表示漂移导致 PG 用例红、巡检同步阻塞）与 8 个 P2。**AC-13「SQLite + PostgreSQL 双库全绿」在当前 HEAD 不成立**：CI 的 PG 作业用 `SESSION_DRIVER=memory` + `WORKFLOW_STORE=memory`（见 `tests/tests.go`），恰好绕开了唯一会暴露 PG 运行时缺陷的两张表。

---

## 1. 审查方法

| 层次 | 手段 | 覆盖 |
|---|---|---|
| 文档一致性 | 通读 PRD / DOMAIN-MODEL / ARCHITECTURE / ROADMAP / AGENTS + CHANGELOG | SSOT 五份 + 变更记录 |
| 静态门禁 | `go build ./...`、`go vet ./...`、`go run ./scripts/archcheck`、`vue-tsc --noEmit`、`vp build` | 全仓 |
| 测试矩阵 | `go test ./...`（SQLite 全包）+ `MOSAIC_TEST_DATABASE_URL=postgres://…`（PG 16） | 25 个 feature + 6 个 domain/provider 包 |
| 真实 E2E | 起 Web + `queue:work`，跑 HTTP 全链路（SQLite 与 PG 各一轮） | Quick Ask / Research 5-Agent / 审批 / Artifact / 完整性 / 跨租户 / 埋点 |
| Git 写回 | 真实 Gitea 1.22（SSH :12222，HTTP :13000），产品自生成 Deploy Key | clone → probe → push → 分支存在性 |
| 故障注入 | 无 Worker 提交、Worker 强杀重启、直接 SQL 篡改 | 红线 9、队列恢复、Append-Only |

---

## 2. 架构与逻辑问题清单

### P0-1 PostgreSQL 运行时不可用（`sessions.user_id` 类型不兼容）

- **现象**：`DATABASE_URL=postgres://…` + `SESSION_DRIVER=database` 下 `POST /api/v1/auth/register` 返回 500：
  ```
  ERROR: invalid input syntax for type bigint: "usr_01M9SWKKP7SKEX0PXF0ZJD2CDJ" (SQLSTATE 22P02)
  SQL: insert into "sessions" (…,"user_id") values (…)
  ```
- **根因**：`database/migrations/0001_01_01_000001_create_sessions_table.go` 直接调用框架 `session.CreateTable(ctx)`；PG 下产出 `user_id bigint`（`\d sessions` 实测），而 `users.id` 是 `varchar(64)` 的 `usr_` ULID。SQLite 的类型亲和性吞掉了这个错误，PG 直接拒绝——正是 `DOMAIN-MODEL §7.2 禁令 7`「禁止依赖 SQLite 宽松类型亲和性」漏网的一处。
- **为什么 CI 没红**：`tests/tests.go` 强制 `SESSION_DRIVER=memory`、`WORKFLOW_STORE=memory`、`CACHE_STORE=memory`，测试从不触碰 `sessions` / `workflow` 持久表。PG 作业只证了 migration + 业务表，未证「PG 下能登录」。
- **影响**：`ARCHITECTURE §6.3/§9` 宣称「切 PG 后业务代码零重构、云端 SaaS 就绪」目前不成立；M5 的「SQLite → PG 迁移演练」也仅验证了数据搬迁，未验证搬迁后可服务。
- **建议**：新增迁移 `ALTER TABLE sessions`（PG：`ALTER COLUMN user_id TYPE text USING user_id::text`；SQLite：no-op）；PG 矩阵补一个走 `SESSION_DRIVER=database` 的登录冒烟；CI 增加 `PG runtime smoke` 作业。修复后 `workflow_*` / `jobs` 表也应做同类巡检（`jobs.id` 为自增 `bigint`，属框架表，需在文档中显式豁免或改造）。

### P0-2 受控 push 绕过 Human Gate

- **现象**：live E2E 中 run 状态为 `waiting_approval`，`POST /api/v1/mission-runs/{run}/vcs-push` 直接 200 并成功在 Gitea 建分支。
- **证据**：`application/orchestrator/service.go:1633` 的 `PushMissionBranch` 仅 `tc.Role.CanWriteResources()`，之后直接解析私钥 + `vcs.PushBranch`，全程未读取 `run.Status` 或 `approvals`。
- **影响**：违反 `ARCHITECTURE §5.3`「不可逆操作前置 Approval 人工闸门」与 `PRD §6.2` Human Gate 语义；prompt injection 或误操作可以「未审批先写远端」。
- **建议**：入参校验加前置条件：`run.Status ∈ {waiting_approval(仅当 is_final_gate 且 status=approved), completed}`；`ai/task-*` 若已存在则拒绝覆盖（当前 `checkout -B` + `push` 会强推同名分支，等价于覆盖远端分支）。

### P1-3 写回链路「通而无效」：推送空提交

- **现象**：`compare/main...ai/task-run_...` → `files: []`、`total_commits: 1`；分支仅一个 `--allow-empty` 提交。
- **根因**：`PushBranch`（`providers/vcs/ssh.go:202`）对克隆目录 `git add -A` 后 `commit --allow-empty`；但生产路径上 Agent 只产出 `change.patch` **Artifact**，从不写入克隆目录，故无内容可提交。
- **影响**：V1.4-B「ai/task-* 受控 push」在产品语义上尚未闭环，只是把管道打通了。同时 `add -A` 会把克隆目录里的**任何**文件（含 sandbox 产物、配置、意外落地文件）无差别提交，缺少路径白名单。
- **建议**：二选一——(a) push 前 `git apply --check` 再把已审批的 `change.patch` 应用到 primary clone（推荐，符合「审批的就是将被推送的内容」）；(b) 让 develop 阶段以可写模式克隆并直接在 clone 内作业。同时去掉默认 `--allow-empty`，空变更应显式报错。

### P1-4 HTTPS 只读 Token 明文落盘且无回收

- **现象**：`AuthenticatedHTTPSURL` 把 token 注入 clone URL 的 userinfo；git 会把该 URL 原样写进 `<clone>/.git/config`。实测（等价 clone）：
  ```
  [remote "origin"]
      url = http://x-access-token:<TOKEN>@127.0.0.1:13000/matea/mosaic-v14-e2e.git
  ```
- **放大因素**：`storage/clones/{ws}/{prj}/{run}/{repo}/` 是**持久**目录（`ensureProjectReposCloned`），而全仓没有任何 clones 清理策略（`grep RemoveAll` 只命中临时目录与失败重试）。token 因此长期驻留磁盘；同一 token 还以 argv 形式出现在 `git clone` 进程命令行，对同机进程可见。
- **对照**：SSH 路径是干净的（私钥写临时文件、`defer RemoveAll`、远端 URL 不含密钥）。
- **影响**：违反红线 5 的「零明文泄露」精神与 `PRD §5.3`「运行时解密 Token，不写入快照/Event」（虽未入快照，但入了更持久的磁盘）。
- **建议**：clone 后立即 `git -C dest remote set-url origin <credential-free-url>`；更优用 `-c http.extraHeader="Authorization: Basic …"`（不入 config）；补 clones TTL 清理 Job（按 `created_at` + 保留最近 N 次运行）。

### P1-5 应用层穿透 providers，Port 边界只做了一半

- **现象**（`application/` 对具体实现的直接依赖）：
  ```
  application/agent/service.go:14        "mosaic/providers/llm"
  application/governance/service.go:13   "mosaic/providers/webhook"
  application/orchestrator/reliability.go:16  "mosaic/providers/webhook"
  application/orchestrator/service.go:8,9,23  "os", "path/filepath", "mosaic/providers/vcs"
  application/tenancy/service.go:13      "mosaic/providers/vcs"
  ```
- **为何 archcheck 没拦**：`scripts/archcheck` 的黑名单只覆盖框架包、SQL 驱动和 `mosaic/adapters|bootstrap|routes|models|services`，**不覆盖 `mosaic/providers`**，也不禁止 `os`/`os/exec`。
- **影响**：`ARCHITECTURE §3.3` 退路架构要求「domain/application/runtime/providers 零改动，只替换 adapters/」——application 直接依赖 providers 具体函数，替换 provider 必须改应用层；`VCSProvider` 这只 Port 在 `application/ports` 里根本不存在（`ToolProvider` 同理）。直接后果：`go test` 输出中 **application 层全部 `[no test files]`**，应用层逻辑无法脱离基础设施单测。
- **建议**：在 `application/ports` 定义 `VCSProvider`（`Probe/Clone/Push`）、`WebhookDispatcher`、`ModelProviderFactory`，由 `adapters` 或 `providers` 实现并注入；`archcheck` 增加「application 禁止 import mosaic/providers」与「禁止 os/exec」两条规则。

### P1-6 跨库 JSON 列表示漂移（PG 用例已红）

- **现象**：`MOSAIC_TEST_DATABASE_URL=postgres://…` 跑 `tests/feature` → 1 红：
  `TestV13DevelopmentSandboxTestRun: expected sandbox.test.run in execution tool calls`
- **根因**：`tool_calls_json` 建列时用 `JSONType()`（PG=`jsonb`）。jsonb 回读是**规范化文本**（`"tool_name": "sandbox.test.run"`，冒号后带空格），SQLite 是 Go 原样 compact（`"tool_name":"sandbox.test.run"`）。测试用子串匹配断言 → PG 必然失败。
- **更大范围**：`events.payload_json`、`run_snapshots.plan_snapshot_json`、`team_versions.members_json`、`evidence_ledger.payload_json` 在 PG 也都是 jsonb（实测响应里 `plan_snapshot_json` 同样带空格）。**哈希链之所以仍 `verified=true`，是因为 `VerifyRunIntegrity` 会把文本重新 `json.Unmarshal` 再用 `CanonicalJSON` 归一化**——即「重算路径」安全，「字符串级消费路径」不安全。
- **影响**：任何未来对 DB 回读 JSON 文本做签名/比对/去重/幂等的逻辑都会跨库不一致；当前已导致 CI 双库矩阵实际为红（与 ROADMAP/CHANGELOG 的 AC-13 结论不符）。
- **建议**：短期修测试断言（先 `json.Unmarshal` 再比较，不匹配文本）；中期把「需要内容稳定的列」统一 `TEXT`（快照/证据/工具调用），jsonb 仅用于**纯查询**列；并在 `DOMAIN-MODEL §7` 增补「JSON 列不得作为字符串参与哈希/比对」的显式禁令。

### P1-7 完整性巡检在 HTTP 请求内同步全量执行

- **现象**：`POST /api/v1/integrity-checks` → `GovernanceHandlers.RunIntegrityInspection` → `Service.RunIntegrityInspection` 在请求协程内 `for { ListRunIDsBatch … verify(每个 run 重算哈希链 + 读盘算 SHA-256) … sleep }` 直到扫完整个组织。
- **偏差**：`ARCHITECTURE §7.2` 明确要求「**后台**只读巡检 Job」「单次巡检总时长上限可配」；实现既非后台、也无总时长上限，且 `handler` 默认 `sleepMS=0`（不传即**不限流**）。
- **影响**：违反红线 9（请求只做校验/建单/投递）；组织内 run 多时单请求可达分钟级，SQLite 下与写事务争锁。
- **建议**：改为投递 Job + `GET /integrity-checks/{id}` 轮询；`sleepMS` 默认 200；补 `max_duration`；仅结束时写汇总（现有逻辑已满足）。

### P2 级问题

| # | 问题 | 位置 | 说明 |
|---|---|---|---|
| P2-1 | 「Planner」是确定性线性链生成器 | `service.go:1820 buildDefaultDAGPlan` | 每节点只依赖前一个节点，永远生成链而非 DAG；Agent 兜底用 `idx % len(enabled)` 静默错配，无告警。AC-04 的 DAG 表达力仅由校验器保证，不由生成器体现 |
| P2-2 | 场景语义硬编码在编排器 | `service.go:1118` `switch strings.ToLower(wi.StageName)` | `report/writing/develop/test` 魔法字符串。V1.2 已允许用户自定义阶段名 → 重命名 `test` 后 Development 克隆与 `sandbox.test.run` **静默失效**。建议改为 `stage_role` 显式字段 |
| P2-3 | 事务外启动 workflow，失败留孤儿 run | `service.go:679,759` | `WithinTx` 提交后才 `workflows.Start`；失败则 `run=queued` 永久无人推进，无补偿/对账 Job |
| P2-4 | 状态迁移两次 CAS 非原子 | `service.go:854,857` / `1010` | 先 `Mission ready→running` 再 `Run queued→planning`；第二步失败时回滚是 best-effort，可留 `mission=running + run=queued` |
| P2-5 | PG 迁移需 `DB_MAX_CONNECTIONS>=2` | 实测 | 与 ADR 的「SQLite 写池 =1」直接冲突；单 `.env` 同时服务两库会踩坑，`ARCHITECTURE §6.4` 未记录 |
| P2-6 | 版本号漂移 | `GET /api/v1/system/info` → `0.2.0-m0`；`GET /api/v1/version` → 404 | CHANGELOG 已到 `0.3.0` + Unreleased(V1.4)；ADR-010 SP-5 曾以 `/api/version` 作为验证点 |
| P2-7 | 凭证接口无「最近使用」审计 | `deploy_credentials` | 只有 created/revoked 审计，无「某密钥何时被哪次 run 使用」的可追溯记录，排障与轮换依据不足 |
| P2-8 | Quick Ask 不产 Artifact | `application/mission` | 问答只存活在 `executions.output_text`，无法进入成果库/做 SHA-256 校验；PRD 未承诺，但与「可验证交付」定位有张力（设计确认项，非缺陷） |

---

## 3. E2E 实测记录

### 3.1 静态与测试矩阵

| 项 | 结果 |
|---|---|
| `go build ./...` / `go vet ./...` | ✅ 0 错误 |
| `go run ./scripts/archcheck` | ✅ 16 个包，0 违规（但见 P1-5 的覆盖盲区） |
| `go test ./...`（SQLite） | ✅ 全绿（feature 16.4s） |
| `go test ./tests/feature ./domain`（PostgreSQL 16） | ❌ 1 红 / 其余绿（P1-6） |
| `vue-tsc --noEmit` + `vp build` | ✅ 0 错 / 2.28s |

### 3.2 SQLite 活链路（Web + Worker + Mock Provider）

21 项断言 **20 通过**（唯一「失败」是 Quick Ask 无 artifact 的设计差异，见 P2-8）：

- 注册 → 自动置备（org/ws/project/team/agent 一次成型）
- Quick Ask：`queued → completed`，`team_id=NULL`，快照 `verified=true`
- Research 5-Agent：`planning → research → analysis → report → review` 严格按 `depends_on` 顺序执行，随后 `waiting_approval`
- 审批 `approved` → 末节点直达 `completed`（`waiting_approval → completed` 路径生效）
- Artifact `research-report.md` 1192B，下载内容 SHA-256 与 `content_sha256` **完全一致**
- `evidence_ledger`：seq 0(config_snapshot) → 1..5(execution_sealed) → 6(approval_decided) → 7(artifact_created)，链哈希连续
- 埋点：`mission_submit`×3、`mission_intent`×2（Quick Ask 按 PRD 不发 intent）、`artifact_view{action:download}` 落 `events`，均带 `req_` 前缀 `request_id`
- 跨租户（B 伪造 `X-Organization-ID: orgA`）：`/artifacts` 403、`/mission-runs/{run}` 403、`/artifacts/{id}/download` 404（不泄露存在性）
- 信封：`code/message/data/request_id` 齐全
- 篡改注入：`audit_logs` UPDATE、`evidence_ledger` DELETE、`run_snapshots` UPDATE、`sealed executions` UPDATE、`agent_versions` UPDATE —— **5/5 被触发器阻断**（`append_only_violation`）

### 3.3 PostgreSQL 活链路

- 默认配置（`SESSION_DRIVER=database`）：**注册即 500**（P0-1）
- `SESSION_DRIVER=memory` 隔离后：同一套 20 项断言 **全部通过**，含 5-Agent、审批、完整性 `verified=true`、Artifact SHA-256 一致、跨租户拒绝
- 结论：业务代码对 PG 基本兼容，**唯一阻塞点是框架 `sessions` 表类型**；JSONB 形态差异见 P1-6

### 3.4 Gitea 真实 SSH 写回

| 步骤 | 结果 |
|---|---|
| `TestGiteaSSHDeployKeyPushE2E`（feature test） | ✅ PASS 5.42s |
| live `scripts/live-e2e-v14-vcs-push.ps1`：产品自生成 Deploy Key → Gitea 登记 → clone → `probe` → `vcs-push` | ✅ PASS |
| 吊销后 `probe` 应失败 | ✅ 失败（预期） |
| Gitea 分支存在性 | ✅ `ai/task-run_...` 存在 |
| **分支内容** | ❌ `compare/main...branch` → `files: []`、`commits: 1`（P1-3） |
| **推送时机** | ❌ run 处于 `waiting_approval` 即允许推送（P0-2） |

> 补充：原 `v14_gitea_ssh_e2e_test.go` 的 push 证明使用的是**测试内新生成的密钥对**（注释自承「Decrypt private key via mosaic secret is not exposed」），产品自身的「密存 → 解密 → 使用」链路只被 API 表面覆盖，未被 push 覆盖。live ps1 脚本补上了这一段，建议把该脚本的能力回灌成 Go 测试（用 `MOSAIC_ALLOW_*` 风格网关），否则 CI 永远测不到真实写回。

### 3.5 隔离与恢复

| 场景 | 结果 |
|---|---|
| 红线 9：Worker 未启动时提交团队任务 | ✅ HTTP 立即 202，`run=queued`、`work_items=0`，无任何同步执行 |
| 启动 Worker 后队列恢复 | ✅ 1s 内完成 5 阶段 → `waiting_approval` |
| 强杀 Worker 命中执行中窗口 | ⚠️ 未命中（Mock Provider 单阶段 ~200ms，5 阶段 ~1s，杀进程前已跑完）。mid-stage 崩溃恢复由 `m4_reliability_governance_test`（双库绿）覆盖，建议后续加「慢速 Provider / 可注入延迟」做真实演练 |

---

## 4. 与 SSOT 的漂移（需要回写文档的地方）

| 文档 | 漂移点 |
|---|---|
| `ROADMAP.md` §1 进度注 | 写「阶段 B 实施中（闸门已开）」，但 B1/B2/B3 均未闭环：B3 无审批前置、无内容语义（P0-2/P1-3） |
| `ROADMAP.md` §4 / `PRD.md AC-13` | 「SQLite+PG 双库全绿」当前不成立（P1-6），且从未验证 PG 运行时（P0-1） |
| `ARCHITECTURE.md §6.3/§6.4` | 未记录 PG 迁移需 `DB_MAX_CONNECTIONS>=2`；未记录 `sessions` 等框架表需适配 ULID 文本主键 |
| `ARCHITECTURE.md §7.2` | 巡检「后台 Job + 总时长上限」在实现中缺失（P1-7），文档应标为未实现或补齐实现 |
| `ARCHITECTURE.md §3.2/§4.3` | `VCSProvider` 被列为四大 Provider 之一，但 `application/ports` 无此接口，且已发生反向依赖（P1-5） |
| `DOMAIN-MODEL.md §7` | 缺「JSON 列不得作为字符串参与哈希/比对」与「框架表（sessions/jobs/cache）豁免清单」两条 |

---

## 5. 下一步规划

### 阶段 1｜止损（1–2 天，先做，阻断后续所有 PG 相关结论）

| # | 动作 | 验收 |
|---|---|---|
| 1.1 | 新增迁移：`sessions.user_id` → `TEXT`（PG `USING user_id::text`，SQLite no-op） | PG + `SESSION_DRIVER=database` 可注册/登录/访问受保护接口 |
| 1.2 | CI 增加 `PG runtime smoke`：`SESSION_DRIVER=database` 跑「注册→建 provider→Quick Ask→读 run」 | 该作业绿；把 `tests/tests.go` 的 `SESSION_DRIVER` 改为可被 env 覆盖 |
| 1.3 | `PushMissionBranch` 增加审批前置校验 + 分支已存在拒绝 | run 非 `completed`/未审批时返回 403/409；重复 push 拒绝 |
| 1.4 | 修 `TestV13DevelopmentSandboxTestRun` 断言（先 `json.Unmarshal` 再比较） | 双库矩阵恢复全绿 |

### 阶段 2｜写回闭环实质化（3–5 天，V1.4-B 收口）

| # | 动作 | 验收 |
|---|---|---|
| 2.1 | push 前应用已审批的 `change.patch`（`git apply --check` → `apply`），移除默认 `--allow-empty` | `compare` 出现 `/change.patch` 对应文件；空变更返回明确错误 |
| 2.2 | `add -A` 收敛为路径白名单（仅 patch 触及文件） | 克隆目录中无关文件不入提交 |
| 2.3 | clone 后 `remote set-url` 去凭据（或改 `http.extraHeader`）；clones TTL 清理 Job | `.git/config` 无 token；`storage/clones` 有回收 |
| 2.4 | `push` 结果写 `events` + `audit_logs`（分支、commit、文件数） | 可从审计追溯「推了什么」 |

### 阶段 3｜结构收敛（P1-5/P1-7，1 周）

- `application/ports` 增 `VCSProvider` / `WebhookDispatcher`，`archcheck` 加「application 禁 import `mosaic/providers`、禁 `os/exec`」两条规则 → 目标：application 包出现首批单测。
- 巡检改 Job + 轮询；`sleepMS` 默认 200 + `max_duration` 上限。
- JSON 列策略落地（快照/证据类统一 `TEXT`；`DOMAIN-MODEL §7` 补禁令）。

### 阶段 4｜产品表达力（P2-1/P2-2，按需）

- Planner 产出真 DAG（分支/并行）+ Agent 分配失败显式报错；
- `stage_role` 显式字段替代 stage 名魔法字符串（`report/writing/develop/test`）；
- `Mission/Run` 状态推进合并为单事务或补偿 Job（P2-3/P2-4）。

### 建议的里程碑口径

修完阶段 1 + 2 再对外宣称「V1.4-B 完成」；阶段 3 完成前不建议宣称「PG 云端 saas 就绪」。

---

## 5.5 复核记录（2026-12-14 17:5x · 阶段 1 + 写回实质化落地后）

结论：**3 项真通、1 项未通、1 项仅代码级**。

| 项 | 声明 | 复核结果 | 证据 |
|---|---|---|---|
| P0-1 PG sessions | 迁移 000120 → TEXT | ✅ **通过** | `\d sessions` → `user_id text`；PG + `SESSION_DRIVER=database` 下 `register` 200、`/auth/me` 200、`sessions.user_id = usr_…` |
| P0-2 push 前置审批 | 仅 completed 可推 | ✅ **通过** | `waiting_approval` 时 `vcs-push` → **403**；审批后 `completed` → 200；重复推送 → 400 |
| P1-3 push 带内容 | apply change.patch、去 `--allow-empty` | ❌ **未通过** | 审批后推送返回 `20001 change.patch failed git apply --check`；远端无分支。见下方根因 |
| P1-4 token 不入 config | clone 后 `remote set-url` | ⚠️ **代码级通过，未 E2E 验证** | 逻辑正确，但 `_ = scrub.Run()` 吞掉失败；且本机无 HTTPS 仓库可跑，建议补一条单测 |
| P1-6 JSON 跨库断言 | 改 `json.Unmarshal` | ✅ **通过** | PG 矩阵 `ok mosaic/tests/feature 30.098s`；SQLite 全绿 |
| P1-7 lite | sleep 默认 200 | ✅ 已改（Job 化仍未做） | `quota_inspector.go` 默认 200ms；同步执行未变 |

### P1-3 根因（已定位到一行）

`providers/vcs/ssh.go` 的 `extractUnifiedDiff` 末尾用 `strings.TrimSpace(...)`，**把补丁最后一行的换行符一起削掉**。git 要求补丁末行必须以 `\n` 结束，否则直接判定补丁损坏：

```
$ git apply --check <提取后的补丁>
error: corrupt patch at …/mosaic-push-probe.patch:11
exit=128
$ printf '\n' >> <补丁> && git apply --check <补丁>
exit=0
$ git apply --index <补丁> && git status --short
A  mosaic_change_test.go          # 路径白名单符合设计：只暂存 patch 触及文件
```

即：**修复方案本身是对的（apply + --index + 白名单 + 去空提交），只差补丁末尾这一个换行**。

### 为什么「相关测试通过」没拦住

1. `TestGiteaSSHDeployKeyPushE2E` 在无 `GITEA_E2E_TOKEN` 时 `t.Skip` → CI 永远不跑；带令牌实跑**是红的**：
   `v14_gitea_ssh_e2e_test.go:77: ssh push: … change.patch failed git apply --check`。
   该用例内的内联补丁同样以 `\n` 结尾，被同一个 `TrimSpace` 削掉。
2. `scripts/live-e2e-v14-vcs-push.ps1` 新加的「push 必须先 403」断言在 **PowerShell 7 上自身崩溃**（`$resp.GetResponseStream()` 只存在于 .NET Framework 的 `HttpWebResponse`，PS7 的 `HttpResponseMessage` 没有该方法），4xx 分支直接抛 `InvalidOperation` → 断言无法执行。
3. 错误信息被丢弃：`if err := run("apply","--check",…); err != nil { return fmt.Errorf("%w: change.patch failed git apply --check", …) }` 未携带 git stderr，线上只能看到「失败」而看不到「为什么」。

### 建议修复 diff（未落地，待确认）

```go
// providers/vcs/ssh.go — extractUnifiedDiff 末尾补换行
out = strings.TrimSpace(out)
if out == "" {
    return ""
}
return out + "\n"   // git apply 要求补丁以换行结尾

// 两个 apply 分支改为携带 git stderr，便于排障
if o, err := runOut("apply", "--check", patchPath); err != nil {
    return fmt.Errorf("%w: change.patch failed git apply --check: %s",
        shared.ErrInvalidArgument, RedactSecrets(strings.TrimSpace(string(o)), ""))
}
```

配套建议（补齐「测不到」）：

- 新增**无网络**单测 `TestChangePatchAppliesCleanly`：临时 `git init` 仓库 + `extractUnifiedDiff` 输出 + `git apply --check`，即可在 CI 兜住本类缺陷（不依赖 Gitea）。
- `TestExtractUnifiedDiff` 增加 `strings.HasSuffix(got, "\n")` 断言。
- `live-e2e-v14-vcs-push.ps1` 的 `Invoke-Api` 兼容 PS7：对 `HttpResponseMessage` 用 `$resp.Content.ReadAsStringAsync().GetAwaiter().GetResult()`。
- 把 Gitea 写回用例改为 CI 内 `services: gitea/gitea:1.22` + 自动建 token，避免长期 `t.Skip` 造成的「假绿」。

---

## 5.6 复核记录（2026-12-14 18:0x · P1-3 修复后）

**P1-3 已真通**（此前我的 `compare` 断言属误判）：

| 检查 | 结果 |
|---|---|
| `waiting_approval` → `vcs-push` | 403 ✅ |
| 审批 → `completed` → `vcs-push` | 200，分支 `ai/task-run_…` ✅ |
| 远端分支文件 | `GET /repos/…/raw/{branch}/mosaic_change_test.go` → **200**，内容 = 补丁内容 ✅ |
| 提交元数据 | `cf4d92d` parent = `72d17d0`(main)，files=`[mosaic_change_test.go]`，+5 ✅ |
| 二次 push | 409 ✅ |

> **Gitea 陷阱（更正我上一轮的验证方式）**：`GET /compare/main...{branch}` 在该版本返回 `total_commits=1` 但 `files: []`，与 `/git/commits/{sha}` 的 files 矛盾。**验证写回必须用 raw/contents 或 commit files，不能用 compare.files**。

测试：`TestChangePatchAppliesCleanly`、`TestExtractUnifiedDiff` PASS；SQLite 全量绿；`gofmt -l` 仍报 `providers/vcs/ssh.go`、`providers/vcs/ssh_test.go`（CRLF/格式，建议加 gofmt 门禁）。

---

## 5.7 WebUI 体验审查（2026-12-14 18:0x · 真实浏览器 CDP 实测）

环境：`go run . migrate` → `npm run dev`（server + queue + vite），Edge 真实交互，新建账号走完 首登 → Quick Ask → 团队任务 → 审批 → 成果预览。

### P0 · 阻断首登主路径

| # | 现象 | 证据 | 建议 |
|---|---|---|---|
| U-1 | **新用户没有默认 Workflow，向导主路径死锁** | 向导弹层显示「工作流：暂无工作流。去编排配置工作流」；DB 实查新 org：`workspaces=1, projects=1, agents=1, teams=1, **workflow_templates=0**, model_providers=0`；编排 → Workflows 亦为「暂无 Workflow」 | Auto-Provision 增建 1 个默认 Research Workflow（planning/research/report + human_approval），或在空态给「一键创建标准模板」 |
| U-2 | **无默认 Model Provider，Quick Ask 静默走 Mock** | 首页写「零前置配置，直连默认单 Agent」，产出为英文模板「Configured with built-in Mock ModelProvider…」 | 首登给出模型选择引导（或显式标注「当前 Mock」徽章），避免用户误判系统不可用 |

### P1 · 状态与语义矛盾（直接影响信任）

| # | 现象 | 证据 |
|---|---|---|
| U-3 | **同页状态自相矛盾**：顶部信息区「状态：queued / waiting_approval」不随状态徽章刷新 | Quick Ask 页：`状态：queued` + 徽章 `completed`；团队任务页：`状态：waiting_approval` + 徽章 `completed`（UI 批准后）。根因：header 用首屏 SSR props，卡片用 polling |
| U-4 | **非 Development 任务也显示「推送 ai/task 分支」** | Quick Ask 页与 Research 评审页均出现该按钮；点击必 403，用户只会看到失败 |
| U-5 | **Artifact 预览不渲染 Markdown** | 预览容器为 `<pre>`：`## 2. 核心维度对比`、`\| 维度 \| 轻量方案 \|…` 表格原样裸露；与 PRD §4.4「Markdown 渲染」不符 |
| U-6 | 「SHA-256 通过 (4)」含义不明 | `(4)` = 已校验条目数，但 UI 无解释；与旁边的 `waiting_approval` 徽章同权重排列 |
| U-7 | **内部 ID 直接暴露** | `Workflow: wfv_…` `Team: tmv_…` `Agent: ["agv_…"]`；成果回执直接贴整段 JSON（artifact_id/content_sha256/size_bytes）；首页 `Request: req_…` |
| U-8 | 中英混杂 | 审批理由 `Human approval required at stage "human_approval"`；状态徽章 `waiting_approval/completed` 与中文界面混排 |

### P2 · 信息架构与可用性

| # | 现象 | 建议 |
|---|---|---|
| U-9 | 审批区在报告正文**上方**，用户被要求在看不到内容时做决定 | 正文在上、审批操作吸底；提供「预览报告」入口在审批卡内 |
| U-10 | 「取消执行」（红）与「批准/驳回」并列，主次不分 | 危险操作收进「更多」菜单，或加二次确认 |
| U-11 | 任务列表标题单元格 title/goal 重复；「任务状态」与「执行状态」两列常同值 | 合并为一列「进度」，hover 展示执行细节 |
| U-12 | 首屏大片空白、无「三步上手」引导 | 加一条引导：① 输入目标 ② 选项目/流程 ③ 下载报告 |
| U-13 | Settings 缺「测试连接」；「设为默认」与「保存提供商」语义不清 | 增加连通性测试与保存后的显式成功回执 |
| U-14 | 顶栏组织/工作区下拉对新用户无意义（各 1 项） | 单租户时折叠为纯文本 |
| U-15 | 侧栏「编排 ▸」与左上「«」风格不一致；折叠/展开交互不统一 | 统一图标体系 |
| U-16 | Workflows 空态只说「添加配置阶段」，未说明「阶段需绑定执行者」 | 空态给模板与字段说明 |

### DX（开发流程）

| # | 现象 | 建议 |
|---|---|---|
| D-1 | 单独 `go run .` 打开页面**纯白无提示**（HTML 注入 `localhost:5173`，vite 未起则全部资源 404） | 非 dev 环境回退 `public/build` manifest；dev 下探测 5173 不可达时在页面/日志给出明确提示 |
| D-2 | `gofmt -l` 报 2 个文件（CRLF） | CI 加 `gofmt -l` 门禁 + `.gitattributes` 统一 LF |

> 说明：本轮 UI 走查严格按项目标准流程（先 `migrate`，再 `npm run dev`）。D-1 是我先前用 `go run .` 单进程组合时踩到的，正好证明该缺陷真实存在且对新人易踩。

---

## 5.8 落地记录（2026-12-14 19:0x）

按审计结论逐项落地，每批独立提交（本地，未 push）：

| 提交 | 覆盖项 |
|---|---|
| `2fb34ca` fix(db) | P0-1：PG `sessions.user_id → TEXT` + `TestSessionDatabaseDriverSmoke` + CI PG smoke |
| `88d513c` fix(vcs) | P0-2 / P1-3 / P1-4 / P1-7-lite：审批门禁、apply change.patch、token 不入 config、巡检默认 200ms |
| `c0359dc` docs | 审计报告 + SSOT 漂移回写 + `.gitignore` |
| `cbdac6a` feat(ui) | U-1..U-8 + D-2：默认工作流置备、Mock 提示、状态同步、Markdown 渲染、审批区下移、中文标签、gofmt 门禁 |
| `e14b183` fix(identity) | 回填唯一约束修复 + `TestV14WorkflowBackfillOnLogin` |

### 关键实现与实测

- **U-1 默认工作流**：`application/identity` 新增 `defaultWorkflowSeed`（planning → research → report → human_approval，阶段钉死默认 Agent），随 `InsertBootstrapBundle` 落库；存量组织经 `EnsureDefaultWorkflowTemplate` 幂等回填（失败写 `tenancy.workflow_backfill_failed` 审计）。浏览器实测：新账号向导出现「Default Research Flow」，提交后 3 阶段执行 → `waiting_approval` → 批准 → `completed`。
- **U-2 Mock 提示**：首页新增黄色提示条 + 「去设置接入模型」链接；Mock 输出改为中文并明确「示例回答，仅用于验证流程」。
- **U-3 状态一致性**：`MissionRunDetail` 通过 `emit('status')` 上抛轮询状态，页头改为 `liveStatus` 优先。实测审批后页头与徽章同时变为「已完成 completed」。
- **U-4 推送按钮**：仅当存在 `code_patch` 产物时出现（Research 页不再显示）。
- **U-5 Markdown 渲染**：新增 `MarkdownView`（markdown-it，`html:false` + 外链 `noopener`），用于产物预览与执行输出。实测报告渲染出 5 个 `<h2>` 与 1 个表格。
- **U-6/U-7/U-8**：完整性徽章改为「完整性校验通过 · N 条证据」；快照 ID 收进「技术详情」折叠并以可读形式呈现；状态/阶段/审批理由全部中文化。
- **U-9**：审批卡移到交付成果与预览之后，并提示「请先核对上方产出」。
- **U-11**：任务列表合并为单一「进度」列（中文徽章），标题不再与 goal 重复。
- **U-12**：首屏新增「三步产出第一份可验证成果」引导（仅无任务时显示）。
- **D-2**：`.gitattributes`（`eol=lf`）+ `gofmt -w`（12 个文件，纯对齐）+ CI gofmt 门禁。

回归：`go build` / `go vet` / `gofmt` 干净；SQLite 全绿；PostgreSQL 16 `tests/feature` 全绿；`vue-tsc` 0 错；`vp build` 通过。

### 仍未做（按优先级 · 2026-12-14 20:5x 更新）

0. ~~`VCSProvider` Port 抽离 + archcheck 扩展（P1-5）~~ **已落地，见 §5.9**。
1. ~~完整性巡检 Job 化 + `max_duration`（P1-7 完整版）~~ **已落地，见 §5.10**。
2. ~~`storage/clones` TTL 清理 Job（P1-4 配套）~~ **已落地，见 §5.11**。
3. ~~`stage_role` 显式字段（P2-2）~~ **已落地，见 §5.12**；**`Planner` 真 DAG（P2-1）仍待做** —— 现可基于稳定 role + 显式 `depends_on` 推进。
4. ~~U-10（取消执行降级）、U-13（设置页测试连接）、U-14（单租户收起下拉）~~ **已落地，见 §5.12**。
5. 浏览器截图在长轮询页面多次 `Page.captureScreenshot` 超时 —— 本轮以 DOM 断言替代；若需视觉回归建议接入 Playwright 截图用例。
6. U-15（侧栏图标体系统一）、U-16（Workflows 空态说明）等 P2 长尾 UI 项未排期。

---

## 5.9 P1-5 落地记录（2026-12-14 19:4x · V1.5-S1/S2）

**先契约后实现**：`ARCHITECTURE.md §3.2` 收紧禁令、新增 §3.4「外部系统 Port」、§4.3 标注 `VCSProvider` 的 Port 位置、补 **ADR-012**；`ROADMAP.md §3.8` 立 V1.5 四项任务与验收口径。契约提交 `5ec2759`，实现随后。

### 交付

| 项 | 内容 |
|---|---|
| `domain/vcs.RepoProvider` | `IsSSHURL` / `NormalizeSSHURL` / `NormalizeHTTPSURL` / `HostPort` / `GenerateDeployKey` / `Probe` / `CloneSSH` / `CloneHTTPS` / `IsCloned` / `Push` / `RunDir` / `RepoDir` / `MarkPrimary` |
| `domain/agent.ModelCatalog` | `ListModels`（→ `ModelCatalogEntry`） |
| `domain/governance.WebhookSender` | `ValidatePublicURL` / `Dispatch` |
| 实现与装配 | `providers/vcs.Provider`、`providers/llm.Catalog`、`providers/webhook.Sender`；`services/services.go` 注入 `WithRepoProvider` / `WithModelCatalog` / `WithWebhookSender` |
| 应用层改造 | orchestrator 与 tenancy 全面改用 Port；`os.Stat + filepath.Join(dest,".git")` 收敛为 `IsCloned`；克隆目录布局改由 `RunDir/RepoDir/MarkPrimary` 提供；`MOSAIC_ALLOW_PRIVATE_WEBHOOK` 下沉到 provider 内部 |
| 门禁 | `scripts/archcheck` 对 `application/**` 新增禁止 `mosaic/providers`、`os/exec`、`path/filepath`（`os` 保留用于 env），并补 `TestCheckImportsRejectsProviderAndInfraDepsInApplication` |
| 单测 | `application/tenancy/ports_test.go`：5 个无基础设施用例（缺 Port 快速失败、非法 SSH URL 不落库、Port 归一化结果落库、HTTPS 不需要 SSH 鉴权、无凭据不发起 probe） |

### 验证

- `go run ./scripts/archcheck` → `OK: checked 17 packages … zero forbidden imports`（新增 `domain/vcs` 后由 16 → 17）。
- `grep -rn "mosaic/providers" application/` → 空；`application/` 中 `os/exec`、`path/filepath` 清零。
- `go build` / `go vet` / `gofmt -l` 干净；`application/tenancy` 从 `[no test files]` 变为有测试通过。
- SQLite 全量绿；**PostgreSQL 16 `tests/feature` 强制重跑绿（17.4s，`-count=1`）**。

### 说明

- `providers/vcs` 仍保留包级函数供 provider 自身单测使用（§3.4「过渡约定」），但 `application/` 已无包级调用。
- 剩余 S3（巡检 Job 化）/ S4（clones GC）在 `ROADMAP §3.8` 待做。

---

## 5.10 P1-7 巡检 Job 化落地（2026-12-14 20:0x · V1.5-S3）

**契约先行**（提交 `026a920`）：`ARCHITECTURE §7.2` 由「目标形态为后台 Job，当前仍同步」改为完整异步契约；`ROADMAP §3.8` 记录 S3 任务与验收。

### 交付

| 项 | 内容 |
|---|---|
| 接口 | `POST /api/v1/integrity-checks` → `202 {check_id,status}`；新增 `GET /api/v1/integrity-checks/{id}` 轮询；保留列表接口 |
| 状态机 | `queued → running → completed｜tampered｜failed｜aborted`（`aborted` = `max_duration_ms` 触顶，已检查量保留） |
| 上限 | `max_duration_ms` 默认 300000，硬上限 1800000；`batch_size` ≤ 50；`sleep_ms` 默认 200 |
| Job | `mosaic.integrity_inspection`（`adapters/queue/integrity_job.go`），Tries=2 / Timeout=35m；重投递按 `scan_cursor` 续扫，终态短路 |
| 落库 | `SaveCheckRun` 改为 `ON CONFLICT(id) DO UPDATE`，每批写进度；迁移 `000130` 增 `max_duration_ms`、`scan_cursor`、`(organization_id,status)` 索引 |
| Port | `ports.IntegrityInspectionJobFactory`（application 不依赖 queue 包） |
| UI | 设置页「完整性巡检」改为投递 + 轮询，展示「已检查 N 条」与状态中文标签 |

### 验证

- 测试（sync 队列）：`TestV15IntegrityInspectionEnqueuesJob`（202 + `check_id` + 轮询终态 + 计数自洽）、`TestV15IntegrityInspectionAbortsAtMaxDuration`（`max_duration_ms=1` → `aborted`）、`TestV15IntegrityInspectionUnknownCheck`（未知 id → 404）。
- 旧断言迁移：M4「AC-07 巡检」与 M5「Demo A 第 7 步」由 `201 + 同步报告` 改为 `202 + 轮询`。
- **实测真异步**（database queue + Worker，非 sync）：POST → `202 queued`；t=1s `running, checked=2, cursor=run_…`；t=2s `completed, checked=3`。请求内零扫描。
- SQLite 全量绿；**PG16 `tests/feature -count=1` 17.9s 绿**；`archcheck` 0 违规；`vue-tsc` 0 错；生产构建通过。

### 备注

- `aborted` 在超大组织是预期行为（保留部分结果 + 审计 `integrity.inspection_aborted`），后续可按 `scan_cursor` 续跑。
- 跨租户隔离由 `FindCheckRun` 的 `organization_id` 条件保证；feature 层因单会话限制改为「未知 id → 404」用例。

---

## 5.11 P1-4 配套：克隆目录回收落地（2026-12-14 20:3x · V1.5-S4）

**契约先行**（提交 `8d336b3`）：`ARCHITECTURE §7.3` 新增「只读克隆目录回收 Job」，明确四条删除判定、`dry_run`、审计字段与 `vcs.CloneReclaimer` Port；`ROADMAP §3.8` 记录 S4 契约与五项验收。

### 交付

| 项 | 内容 |
|---|---|
| Port | `domain/vcs.CloneReclaimer`（`ScanClones` / `RemoveClone`） |
| 实现 | `providers/vcs.Reclaimer`：严格按 `<root>/<ws>/<prj>/<run>` 三级扫描，跳过符号链接与多余层级；`RemoveClone` 二次校验路径深度 / `..` / 中间层符号链接 |
| 策略 | `planCloneGC` **纯函数**：租户 workspace 白名单 → 每 project 按 mtime 保留最近 `keep_per_project` → 仅终态（completed/failed/cancelled）→ mtime 早于 `retention_hours` |
| 接口 | `POST /api/v1/maintenance/clone-gc` → `202 {dispatched, dry_run, retention_hours, keep_per_project}`；参数越界自动 clamp（默认 168h / 20，上限 2160h / 200） |
| Job | `mosaic.clone_gc`（`jobs.All` 已登记，`Tries=1`、`Timeout=10m`），payload 只带原语 |
| 审计 | `clones.reclaimed`（scanned/eligible/deleted/kept_active/kept_recent/kept_foreign/skipped/bytes_freed）；单目录失败记 `clones.reclaim_failed` 并继续 |

### 验证

- 单测：`planCloneGC` 五例（活跃永不删、最新 N 保留、保留期内不删、未知 run 跳过、他租户目录不碰）+ 参数 clamp；`Reclaimer` 六例（三级扫描、文件/多余层级忽略、符号链接跳过、4 类非法路径拒绝、合法删除、符号链接中间层拒绝）。符号链接用例在 Windows 无权限时 `t.Skip`，CI Linux 生效。
- 真机双向验证（database queue + Worker）：
  1. 过期终态目录被删，等待审批目录保留；`scanned=11, kept_foreign=9` → 租户白名单生效，未误碰他人目录。
  2. 反向排列（活跃 run 设为最旧）：`kept_active=1, deleted=0` → 状态保护独立生效，不依赖 keep-N。
- SQLite 全量绿；**PG16 `tests/feature -count=1` 34.0s 绿**；`archcheck` 0 违规；`go vet` 干净。

### 备注

- `storage/clones` 下仍有少量旧版两级布局（`<prj>/<run>`）残留，扫描器按设计**只认三级**，故不会成为删除候选 —— 属安全默认，可手工清理。
- 未接入 cron：当前为按需触发，后续可在部署层加定时（`worker` 侧无调度器）。

---

## 5.12 P2-2 / UI 收尾落地（2026-12-14 20:5x）

**契约先行**（提交 `600979d` + 表格修复 `e84d6f1`）：`DOMAIN-MODEL §4.1a` 定义 8 类 `stage_role` 语义、`ARCHITECTURE §4.3a` 定义分派契约、`ROADMAP §3.8` P2 表列验收口径；实现 `691925a` 随后。UI 三项沿用 §5.7 的审计发现，不另立契约。

### 交付

| 项 | 内容 |
|---|---|
| P2-2 领域 | `StageSpec.stage_role`（`planning/research/report/writing/develop/test/review/other`）+ `ResolveStageRole` / `IsValidStageRole` / `IsApprovalStage`；Human Gate 改认 `requires_approval` |
| P2-2 贯通 | `stages_json → PlanNode.role → work_items.stage_role → 执行器分派`；pre-preset、Auto-Provision、WorkflowEdit、types.ts 同步 |
| P2-2 迁移 | `000140` 增 `work_items.stage_role`（`NOT NULL DEFAULT ''`）并从 `stage_name` 回填历史行；空 role 走 `ResolveStageRole` 兼容回退 |
| U-10 | `MissionRunDetail.vue`「取消执行」由红色实心按钮降级为弱化虚线下划线文本；点击先弹 `ConfirmDialog`（取消→保留执行、确认→`POST /cancel`） |
| U-13 | `Settings/Index.vue` 每个模型提供商新增「测试连接」，调用 `/model-providers/{id}/models`，回显「连接正常 · 可用模型 N 个」或失败原因，含 loading 禁用 |
| U-14 | `AppShell.vue` 单组织 / 单工作区时把下拉折叠为纯文本（仅桌面端 `sm:inline` 显示） |

### 验证

- 单测 / 集成：`domain/workflow/stage_role_test.go`、`application/orchestrator/plan_role_test.go`、`tests/feature/v15_stage_role_test.go`（改名不改行为、历史回填、空 role 回退）。
- 门禁：`gofmt -l` 空；`go build ./...` / `go vet ./...` 干净；`go run ./scripts/archcheck` → `OK: checked 17 packages, zero forbidden imports`。
- 双库：`go test ./...` 全绿（SQLite feature 13.99s）；**PG16 `tests/feature -count=1` 20.74s 绿**。
- 前端：`vue-tsc --noEmit` 0 错；`vp build` 1.59s 通过。
- 真机 CDP DOM 断言（dev 栈 Web 8000 + Vite 5173）：
  1. U-14：单租户 header `select` 数 = 0，组织 / 工作区降级为可见静态文本。
  2. U-13：点击「测试连接」→ `GET /models` 200 → 显示「连接正常 · 可用模型 2 个」，按钮恢复。
  3. U-10：活跃 run 下按钮 class 为弱化样式；点击仅弹确认框且**不发** `cancel` 请求；「取消」关闭弹窗且 run 保持 running；「确认」才发出 `POST /api/v1/mission-runs/{run}/cancel`。

### 备注（部署提示）

- 本轮真机验证发现：dev 本地 `storage/mosaic.sqlite` 若**未跑 `000140` 迁移**，`GET /api/v1/mission-runs/{run}` 会因 `SELECT stage_role` 缺列而 500（页面卡在「加载任务详情…」）。补跑 `go run . migrate` 后列与回填齐全、接口恢复 200。**升级到含 P2-2 的版本必须先执行迁移**，此为部署步骤而非代码缺陷。
- 验证过程中临时改动的 dev 库 run 状态已恢复为 `completed`；工作区仅含预期的 3 个 UI 文件与 2 个文档改动。
- P2-1 前置已就绪：`stage_role` 稳定，可直接基于 role + 显式 `depends_on` 构造真 DAG。

---

## 6. 项目档案（过期）

> **过期**。下面两段卡片停在 P2-2 / S1–S4 / UI 收尾之前，债务清单已不准。当前状态以 **§5.12** 为准；排期以 `ROADMAP.md` 为准。U-15、U-16 与 Playwright 截图已列入 ROADMAP §3.8「未排期」，不在本节跟踪。

## 6.1 当日档案原文（保留，勿当现状）

```
📋 项目档案
- 项目名称与定位：Mosaic — 通用 AI Collaboration Platform（个人开发者/小团队，自部署优先）
- 平台选型：Web（Go 1.27 + Laravel Go v0.3.0 + Inertia + Vue 3 + TS）
- 技术栈：SQLite(WAL,FK,busy_timeout=5000,写池=1) / PostgreSQL 16（目标库）/ 本地 Artifact 存储 / Database Queue & Durable Workflow
- 当前阶段：Phase 3 上线发布（V1.4 阶段 B 写回闭环收口中；阶段 1 止损已复核通过，P1-3 待一行修复）
- 已完成产出：V1.0(M0–M5) + V1.1 + V1.2 + V1.3 + V1.4-C 全部落地；阶段 1 止损（P0-1/P0-2/P1-4/P1-6/P1-7-lite）+ 文档回写
- 技术债务：P1-3 补丁尾换行（阻塞写回）、P1-5 providers 穿透、P1-7 Job 化、clones TTL、Planner 真 DAG / stage_role
- 下一步计划：修 P1-3 一行 + 补无网络 apply 单测（0.5 天）→ 复验真实写回（含 Gitea 内容比对）→ 阶段 3 结构收敛
```

```
📊 阶段复盘卡（审查 → 修复）
- 本阶段完成度：100%（审查 + 双库 + 真实写回 E2E 全部执行）
- 阻塞问题：PG 运行时不可用；push 前置审批缺失；push 内容为空
- 下阶段计划：阶段 1 四项止损，验收标准见 §5
```

---

## 附录：本次 E2E 环境与复现命令

```bash
# 基础设施
docker start gitea-e2e                                            # SSH :12222 / HTTP :13000
docker run -d --name mosaic-pg-e2e -e POSTGRES_PASSWORD=postgres \
  -p 15432:5432 postgres:16-alpine

# 双库测试
go test ./...
MOSAIC_TEST_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:15432/mosaic_test?sslmode=disable" \
  go test ./tests/feature/...

# PG 运行时（注意 DB_MAX_CONNECTIONS>=2，否则 migrate 拒绝）
DATABASE_URL="postgres://postgres:postgres@127.0.0.1:15432/mosaic_runtime?sslmode=disable" \
  DB_MAX_CONNECTIONS=4 go run . migrate
DATABASE_URL="…" DB_MAX_CONNECTIONS=8 go run . &                    # Web
DATABASE_URL="…" DB_MAX_CONNECTIONS=8 go run . queue:work --concurrency=1 --sleep=1 &

# 真实写回
$env:GITEA_E2E_TOKEN='<gitea token>'; pwsh scripts/live-e2e-v14-vcs-push.ps1
docker exec -u git gitea-e2e gitea admin user generate-access-token \
  --username matea --token-name e2e --scopes all --raw
```
