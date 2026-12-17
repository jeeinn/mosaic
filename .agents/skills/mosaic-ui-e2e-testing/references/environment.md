# 环境：服务、端口、代理与浏览器自动化

以下事实验证于 2026-12-16（Windows / Git Bash + PowerShell 7 / Node 22.x / Go 1.27.4）。具体版本、端口与工具以当前环境实测为准。

## 仓库与配置

- 所有命令以仓库根目录为工作目录；不要假定终端默认 cwd 已在仓库根目录，跨目录调用 git 时使用 `git -C <repo-root>`。
- `.env`：`APP_URL=http://127.0.0.1:8000`、`DATABASE_URL=sqlite:storage/mosaic.sqlite`、`DB_MAX_CONNECTIONS=1`，session/cache/queue/workflow store 均为 `database`。
- 前端 dev 脚本：`npm run dev` = `concurrently` 启动 `go run .`、`go run . queue:work --concurrency=1 --sleep=1` 与 `vp dev`。
- Vite 入口二进制：`node node_modules/vite-plus/bin/vp dev`（`vp.ps1`/`vp.cmd` shim 从工具中启动更困难）。Vite 监听 `:5173`；**实测可能只绑定 IPv6 `::1`**：`curl http://127.0.0.1:5173/@vite/client` 返回 000，而 `http://localhost:5173/@vite/client` 返回 200。健康检查用 `localhost`；页面仍统一访问 `http://127.0.0.1:8000`。
- Node 路径可用 `(Get-Command node).Source` 获取，不要硬编码个人目录。
- `npm run build` 输出到 `public/build/`（已被 `.gitignore` 忽略），可安全用于验证构建；`npx vue-tsc --noEmit` 用于类型检查。

## 迁移

```
cd <repo-root>
go run . migrate
```

迁移内嵌在 Go 二进制中（`bootstrap.Options().Migrations = migrations.All`）。新增表/列必须先执行 migrate，否则详情端点会静默返回 500（2026-12-14 审计中 `stage_role` 即为真实案例）。

- 本地 dev 库可能已经由分支作者执行过迁移，此时输出 `No pending migrations found` 属正常，不代表迁移失败；首次建库路径由 feature 测试（各自全新 SQLite）覆盖。
- **只读抽查已落库迁移**：需要确认回填行/触发器/列默认值时，可在 `storage/` 下放临时 `check_db.go`（`database/sql` + `_ "modernc.org/sqlite"`，`sql.Open("sqlite", "file:storage/mosaic.sqlite?mode=ro")`），`go run .\storage\check_db.go` 后立即删除临时文件。V1.8 实测抽查项：`documents` vs `document_versions` 行数、`created_by_user_id=''` 的回填 v1 行、`sqlite_master` 中 `tbl_name='document_versions'` 的触发器数量（应为 2）、`users.timezone` 分布。不要以写方式改动业务库。

## 常驻服务（关键）

会话后台任务（`run_in_background`）约 2 分钟后会被回收，会杀掉 `npm run dev` 并引发连锁连接失败。不要依赖它运行服务，改为 `Start-Process -PassThru` 启动独立的 `npm run dev` 进程（记下 PID，测试结束用 `taskkill /PID <pid> /T /F` 清理整棵进程树，含 concurrently 子进程 `go run .`、`go run . queue:work` 与 `vp dev`）。

**第一步：启动前检查端口占用**（8000 server、5173 Vite；如同时用真实 Gitea 再检查 13000/12222）：

```
$busy = Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.LocalPort -in 8000,5173 }
if ($busy) {
  $busy | Select-Object LocalAddress,LocalPort,OwningProcess | Format-Table -AutoSize
  $busy.OwningProcess | Sort-Object -Unique | ForEach-Object {
    Get-CimInstance Win32_Process -Filter "ProcessId=$_" | Select-Object ProcessId,Name,CommandLine | Format-List
  }
}
```

- 占用者是本 Skill 上一轮遗留的 Mosaic 测试进程（如 `storage/mosaic-test.exe`、`go run .`、`vp dev`）时，先用 `Stop-Process`/`taskkill /T /F` 清掉再启动，避免端口冲突或连到旧二进制。
- 占用者属于用户自己或其它程序时，不要盲目 kill，先向用户确认或复用现有服务。

**第二步：用统一的 `npm run dev` 启动**（不要拆分为 `go run .` / `queue:work` / `vp dev` 多个子命令分别启动）：

