# V1.8 上下文偏好分支 — 测试用例与实测报告

> 日期：2026-12-16 · 测试对象：`X:/mosaic` @ `75b897d`（分支 `feat/v1.8-context-preferences`，基线 `main` @ `5de3bce`，领先 1 个提交，36 文件 +1472/-141）
> 环境：Windows / Go 1.27.4 / Node 22.23.2 / 内置浏览器（bib）/ SQLite（本地 dev 库）
> 服务：`go run . migrate` → server `:8000` + queue worker（concurrency=1）+ Vite `:5173`（`localhost` 解析到 `::1`）
> 变更范围：文档版本与归档（`document_versions`）、上下文选择器规模化、用户级 `timezone` 偏好

---

## 0. 结论摘要

三条 V1.8 交付线在后端、API、数据迁移与核心交互上**功能正确、总体符合 ADR/SSOT 契约**：Go 全量测试、archcheck、vet、`vue-tsc`、前端构建全部通过；新增 HTTP E2E 脚本 **54/54 断言通过**；真实浏览器 UI 共 **17 项检查，15 PASS / 2 FAIL**（同一产品缺陷的两个页面表现）。

发现 **1 个 P1 功能缺陷**：用户时区偏好未覆盖全部日期展示点——项目工作台与成果库仍按原始 UTC 字符串展示时间，同一任务在「任务」页显示 14:47、在项目页/成果库显示 06:47/06:46，与 AC-25「界面按用户时区展示」及 ROADMAP T3.2「所有日期展示统一走 formatter」不符。另有 **1 个 P2 可用性问题**：资料删除已改为归档，但 UI 仍是无确认的「删除」且无归档入口，归档后界面无法再访问版本历史。无 P0 阻塞项。

| 等级 | 问题 | 类型 | 状态 |
|---|---|---|---|
| **P1-1** | 项目工作台（最近任务/最近交付）与成果库时间展示忽略用户时区偏好，仍显示 UTC | 功能/AC-25 未完全达标 | 待修复 |
| **P2-1** | 资料「删除」即归档：无确认弹窗、文案仍为删除/已删除，且归档后 UI 无入口查看历史版本 | UI 可用性/语义一致性 | 待修复 |

---

## 1. 分支主要改动（审查基线）

| 层面 | 改动 | 对应契约 |
|---|---|---|
| 迁移 | `000210`：`documents.archived_at` + `document_versions` 表（`dvr_` 前缀、唯一约束、复合外键、存量回填 version 1、Append-Only 触发器）；`000220`：`users.timezone` 默认 `UTC` | DOMAIN-MODEL §2.1/§6.1b/§6.3 |
| 领域/应用 | `DocumentVersion` 实体；`CreateDocument` 写 v1、`UpdateDocument` 同事务追加 v+1、`DeleteDocument` 改为归档、版本列表/详情；`SaveArtifactAsDocument` 经 `CreateDocument` 落 v1；`UpdatePreferences` 支持 locale/timezone 部分更新 | DOMAIN-MODEL §6.1b；ARCHITECTURE §8.8/§8.9 |
| API | 新增 `GET /documents/{document}/versions`、`GET /documents/{document}/versions/{version}`；`GET /artifacts` 新增 `q`（按名称或来源任务标题） | ARCHITECTURE §8.8/§8.9 |
| 前端 | `DocumentHistoryModal` + 项目/工作区资料「历史」入口；`NewMissionWizard` 搜索（防抖）、最近使用（localStorage）、按任务分组、已选数量与 Token 估算；Settings 时区控件；`formatDateTime` 支持时区 | ROADMAP §3.14 T1–T3 |
| 测试 | 新增 `v18_context_picker_test.go`、`v18_document_versions_test.go`、`v18_timezone_test.go`（6 个 feature 用例） | AC-23 ~ AC-25 |

---

## 2. 测试用例矩阵与执行结果

### 2.1 静态与自动化测试

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| AUT-01 | `go run . migrate` | 迁移成功（本地 dev 库已由分支预迁移：`No pending migrations found`） | ✅ PASS |
| AUT-02 | `go test ./...` 全量 | 全绿，无失败包 | ✅ PASS（`tests/feature` 54.313s 等全部 ok） |
| AUT-03 | `go test ./tests/feature -run TestV18 -count=1 -v` | 6 个 V1.8 用例通过 | ✅ PASS（2.020s，6/6） |
| AUT-04 | `npx vue-tsc --noEmit` | 无类型错误 | ✅ PASS（exit 0） |
| AUT-05 | `npm run build` | 生产构建成功 | ✅ PASS（14.67s） |
| AUT-06 | `go run ./scripts/archcheck` | domain/application 零框架 import | ✅ PASS（18 packages） |
| AUT-07 | `go vet ./...` | 无告警 | ✅ PASS（exit 0） |
| AUT-08 | dev SQLite 迁移结果抽查（只读直连） | 存量资料回填 v1、触发器存在 | ✅ PASS（`docs=22 versions=29 backfilled=4 triggers=2`；4 条回填行均为 `version_number=1`、`created_by_user_id=''`） |

