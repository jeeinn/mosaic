# 阶段暂停 / 修订 / 终止分支 — 测试用例与实测报告

> 日期：2026-12-16 · 测试对象：`X:/mosaic` @ `75460fb`（分支 `feat/stage-pause-revise`，相对 `main` 领先 1 个提交）
> 环境：Windows / Go 1.27.4 / Node 22.23.4 / Edge CDP / SQLite（本地 dev 库）
> 服务：`go run . migrate` → server `:8000` + queue worker（concurrency=1）+ Vite `:5173`
> 变更范围：28 文件、+1106/-108（- 领域实体/状态机、Durable Workflow、API、前端组件、迁移、测试）

---

## 0. 结论摘要

本轮分支的新特性**功能正确、与 ADR 决策一致**。**自动化与 E2E 共 34 项断言全部通过，无功能性缺陷**。Go 全量测试（含 2 个新增 stage_pause feature 测试）通过、前端 `vue-tsc` 通过、真实浏览器 UI 点击链路全部通过。

发现 **1 个 P2 可用性问题**（暂停面板中多轮工单同名、缺少轮次标识）与 **1 条测试脚本层面的时序陷阱**（非产品缺陷，已在报告中澄清并修正，供后续回归借鉴）。无 P0/P1 阻塞项，可进入下一轮修复/合入流程。

| 等级 | 问题 | 类型 | 状态 |
|---|---|---|---|
| **P2-1** | 暂停面板多轮工单同名（如两个 `draft` 均显示"已完成"），用户无法区分轮次 | UI 可用性 | 待修复 |
| **NOTE-1** | E2E 脚本在 `POST /revise` 后立即读 `pause_work_item_id` 会读到旧值（worker 异步） | 测试方法 | 已修正（加状态稳定等待） |

---

## 1. 分支主要改动（审查基线）

| 层面 | 改动 | 对应 ADR |
|---|---|---|
| 领域实体 | `WorkItem` 增 `pause_after`/`round`/`supersedes_work_item_id`；新增 `RunControl`、`RunRevision` | DOMAIN-MODEL §4.1a |
| 状态机 | 停点 `running→paused`、继续 `paused→running`；`paused` 纳入产物未封存判定 | DOMAIN-MODEL §4.1a |
| 工作流 | `MultiAgentMissionWorkflow` 在停点写令牌后 `WaitFor`，恢复后从库重读当前轮工单 | ARCHITECTURE §4.3c |
| 应用逻辑 | `pause_revise.go`：停点判定、轮次插入、redo≤3、追踪取最新未取代工单 | ARCHITECTURE §4.3c |
| API | 新增 `POST /mission-runs/{run}/continue`、`/revise` | ARCHITECTURE §4.2 |
| 前端 | `MissionRunDetail.vue` 暂停面板（继续/追问/重做/取消）；编辑器新阶段默认勾选 pause_after，审批阶段隐藏 | ARCHITECTURE §4.3c |
| 迁移 | `000200`：work_items 加 3 列；新建 `run_controls`、`run_revisions`（Append-Only 触发器） | DOMAIN-MODEL §6 |

---

## 2. 测试用例矩阵与执行结果

### 2.1 静态与自动化测试

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| AUT-01 | `go run . migrate` | 迁移成功，`000200` 应用 | ✅ PASS |
| AUT-02 | `go test ./...` 全量 | 全绿，无失败包 | ✅ PASS（34 包 ok） |
| AUT-03 | `go test ./tests/feature -run TestStagePause -v` | 两个用例通过 | ✅ PASS（`TestStagePauseThenContinue` 0.09s、`TestStagePauseRedoStopsAfterThree` 0.10s） |
| AUT-04 | `npx vue-tsc --noEmit` | 无类型错误 | ✅ PASS（exit 0） |
| AUT-05 | `go build .` | 编译成功 | ✅ PASS |

### 2.2 E2E 逻辑测试（真实 HTTP + queue worker）

来源：`scripts/test-stage-pause-e2e.ps1`（本轮新增，可复用回归）。**最终 16/16 PASS**。

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| TC-01 | `pause_after=true` 阶段完成后 | run 进入 `paused`，`pause_work_item_id` 非空，下游 `finish` 保持 `pending` | ✅ PASS |
| TC-02 | `POST /continue` | 接口 200；run 推进至 `completed` | ✅ PASS |
| TC-03 | 缺省 `pause_after`（不传字段） | 自动继续，run 直接 `completed`（不暂停） | ✅ PASS（ADR 默认值一致） |
| TC-04 | `POST /revise action=followup` | 接口 200；新建 round≥2 且 `supersedes_work_item_id` 指向旧工单；旧工单保持 `succeeded` | ✅ PASS |
| TC-05 | `POST /revise action=redo` 连续 4 次 | 前 3 次 200，各生成新轮次；第 4 次 409 | ✅ PASS（修正时序后） |
| TC-06 | 空修订说明（空白字符串） | 400 拒绝 | ✅ PASS |
| TC-07 | 暂停中 `POST /cancel` | 接口 200；run 变为 `cancelled`，无挂起 | ✅ PASS |

