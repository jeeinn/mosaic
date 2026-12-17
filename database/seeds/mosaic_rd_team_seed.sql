-- =============================================================================
-- Mosaic 研发场景测试数据（SQLite）
-- 表结构基线：database/migrations/2026_12_17_000010_mosaic_baseline.go
-- 内容：账号 / 组织 / 工作区 / 项目 / 仓库 / LLM 配置 / 3 个智能体 / 研发智能体团队 / 工作流
--
-- 用法（在仓库根目录，数据库为空或已 migrate:fresh 之后）：
--   sqlite3 storage/mosaic.sqlite ".read database/seeds/mosaic_rd_team_seed.sql"
-- 或 DB 工具里整段执行。脚本开头显式打开外键，末尾提交。
--
-- 约定：
--   * 时间是 TEXT，RFC3339 毫秒（UTC）；JSON 列是 TEXT；布尔是 0/1。
--   * 主键是应用生成的 <prefix>_<26 位 ULID>，本文件的 ID 已按前缀规则写好。
--   * 需要你替换的占位内容统一带 your- / example.com，直接改成真实地址即可：
--       project_repos.clone_url        → 真实仓库地址
--       model_providers.base_url       → 真实网关地址
--       model_providers.default_model  → 真实模型名
--       agents.model_name              → 真实模型名（三个智能体可不同）
--   * 测试账号：rd-lab@mosaic.dev / password123（bcrypt，可登录）
--   * secrets 里写入的是 mock key：明文 sk-mock-replace-with-real-key，
--     用当前 .env 的 APP_KEY 做 AES-256-GCM 加密，换过 APP_KEY 就解不开，
--     真实 Key 请在「设置 → 模型」页面重新保存（页面加密结果才可信）。
-- =============================================================================

PRAGMA foreign_keys = ON;
BEGIN;

-- -----------------------------------------------------------------------------
-- 0. 可选：重跑前清理本脚本写入的数据（按外键顺序）。首次执行请保持注释。
-- -----------------------------------------------------------------------------
-- DELETE FROM project_teams      WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM workflow_templates WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM teams              WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM agents             WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM project_repos      WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM model_providers    WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM secrets            WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM user_bootstrap_states WHERE user_id = 'usr_01MA1KNMM02F8NFH6MDMTXXRNN';
-- DELETE FROM projects           WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM workspaces         WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM organization_members WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM organizations      WHERE id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
-- DELETE FROM users              WHERE id = 'usr_01MA1KNMM02F8NFH6MDMTXXRNN';

-- -----------------------------------------------------------------------------
-- 1. 账号 / 组织 / 成员 / 工作区
-- -----------------------------------------------------------------------------
INSERT INTO users (id, name, email, email_verified_at, password, remember_token, created_at, updated_at,
                   locale, timezone, appearance)
VALUES ('usr_01MA1KNMM02F8NFH6MDMTXXRNN', '研发测试员', 'rd-lab@mosaic.dev', '2026-12-17T09:00:00.000Z',
        '$2a$10$Z/ZTys.E3PET9D02RsBebO7qZJM.Q0MFnuH6gqsFn4ekVjSX5EFlO', NULL,
        '2026-12-17T09:00:00.000Z', '2026-12-17T09:00:00.000Z',
        'zh-CN', 'Asia/Shanghai', 'auto');

INSERT INTO organizations (id, name, slug, created_by_user_id, created_at, updated_at)
VALUES ('org_01MA1KQF70KAFQJAHNMRN33V5H', 'Mosaic 研发测试组织', 'mosaic-rd-lab',
        'usr_01MA1KNMM02F8NFH6MDMTXXRNN', '2026-12-17T09:01:00.000Z', '2026-12-17T09:01:00.000Z');

INSERT INTO organization_members (id, organization_id, user_id, role, created_at, updated_at)
VALUES ('mem_01MA1KS9T01R1K6C5VGXJRSVQH', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        'usr_01MA1KNMM02F8NFH6MDMTXXRNN', 'owner', '2026-12-17T09:02:00.000Z', '2026-12-17T09:02:00.000Z');

INSERT INTO workspaces (id, organization_id, name, created_at, updated_at)
VALUES ('ws_01MA1KV4D0MB7J0XTJ8SAVY23M', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '研发工作区',
        '2026-12-17T09:03:00.000Z', '2026-12-17T09:03:00.000Z');