> AUT-03 明细：`TestV18ContextPickerSearchFiltering` 0.24s、`TestV18DocumentVersionsAppendReadAndArchive` 0.18s、`TestV18DocumentVersionsCrossTenantDenied` 0.24s、`TestV18FrozenManifestSurvivesDocumentArchive` 0.27s、`TestV18SaveArtifactAsDocumentStartsAtVersionOne` 0.44s、`TestV18TimezonePreference` 0.47s。

### 2.2 HTTP E2E（真实 HTTP + queue worker）

来源：本轮新增 `scripts/test-v18-e2e.ps1`（可复用回归）。**最终 54/54 PASS**（含 7 条环境/数据准备断言）。

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| TC-01 | 新建资料 → 查版本 | 201；版本列表 1 条 `v1`，`dvr_` 前缀、`content_sha256=SHA256(content)`、`created_by_user_id=操作者`、`created_at` 为 UTC（`...Z`） | ✅ PASS |
| TC-02 | `PATCH` 修改标题/正文 → 查版本 | 200；追加 `v2`，列表按版本号倒序，`v1` 正文与哈希不变，`v2` 哈希不同且匹配 | ✅ PASS |
| TC-03 | 读取历史版本与非法版本号 | `v1` 回放旧正文；`v0` → 400/20001；`v99` → 404/30001；`vabc` → 400/20001 | ✅ PASS |
| TC-04 | 资料检索 `q` | 活跃资料可按标题/正文命中 | ✅ PASS |
| TC-05 | `DELETE` 归档资料 | 200；搜索隐藏；`PATCH` 404；再次 `DELETE` 404；`GET versions` 仍返回 2 条且 `v1` 可读 | ✅ PASS |
| TC-06 | 归档资料作为新 `context_refs` | 提交任务返回 404/30001 | ✅ PASS |
| TC-07 | 冻结 Manifest 不受后续修改/归档影响 | 带资料上下文提交并完成；修改+归档资料后 `context.manifest_hash` 不变且原正文仍在 | ✅ PASS |
| TC-08 | 文档搜索过滤 | 仅命中标题匹配项，已归档项与不匹配项不出现；无匹配返回 `items:[]` | ✅ PASS |
| TC-10 | 交付物搜索 `q` | 按来源任务标题命中、按交付物名称命中；无匹配返回空 `items` | ✅ PASS |
| TC-11 | `context_refs` 提交协议不变 | 同时引用 document + artifact 创建任务 201；`/missions/{id}/context` 的 `refs` 为 2 且类型齐全 | ✅ PASS |
| TC-12 | 交付物存成资料 | 201；该资料版本列表为 `v1` 且正文非空 | ✅ PASS |
| TC-13 | 跨租户隔离 | 另一租户按项目 ID 搜索文档/交付物不泄露；访问版本列表/详情均 404 | ✅ PASS |
| TC-14 | 未登录偏好接口 | GET/PATCH `/auth/me/preferences` → 401 | ✅ PASS |
| TC-15 | 注册默认偏好 | 注册返回 `locale=zh-CN`、`timezone=UTC`；`/auth/me` 与 preferences 含 `timezone=UTC` | ✅ PASS |
| TC-16 | 部分更新 | 只传 `timezone` 保持 locale；只传 `locale` 保持 timezone | ✅ PASS |
| TC-17 | 非法参数负面用例 | 空 body 400；`Mars/Olympus`、`Local`、`asia/shanghai`、`Asia/Shangai` 均 400/code 20001；`locale=en-us` 400 | ✅ PASS |
| TC-18 | 空串重置 | 空白 `timezone` 回退 `UTC`；空 `locale` 回退 `zh-CN` | ✅ PASS |
| TC-19 | Inertia 共享 prop | 登录后 GET `/settings` 的 `data-page` 含 `Asia/Shanghai` 与 `en-US`；游客 `/login` 共享 prop 默认 `timezone:UTC` | ✅ PASS |
| TC-20 | 跨登出/登录保持 | 重新登录后仍为 `locale=en-US`、`timezone=Asia/Shanghai` | ✅ PASS |
| TC-21 | 跨用户隔离 | 用户 B 默认 `UTC`/`zh-CN`；B 的 PATCH 携带伪造 `user_id=A` 只修改 B，A 值不变 | ✅ PASS |

### 2.3 UI 点击测试（内置浏览器真实点击）

流程覆盖：UI 注册 → 设置时区 → 项目资料创建/编辑/历史/归档 → 工作区历史 → 新建任务向导上下文搜索/最近使用/Token 估算/提交 → 切换英文。