> TC-05 诊断证据（修正时序后逐轮观测）：
> ```
> iter1: pauseWI→…SN  wis=[draft:r1:succeeded, draft#r2:r2:succeeded]
> iter2: pauseWI→…BH  wis=[…, draft#r2#r3:r3:succeeded]
> iter3: pauseWI→…G32 wis=[…, draft#r2#r3#r4:r4:succeeded]
> iter4: HTTP 409  （redo 上限 3 生效）
> ```
> 轮次后缀逐轮叠加（`node_key` 加 `#rN`），旧工单不回退，与 ARCHITECTURE §4.3c 完全一致。

### 2.3 UI 点击测试（Edge 真实浏览器）

通过浏览器 CDP 完成：注册 → 编排 → 工作流编辑器 → 新建工作流 → 任务详情暂停/继续/追问/取消全流程。

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| UI-01 | 新建工作流默认三个阶段 | planning/execution 非审批阶段的"这一阶段做完后暂停"默认勾选 | ✅ PASS |
| UI-02 | 人工审批阶段 | 不显示 pause_after 复选框 | ✅ PASS（ADR：审批阶段不使用） |
| UI-03 | 点击"加阶段" | 新增阶段 pause_after 默认勾选 | ✅ PASS |
| UI-04 | 暂停任务状态展示 | 显示"已暂停"（人类可读，非裸状态） | ✅ PASS |
| UI-05 | 暂停提示文案 | 显示"可以继续、补充说明，或终止整次运行" | ✅ PASS |
| UI-06 | 暂停面板控件 | 继续 / 追加一句 / 从这里重做 / 取消执行 + 修订输入框齐全 | ✅ PASS |
| UI-07 | 暂停时进度条 | draft 已完成、finish"待就绪"（下游未解锁） | ✅ PASS |
| UI-08 | 派生任务入口 | "基于此任务继续"存在 | ✅ PASS |
| UI-09 | 点击"继续" | 状态→已完成；暂停面板消失；进度 2/2；证据 2→3 | ✅ PASS |
| UI-10 | 空说明点击"追加一句" | 不推进，仍暂停（前端校验） | ✅ PASS |
| UI-11 | 填写说明点击"追加一句" | 执行步骤 2→3，新工单携带新说明执行 | ✅ PASS（另见 P2-1） |
| UI-12 | 点击"取消执行" | 弹出确认对话框 + 风险提示 | ✅ PASS |
| UI-13 | 确认取消 | 状态→已取消，"继续"按钮消失 | ✅ PASS |

### 2.4 ADR 一致性专项核对

| ADR 条款（ARCHITECTURE §4.3c / DOMAIN-MODEL §4.1a） | 核对方式 | 结论 |
|---|---|---|
| `pause_after` 缺省 false、编辑器新阶段默认勾选 | E2E TC-03 + UI-01/03 | ✅ 一致 |
| 审批阶段不使用 pause_after | 代码 `PauseAfter: st.PauseAfter && !requiresApproval`（service.go:432）+ UI-02 | ✅ 一致 |
| 停点看工单做完（单智能体）而非状态刚变 succeeded | 代码 `ExecuteWorkItemStep` 在成功分支判停（service.go:1484） | ✅ 一致 |
| 团队停点在 synthesis 收尾、内部工单不暂停 | 单测 `pause_revise_test.go`（leader/member 不暂停、synthesis 暂停）| ✅ 一致 |
| 暂停不解锁下游、继续后解锁 | E2E TC-01 + UI-07/09 | ✅ 一致 |
| 令牌写在 run_controls 后再 WaitFor；恢复后重读当前轮 | 代码 workflow.go:119-140 + E2E TC-05 轮次观测 | ✅ 一致 |
| 追问/重做新建工单带 round + supersedes，旧工单不回退 | E2E TC-04 + TC-05 诊断 | ✅ 一致 |
| 修订写 Append-Only `run_revisions`，不改 Goal/快照 | 迁移 `000200` 建 Append-Only 触发器 + 代码 `recordRevision` | ✅ 一致 |
| `redo` 每次运行最多 3 条 | E2E TC-05（第 4 次 409）+ feature 测试 | ✅ 一致 |
| 取消作用整次运行、暂停中取消需 Resume 令牌并取消工作流 | E2E TC-07 + UI-12/13 + 代码 reliability.go:267-274 | ✅ 一致 |
| `paused` 视为产物未封存 | 代码 `integrity.go:75` 将 RunPaused 纳入 `sealDeferred` | ✅ 一致 |

---

## 3. 问题清单

### P2-1 — 暂停面板多轮工单同名，缺少轮次标识

