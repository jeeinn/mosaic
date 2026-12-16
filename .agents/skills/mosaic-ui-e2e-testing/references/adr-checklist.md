# ADR 一致性检查清单

## 使用方法（每个新分支先做这一步）

1. 先读本分支 SSOT diff（`ARCHITECTURE.md` / `DOMAIN-MODEL.md` / `PRD.md` / `ROADMAP.md`），从 diff 中提炼“决策 → 预期行为”行，追加到下方对应分支小节；不要直接照抄上一分支的清单。
2. 每行格式：决策 → 证据来源；证据必须可定位（用例 ID、Go 测试名或 `文件:行号`），“看起来一致”不算证据。
3. 展示类/偏好类契约（时区、i18n、状态文案）必须同时有：接口/字段证据 + **跨页面 UI 证据**；只验证已改造页面会漏掉旧页面旁路。
4. 负面用例同等重要：非法状态边、跨租户访问、Append-Only UPDATE/DELETE、非法参数/未登录、归档后引用拒绝都属于 ADR 合规的一部分，不是可选项。
5. 若仓库自带 feature 测试与 E2E 观测矛盾，先怀疑 E2E 时序/脚本（参见 `references/timing-pitfalls.md`），再用源码/feature 测试交叉确认。

## V1.8 契约核对（2026-12-16；`document_versions` / 上下文选择器 / 用户 `timezone`）

| 决策 | 证据来源（本轮已取证；修复 P1-1/P2-1 后需复验） |
|---|---|
| `documents.archived_at` 可空；`DELETE /api/v1/documents/{document}` 语义为归档 | 迁移 `000210`；`application/mission/service.go` `DeleteDocument`；E2E TC-05 |
| `document_versions`：`dvr_` 前缀、`UNIQUE(org,id)`、`UNIQUE(org,document_id,version_number)`、复合外键、SQLite/PG Append-Only 触发器 | 迁移 `000210`；dev SQLite 触发器=2；feature `TestV18DocumentVersionsAppendReadAndArchive` 验证 UPDATE/DELETE 被拒；E2E TC-01 |
| 新建资料与「交付物存成资料」写 version 1 | `service.go` `CreateDocument` / `integrity.go` `SaveArtifactAsDocument`；E2E TC-01/TC-12 |
| `PATCH` 修改资料在同一事务追加 version+1，旧版本不可变（标题/正文/SHA-256/创建者） | `service.go` `UpdateDocument`；E2E TC-02/TC-03 |
| 存量资料迁移回填 version 1，`created_by_user_id=''`，`content_sha256=SHA256(content)` | 迁移 `000210` 回填代码；dev 库只读抽查回填行（V1.8 实测 4 条） |
| 归档后列表/检索默认隐藏、不可再 PATCH/DELETE、不可作为新 `context_refs`；版本列表/详情仍可读（含归档资料）；冻结 Manifest 哈希不变 | E2E TC-05/TC-06/TC-07；feature `TestV18FrozenManifestSurvivesDocumentArchive` |
| `GET /api/v1/documents?include_archived=1` 显式返回归档资料并带 `archived_at`（默认仍排除、`q` 过滤仍生效、跨租户不泄露）；资料页/工作区「显示已归档」复选框可查看归档资料历史 | E2E TC-05/TC-08/TC-13；feature `TestV18ArchivedDocumentListScopedByTenant`；UI-R4/UI-R5 |
| 资料归档操作为 `Archive` 按钮 + `ConfirmDialog` 确认（标题含资料名、说明归档后果），取消不变更，确认后 toast `document_archived` 并隐藏；归档行保留 `History`、无 Edit/Archive | UI-R3/UI-R4；`Projects/Show.vue` `archiveDoc` 与 `ConfirmDialog` |
| 上下文选择器复用现有列表 API（不新增聚合端点）；文档 `q`、交付物 `q` 按名称或 `mission_title`；严格限定当前租户/项目且排除归档 | `routes/api.go`；`artifact ListByOrg`；E2E TC-08/TC-10/TC-13；UI 搜索/分组用例 |
| 「最近使用」为前端 localStorage 按项目记录（提交成功后写入）；按 `mission_title` 分组；Token 估算由前端计算并标注“估算”；`context_refs` 提交协议不变 | `NewMissionWizard.vue`；UI-09/11/13；E2E TC-11 |
| `users.timezone` 默认 `UTC`、IANA 校验（拒绝 `Local`、大小写敏感）、空白回退 `UTC`、`PATCH` 支持只改一个字段、仅修改会话用户、跨登出/登录保持 | 迁移 `000220`；`domain/tenancy/timezone.go`；`application/identity/service.go` `UpdatePreferences`；E2E TC-14~TC-21；feature `TestV18TimezonePreference` |
| `GET/PATCH /auth/me/preferences`、`/auth/me`、注册/登录返回 `timezone`；未登录 401；非法参数 `code=20001` | E2E TC-14~TC-18/TC-20 |
| Inertia 共享 prop `timezone`：游客/空值回退 `UTC`，登录用户取偏好 | `bootstrap/app.go`；`adapters/inertia/handlers.go` `pageProps`；E2E TC-19；游客 `/login` HTML `"timezone":"UTC"` |
| 服务端时间字段/存储/哈希保持 UTC；**所有前端日期展示统一按用户时区走 `formatDateTime`** | E2E TC-01 `created_at` 原始 `...Z`；`formatDateTime` 注入 `timeZone`；任务页/资料历史弹窗/项目工作台/成果库跨页面对照 UI-R1/UI-R2（2026-12-16 复测已修复原 raw `replace('T').slice(0,16)` 旁路） |
| 中文/英文双语字典 key 同步（`en-US.ts` 为基准、`zh-CN.ts` 补充） | `git diff` 双语 key 一致；UI 英文标签/弹窗/时区提示验收 |
| `/api/v1` 信封与错误码分段（`20001` 参数、`30001` 资源不存在、`401` 未登录） | E2E TC-03/TC-14 等响应 |
| 架构红线：域/应用零框架依赖、无 `Mission.mode`、租户隔离、Append-Only 不可绕过 | `go run ./scripts/archcheck`；diff 审查；跨租户与触发器负面用例 |