| 用例 ID | 用例 | 预期 | 结果 |
|---|---|---|---|
| UI-01 | 注册页填写并提交 | 注册成功进入首页，侧栏显示用户与组织 | ✅ PASS |
| UI-02 | 设置 → 语言标签 | 显示「时区」区块、说明文案、默认值 `UTC`、保存按钮 disabled | ✅ PASS |
| UI-03 | 输入 `Asia/Shanghai` 保存 | 保存后整页刷新；回到语言标签输入框回显 `Asia/Shanghai`，保存 disabled | ✅ PASS |
| UI-04 | 输入非法时区 `Mars/Olympus` 保存 | 不刷新，出现错误 toast（英文界面显示 `Invalid request parameters.`） | ✅ PASS |
| UI-05 | 项目资料新建后点「历史」 | 弹窗标题「历史版本」，显示 `v1 当前版本`、内容 SHA-256、正文与时间 14:45:16（按 Asia/Shanghai 展示） | ✅ PASS |
| UI-06 | 编辑资料为第二版后查看历史 | 列表显示 `v2 当前版本` 与 `v1`；点击 `v1` 回放旧正文与旧 SHA-256 | ✅ PASS |
| UI-07 | 点击资料「删除」 | 无确认弹窗，立即从列表消失并提示「已删除」，界面无归档入口 | ⚠️ 记录 P2-1（行为符合归档隐藏，但 UI 无确认/无归档历史入口） |
| UI-08 | 工作区 → 项目资料 →「历史」 | 可打开同一历史弹窗并展示版本与 SHA-256 | ✅ PASS |
| UI-09 | 新建任务向导展开上下文 | 列出项目资料，并按来源任务标题「界面分组任务」分组展示交付物 | ✅ PASS |
| UI-10 | 搜索框输入「界面搜索甲」 | 250ms 防抖后仅保留匹配资料，另一资料与交付物隐藏 | ✅ PASS |
| UI-11 | 勾选资料 | 出现「已选 1 项 · 上下文约 3 tokens（估算） · 计入本次任务输入，受配额限制」 | ✅ PASS |
| UI-12 | 提交带上下文的任务 | 创建成功跳转任务列表，状态「待执行」，更新时间显示 14:47:27（Asia/Shanghai） | ✅ PASS |
| UI-13 | 重新打开向导上下文 | 出现「最近使用」标签「界面搜索甲」；点击后勾选并恢复已选数量/token 估算 | ✅ PASS |
| UI-14 | 搜索无匹配关键字 | 显示空态「没有匹配的资料或交付物。」 | ✅ PASS |
| UI-15 | 切换语言 English 并查看设置/历史弹窗 | 标签/提示文案为英文，日期格式为 `12/16/2026, 2:46:40 PM`（时区生效） | ✅ PASS |
| UI-16 | 项目工作台「最近任务/最近交付」时间 | 应与任务页同一任务一致显示 14:47 / 14:46 | ❌ FAIL：显示 `2026-12-16 06:47` / `06:46`（UTC） |
| UI-17 | 成果库列表时间 | 应与历史/任务页一致显示 14:46 | ❌ FAIL：显示 `2026-12-16 06:46`（UTC） |

> UI-16/UI-17 对照证据：同一任务在 `/missions` 显示 `2026/12/16 14:47:27`，在 `/projects/{id}` 显示 `2026-12-16 06:47`；同一交付物在 `/artifacts` 显示 `2026-12-16 06:46`，在资料历史弹窗与任务页为 14:46 时区展示。

### 2.4 ADR / SSOT 一致性专项核对

