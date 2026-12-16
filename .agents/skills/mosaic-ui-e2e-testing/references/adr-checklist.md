# ADR 一致性检查清单

事实源：`ARCHITECTURE.md` §4.3c 与 `DOMAIN-MODEL.md` §4.1a（阶段暂停 / 修订 / 取消决策，日期 2026-12-16）。针对任何新分支，先阅读 SSOT diff，再据此调整本清单。

每行格式：决策 → 证据来源。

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

## 通用 ADR 核验规则

- 在报告中引用精确证据（用例 ID、测试名或 `file:line`）。“看起来一致”不算证据。
- 负面用例同等重要：非法状态边、跨租户访问、Append-Only UPDATE/DELETE 与校验拒绝都属于 ADR 合规的一部分，不是可选项。
- 若仓库自带 feature 测试与 E2E 观测矛盾，先怀疑 E2E 时序/脚本（参见 `references/timing-pitfalls.md`）。