## 阶段暂停 / 修订 / 取消契约核对（2026-12-16，`feat/stage-pause-revise`）

事实源：`ARCHITECTURE.md` §4.3c 与 `DOMAIN-MODEL.md` §4.1a。

| 决策 | 证据来源 |
|---|---|
| `pause_after` 默认为 false；编辑器为新建阶段默认勾选 | E2E 默认用例（不传字段 → 自动完成）+ WorkflowNew/WorkflowEdit 的 UI 复选框检查 |
| 人工审批阶段永不使用 `pause_after` | 源码：`application/orchestrator/service.go` 的 `PauseAfter: st.PauseAfter && !requiresApproval`；UI：审批阶段隐藏复选框 |
| 停点含义是“阶段工作已完成”，而非状态翻转 | 源码：`ExecuteWorkItemStep` 仅在 succeeded 分支检查 `shouldPauseAfter` |
| Team stage 在 `synthesis` 暂停，而不是 lead dispatch；内部成员不暂停 | 单测：`application/orchestrator/pause_revise_test.go`（`shouldPauseAfter` 在 lead/member/synthesis 上的行为） |
| 暂停的 run 不释放下游；continue 后才释放 | E2E：暂停期间下游 work item 保持 `pending`；`/continue` 后完成 |
| 令牌在 `WaitFor` 前写入 `run_controls`；resume 从 DB 重新读取当前轮次 | 源码：`adapters/queue/workflow.go` 暂停代码块 + redo 后 E2E 轮次观测 |
| follow-up / redo 插入带 `round` 与 `supersedes_work_item_id` 的新 work item；旧项保持 succeeded | E2E：存在 round≥2 的行且旧行仍为 `succeeded` |
| 修订说明写入 Append-Only 的 `run_revisions`；Goal 与快照不被改动 | 迁移 `000200` + `recordRevision`；检查 Append-Only 触发器存在 |
| `redo` 每次 run 上限为 3 次 | E2E：第 4 次 `/revise action=redo` 返回 HTTP 409；feature 测试 `TestStagePauseRedoStopsAfterThree` |
| Cancel 作用于整个 run；取消暂停中的 run 会恢复令牌并取消 workflow | E2E cancel 用例 + 源码 `application/orchestrator/reliability.go`（`ResumeApproval(..., "cancelled")` + `Cancel`） |
| `paused` 计入“产物尚未封存” | 源码 `application/mission/integrity.go`：`sealDeferred` 包含 `RunPaused` |
| 新端点遵循 `/api/v1` 信封与错误码 | 检查 E2E 响应的 `code`/`message`；端点必须使用共享信封 |

## 每个分支结束后的沉淀规则

- 把本轮新发现、且下次测试仍适用的契约决策补进对应分支小节，并保留证据位置；
- 把容易踩的环境/脚本陷阱写进 `references/environment.md` 或 `references/timing-pitfalls.md`，不要只留在某次报告里；
- 通用规则（证据标准、跨页面核验、负面用例）只维护在本文件顶部，不在多个文件重复。