| 决策/契约条款 | 核对方式 | 结论 |
|---|---|---|
| `documents.archived_at` 可空；`DELETE` 语义为归档 | 迁移 `000210` + `service.go:890` + E2E TC-05 | ✅ 一致 |
| `document_versions` 字段、`dvr_` 前缀、`UNIQUE(org,id)` 与 `(org,document_id,version_number)`、复合外键、Append-Only 触发器 | 迁移 `000210`；dev SQLite `triggers=2`；feature 测试 UPDATE/DELETE 被 `append_only_violation` 拒绝；E2E TC-01 校验前缀与租户字段 | ✅ 一致 |
| 新建资料写 v1；交付物存成资料写 v1 | `service.go:816` + `integrity.go:257` 调用 `CreateDocument`；E2E TC-01/TC-12 | ✅ 一致 |
| `PATCH` 同事务追加 v+1 且旧版本不可变 | `service.go:854` + E2E TC-02/TC-03（历史回放与 SHA 校验） | ✅ 一致 |
| 存量资料迁移回填 v1，`created_by_user_id=''`，`content_sha256=SHA256(content)` | dev 库抽查 4 条回填行均为 v1 且 user 为空；迁移源码逐行计算 SHA-256 | ✅ 一致 |
| 归档后列表/检索隐藏、拒绝 PATCH/DELETE/新上下文引用；版本历史可读；冻结 Manifest 不变 | E2E TC-05/TC-06/TC-07 + feature 三个归档相关用例 | ✅ 一致 |
| 上下文选择器复用现有列表 API、不新增聚合端点 | `routes/api.go` 仅新增版本路由；`NewMissionWizard` 调用 `/documents?...&q=` 与 `/artifacts?...&q=`；E2E TC-08/TC-10 | ✅ 一致 |
| 搜索严格限定当前项目与租户，归档资料排除 | `artifact ListByOrg` 带 `organization_id`/`project_id` 条件 + `archived_at IS NULL`；E2E TC-08/TC-10/TC-13；feature 跨租户用例 | ✅ 一致 |
| 最近使用为前端 localStorage；按任务分组用 `mission_title`；Token 估算并标注「估算」；`context_refs` 协议不变 | `NewMissionWizard` 源码 + UI-09/11/13 + E2E TC-11 | ✅ 一致（按项目 ID 记录；Token 对交付物按 `size_bytes` 粗估） |
| `users.timezone` 默认 `UTC`、IANA 校验（含拒绝 `Local`）、空白回退 `UTC`、部分 PATCH、仅会话用户 | 迁移 `000220` + `domain/tenancy/timezone.go` + E2E TC-15~TC-18/TC-21；feature TestV18TimezonePreference | ✅ 一致 |
| `GET/PATCH /auth/me/preferences` 与 `/auth/me`、注册/登录返回 `timezone`；未登录 401；非法参数 code 20001 | E2E TC-14~TC-18 | ✅ 一致 |
| Inertia 共享 prop `timezone`（游客/空值回退 UTC；登录用户取偏好） | `bootstrap/app.go` + `handlers.go` pageProps；E2E TC-19；游客 `/login` HTML 抽查 `"timezone":"UTC"` | ✅ 一致 |
| 服务端时间/存储/哈希保持 UTC，仅前端按用户时区展示 | E2E TC-01 原始 JSON `created_at` 以 `Z` 结尾；`formatDateTime` 注入 `timeZone`；UI-05/06/12/15 任务页与历史弹窗按 Asia/Shanghai 展示 | ⚠️ **部分不一致**：`Projects/Show.vue`、`Artifacts/Index.vue` 仍显示原始 UTC（UI-16/17，P1-1） |
| 前端字典 `en-US` 为基准、`zh-CN` 扩展；新增 key 双语补齐 | `git diff` 双语文件新增同一组 key；UI-15 英文界面弹窗/时区文案正常 | ✅ 一致 |
| 新端点遵循 `/api/v1` 信封与错误码分段 | E2E TC-03（400/20001、404/30001）、TC-14（401）与各响应 `code/message/request_id` | ✅ 一致 |
| 架构红线（域/应用零框架依赖、无新增 `Mission.mode`、租户隔离、Append-Only 不可绕过） | `archcheck` OK；diff 未触碰禁止项；feature 触发器与跨租户负面用例；E2E TC-13 | ✅ 一致 |

---

## 3. 问题清单

### P1-1 — 项目工作台与成果库的时间展示忽略用户时区偏好（仍显示 UTC）

- **现象**：用户时区设置为 `Asia/Shanghai` 后，同一任务在「任务」页显示 `2026/12/16 14:47:27`，在项目工作台「最近任务」显示 `2026-12-16 06:47`（UTC）；同一交付物在成果库显示 `2026-12-16 06:46`，在资料历史弹窗/任务页为 14:46。
- **证据**：UI-16、UI-17；`resources/js/pages/Projects/Show.vue:94-96` 的 `formatTime` 直接 `String(v).replace('T',' ').slice(0,16)`，并在 375/387/419 行使用；`resources/js/pages/Artifacts/Index.vue:28-30` 同样直接截取，并在 52 行使用。两者均未引入 `@/lib/i18n` 的 `formatDateTime`。
- **对比**：`Missions/Index.vue:82`、`Orchestration/Repos.vue:66`、`DocumentHistoryModal.vue:80` 已走 `formatDateTime`（按 `timezone` 转换），因此仅这两页不一致。
- **影响**：P1。AC-25「界面按用户时区展示」与 `ROADMAP.md §3.14 T3.2`「所有日期展示统一走该 formatter」未完全闭环；用户看到相差 8 小时（或其它偏移）的错误本地时间，且跨页面自相矛盾。
- **建议**：
  1. 将 `Projects/Show.vue`、`Artifacts/Index.vue` 的 `formatTime` 改为调用 `formatDateTime`（空值返回 `''`/`'—'`，保留既有占位行为）。
  2. 可顺带把各页 `formatTime` 统一收敛到 `lib/i18n`，避免继续复制 raw slice 实现。
  3. 增加前端单测或 UI 回归：切换时区后检查项目页、成果库、任务页三处时间一致。

### P2-1 — 资料删除改为归档后，UI 仍是无确认的「删除」且无归档入口