- **现象**：followup/redo 后，"执行步骤"列表中出现多个同名 `draft` 工单（如两个都显示"已完成"），用户无法从 UI 判断哪一轮是当前有效轮次、哪一轮已被取代。
- **证据**：UI-11 中步骤列表 `draft 已完成 / draft 已完成 / finish 待就绪`；新工单 `node_key` 为 `stage_01_draft#r2`，但 UI 展示的 `label` 仍取 `stage_name`（`draft`），未附加轮次。
- **定位**：`resources/js/components/MissionRunDetail.vue` 的 `progressSteps` / `groupedWork` 以 `stage_name` 作为展示标签，未消费 `work_items[].round` 与 `supersedes_work_item_id`。
- **影响**：P2 可用性。多次修订后用户对"哪份产出有效"产生困惑，可能误判任务状态；不影响数据正确性与状态机。
- **建议**：
  1. 对被取代工单（`supersedes_work_item_id` 非空或存在指向它的新工单）以弱化样式（灰显/删除线）或"旧轮次"角标展示。
  2. 对 `round > 1` 的工单在标签后追加 `· 第 N 轮`。
  3. `types.ts` 的 `RunDetail['work_items']` 已含 round/supersedes 字段（本分支已加），前端可直接使用。

### NOTE-1 — E2E 脚本读取 pause_work_item_id 的时序陷阱（非产品缺陷）

- **现象**：初版脚本在 `POST /revise`（followup/redo）返回后立即读取 `pause_work_item_id`，连续读到旧值，导致后续 revise 因 `target_work_item_id` 为已取代工单而返回 404，误判为"redo 上限失效"。
- **根因**：revise 接口同步完成"插入新工单 + Resume 令牌"后即返回，新一轮工单由 queue worker **异步**执行并再次命中停点、异步更新 `run_controls.pause_work_item_id`。脚本读取过早。
- **澄清**：这是测试脚本时序问题，不是产品缺陷。项目自带同步 feature 测试 `TestStagePauseRedoStopsAfterThree` 一直 PASS；加入"状态稳定等待"后 E2E 16/16 PASS。
- **建议**：后续回归脚本在每次 revise 后轮询 `mission_run.status == paused` 且 `pause_work_item_id` 发生变化（或等待 N 秒/证据数增加）后再取目标工单。已体现在 `scripts/test-stage-pause-e2e.ps1` 的 TC-05。

---

## 4. 环境问题记录（非产品缺陷，供复现参考）

| 问题 | 说明 | 处置 |
|---|---|---|
| 后台任务被会话时限回收 | 用会话后台任务起 `npm run dev`，约 2 分钟后被回收，服务中断导致首轮 E2E 连接失败 | 改为 `go build` 后用独立进程常驻 server/queue/vite |
| Vite 模块未随 server 重启 | 独立重启 server 后 Vite 进程已退出，页面因缺 `app.ts` 空白 | 单独启动 Vite（入口 `node_modules/vite-plus/bin/vp dev`） |
| 系统代理干扰本地 HTTP | 子进程 `Invoke-WebRequest` 走 MITM 代理导致 localhost 连接失败 | 脚本内置 `NO_PROXY=*` 并清空代理变量；curl 用 `--noproxy '*'` |
| 子 PowerShell `-File` 代理清除不生效 | diag 脚本在子进程中注册持续 status=0 | 关键诊断统一在主会话执行，逻辑并入 E2E 主脚本 |
| Inertia 页面应访问 `:8000` | Vite `:5173` 根路径为 SPA fallback 占位页，前端模块由它提供但 HTML 由 server 渲染 | UI 测试统一访问 `http://127.0.0.1:8000` |

---

## 5. 修复建议优先级与下一轮重点

1. **P2-1（建议本轮修）**：暂停面板工单加轮次标识 + 被取代工单弱化。纯前端，改动小，收益直接。
2. **补充测试（建议）**：
   - 团队节点停点（synthesis）的 E2E 目前仅有单测，建议补一条真实团队工作流 E2E。
   - `run_revisions` Append-Only 触发器负面测试（尝试 UPDATE/DELETE 应被拒），当前仅建表时创建，未见针对本分支的专项用例。
3. **回归基线**：`scripts/test-stage-pause-e2e.ps1` 可作为后续修复后的回归脚本（16 项断言，约 20 秒）。

---

## 6. 复现命令

```bash
# 环境准备
cd X:/mosaic
go run . migrate                      # 迁移（含 000200）
go build -o storage/mosaic-test.exe . # 编译常驻二进制
# 启动 server / queue / vite（建议独立进程常驻，避免会话回收）
storage/mosaic-test.exe
storage/mosaic-test.exe queue:work --concurrency=1 --sleep=1
node node_modules/vite-plus/bin/vp dev

# 自动化
go test ./...
go test ./tests/feature -run TestStagePause -v
npx vue-tsc --noEmit

# E2E（本地 HTTP，需 NO_PROXY=*）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test-stage-pause-e2e.ps1
```

---

*报告生成：2026-12-16 · 测试执行基于分支 `75460fb`。所有 PASS 项均有实测输出佐证。*
