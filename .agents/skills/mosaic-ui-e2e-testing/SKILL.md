---
name: mosaic-ui-e2e-testing
description: Mosaic 仓库（Go + Inertia/Vue）的端到端测试流程。覆盖 SQLite 迁移、先检查端口占用再通过 npm run dev 启动常驻 server/queue/Vite 进程、运行 Go 单元与 feature 测试、通过浏览器自动化驱动真实 UI 点击、对照 ARCHITECTURE.md/DOMAIN-MODEL.md 的 ADR 决策校验工作流行为，并输出测试报告。当被要求测试 Mosaic 分支、执行 UI/流程/逻辑测试、核验 ADR/工作流一致性或为当前分支编写测试报告时使用。
---

# Mosaic UI 与 E2E 测试

## 目的

在 Mosaic 分支上执行可重复、有证据支撑的测试循环：对照五份 SSOT 文档审查分支改动，执行自动化 + HTTP E2E + 真实浏览器 UI 测试，核验工作流行为是否符合 ADR 决策，并将缺陷记录到结构化报告供下一轮修复使用。

## 何时使用

- 被要求“测试当前分支”“执行 UI 点击与逻辑测试”“核验工作流是否符合 ADR”或“输出带测试用例的测试报告”。
- 对 `mosaic` 仓库进行任何结合迁移、服务启动、浏览器交互与 ADR 一致性检查的分支级验证。

## 硬性约束（来自 AGENTS.md 与本仓库）

- 报告只写入现有 `docs/audits/` 目录，命名为 `YYYY-MM-DD-<topic>-test-report.md`；不得在其他位置新增测试文档（AGENTS.md §6 禁止文档膨胀）。
- 不得把测试脚本失败直接当作产品缺陷；提交缺陷前必须先用仓库自带的 `go test` feature 测试交叉验证。
- 未经用户明确确认，不执行 commit / tag / push。
- PowerShell 中不要使用 `>/dev/null`（会写入 `C:\dev\null` 并失败）；使用 `$null = <cmd>`。

## 工作流

### 1. 先审查分支改动

- 在仓库根目录执行 `git status --short`、`git branch --show-current`、`git log --oneline --decorate -15`，以及相对基线分支的 `git diff <base>...HEAD --stat`。
- 阅读 SSOT 改动：`git diff <base>...HEAD -- ARCHITECTURE.md DOMAIN-MODEL.md ROADMAP.md PRD.md AGENTS.md`。
- 在设计用例前阅读核心实现与现有 feature 测试，建立 ADR 一致性基线（见 `references/adr-checklist.md`）。
- **全链路旁路扫描（防“只测主路径漏掉旧页面”）**：按分支主题 grep 全仓同类实现。例如时间/时区/本地化偏好改造，除新增/修改的页面外，还要 grep `replace('T'`、`slice(0, 16)`、`toLocaleString`、`toLocaleDateString`、`formatTime` 等旁路；权限/租户改造 grep 所有列表仓储查询。发现旁路就在 UI 用例中做“同一数据跨页面交叉对照”。
- **迁移落库抽查**：若本地 dev 库已迁移（`No pending migrations found` 属正常），可用只读 SQLite 临时 Go 程序（`modernc.org/sqlite`，放在 `storage/` 下运行后立即删除）核对回填行数、列默认值、Append-Only 触发器数量；不要修改业务库数据。

### 2. 迁移后启动服务

- 先迁移：在仓库根目录执行 `go run . migrate`（已迁移的 dev 库会输出 `No pending migrations found`，继续即可）。
- **启动前先检查端口占用**：确认 `8000`（server）与 `5173`（Vite）未被占用（`Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.LocalPort -in 8000,5173 }`，并记录 `OwningProcess` 确认属主）。若是自己上一轮启动的 Mosaic 测试进程，先停止并清理整棵进程树后再启动；若属于用户或其它程序，不要盲目 `taskkill`，先询问或复用其服务。具体命令见 `references/environment.md`。
- 服务必须**常驻**：会话后台任务约 2 分钟后会被回收。使用仓库统一的 `npm run dev`（`concurrently` 同时拉起 server、queue worker 与 Vite）启动，**不要拆分为多个子命令/进程分别启动**；用 `Start-Process -PassThru` 让 `npm run dev` 以独立进程常驻，并记录 PID 供测试结束用 `taskkill /PID <pid> /T /F` 清理整棵进程树。
- 任何测试前先做健康检查：`http://127.0.0.1:8000/up` 返回 200；Vite 检查用 `http://localhost:5173/@vite/client`（Vite 可能只监听 IPv6 `::1`，`127.0.0.1:5173` 会误报 000）。`npm run dev` 下 server/queue 通过 `go run` 冷启动编译，首次健康检查应带重试（等 10–30 秒）。

### 3. 先设计测试用例再点击