- **现象**：在项目工作台资料 Tab 点击「删除」，无确认弹窗即发送 `DELETE /api/v1/documents/{id}`，资料从列表消失并提示「已删除」；由于归档资料在列表/检索中隐藏，用户在 UI 中无法再打开其版本历史（仅 API 可按已知 ID 读取 `/versions`）。
- **证据**：UI-07；`resources/js/pages/Projects/Show.vue:228-241`（`removeDoc` 直接 DELETE + `toast.success(t('deleted'))`）、`:444` 按钮文案 `t('delete')`；同页项目删除使用 `ConfirmDialog`，资料删除没有；`DOMAIN-MODEL §6.1b` 明确「版本历史仍可读」但 UI 未提供归档列表/恢复/查看历史入口。
- **影响**：P2 可用性与语义一致性。用户会误以为数据已永久删除，且无法从界面找回或查看已归档资料的版本历史；无确认也增加误触风险（虽然归档本身可恢复性优于物理删除）。
- **建议**：
  1. 按钮/提示文案改为「归档 / 已归档」，操作前加 `ConfirmDialog`（说明会从列表隐藏、历史版本保留）。
  2. 在项目/工作区资料列表提供「显示已归档」开关或归档区，允许查看归档资料的版本历史（至少让「版本历史仍可读」在 UI 可触达）。
  3. 若产品明确保持「归档即隐藏且不可恢复」，也应在确认弹窗中明示，避免「已删除」误导。

### 其他观察（未登记为缺陷）

- `Settings/Index.vue` 保存时区后调用 `window.location.reload()`，会重置到默认「模型与凭据」Tab（与既有语言切换行为一致，非本分支新增回归），体验略突兀。
- `UpdatePreferences` 为“先读用户再写两个字段”的实现；若同一用户并发发送“只改 locale”与“只改 timezone”两个 PATCH，理论上存在后写覆盖前者的竞态窗口（本地 SQLite 单连接下未复现，未达缺陷登记证据标准；可改为 SQL 按字段增量更新或事务内加锁）。
- `NewMissionWizard` 对交付物 Token 估算直接把 `size_bytes` 当字符数除以 4（中文按字节粗估会偏低），但 UI 明确标注「估算」，符合契约口径，仅作后续精度优化提示。

---

## 4. 环境问题记录（非产品缺陷）

| 问题 | 说明 | 处置 |
|---|---|---|
| Vite 只监听 IPv6 `::1:5173` | `curl http://127.0.0.1:5173/@vite/client` 返回 000，但端口在监听；改用 `http://localhost:5173` 返回 200 | UI 测试统一访问 `http://127.0.0.1:8000` 页面，Vite 模块由页面按 `localhost` 加载；健康检查用 `localhost` |
| PowerShell `ConvertFrom-Json` 自动把 ISO 时间转成 `DateTime` | 首轮 E2E 的 `created_at` 字符串断言误报 FAIL（显示 `12/16/2026 06:42:25`），原始响应实际为 `2026-12-16T06:42:25Z` | 脚本改为对响应 Raw 文本做正则校验（`...Z`），修正后 PASS；非产品缺陷 |
| 首轮 TC-11 断言字段/状态假设错误 | `execute_now=false` 时 `/team-missions` 正确返回 201；引用列表在 `/missions/{id}/context` 的 `refs` 字段而非 mission 详情 `context_refs` | 修正脚本断言后通过；非产品缺陷 |
| 本地 dev 库迁移已应用 | `go run . migrate` 输出 `No pending migrations found`，无法在该库观察首次迁移过程 | 用 dev 库抽查回填行/触发器；首次建库迁移路径由 6 个 feature 测试（各自全新 SQLite）覆盖 |
| PostgreSQL 未在本地实跑 | 本机无运行中的 PG 实例，双库矩阵按 ROADMAP 依赖 CI | 报告仅对 SQLite 实测负责；PG 侧留存 CI 验证项 |

---

## 5. 修复建议与下一轮重点

1. **P1-1（建议本轮修）**：`Projects/Show.vue` 与 `Artifacts/Index.vue` 改用 `formatDateTime`，并检查全仓是否还有 raw `replace('T')` 时间截取；补一条切换时区后的 UI 回归。
2. **P2-1（建议本轮或紧随修复）**：归档确认与文案、归档列表/历史入口。
3. **回归基线**：`scripts/test-v18-e2e.ps1` 可作为本分支回归脚本（54 项断言，包含正向与跨租户/非法值负面用例）。
4. 后续可选：补 PostgreSQL 矩阵运行记录、补 `UpdatePreferences` 并发用例。

---

## 6. 复现命令