```
cd <repo-root>
$npm = (Get-Command npm.cmd).Source
$p = Start-Process -FilePath $npm -ArgumentList @("run","dev") -WorkingDirectory "<repo-root>" -PassThru
# 记录 $p.Id；如需日志可重定向到仓库外的临时目录，避免重定向到 storage/ 下的文件（曾导致 Start-Process 中断）
```

如需在 Windows 上复现真实 SSH 场景，启动前确认 `$env:HOME` 为原生 Windows 路径（如 `C:\Users\<user>`），不要继承 Git Bash 的 `/c/...`。

**第三步：健康检查**（`go run` 冷启动需要编译，带重试等待 10–30 秒）：

- `curl.exe -s --noproxy '*' -o NUL -w "%{http_code}" http://127.0.0.1:8000/up` → 200。
- Vite：`curl.exe -s --noproxy '*' -o NUL -w "%{http_code}" http://localhost:5173/@vite/client` → 200（Vite 可能只监听 IPv6 `::1`，用 `127.0.0.1` 会误报 000）。
- 常见失败排查：端口已被旧进程占用（`concurrently` 会报错或 Vite 自动改端口到 5174，导致与后端约定不一致）；上一个残留进程未清理；`go run` 编译报错（查看进程日志）。

**清理**：

```
taskkill /PID <npm-run-dev-pid> /T /F
```

清理后再确认 8000/5173 已释放。

## 系统代理

部分机器启用了本地 MITM 系统代理（实测为 `127.0.0.1:7897`），会破坏来自部分进程的本地 HTTP 请求：

- 对 localhost 始终使用 `curl --noproxy '*'`。
- PowerShell E2E 脚本顶部设置：
  ```
  $env:NO_PROXY='*'; $env:no_proxy='*'
  $env:HTTP_PROXY=''; $env:HTTPS_PROXY=''; $env:http_proxy=''; $env:https_proxy=''
  ```
- 注意：曾观察到子进程 `powershell -File script.ps1` 并未可靠继承已清理的代理环境变量；主 E2E 脚本可正常工作是因为请求函数定义并调用在同一进程内。若子进程出现 `status=0` 或“Unable to connect to the remote server”，把请求逻辑移入当前会话或已知可用的主脚本。

## 浏览器自动化

- 优先使用当前环境提供的浏览器自动化工具，按对应工具的文档完成连接与授权；本 Skill 不依赖个人目录或固定端口。
- **内置浏览器（`omni_device_use` + `browser-operator`，2026-12-16 实测可用）**：
  - 使用前必须完整读取 `agent_mode/workspace/.skills/browser-operator/SKILL.md`；第一条消息只做一次入口调用：`tab = await gcu.createBrowserTab('bib', 'http://127.0.0.1:8000/register')`。
  - REPL 外层不要用 `let/const/var`；页面 DOM 操作放在 `tab.evaluate(String.raw\`...\`)` 中并显式 `return`。
  - 输入 API：`await tab.typeText(12, '文本', {mode: 'replace'})`（第一个参数是 AX 索引，不是 `typeText('文本')`）；点击 `await tab.click(17)`；导航 `await tab.goto(url)` 后需要重新 `getState()`。
  - 登录/注册可直接在 UI 表单操作；批量准备数据可在一次 `evaluate` 中用同步 `XMLHttpRequest` 调同源 API（浏览器会话 cookie 自动携带）。
  - 防抖搜索输入后 `await tab.waitForTimeout(900)` 再 `getState()`；提交向导后最近使用记录才写入 localStorage，需重新打开向导验证。
  - 测试结束 `await tab.close()` 只关闭自己创建的标签页；同时停止自己启动的 server/queue/Vite 进程。
- 使用 `computer-operator` 操作 Edge/本地浏览器窗口亦可，但需按该 Skill 读取完整说明；不要硬编码 CDP 端口。
- 启动前按所用工具的规范向用户展示必要的提示与授权说明；只操作本 Skill 自己创建的标签页。
- 访问本地 `http://127.0.0.1:8000` 时同样注意跳过系统代理。
- 若采用 CDP HTTP 代理，常见端点包括 `/targets`、`POST /new`（body 为 URL）、`/info?target=ID`、`POST /eval?target=ID`（body 为 JS 表达式）、`/click?target=ID`（body 为 CSS selector）、`POST /navigate?target=ID`（body 为 URL）、`/close?target=ID`、`screenshot?target=ID&file=...`；具体路径与参数以所用工具当前文档为准。
