# 时序陷阱与误报模式

## 异步变更端点：绝不立即读取派生 ID

2026-12-16 在 stage pause/redo 上观察到：

- `POST /api/v1/mission-runs/{run}/revise` 会同步插入新的 work-item 轮次并恢复 durable-workflow 令牌，然后返回 200。
- 新 work item 由 queue worker（`concurrency=1`）**异步**执行，执行到停点后才更新 `run_controls.pause_work_item_id`。
- 响应返回后立即读取 `pause_work_item_id` 会得到**旧** work item；把这个过期 ID 传给下一次 `/revise` 会得到 HTTP 404（`资源不存在`），看起来像“redo 上限失效”，实际只是测试脚本竞态。

正确模式：

```
POST /revise
循环等待直到 (mission_run.status == "paused" 且 pause_work_item_id != 上一个值)
    或出现终态 — 有界等待（例如 15–30 s，每 400–500 ms 轮询）
然后再读取 pause_work_item_id 进入下一步
```

仓库内的同步 Go feature 测试 `TestStagePauseRedoStopsAfterThree` 在整个误报排查期间始终通过——以它作为判定基准（oracle）。

## 其他已观察到的误报模式

| 现象 | 真实原因 | 处理方式 |
|---|---|---|
| 首次 E2E 运行：所有请求都报“Unable to connect to the remote server” | server 进程随会话后台任务被回收，并非产品缺陷 | 以独立进程方式重新启动服务 |
| 前端页面空白，`document.body.innerText` 为空 | Vite 进程已退出；HTML 引用的 `:5173/@vite/client` 无响应 | 重启 Vite；确认 `@vite/client` 与 `app.ts` 返回 200 |
| `curl` 访问 localhost 返回 000 但端口在监听 | MITM 系统代理拦截 | `curl --noproxy '*'` |
| `/click` 使用 `button:has-text("x")` 抛出 DOMException | CDP `/click` 只支持普通 CSS selector，`:has-text` 是 Playwright 专有语法 | 用 `/eval` + `[...buttons].find(x => x.innerText.trim()==='x').click()` |
| `/eval` 中 `async () => {...}` 返回 `{}` | CDP eval 未等待 Promise | 在单次 `/eval` 中使用同步 `XMLHttpRequest` |
| `>/dev/null` 报错“Could not find part of path C:\dev\null” | PowerShell 重定向语义 | 使用 `$null = <command>` |

## V1.8 实测经验（2026-12-16）

### Core / 脚本断言

- **PowerShell `ConvertFrom-Json` 会自动把 ISO 时间字符串转成 `DateTime`**：`($json.data.created_at -match 'Z$')` 必然失败（渲染成 `12/16/2026 06:42:25`），不是产品 bug。改用响应 `Raw` 文本正则：`$resp.Raw -match '"created_at":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z"'`。
- `/team-missions` 提交状态码取决于 `execute_now`：**`execute_now=false` → 201（created），`true` → 202（accepted）**；两者 `code` 均为 0。
- 任务上下文引用列表读取 `GET /api/v1/missions/{mission}/context` → `data.refs`（不是 mission 详情的 `context_refs`）；字段为 `source_type`/`source_id`。
- 生成交付物：先 `POST /api/v1/research/missions {topic}`（202，返回 `data.mission_run.id`），再轮询 `GET /api/v1/mission-runs/{run}` 至 `completed`（mock provider 下约 1–3 秒），`data.artifacts[0].id` 即交付物 ID；随后才能做 `artifacts?q=` 与 `save-as-document` 断言。
- 用户时区/偏好部分更新：`PATCH /api/v1/auth/me/preferences` 支持只传 `locale` 或只传 `timezone`；空 body 400/20001；`Mars/Olympus`、`Local`、`asia/shanghai` 均 400/20001；空白字符串重置为 `UTC`/`zh-CN`。伪造 `user_id` 字段不生效（只改会话用户）。

### UI 点击

- 防抖搜索（250ms）输入后至少等 900ms 再看 `getState()`；列表 DOM/AX 索引会随过滤结果增删，必须重新观察。
- 向导「最近使用」来自 localStorage，且只在 `submit()` 成功后写入；必须真正提交一次任务并重新打开向导验证 chip。
- 列表页时间展示是时区偏好最容易漏的地方：设置 `Asia/Shanghai` 后，同一任务在 `/missions` 显示 14:47，而在 `/projects/{id}`、`/artifacts` 曾仍显示 UTC 06:47（2026-12-16 首轮发现并已修复）。**必须做跨页面同记录时间对照**，并 grep `replace('T'`/`slice(0, 16)`/`toLocaleString` 找旁路 formatter。
- 归档资料历史可达性回归：项目资料 Tab 与工作区项目资料面板均有「显示已归档」复选框（请求 `GET /documents?...&include_archived=1`）；勾选后归档行应显示 `Archived` 徽标且只保留 `History`（无 Edit/Archive），点开历史能回放版本。归档按钮必须先弹 `ConfirmDialog`，点 Cancel 不得变更数据。
- Vite dev 输出只在 `http://localhost:5173` 可访问（可能只监听 `::1`）；页面 HTML 仍由 `http://127.0.0.1:8000` 提供，浏览器内 `location.pathname` 可直接取当前项目 ID 用于同步 XHR 造数。

### 首次运行误报处理

- 报告里的失败先区分“断言假设错”与“产品缺陷”：本轮前两次 FAIL 分别是 `ConvertFrom-Json` 时间类型转换、以及 TC-11 误把 `execute_now=false` 当 202/在 mission 详情找 `context_refs`；修正脚本后 54/54 PASS，均非产品缺陷。
- 只有至少被两个独立信号佐证（仓库 feature 测试 + E2E，或 E2E + 浏览器 UI）的行为才登记为 P0/P1/P2 产品缺陷；例如时区展示缺陷由“/missions 14:47 vs /projects 06:47”UI 对照 + `Projects/Show.vue:94` 源码佐证。

## 报告规则

将环境/脚本问题放入报告专门的“环境问题记录（非产品缺陷）”章节，与缺陷列表区分开。只有至少被两个独立信号佐证（仓库 feature 测试 + E2E，或 E2E + 浏览器 UI）的行为，才登记为 P0/P1/P2 产品缺陷。