```powershell
# 环境准备
cd X:\mosaic
go run . migrate
go build -o storage/mosaic-test.exe .
# 独立进程常驻（避免会话任务回收）
Start-Process -FilePath "X:\mosaic\storage\mosaic-test.exe" -WorkingDirectory "X:\mosaic" -PassThru
Start-Process -FilePath "X:\mosaic\storage\mosaic-test.exe" -ArgumentList @("queue:work","--concurrency=1","--sleep=1") -WorkingDirectory "X:\mosaic" -PassThru
Start-Process -FilePath "<node.exe>" -ArgumentList @("node_modules\vite-plus\bin\vp","dev") -WorkingDirectory "X:\mosaic" -PassThru
# 健康检查：http://127.0.0.1:8000/up 返回 200；Vite 检查 http://localhost:5173/@vite/client 返回 200

# 自动化
go test ./...
go test ./tests/feature -run TestV18 -count=1 -v
npx vue-tsc --noEmit
npm run build
go run ./scripts/archcheck
go vet ./...

# HTTP E2E（本地，脚本内置 NO_PROXY=*）
& .\scripts\test-v18-e2e.ps1
# 期望末尾：=== SUMMARY: PASS=54 FAIL=0 TOTAL=54 ===
```

---

## 7. 问题修复方案

### 7.1 P1-1 修复方案：统一日期时间展示到 `formatDateTime`

**改动文件**：`resources/js/pages/Projects/Show.vue`、`resources/js/pages/Artifacts/Index.vue`

1. 两个文件都从 i18n 引入 `formatDateTime`：
   - `Projects/Show.vue`：`import { formatDateTime, t } from '@/lib/i18n';`
   - `Artifacts/Index.vue`：`import { formatDateTime, t } from '@/lib/i18n';`
2. 将本地 `formatTime` 替换为与 `Missions/Index.vue` 一致的安全包装（空值保留原占位符，非法日期降级显示原串）：

```ts
// Projects/Show.vue（空值返回 '—'）
function formatTime(v?: string): string {
    if (!v) return '—';
    const d = new Date(v);
    if (Number.isNaN(d.getTime())) return String(v).slice(0, 19);
    return formatDateTime(d);
}
```

```ts
// Artifacts/Index.vue（空值返回 ''）
function formatTime(v?: string): string {
    if (!v) return '';
    const d = new Date(v);
    if (Number.isNaN(d.getTime())) return String(v).slice(0, 19);
    return formatDateTime(d);
}
```

3. 清理/防回归：
   - 全仓 grep `replace('T', ' ')`、`slice(0, 16)`、`toLocaleString(`、`toLocaleDateString(`，确认没有其它绕过 `formatDateTime` 的展示点（当前仅这两处）。
   - 可选的进一步收敛：在 `resources/js/lib/i18n/index.ts` 导出 `formatDateTimeOr(value, fallback)`，淘汰各页面复制的 `formatTime` 包装。
4. 重新验证：
   - `npx vue-tsc --noEmit`、`npm run build`。
   - UI 回归：用户时区设为 `Asia/Shanghai` 后，同一任务/交付物在 `/missions`、`/projects/{id}`、`/artifacts` 三处时间一致（例如均显示 14:47，而非 06:47）；切回 `UTC` 后三处同步变为 06:47。
   - 服务端无需改动（API 仍保持 UTC 时间字段与哈希语义不变）。

### 7.2 P2-1 修复方案：归档确认、文案与归档资料可达性

**改动文件**：`resources/js/pages/Projects/Show.vue`、`resources/js/lib/i18n/en-US.ts`、`resources/js/lib/i18n/zh-CN.ts`（如需界面查看已归档，再扩展列表 API 与 SSOT）

1. **最小修复（确认 + 文案，不改 API）**：
   - 在 `Projects/Show.vue` 增加 `archiveTarget = ref<ProjectDocument | null>(null)` 与 `archiveBusy = ref(false)`；原「删除」按钮改为 `@click="archiveTarget = doc"`。
   - 新增 `<ConfirmDialog>`（复用现有组件）：
     - `:open="!!archiveTarget"`
     - `:title="t('archive_document_title', { title: archiveTarget?.title || '' })"`
     - `:message="t('archive_document_hint')"`（说明：归档后从列表/检索隐藏、不可再作为新上下文引用、历史版本保留）
     - `:confirm-label="t('archive')"`、`:danger="true"`、`:loading="archiveBusy"`
     - `@confirm="archiveDoc"`、`@cancel="archiveTarget = null"`
   - `archiveDoc()` 内调用现有 `DELETE /api/v1/documents/{id}`，成功后 `toast.success(t('document_archived'))`、刷新列表、清空 `archiveTarget`；失败提示 `t('archive_failed')`。
   - 新增 i18n key（`en-US.ts` 为基准、`zh-CN.ts` 同步补齐），例如：
     - `archive` / `归档`、`archive_document_title`（`Archive “{title}”?` / `归档“{title}”？`）、`archive_document_hint`、`document_archived` / `已归档`、`archive_failed` / `归档失败`。
2. **可选增强（让“版本历史仍可读”在 UI 可达）**：
   - 后端为 `GET /api/v1/documents` 增加可选 `include_archived=1`（或 `status=archived`），`DocumentRepository.Search` 默认保持 `archived_at IS NULL`，仅在显式参数下包含归档行并返回 `archived_at`；同步更新 `DOMAIN-MODEL.md §6.1b`、`ARCHITECTURE.md §8.8` 与 PRD AC-23 描述。
   - 项目资料 Tab 增加「显示已归档」复选框（对齐工作区项目列表已有模式），归档资料以弱化样式展示并保留「历史」按钮；补 feature 测试（默认不返回归档、带参数返回、跨租户仍不泄露）与 UI 点击用例。
