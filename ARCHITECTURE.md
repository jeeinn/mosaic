# Mosaic — 架构基线（ARCHITECTURE）

> 本文是模块边界、运行时和接口约定的唯一事实源。
> 产品行为见 `PRD.md`。数据见 `DOMAIN-MODEL.md`。

## 1. 选型

- 后端 Go，Web 框架 Laravel Go。前端 Inertia + Vue 3 + TypeScript。
- 默认数据库 SQLite。PostgreSQL 遵守同一套跨库禁令。双库 CI 不是当前合并门禁。
- 队列和 durable workflow 走框架的数据库实现，经 `adapters/queue` 接入。业务工作流不依赖框架的阶段模型。
- 模型接入是 HTTP Provider：OpenAI 兼容、Anthropic、Mock。
- 部署是单机 Web 进程加 Worker 进程。HTTP 请求只校验、建单、入队，不跑智能体循环。

## 2. 目录

```text
domain/          实体、状态机、Port。零框架依赖
application/     用例。不导入 providers、os/exec、path/filepath，也不导入框架
runtime/         智能体循环、策略、内置工具
providers/       模型、MCP、存储、VCS、Webhook 的具体实现
adapters/        orm、migration、queue、inertia
database/migrations/2026_12_17_000010_mosaic_baseline.go
resources/js/    Vue 页面
```

依赖方向：`adapters/` → `application/` → `domain/`。`providers/` 和 `runtime/` 只依赖 `domain/` 的接口。`scripts/archcheck` 检查这些禁令。

模块名：`identity`、`tenancy`、`project`、`agent`、`team`、`workflow`、`mission`、`execution`、`artifact`、`governance`。

产品实体的包是 `domain/agent`，应用服务在 `application/agent`。`AGENTS.md` 这个文件名指仓库贡献者规范，不是智能体包。

## 3. 执行

一条队列任务读 `work_items` 推进一次运行。Quick Ask 和团队任务走同一条路径。进程重启后，未完成工单还在表里，继续执行，不重做已成功的工单。

提交时把外层阶段图写入 Append-Only 的 `run_specs`。执行到节点时读取当前智能体或智能体团队。团队节点由编排器校验团长返回的子任务，再落成带 `parent_node_key` 的工单。

Laravel Go 的 durable workflow 只负责把这次运行重新叫醒。进度以工单表为准。

## 4. 智能体的身份和工具

智能体的 `instructions` 只描述角色、目标和何时调用工具。不同角色是不同的提示词，不是不同的运行时。

工具能不能用，由 `policies_json` 里的允许列表和 `runtime/policy` 决定。提示词不是安全边界。

现有内置工具是项目资料检索、HTTP GET、交付物写入和沙箱测试。外部 MCP 工具在运行时接入后才出现。

Git 写回（status、diff、commit、push）应做成窄工具，而不是写进研发智能体的提示词：

- 服务端限制分支前缀，拒绝 `--force` 和任意分支。
- 私钥留在 Deploy Key 的密文里，不进入模型上下文。
- push 作为外部副作用，沿用 `side_effect_records` 的幂等记录。
- 不提供通用 shell。

本基线只记下这个边界，不实现这些 git 工具，也不改变现有研发场景的克隆和 push 行为。

## 5. 接口

- JSON API 前缀 `/api/v1`，信封为 `code`、`message`、`data`、`request_id`。
- 智能体资源是 `/api/v1/agents`。页面是 `/orchestration/agents` 与 `/orchestration/agents/{agent}`。
- 普通任务是 `POST /api/v1/team-missions`。快速创建是 `POST /api/v1/quick-ask`。
- 租户路由从会话解析组织，不信任请求体里的 `organization_id`。
- 凭据和模型配置的响应使用白名单 DTO。

## 6. 退路

如果框架升级的修复成本高到需要换掉适配层，只替换 `adapters/`。`domain/`、`application/`、`runtime/`、`providers/` 保持不动。退路的 HTTP、数据库和队列使用标准库实现，前端改为直接调用 `/api/v1`。