输出带编号的测试矩阵，覆盖四层：静态/自动化（`go test ./...`、定向 `-run`、`vue-tsc`、`npm run build`、`archcheck`、`go vet`）、HTTP E2E（正向逻辑 + 负面用例）、UI 点击（真实浏览器）、ADR 一致性。为每条用例分配 ID 与预期结果。涉及用户偏好/展示格式的分支，必须包含“同一记录在两个以上页面/接口的展示一致性”用例。

### 4. 运行自动化测试

- 全量 `go test ./...`，定向取证 `go test ./tests/feature -run <NewTest> -count=1 -v`（`-count=1` 避免缓存假证据），以及 `npx vue-tsc --noEmit`、`npm run build`（输出到被忽略的 `public/build/`）、`go run ./scripts/archcheck`、`go vet ./...`。

### 5. 运行 HTTP E2E

- 以仓库根目录 `scripts/test-stage-pause-e2e.ps1`（阶段暂停）或 `scripts/test-v18-e2e.ps1`（V1.8 文档版本/上下文/时区）为基线模式，按分支适配用例主体；脚本自行输出 PASS/FAIL 行。
- 关键时序规则：在异步变更端点（如 `/revise`）之后，**先等待状态稳定**再读取 `pause_work_item_id` 等派生 ID，否则读到旧值会导致误报 404。详见 `references/timing-pitfalls.md`。
- 断言原始 UTC 时间时检查响应 `Raw` 文本（`"created_at":"...Z"`），不要让 PowerShell `ConvertFrom-Json` 转成 `DateTime` 后再比字符串；`/team-missions` 在 `execute_now=false` 返回 **201**、`true` 返回 **202**；上下文引用列表从 `/missions/{id}/context` 的 `data.refs` 读取。详见 `references/timing-pitfalls.md`。

### 6. 通过浏览器驱动 UI 点击

- 使用当前环境可用的浏览器自动化工具（内置浏览器 `omni_device_use` + `browser-operator` Skill，或 `agent-browser`、`playwright-cli`、本地 CDP 代理），不要硬编码个人路径或固定端口；连接与授权说明见 `references/environment.md`。
- 使用 `omni_device_use` 时先完整读取 `browser-operator/SKILL.md`：第一条消息只做一次入口调用（如 `tab = await gcu.createBrowserTab('bib', url)`）；DOM 读取用 `tab.evaluate(...)`；`typeText` 签名为 `tab.typeText(index, text, {mode: 'replace'})`；导航后重新 `getState()` 获取新索引。
- 导航到 `http://127.0.0.1:8000`（不要使用 Vite `:5173` 根路径——那里只是 SPA fallback，Inertia HTML 由 `:8000` 提供）。
- 优先通过 AX 索引或 DOM 文本定位并触发点击；若使用 CDP `/click` 端点，它只接受 CSS selector，不支持 `:has-text`。
- 防抖搜索输入后等待 ≥900ms 再观察结果；localStorage 类“最近使用”只在提交成功后写入，需重新打开向导验证。在浏览器会话内准备测试数据时，优先在单次 `eval/evaluate` 中使用同步 `XMLHttpRequest`；异步 `fetch` 可能返回空对象。
- 同一数据跨页面核验时（最易发现展示缺陷）：分别打开任务列表、项目工作台、成果库/详情页，比对同一记录的时间/数值/状态文本是否一致。
- 只关闭本 Skill 自己创建的标签页，不要操作用户已有的标签页；测试结束停止自己通过 `npm run dev` 启动的进程树（`taskkill /PID <pid> /T /F`）。

### 7. 核验 ADR 一致性

对 `references/adr-checklist.md` 中的每项决策引用佐证证据（E2E 用例、feature 测试或源码行号）。先按本次 SSOT diff 调整清单，再逐条填证据；没有证据不得声称“一致”。展示类契约（时区、i18n、状态标签）必须给出跨页面 UI 证据，不能只看实现了 `formatDateTime` 的页面。

### 8. 编写报告

写入 `docs/audits/YYYY-MM-DD-<topic>-test-report.md`，包含：结论摘要、分支改动摘要、带结果的完整测试矩阵、与当前权威文档的一致性、带严重级别（P0/P1/P2）与代码位置的缺陷列表、每个缺陷的代码级修复方案、仅限环境的问题、复现命令。报告不是产品事实源。

## 附带资源

- `references/environment.md` — 服务启动、端口、IPv6 Vite、代理绕过、浏览器自动化（含内置浏览器）、SQLite 抽查。
- `references/adr-checklist.md` — 待核验的决策点（通用方法 + 当前已沉淀的 V1.8 与阶段暂停清单）。
- `references/timing-pitfalls.md` — 异步状态时序、PowerShell/JSON 断言陷阱与误报模式。
- 仓库根目录 `scripts/test-stage-pause-e2e.ps1` — 阶段暂停/修订 HTTP E2E 回归基线（16 条断言）。
- 仓库根目录 `scripts/test-v18-e2e.ps1` — V1.8 文档版本/上下文/时区 HTTP E2E 回归基线（57 条断言，含 `include_archived=1` 归档列表与跨租户用例）；按分支复制并适配；不要在本 Skill 目录内维护副本。