3. 重新验证：
   - 点击「归档」先弹确认框，取消不变更；确认后从默认列表消失并提示「已归档」。
   - 归档资料的 `/documents/{id}/versions` 仍可读（已有 feature + E2E TC-05 回归）；若实现可选增强，则从归档列表可打开历史弹窗。

### 7.3 其他观察的处置建议（非本轮必改）

- 时区保存后 `window.location.reload()` 重置到默认 Tab：可改用 Inertia `router.reload({ preserveState: true, preserveScroll: true })` 或记住当前 Tab（sessionStorage/查询参数）；与语言切换共用逻辑时一并处理。
- `UpdatePreferences` 并发覆盖风险：可把读写收敛为单条部分更新 SQL（如 `UPDATE users SET locale = COALESCE(?, locale), timezone = COALESCE(?, timezone), updated_at = ? WHERE id = ?`，未传字段传 `NULL`），或放在事务中；补并发 PATCH 测试。
- 交付物 Token 估算：明确 `size_bytes` 为字节口径的粗估；若要更准可基于预览正文长度计算，保持 UI「估算」标注不变。

---

## 8. 修复与复测记录（2026-12-16）

### 8.1 本次修复内容

| 缺陷 | 修复摘要 | 涉及文件 |
|---|---|---|
| **P1-1** | 两个页面 `formatTime` 改为 `formatDateTime` 时区包装（空值/非法日期安全降级） | `resources/js/pages/Projects/Show.vue`、`resources/js/pages/Artifacts/Index.vue` |
| **P2-1（最小修复）** | 资料删除改为「归档」：新增 `ConfirmDialog` 确认（标题含资料名、说明归档后果）、成功 toast `document_archived`、新增双语 i18n key；归档行隐藏编辑/归档操作 | `resources/js/pages/Projects/Show.vue`、`resources/js/lib/i18n/en-US.ts`、`zh-CN.ts` |
| **P2-1（可选增强）** | `GET /api/v1/documents` 新增显式 `include_archived=1`（默认仍排除归档，`q` 过滤与租户/项目隔离保持）；项目资料 Tab 与工作区项目资料面板新增「显示已归档」复选框，归档资料显示 `Archived` 徽标并保留「历史」入口 | `domain/mission/entities.go`、`adapters/orm/mission_repo.go`、`application/mission/service.go`、`runtime/tools/registry.go`、`adapters/inertia/agent_mission_handlers.go`、`resources/js/pages/Projects/Show.vue`、`resources/js/pages/Workspace/Index.vue` |
| 测试补齐 | 新增 `TestV18ArchivedDocumentListScopedByTenant`（默认隐藏、`include_archived=1` 可见带 `archived_at`、`q` 仍过滤、跨租户不泄露）；原版本测试补 `include_archived=1` 断言；HTTP E2E 脚本新增 3 条断言 | `tests/feature/v18_document_versions_test.go`、`scripts/test-v18-e2e.ps1` |
| 文档联动 | 同步 `DOMAIN-MODEL.md` §6.1/§6.1b、`ARCHITECTURE.md` §8.8、`PRD.md`（AC-23 与说明）、`ROADMAP.md` T1.0、`CHANGELOG.md` | SSOT 五份文档 |

### 8.2 静态与自动化复测

| 用例 | 结果 |
|---|---|
| `go build ./...` / `go test ./...` | ✅ PASS（`tests/feature` 41.705s 全绿） |
| `go test ./tests/feature -run TestV18 -count=1 -v` | ✅ PASS（7/7，含新增 `TestV18ArchivedDocumentListScopedByTenant` 0.07s） |
| `npx vue-tsc --noEmit` | ✅ PASS（exit 0） |
| `npm run build` | ✅ PASS（2.92s） |
| `go run ./scripts/archcheck` | ✅ PASS（18 packages，零禁止 import） |
| `go vet ./...` | ✅ PASS（exit 0） |

### 8.3 HTTP E2E 复测

`& .\scripts\test-v18-e2e.ps1` → **57/57 PASS**（较首轮 54 条新增 3 条）：
- TC-05：`include_archived=1` 能列出归档资料且 `archived_at` 非空（同时继续验证默认搜索隐藏、PATCH/DELETE 404、历史版本可读）。
- TC-08：`include_archived=1` 包含归档项且 `q` 过滤仍生效（不匹配项与 beta 不出现）。
- TC-13：跨租户带 `include_archived=1` 也不泄露归档/活跃资料 ID。

### 8.4 UI 真实浏览器复测