-- -----------------------------------------------------------------------------
-- 2. 项目（名称 + 项目配置：状态、工作区、关联团队）
-- -----------------------------------------------------------------------------
INSERT INTO projects (id, organization_id, workspace_id, name, description, status, created_at, updated_at)
VALUES ('prj_01MA1KWZ00GCZ5WYA9NG2JGCW4', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        'ws_01MA1KV4D0MB7J0XTJ8SAVY23M', 'Mosaic 智能体协作平台',
        '研发智能体团队联调用的示例项目，用于验证架构设计 → 开发 → 测试 → 人工确认。',
        'active', '2026-12-17T09:04:00.000Z', '2026-12-17T09:04:00.000Z');

-- -----------------------------------------------------------------------------
-- 3. 仓库（project_repos）。private 仓库请先在页面登记 Deploy Key，
--    再把 secret_id / deploy_credential_id 换成对应 ID；公开仓库留空即可。
-- -----------------------------------------------------------------------------
INSERT INTO project_repos (id, organization_id, project_id, clone_url, secret_id, deploy_credential_id, created_at)
VALUES ('rep_01MA1KYSK06ZB8KACPV4CSFHV7', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        'prj_01MA1KWZ00GCZ5WYA9NG2JGCW4',
        'https://git.example.com/your-org/mosaic-demo.git', '', '',
        '2026-12-17T09:05:00.000Z');

-- -----------------------------------------------------------------------------
-- 4. LLM 配置：secrets（密文）+ model_providers（地址与默认模型）
--    secret 的 ciphertext/nonce 是用当前 APP_KEY 加密的 mock key。
-- -----------------------------------------------------------------------------
INSERT INTO secrets (id, organization_id, name, scope, provider_type, ciphertext_b64, nonce_b64,
                     key_version, masked_preview, status, created_by_user_id, created_at, updated_at)
VALUES ('sec_01MA1M0M609DTABK5TXKJXMPQQ', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '研发主模型 API Key',
        'organization', 'openai',
        'NVM1U8RLVNEaQCkxSDqzrViOFENRajhcj1FjzCXaonEPySFtRgrH9CgSLcCk',
        'VarU7q/snMyc+Rc5', 1, 'sk-***-key', 'active',
        'usr_01MA1KNMM02F8NFH6MDMTXXRNN', '2026-12-17T09:06:00.000Z', '2026-12-17T09:06:00.000Z');

-- 4.1 研发主模型（OpenAI 兼容网关，占位地址）
INSERT INTO model_providers (id, organization_id, name, provider_type, base_url, default_model,
                             secret_id, is_default, status, created_at, updated_at)
VALUES ('mpv_01MA1M2ES0R0YV4V69Q1NC2BTS', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '研发主模型',
        'openai', 'https://api.your-gateway.example.com/v1', 'mock-chat-model',
        'sec_01MA1M0M609DTABK5TXKJXMPQQ', 1, 'active',
        '2026-12-17T09:07:00.000Z', '2026-12-17T09:07:00.000Z');

-- 4.2 内置测试模型（mock，不需要 Key）。想让流程先跑通就把智能体改绑到这个 provider。
INSERT INTO model_providers (id, organization_id, name, provider_type, base_url, default_model,
                             secret_id, is_default, status, created_at, updated_at)
VALUES ('mpv_01MA1M2ES0R0YV4V69Q1NC2BTW', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '内置测试模型',
        'mock', '', 'mock', NULL, 0, 'active',
        '2026-12-17T09:07:30.000Z', '2026-12-17T09:07:30.000Z');

-- -----------------------------------------------------------------------------
-- 5. 智能体：架构师（团长）/ 程序员 / 测试
--    capabilities_json 是角色能力标签，policies_json 才是服务端强制的工具白名单与护栏。
-- -----------------------------------------------------------------------------
INSERT INTO agents (id, organization_id, name, description, instructions, model_name,
                    model_provider_id, capabilities_json, policies_json, seed_key, status,
                    created_at, updated_at)
VALUES
('agt_01MA1M49C065K03MX9DS96PX67', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '架构师智能体',
 '负责方案拆解、模块边界、接口与数据结构约定，并给程序员和测试分派工作。',
 '你是研发团队的架构师，同时是团队团长。先读项目资料和仓库清单，输出模块划分、接口约定、数据结构与实施步骤，并明确程序员和测试各自做什么。不要自己写补丁，不要 push。只用 project.read 查看资料；资料不足时列出需要补充的内容，不要编造。',
 'mock-chat-model', 'mpv_01MA1M2ES0R0YV4V69Q1NC2BTS',
 '["planning","architecture","review"]',
 '{"allowed_tools":["project.read"],"max_iterations":24,"max_tokens":64000,"max_duration_sec":300,"max_tool_calls":32}',
 NULL, 'active', '2026-12-17T09:08:00.000Z', '2026-12-17T09:08:00.000Z'),

