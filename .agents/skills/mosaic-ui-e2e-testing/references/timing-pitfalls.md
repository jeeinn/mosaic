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

## 报告规则

将环境/脚本问题放入报告专门的“环境问题记录（非产品缺陷）”章节，与缺陷列表区分开。只有至少被两个独立信号佐证（仓库 feature 测试 + E2E，或 E2E + 浏览器 UI）的行为，才登记为 P0/P1/P2 产品缺陷。
