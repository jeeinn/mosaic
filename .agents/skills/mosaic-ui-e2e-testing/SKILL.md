---
name: mosaic-ui-e2e-testing
description: Mosaic 仓库（Go + Inertia/Vue）的端到端测试流程。覆盖 SQLite 迁移、启动常驻 server/queue/Vite 进程、运行 Go 单元与 feature 测试、通过浏览器自动化驱动真实 UI 点击、对照 ARCHITECTURE.md/DOMAIN-MODEL.md 的 ADR 决策校验工作流行为，并输出测试报告。当被要求测试 Mosaic 分支、执行 UI/流程/逻辑测试、核验 ADR/工作流一致性或为当前分支编写测试报告时使用。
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
- 阅读 SSOT 改动：`git diff <base>...HEAD -- ARCHITECTURE.md DOMAIN-MODEL.md ROADMAP.md CHANGELOG.md`。
- 在设计用例前阅读核心实现与现有 feature 测试，建立 ADR 一致性基线（见 `references/adr-checklist.md`）。

### 2. 迁移后启动服务

- 先迁移：在仓库根目录执行 `go run . migrate`。
- 服务必须**常驻**：会话后台任务约 2 分钟后会被回收。先编译一次（`go build -o storage/mosaic-test.exe .`），再用 `Start-Process -PassThru` 以独立进程分别启动 server、queue worker 与 Vite。具体命令与代理处理见 `references/environment.md`。
- 任何测试前先做健康检查：`http://127.0.0.1:8000/up` 返回 200。

### 3. 先设计测试用例再点击

输出带编号的测试矩阵，覆盖四层：静态/自动化（`go test ./...`、定向 `-run`、`vue-tsc`）、HTTP E2E（正向逻辑 + 负面用例）、UI 点击（真实浏览器）、ADR 一致性。为每条用例分配 ID 与预期结果。

### 4. 运行自动化测试

- 全量 `go test ./...`，定向取证 `go test ./tests/feature -run <NewTest> -v`，以及 `npx vue-tsc --noEmit`。

### 5. 运行 HTTP E2E

- 以仓库根目录 `scripts/test-stage-pause-e2e.ps1` 为基线模式，按分支适配用例主体；脚本自行输出 PASS/FAIL 行。
- 关键时序规则：在异步变更端点（如 `/revise`）之后，**先等待状态稳定**再读取 `pause_work_item_id` 等派生 ID，否则读到旧值会导致误报 404。详见 `references/timing-pitfalls.md`。

### 6. 通过浏览器驱动 UI 点击

- 使用当前环境可用的浏览器自动化工具（如 `agent-browser`、`playwright-cli` 或本地 CDP 代理），不要硬编码个人路径或固定端口；连接与授权说明见 `references/environment.md`。
- 导航到 `http://127.0.0.1:8000`（不要使用 Vite `:5173` 根路径——那里只是 SPA fallback，Inertia HTML 由 `:8000` 提供）。
- 优先通过 DOM 文本定位并触发点击，例如 `[...document.querySelectorAll('button')].find(x => x.innerText.trim()==='...').click()`；若使用 CDP `/click` 端点，它只接受 CSS selector，不支持 `:has-text`。
- 在浏览器会话内创建测试数据时，优先在单次 `/eval` 中使用同步 `XMLHttpRequest`；在 `/eval` 中直接使用异步 `fetch` 可能返回空对象。
- 只关闭本 Skill 自己创建的标签页，不要操作用户已有的标签页。

### 7. 核验 ADR 一致性

对 `references/adr-checklist.md` 中的每项决策引用佐证证据（E2E 用例、feature 测试或源码行号）。没有证据不得声称“一致”。

### 8. 编写报告

写入 `docs/audits/YYYY-MM-DD-<topic>-test-report.md`，包含：结论摘要、分支改动摘要、带结果的完整测试矩阵、ADR 一致性表、带严重级别（P0/P1/P2）与代码位置的缺陷列表、仅限环境的问题（与产品缺陷明确分开）、复现命令。沿用现有审计报告风格（参见 `docs/audits/2026-12-14-architecture-e2e-audit.md`）。

## 附带资源

- `references/environment.md` — 服务启动、端口、代理绕过、浏览器自动化。
- `references/adr-checklist.md` — 待核验的决策点及证据位置。
- `references/timing-pitfalls.md` — 异步状态时序规则与误报模式。
- 仓库根目录 `scripts/test-stage-pause-e2e.ps1` — 可复用的 HTTP E2E 回归基线（16 条断言），按分支复制并适配；不要在本 Skill 目录内维护副本。