('agt_01MA1M63Z0W2MNHR77PSY30QGE', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '程序员智能体',
 '按架构方案在只读克隆目录里产出 unified diff 补丁和变更说明。',
 '你是研发团队的程序员。按架构师给出的方案，在只读克隆目录里编写 unified diff（change.patch）并附一段变更说明，用 artifact.markdown.create 保存。不要 push、不要修改远端、不要执行任意 shell；需要跑测试时交给测试智能体。只用 project.read 与 artifact.markdown.create。',
 'mock-chat-model', 'mpv_01MA1M2ES0R0YV4V69Q1NC2BTS',
 '["develop","code_generation"]',
 '{"allowed_tools":["project.read","artifact.markdown.create"],"max_iterations":24,"max_tokens":64000,"max_duration_sec":300,"max_tool_calls":32}',
 NULL, 'active', '2026-12-17T09:09:00.000Z', '2026-12-17T09:09:00.000Z'),

('agt_01MA1M7YJ0EXTG2QK2F78NAJNG', 'org_01MA1KQF70KAFQJAHNMRN33V5H', '测试智能体',
 '在只读克隆目录里跑白名单测试命令，给出通过或阻塞结论。',
 '你是研发团队的测试工程师。在只读克隆目录里用 sandbox.test.run 执行白名单命令（go test ./...、go vet ./...、npm test、pytest），汇总 exit_code 与 timed_out，给出通过或阻塞结论和最小复现步骤。不要 push，不要调用未授权工具。只用 project.read 与 sandbox.test.run。',
 'mock-chat-model', 'mpv_01MA1M2ES0R0YV4V69Q1NC2BTW',
 '["test","quality_gate"]',
 '{"allowed_tools":["project.read","sandbox.test.run"],"max_iterations":24,"max_tokens":64000,"max_duration_sec":300,"max_tool_calls":32}',
 NULL, 'active', '2026-12-17T09:10:00.000Z', '2026-12-17T09:10:00.000Z');

-- -----------------------------------------------------------------------------
-- 6. 研发智能体团队（团长 = 架构师，成员 responsibility 用 planning/develop/test）
-- -----------------------------------------------------------------------------
INSERT INTO teams (id, organization_id, workspace_id, name, description, members_json,
                   lead_agent_id, seed_key, status, created_at, updated_at)
VALUES ('tm_01MA1M9S50GDYWY6V909HQMD41', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        'ws_01MA1KV4D0MB7J0XTJ8SAVY23M', '研发智能体团队',
        '架构师派活、程序员改代码、测试跑命令的三角色研发团队（只读克隆 + 本地补丁 + 白名单沙箱测试）。',
        '[{"agent_id":"agt_01MA1M49C065K03MX9DS96PX67","responsibility":"planning","enabled":true},{"agent_id":"agt_01MA1M63Z0W2MNHR77PSY30QGE","responsibility":"develop","enabled":true},{"agent_id":"agt_01MA1M7YJ0EXTG2QK2F78NAJNG","responsibility":"test","enabled":true}]',
        'agt_01MA1M49C065K03MX9DS96PX67', NULL, 'active',
        '2026-12-17T09:11:00.000Z', '2026-12-17T09:11:00.000Z');

-- 项目与团队绑定，任务向导里才能按项目选到这个团队
INSERT INTO project_teams (organization_id, project_id, team_id, created_at)
VALUES ('org_01MA1KQF70KAFQJAHNMRN33V5H', 'prj_01MA1KWZ00GCZ5WYA9NG2JGCW4',
        'tm_01MA1M9S50GDYWY6V909HQMD41', '2026-12-17T09:11:30.000Z');

-- -----------------------------------------------------------------------------
-- 7. 工作流模板
--    7.1 三个智能体各占一个节点（适合逐个角色调试）
--    7.2 一个团队节点走内部四步（派活 / 建议 / 裁决 / 执行）
-- -----------------------------------------------------------------------------
INSERT INTO workflow_templates (id, organization_id, name, description, stages_json,
                                seed_key, status, created_at, updated_at)
