# 环境：服务、端口、代理与浏览器自动化

以下事实验证于 2026-12-16（Windows / Git Bash + PowerShell 7 / Node 22.x / Go 1.27.4）。具体版本、端口与工具以当前环境实测为准。

## 仓库与配置

- 所有命令以仓库根目录为工作目录；不要假定终端默认 cwd 已在仓库根目录，跨目录调用 git 时使用 `git -C <repo-root>`。
- `.env`：`APP_URL=http://127.0.0.1:8000`、`DATABASE_URL=sqlite:storage/mosaic.sqlite`、`DB_MAX_CONNECTIONS=1`，session/cache/queue/workflow store 均为 `database`。
- 前端 dev 脚本：`npm run dev` = `concurrently` 启动 `go run .`、`go run . queue:work --concurrency=1 --sleep=1` 与 `vp dev`。
- Vite 入口二进制：`node node_modules/vite-plus/bin/vp dev`（`vp.ps1`/`vp.cmd` shim 从工具中启动更困难）。Vite 监听 `:5173`。
- Vite `:5173` 根路径返回 Laravel-Vite 404 占位页，这是正常的。应用 HTML 由 Go server 在 `:8000` 渲染；`:5173` 只提供 JS 模块（`/@vite/client` → 200，`/resources/js/app.ts` → 200）。

## 迁移

```
cd <repo-root>
go run . migrate
```

迁移内嵌在 Go 二进制中（`bootstrap.Options().Migrations = migrations.All`）。新增表/列必须先执行 migrate，否则详情端点会静默返回 500（2026-12-14 审计中 `stage_role` 即为真实案例）。

## 常驻服务（关键）

会话后台任务（`run_in_background`）约 2 分钟后会被回收，会杀掉 `npm run dev` 并引发连锁连接失败。不要依赖它运行服务，改为 `Start-Process -PassThru` 启动独立进程：

```
cd <repo-root>
go build -o storage/mosaic-test.exe .
# 以下每个命令各自启动一个独立进程：
$p = Start-Process -FilePath "<repo-root>\storage\mosaic-test.exe" -WorkingDirectory "<repo-root>" -PassThru
# queue:
$p = Start-Process -FilePath "<repo-root>\storage\mosaic-test.exe" -ArgumentList @("queue:work","--concurrency=1","--sleep=1") -WorkingDirectory "<repo-root>" -PassThru
# vite:
$p = Start-Process -FilePath "<node-path>" -ArgumentList @("node_modules\vite-plus\bin\vp","dev") -WorkingDirectory "<repo-root>" -PassThru
```

避免在同一批命令中把 `-RedirectStandardOutput`/`-RedirectStandardError` 重定向到 `storage/` 下的文件——曾导致整条 `Start-Process` 命令中断。优先只传 `-PassThru`。

健康检查：`curl -s --noproxy '*' -o NUL -w "%{http_code}" http://127.0.0.1:8000/up` → 200。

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

- 优先使用当前环境提供的浏览器自动化工具（如 `agent-browser`、`playwright-cli` 或可用的本地 CDP 代理），按对应工具的文档完成连接与授权；本 Skill 不依赖个人目录或固定浏览器端口。
- 启动前按所用工具的规范向用户展示必要的提示与授权说明；只操作本 Skill 自己创建的标签页。
- 访问本地 `http://127.0.0.1:8000` 时同样注意跳过系统代理。
- 若采用 CDP HTTP 代理，常见端点包括 `/targets`、`POST /new`（body 为 URL）、`/info?target=ID`、`POST /eval?target=ID`（body 为 JS 表达式）、`/click?target=ID`（body 为 CSS selector）、`POST /navigate?target=ID`（body 为 URL）、`/close?target=ID`、`screenshot?target=ID&file=...`；具体路径与参数以所用工具当前文档为准。