| 复测 ID | 操作与预期 | 结果 |
|---|---|---|
| UI-R1 | 时区为 `Asia/Shanghai`，打开项目工作台：最近任务显示 `12/16/2026, 2:47:27 PM`、最近交付显示 `2:46:41 PM`（不再为 UTC 06:47/06:46） | ✅ PASS（P1-1 关闭） |
| UI-R2 | 打开 `/artifacts`：交付物时间显示 `12/16/2026, 2:46:41 PM` | ✅ PASS（P1-1 关闭） |
| UI-R3 | 项目资料 Tab：按钮显示 `Archive`；点击后弹出确认框 `Archive “界面搜索甲”?` 与归档说明；点 `Cancel` 后资料仍在 | ✅ PASS |
| UI-R4 | 再次点击 `Archive` → 确认框点 `Archive`：资料从默认列表消失；勾选 `Show archived` 后出现 `Archived` 徽标与 `History`（无 Edit/Archive）；点击 `History` 正常打开版本历史（v1、SHA-256、本地时间 2:46:40 PM） | ✅ PASS（P2-1 关闭） |
| UI-R5 | 工作区 → Project documents：默认隐藏归档资料；勾选 `Show archived` 后归档资料带 `Archived` 徽标并保留 `History` 入口 | ✅ PASS |

### 8.5 复测结论

- **P1-1 已关闭**：项目工作台与成果库时间按用户时区展示，与任务页/历史弹窗一致。
- **P2-1 已关闭**：归档操作有明确确认与归档文案；默认列表仍隐藏归档，用户可通过「显示已归档」查看归档资料并进入版本历史；API 默认契约与上下文选择器排除归档行为保持不变。
- 修复未引入回归：V1.8 feature 7/7、HTTP E2E 57/57、UI 复测 5/5、构建与静态门禁全绿；未做任何 git commit/tag/push。

---

*报告生成：2026-12-16 · 测试基于分支 `feat/v1.8-context-preferences` @ `75b897d`（基线 `main` @ `5de3bce`），修复改动为工作区未提交变更。PASS 项均有实际输出/UI 状态佐证；`scripts/test-v18-e2e.ps1` 与本报告均未提交 git。*
## 9. 2026-12-16 改进功能复测：偏好设置页与账户级外观

### 9.1 变更摘要

- 侧栏左下角用户信息改为菜单入口：弹出「偏好设置」（`/preferences`）与「退出登录」；顶栏移除重复 Logout；折叠侧栏保留头像入口。
- 新增独立页面 `Preferences/Index`（`GET /preferences`，`requireUser`）：时区设置 + 「外观」设置；Settings 移除时区与外观 tab，保留组织级配置与语言切换。
- 外观从浏览器本地改为账户级：`users.appearance`（`auto | light | dark`，默认 `auto`）经 `GET/PATCH /api/v1/auth/me/preferences` 读写；Inertia 共享 prop `appearance` 与根模板 `ViewData.appearance` 保证登录后首屏按账户值渲染，`localStorage['mosaic-theme']` 仅作游客兜底。

### 9.2 测试与结果

| 检查 | 结果 |
|---|---|
| `npx vue-tsc --noEmit` | ✅ PASS（修复 i18n 重复 `appearance` key 后） |
| `npm run build` | ✅ PASS |
| `go test ./...` | ✅ PASS（含 `TestV18TimezonePreference` 新增 appearance 默认值/部分更新/非法值/重置/跨登录持久化/首屏 serverMode 断言） |
| `go run ./scripts/archcheck` / `go vet ./...` | ✅ PASS |
| `scripts/test-v18-e2e.ps1` | ✅ **61/61 PASS**（由 57 条新增 4 条 appearance 相关断言） |
| UI：用户菜单 / 折叠侧栏 | ✅ 仅「偏好设置」「退出登录」；点击外部与 Esc 关闭；折叠侧栏头像仍可打开菜单 |
| UI：`/preferences` 外观 | ✅ 切换 Light/Dark 即时生效，API 返回 updated appearance；清除 localStorage 后刷新仍按账户值恢复（首屏注入 `var serverMode = "light"`）；Inertia 导航不回退 |
| UI：时区 / i18n / Settings | ✅ 时区保存后刷新回显；中英文文案均生效；Settings 仅保留模型/治理/集成/巡检/语言 5 个 tab |

### 9.3 发现并修复的问题

- 前端 i18n 已存在 `appearance` key，新增同义 key 触发 `vue-tsc` TS1117 → 合并保留单一 key（中英文同步）。
- feature 测试中游客访问 `/preferences` 默认跟随重定向 → 改为 `WithoutRedirects()` 断言 302。
- 偏好设置页副标题原写“仅当前账号和当前浏览器生效”，与外观账户级不符 → 中英文均改为“保存在账户中，登录任意浏览器或设备都会生效”。

*复测结论：改进功能通过自动化与真实浏览器验证，未引入既有 V1.8 回归；测试后已恢复测试账号默认语言/时区/外观并停止本地服务。*