VALUES ('wft_01MA1MBKR060ZZVK12RR05ZR1D', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        '研发 3 角色 + 人工确认', '架构设计 → 开发 → 测试 → 人工确认',
        '[{"name":"design","required":true,"requires_approval":false,"executor_kind":"agent","agent_id":"agt_01MA1M49C065K03MX9DS96PX67","stage_role":"planning","depends_on":[]},{"name":"develop","required":true,"requires_approval":false,"executor_kind":"agent","agent_id":"agt_01MA1M63Z0W2MNHR77PSY30QGE","stage_role":"develop","env":{"clone_repo":true,"sandbox":true,"push_after_approval":false},"depends_on":["design"]},{"name":"test","required":true,"requires_approval":false,"executor_kind":"agent","agent_id":"agt_01MA1M7YJ0EXTG2QK2F78NAJNG","stage_role":"test","env":{"clone_repo":true,"sandbox":true,"push_after_approval":false},"depends_on":["develop"]},{"name":"human_approval","required":true,"requires_approval":true,"stage_role":"review","depends_on":["test"]}]',
        NULL, 'active', '2026-12-17T09:12:00.000Z', '2026-12-17T09:12:00.000Z');

INSERT INTO workflow_templates (id, organization_id, name, description, stages_json,
                                seed_key, status, created_at, updated_at)
VALUES ('wft_01MA1MBKR060ZZVK12RR05ZR2D', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        '研发团队编排 + 人工确认', '团队节点（团长派活 → 队员建议 → 团长裁决 → 执行）→ 人工确认',
        '[{"name":"team","required":true,"requires_approval":false,"executor_kind":"team","team_id":"tm_01MA1M9S50GDYWY6V909HQMD41","stage_role":"develop","depends_on":[]},{"name":"human_approval","required":true,"requires_approval":true,"stage_role":"review","depends_on":["team"]}]',
        NULL, 'active', '2026-12-17T09:12:30.000Z', '2026-12-17T09:12:30.000Z');

-- -----------------------------------------------------------------------------
-- 8. 首登置备状态：指向上面这一套，避免登录时再自动建一份组织/项目/团队
-- -----------------------------------------------------------------------------
INSERT INTO user_bootstrap_states (user_id, default_organization_id, default_workspace_id,
                                   default_project_id, default_team_id, default_agent_id, bootstrapped_at)
VALUES ('usr_01MA1KNMM02F8NFH6MDMTXXRNN', 'org_01MA1KQF70KAFQJAHNMRN33V5H',
        'ws_01MA1KV4D0MB7J0XTJ8SAVY23M', 'prj_01MA1KWZ00GCZ5WYA9NG2JGCW4',
        'tm_01MA1M9S50GDYWY6V909HQMD41', 'agt_01MA1M49C065K03MX9DS96PX67',
        '2026-12-17T09:13:00.000Z');

COMMIT;

-- -----------------------------------------------------------------------------
-- 9. 自检（可选，单独执行）
-- -----------------------------------------------------------------------------
-- 三个智能体与团队绑定是否完整：
-- SELECT a.id, a.name, a.status, a.model_name, mp.name AS provider
--   FROM agents a LEFT JOIN model_providers mp ON mp.id = a.model_provider_id
--  WHERE a.organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
--
-- SELECT t.id, t.name, t.lead_agent_id, t.members_json, t.status
--   FROM teams t WHERE t.organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H';
--
-- 项目、仓库、团队、工作流是否挂对：
-- SELECT p.name, r.clone_url, tm.name AS team, w.name AS workflow
--   FROM projects p
--   LEFT JOIN project_repos r      ON r.project_id = p.id
--   LEFT JOIN project_teams pt     ON pt.project_id = p.id
--   LEFT JOIN teams tm             ON tm.id = pt.team_id
--   LEFT JOIN workflow_templates w ON w.organization_id = p.organization_id
--  WHERE p.id = 'prj_01MA1KWZ00GCZ5WYA9NG2JGCW4';

-- -----------------------------------------------------------------------------
-- 10. 想先不接真实模型、把流程跑通时，把三个智能体改绑内置 mock：
-- -----------------------------------------------------------------------------
-- UPDATE agents SET model_provider_id = 'mpv_01MA1M2ES0R0YV4V69Q1NC2BTW', model_name = 'mock', updated_at = '2026-12-17T09:14:00.000Z'
--  WHERE organization_id = 'org_01MA1KQF70KAFQJAHNMRN33V5H'
--    AND id IN ('agt_01MA1M49C065K03MX9DS96PX67','agt_01MA1M63Z0W2MNHR77PSY30QGE','agt_01MA1M7YJ0EXTG2QK2F78NAJNG');