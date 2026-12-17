# Mosaic — 开发规范（AGENTS.md）

> 本文件约束在本仓库里改代码的人和 Coding Agent。
> 产品里的执行角色叫 Agent，中文界面称智能体，包是 `domain/agent`。本文件名只是贡献者规范。

## 1. 唯一事实源

| 文档 | 负责范围 |
|---|---|
| `PRD.md` | 产品定位、工作流、首页入口、场景、不做清单 |
| `DOMAIN-MODEL.md` | 实体、表、ID、状态约束、跨库规则 |
| `ARCHITECTURE.md` | 模块边界、执行路径、工具边界、接口约定 |
| `ROADMAP.md` | 现在要稳的路径和明确不做 |
| `AGENTS.md` | 开发红线、开工流程、提交自检 |

不要把同一条规则复制进多份文档。不要为子模块新增权威 Markdown。测试报告可以写入 `docs/audits/`，那不是产品事实源。

## 2. 开工

1. 先读 `ROADMAP.md`、相关实体（`DOMAIN-MODEL.md`）和边界（`ARCHITECTURE.md`）。
2. 先核对当前 Laravel Go 和本仓库已有写法，不把 PHP Laravel 或旧框架习惯套进来。
3. 改表、状态边或接口时，只更新负责那件事的一份权威文档。

处理对应领域时再加载 `.agents/skills/`。权威文档优先于 Skill 里的通用示例。前端按仓库现有的 Vue 3 写法，不按 Skill 示例改成 React。

## 3. 红线

1. `domain/` 与 `application/` 不导入框架、HTTP 包或 SQL 驱动。`application/` 不导入 `mosaic/providers`、`os/exec`、`path/filepath`。
2. 不新增 `Mission.mode`。
3. 不在 Handler 里直接改 `status`。状态边走领域迁移表，仓储用带 `organization_id` 和当前 `status` 的 CAS，并检查 `rows_affected == 1`。
4. 不信任客户端传入的 `organization_id`。
5. 不把 Secret 或带密钥的模型配置直接序列化给前端。日志、事件和错误里不打印明文密钥。
6. 不为 `run_specs` 和 `audit_logs` 写 UPDATE 或 DELETE。不恢复版本表、证据哈希链、配置根快照或资料版本史。
7. 遵守 `DOMAIN-MODEL.md` 的跨库禁令。不用数据库 `ENUM`、浮点金额、自增主键或 `SELECT FOR UPDATE`。
8. 产品事件进 `events`。审批、凭据和权限进 `audit_logs`。两者都带 `request_id`。
9. HTTP 请求不跑智能体循环，只建单和入队。
10. 不实现自动 PR、自动 rebase、Redis、Kafka、向量库、拖拽式工作流编辑器或支付系统。受控 `git push` 仍只允许约定分支前缀，禁止 `--force`。Git 操作做成工具，不写进智能体提示词。本基线不新增这些工具。
11. 不恢复智能体、Team、Workflow 的版本化。`run_specs` 不冻结智能体或团队正文。外层阶段名单提交后不改。暂停时只能修订本次运行的目标或补充背景，并为当前节点开新一轮。

## 4. 任务单

```markdown
### Task: <名称>
- **目标**：
- **涉及模块**：
- **不可越界**：
- **验收**：
- **测试**：正向与负面（非法状态边、跨租户、CAS）
- **文档**：要更新的唯一事实源，或「无」
```

## 5. 完成前自检

- [ ] `domain/` 与 `application/` 没有越界 import。
- [ ] 新查询带 `organization_id`，并有跨租户负面测试。
- [ ] 状态变更走迁移表和 CAS。
- [ ] 凭据响应是白名单 DTO。
- [ ] 没有为 `run_specs`、`audit_logs` 写更新或删除，也没有加回版本表。
- [ ] 没有触犯跨库禁令。
- [ ] 改了表、状态或接口时，已更新对应的一份权威文档。
- [ ] 代码、表和英文界面使用 Agent；中文界面使用智能体。本文件名保持 `AGENTS.md`。

## 6. 不要做的事

- 不为只有一个实现的小工具提前做多层工厂。
- 不悄悄更换架构约束。框架阻塞时停下来说明。
- 不用空 catch、忽略 `rows_affected` 或删测试来换绿灯。
- 不回滚任务范围之外的现有行为。
