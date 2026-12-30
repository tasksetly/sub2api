# Tasksetly 项目开发文档

> 这份文档是给 Claude Code 看的快速参考，开发前先读这里，减少重复探索。

## 快速定位

| 文件 | 用途 |
|------|------|
| **CLAUDE_DEV.md** | 本文档，开发前必读 |
| **AGENTS.md** | Git 工作流规则：功能完成后提交，不编译，只提交相关文件 |
| **DEV_GUIDE.md** | 环境配置和 CI 要求 |
| **README.md** | 项目介绍（用户视角） |

---

## 项目结构

```
sub2api/
├── backend/                    # Go 后端（Gin + Ent ORM）
│   ├── cmd/
│   │   ├── server/            # 主服务入口
│   │   ├── jwtgen/            # JWT 生成工具
│   │   ├── profit-preview/    # 利润预览工具
│   │   └── cleanup-ingress-reject-logs/  # 日志清理
│   ├── ent/                   # Ent ORM 生成代码（不要手动改，改 schema 后 go generate）
│   │   └── schema/            # 数据库 schema 定义（45+ 表）
│   ├── internal/
│   │   ├── config/            # 配置加载
│   │   ├── domain/            # 领域模型和常量（枚举、配置结构）
│   │   ├── handler/           # HTTP handlers（按模块分包）
│   │   │   └── admin/         # 管理员专用 handlers
│   │   ├── middleware/        # Gin 中间件（auth、CORS、rate limit）
│   │   ├── model/             # 请求/响应 DTO
│   │   ├── repository/        # 数据库访问层（读写封装）
│   │   ├── service/           # 业务逻辑层（核心逻辑在这里）
│   │   ├── platform/          # 第三方平台集成（OAuth）
│   │   ├── payment/           # 支付集成（Stripe、Airwallex、微信）
│   │   ├── pkg/               # 通用工具包
│   │   ├── server/            # HTTP 服务器配置和路由注册
│   │   ├── setup/             # 安装向导
│   │   ├── util/              # 内部工具函数
│   │   ├── web/               # 前端静态文件嵌入和 HTML 缓存
│   │   ├── integration/       # 外部服务集成
│   │   ├── securityaudit/     # 安全审计
│   │   └── testutil/          # 测试工具
│   ├── migrations/            # 数据库迁移文件
│   ├── pkg/                   # 对外暴露的工具包（pluginapi）
│   ├── resources/             # 嵌入资源
│   ├── dev-docs/              # 后端开发文档
│   ├── scripts/               # 脚本
│   ├── go.mod                 # Go 依赖（Go 1.27.3）
│   └── Dockerfile             # 后端构建镜像
├── frontend/                  # Vue 3 前端（TypeScript + TailwindCSS）
│   ├── src/
│   │   ├── api/               # API 调用封装（axios 封装，按模块分文件）
│   │   │   └── admin/         # 管理员 API
│   │   ├── assets/            # 静态资源（图片、图标）
│   │   │   └── icons/         # 图标
│   │   ├── components/        # 通用组件（按功能分子目录）
│   │   │   ├── common/        # 通用 UI 组件
│   │   │   ├── layout/        # 布局组件（Header、Sidebar）
│   │   │   ├── charts/        # 图表组件
│   │   │   ├── auth/          # 认证相关组件
│   │   │   ├── admin/         # 管理员组件
│   │   │   ├── keys/          # API Key 组件
│   │   │   ├── account/       # 账户组件
│   │   │   ├── channels/      # 渠道组件
│   │   │   ├── modelPlaza/    # 模型广场组件
│   │   │   ├── tickets/       # 工单组件
│   │   │   ├── payment/       # 支付组件
│   │   │   ├── user/          # 用户组件
│   │   │   └── Guide/         # 引导组件（driver.js）
│   │   ├── composables/       # Vue 组合式函数（useSeoMeta 等）
│   │   ├── constants/         # 常量定义
│   │   ├── features/          # 功能模块（相对独立的子功能）
│   │   │   ├── channel-monitor-v2/  # 渠道监控 v2
│   │   │   └── prompt-audit/  # Prompt 审计
│   │   ├── i18n/              # 国际化（en/zh）
│   │   │   └── locales/       # 翻译文件（en.ts、zh.ts）
│   │   ├── router/            # Vue Router 配置
│   │   ├── stores/            # Pinia 状态管理
│   │   ├── styles/            # 全局样式
│   │   ├── types/             # TypeScript 类型定义
│   │   ├── utils/             # 工具函数
│   │   ├── views/             # 页面组件
│   │   │   ├── admin/         # 管理员页面
│   │   │   ├── auth/          # 认证页面
│   │   │   ├── user/          # 用户页面
│   │   │   ├── public/        # 公开页面
│   │   │   └── setup/         # 安装向导页面
│   │   ├── App.vue            # 根组件
│   │   └── main.ts            # 入口文件（注册 pinia/router/i18n/head）
│   ├── public/                # 静态文件（robots.txt、sitemap.xml、llms.txt）
│   ├── package.json           # 前端依赖（用 pnpm）
│   ├── pnpm-lock.yaml         # pnpm 锁文件（必须提交）
│   ├── index.html             # HTML 入口（含 SEO meta）
│   └── vite.config.ts         # Vite 构建配置
├── deploy/                    # 部署配置（Docker Compose、K8s）
├── docs/                      # 用户文档
├── openspec/                  # OpenAPI 规范
└── tools/                     # 开发工具脚本
```

---

## 技术栈

### 后端

| 技术 | 版本 | 说明 |
|------|------|------|
| **Go** | 1.27.3 | 后端语言 |
| **Ent** | 0.14.5 | ORM 框架（Facebook 出品） |
| **Gin** | - | HTTP 框架 |
| **PostgreSQL** | 15+ | 主数据库 |
| **Redis** | 7+ | 缓存 + 会话 |

### 前端

| 技术 | 版本 | 说明 |
|------|------|------|
| **Vue** | 3.5+ | 前端框架（Composition API） |
| **Vue Router** | 4.2+ | 路由 |
| **Pinia** | 2.1+ | 状态管理 |
| **Vue I18n** | 9.14+ | 国际化（en/zh） |
| **TailwindCSS** | 3.4+ | 样式框架 |
| **Vite** | 5.0+ | 构建工具 |
| **TypeScript** | 5.6+ | 类型系统 |
| **@vueuse/core** | 10.7+ | Vue 组合式工具库 |
| **@vueuse/head** | 2.0+ | 动态 meta 标签（SEO） |

---

## 核心功能模块

### 后端（`backend/internal/`）

| 模块 | 路径 | 说明 |
|------|------|------|
| **用户管理** | `handler/user_handler.go`<br>`service/user.go`<br>`repository/user_repo.go` | 注册、登录、OAuth（GitHub/Google/微信/钉钉/OIDC）、邮箱验证 |
| **API Key** | `handler/apikey_handler.go`<br>`service/api_key.go` | API Key 生成、管理、配额 |
| **模型管理** | `handler/model_handler.go`<br>`service/model.go` | 支持 Claude、OpenAI、Gemini 等多个平台 |
| **渠道管理** | `handler/channel_handler.go`<br>`service/channel.go` | 上游渠道配置、监控、负载均衡 |
| **订阅计费** | `handler/subscription_handler.go`<br>`service/subscription.go` | 订阅套餐、充值、配额分发 |
| **支付集成** | `payment/stripe.go`<br>`payment/airwallex.go`<br>`payment/wechat.go` | Stripe、Airwallex、微信支付 |
| **使用统计** | `handler/usage_handler.go`<br>`service/usage.go` | 用户调用量、成本统计、渠道监控 |
| **管理后台** | `handler/admin/` | 用户管理、渠道配置、审计日志、风控 |
| **安全审计** | `securityaudit/` | Prompt 审计、内容审核 |
| **安装向导** | `setup/` | 首次部署时的配置向导 |

### 前端（`frontend/src/`）

| 模块 | 路径 | 说明 |
|------|------|------|
| **首页** | `views/HomeView.vue` | 公开落地页 |
| **认证** | `views/auth/` | 登录、注册、OAuth 回调、忘记密码 |
| **仪表盘** | `views/DashboardView.vue` | 用户概览 |
| **API Key** | `views/KeysView.vue` | Key 管理 |
| **使用统计** | `views/UsageView.vue` | 调用量、成本图表 |
| **订阅充值** | `views/PurchaseView.vue` | 购买套餐、充值 |
| **支付** | `views/payment/` | Stripe、Airwallex、微信、二维码 |
| **模型广场** | `views/ModelPlazaView.vue` | 可用模型展示 |
| **Playground** | `views/PlaygroundView.vue` | 在线调试 |
| **工单** | `views/TicketsView.vue` | 用户工单 |
| **管理后台** | `views/admin/` | 管理员功能（用户、渠道、订阅、审计） |
| **国际化** | `i18n/locales/en.ts`<br>`i18n/locales/zh.ts` | 中英文翻译 |
| **状态管理** | `stores/` | auth、app、admin、quota 等 |
| **SEO** | `backend/internal/web/seo.go`（服务端按路由注入）<br>`public/sitemap.xml`<br>`public/robots.txt`<br>`public/llms.txt` | SEO 优化（2026-11-03 新增，2026-12-02 改为服务端注入） |

---

## 开发工作流

### 0. 开发前必读

1. **先读这份文档（CLAUDE_DEV.md）**，了解项目结构。
2. **读 AGENTS.md**，知道不能编译、功能完成后要提交 git。
3. **优先复用代码**：搜索 `backend/internal/` 和 `frontend/src/` 看有没有现成的组件/函数/API。

### 1. 接到任务后

```bash
# 1. 搜索相关代码（找可复用的）
grep -r "关键词" backend/internal frontend/src

# 2. 读相关文件（不要只看函数名，要看实现）
Read backend/internal/service/xxx.go
Read frontend/src/views/xxx.vue

# 3. 开始写代码（优先复用现有函数、组件、样式）
```

### 2. 写代码时

- **后端**：
  - 新增 API：`handler/` 里加 handler，`service/` 加业务逻辑，`repository/` 加数据库操作。
  - 修改数据库：编辑 `ent/schema/`，跑 `go generate ./...` 生成代码（但 AGENTS.md 说不编译，所以只改 schema，告诉用户自己跑）。
  - 错误处理：用 `pkg/httputil` 的 `RespondError`，不要直接 `c.JSON`。
  - 日志：用 `log` 包（项目里有统一封装）。

- **前端**：
  - 新增页面：`views/` 加 `.vue`，`router/index.ts` 加路由，`i18n/locales/` 加翻译。
  - API 调用：`api/` 里封装，返回 Promise，用 axios。
  - 状态管理：优先在组件里用 `ref/reactive`，跨页面共享才用 Pinia store。
  - 样式：用 Tailwind class，不要写 `<style scoped>`（除非必须）。
  - 国际化：所有文案用 `$t('key')`，不要写死中文或英文。
  - SEO：新页面在 `router/index.ts` 的 `meta` 里加 `titleKey/descriptionKey`，然后在 `useSeoMeta.ts` 里调用。

### 3. 功能写完后

```bash
# 1. 静态检查（不编译）
git diff --check

# 2. 提交（只提交本次改动的文件）
git add backend/internal/handler/xxx.go frontend/src/views/xxx.vue
git commit -m "feat: 功能描述

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"

# 3. 更新这份文档（CLAUDE_DEV.md）
# 在"功能清单"章节加一行新功能
```

### 4. 功能清单更新规则

每完成一个功能，在下面"功能清单"章节加一行：

```markdown
| 2026-11-03 | SEO 优化 | 加 meta、sitemap、llms.txt、@vueuse/head | frontend/index.html, frontend/src/composables/useSeoMeta.ts | 085b9aad7 |
```

---

## 功能清单

| 日期 | 功能 | 说明 | 主要文件 | Commit |
|------|------|------|----------|--------|
| 2026-12-30 | 分组按 API Key 指定首选上游账号 | 管理员在分组编辑中填写组内 API Key ID 和上游账号 ID；账号不可选或抢不到并发槽时回到组内调度，保留模型、配额和续接归属等限制。认证缓存只保存当前 Key 的首选账号，命中不新增查询。新增迁移 276 和回归用例，通过 Go 格式/语法、Vue/TypeScript 语法、中英文文案键及差异检查，未构建、运行测试或执行迁移 | `frontend/src/views/admin/GroupsView.vue`<br>`backend/internal/service/{group_api_key_account_routing,gateway_scheduling,openai_account_scheduler}.go`<br>`backend/migrations/276_group_api_key_account_routing.sql` | 见本次提交 |
| 2026-12-29 | SVG 智商测试分组卡片与历史弹窗 | 恢复上方糖果测试的逐组历史色条；下方 SVG 按分组并排展示最新作品，点击卡片查看该组历史，再选一张查看大图或源码。保留筛选、分组提示词及快捷入口 | `frontend/src/views/IntelligenceTestView.vue`<br>`frontend/src/components/intelligenceTest/CandyTestResults.vue` | 见本次提交 |
| 2026-12-29 | 统一配置向导启动命令 | 网站只推荐 `npx @tasksetly/client-setup`，按编号选择客户端，回车确认配置；快捷参数仅保留在仓库说明中 | `frontend/public/docs/quickstart.html`、`frontend/public/docs/install-tools.html`、`docs/client-setup.md` | 本次提交 |
| 2026-12-29 | 新增 npx 与客户端安装教程并重写快速开始页 | 新增独立安装准备页面，说明 Node.js 同时提供 npm/npx，链接 WorkBuddy、Codex、Claude Code、Pi 官方安装资料，并给出 dsh 安装来源提示；快速开始页与仓库指南互相链接，补充 npx 命令和 WorkBuddy 原生 Chat 配置说明。仅做差异及静态链接/文案检查，未构建或部署 | `frontend/public/docs/install-tools.html`<br>`frontend/public/docs/quickstart.html`<br>`docs/client-setup.md` | 2bb656430 |
| 2026-12-29 | WorkBuddy 配置向导固定使用原生 Chat Completions | WorkBuddy 使用默认网关 `https://z.tasksetly.com`，固定请求 `/v1/chat/completions`，关闭自定义协议与 OpenAI Responses API 选项，并移除协议选择参数；撤销此前针对 WorkBuddy Responses 流式回复的兼容补丁。已做差异和 Node 语法静态检查，未运行测试、构建或部署 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs`<br>`backend/internal/service/openai_workbuddy_responses_compat.go`（删除） | f927bb976 |
| 2026-12-29 | 发布 WorkBuddy 原生 Chat 配置向导 npm 2.0.2 | npm 的 `2.0.1` 已处于不可覆盖的 staged 状态，改发 `2.0.2`；npm 已接受发布并处理中，registry 查询尚未可见。发布后可用 `npx @tasksetly/client-setup@2.0.2 apply workbuddy` | `frontend/public/docs/client-setup/package.json`<br>`docs/client-setup.md` | 已发布，等待 registry 生效 |
| 2026-12-29 | 修复配置向导推理等级选择的终端输入切换 | 模型和推理等级共用一次原始输入会话，避免两步之间恢复终端回显；确认或取消后才恢复终端。不改默认档位和配置写入规则。已补方向键和输入模式回归用例，通过 Node 语法和差异检查，未运行测试或终端联调 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 修复 WorkBuddy 向导只设档位未启用思考 | 写入 `onlyReasoning: true`，使两种协议下选中该模型时进入「仅思考模式」，即使不指定档位也生效。不改其他模型、全局或会话配置。已补回归用例，通过 Node 语法和差异检查，未运行测试、联调或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`frontend/public/docs/quickstart.html`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | WorkBuddy 向导选择接口协议并默认开启思考 | 默认 `/v1/responses`，可输入 `/v1/chat/completions` 或通过 `--workbuddy-protocol` 指定。按客户端格式写入实际协议和完整 URL，即使不指定推理等级也启用思考能力，不覆盖全局或会话设置。已补默认值、协议切换和保留配置用例，通过 Node 语法及差异检查，未运行测试、联调或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`frontend/public/docs/quickstart.html`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 配置向导选择推理等级并自动备份 | 五个客户端选完模型后可选推理等级，默认 `medium`，可不指定；确认等级后先自动备份再写入，不再询问，恢复和删除仍需确认。WorkBuddy 兼容模型数组和对象格式，保留已有模型。已补回归用例，通过 Node 语法及差异检查，未运行测试、构建或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`frontend/public/docs/quickstart.html`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | WorkBuddy 模型显示 Tasksetly 后缀 | 新增或重选 Tasksetly 模型时为显示名补 ` (tasksetly)`，保留自定义名称主体和实际请求 ID，重复配置不重复加后缀，不覆盖其他供应商同 ID 的条目。已补命名与幂等用例，通过 Node 语法及差异检查，未运行测试或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | WorkBuddy 向导保留已有模型 | 写入前备份并合并 `models.json`，追加新模型，保留现有条目、启用状态和其他字段。同 ID 的 Tasksetly 模型只更新地址和 Key；其他供应商同 ID、重复条目或无法解析的配置不写入。已补回归用例，通过 Node 语法和差异检查，未运行测试或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 配置向导直接覆盖与备份删除 | 新增 Shell 启动入口；确认后先备份，再覆盖五个客户端的主配置，Codex 直接写 `config.toml`，不创建命名 profile，保留 Pi 其他登录项和 dsh 其他环境变量。可查看、按编号恢复及二次确认删除单条备份，旧 profile 备份仍可按编号恢复。已更新覆盖与删除用例，通过 Shell、Node 和差异静态检查，未运行测试或发布 | `frontend/public/docs/client-setup/{client-setup.sh,client-setup.mjs,package.json}`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 配置向导为 API Key 增加掩码反馈 | 输入或粘贴时显示星号和位数，删除时更新；确认后仅显示长 Key 的前后各 4 位，中间用星号替代，短 Key 全部掩码。保留完整 Key 的内部处理，不将真实输入写入终端输出。已补掩码与退格用例，仅做语法、差异静态检查，未运行测试或发布 | `frontend/public/docs/client-setup/client-setup.mjs`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 配置向导联网选模型 | 五个客户端先隐藏输入 Key，再向所选网关请求 `GET /v1/models`，以方向键选择，不再手填或猜测模型 ID；确认后才备份和写入，取消及读取失败不改配置。请求限时限大小，不跟随重定向或打印错误正文，恢复仍离线。准备 npm `2.0.0`（未发布）；已补目录、方向键和取消用例，仅通过语法、包清单、下载链接及差异静态检查，未运行测试或联调 | `frontend/public/docs/client-setup/{client-setup.mjs,package.json}`<br>`frontend/public/docs/quickstart.html`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 修正配置向导的 npm 发布清单 | 使用 npm 规范化后的 `bin` 路径，发布包仅含 CLI、清单和许可证。确认打包内容与发布清单无警告；官方 npm registry 因账号缺少发布级双重验证拒绝发布，版本尚未上线 | `frontend/public/docs/client-setup/package.json` | 见本次提交 |
| 2026-12-28 | 快捷配置向导改用 Node.js | 以零第三方依赖的 Node.js 22+ CLI 替代 Python 下载版，三种系统共用启动命令，准备 `@tasksetly/client-setup` npm 包和 `npx` 入口（未发布）。保留五个客户端、隐藏输入与备份恢复，兼容旧备份；Codex 改用独立 profile，不改写原 `config.toml`。已补离线用例，通过 Node 语法、包清单、下载链接与差异静态检查，未运行测试、打包或构建 | `frontend/public/docs/client-setup/{client-setup.mjs,package.json}`<br>`frontend/public/docs/quickstart.html`<br>`docs/client-setup.md`<br>`tools/client-setup.test.mjs` | 见本次提交 |
| 2026-12-28 | 跨平台客户端快捷配置 | 在快速开始页提供本地向导，支持 Windows、macOS、Linux 上的 Codex、Pi、Claude Code、DeepSeek Harness 与 WorkBuddy。默认 `https://z.tasksetly.com`，可改地址和模型，Key 仅在终端隐藏输入；合并用户配置、写前备份，支持按历史编号恢复并保留恢复前的配置。已补离线回归用例，通过差异、Python 3.11 语法与下载链接静态检查，未运行测试、构建或客户端联调 | `frontend/public/docs/{client-setup.py,quickstart.html}`<br>`docs/client-setup.md`<br>`tools/test_client_setup.py` | 见本次提交 |
| 2026-12-27 | 上游余额与成本对账统一折算口径 | 余额合计逐家按修正系数折算后求和，不受筛选或分页影响。上游列表、分组比价及财务表展示折算余额、到账和限额，并保留上游原值。财务表并列原始消耗、折算成本及本地估算成本，实付原币和已落账成本不重复折算，余额提醒阈值仍用上游原值。已补回归用例，通过差异、Go 格式、ESLint、Vue/TypeScript 语法及中英文文案键检查，未编译、构建或运行测试 | `backend/internal/repository/upstream_provider_repo.go`<br>`frontend/src/components/admin/upstream/Upstream{Amount,FinanceTable,ProviderTable,GroupComparisonTable}.vue`<br>`frontend/src/views/admin/UpstreamProvidersView.vue` | 见本次提交 |
| 2026-12-27 | 自助开票列表对齐充值与兑换历史 | 在线订单复用充值账单表格；卡网兑换记录展示与兑换历史一致的编号、兑换码掩码、时间、到账内容，并单列核验实付和开票状态。开票历史分列关联订单 ID 与兑换记录编号；保留跨页混选和现有开票规则。已补回归用例，通过差异、Go 格式、ESLint、Vue/TypeScript 语法及中英文文案键检查，未构建或运行测试 | `frontend/src/components/payment/InvoiceApplicationPanel.vue`<br>`frontend/src/views/user/RedeemView.vue`<br>`backend/internal/service/invoice_redeem.go` | 见本次提交 |
| 2026-12-26 | 补齐简易模式自助开票菜单 | 简易模式隐藏管理员个人区时，将「自助开票」补到左侧管理菜单；标准模式及普通用户保留原入口、不重复显示。已补角色和模式组合用例，通过 ESLint、Vue/TypeScript 语法和差异检查，未构建或运行测试 | `frontend/src/components/layout/AppSidebar.vue`<br>`frontend/src/components/layout/__tests__/AppSidebar.channels.spec.ts` | 见本次提交 |
| 2026-12-26 | 自助开票页与卡网兑换开票 | 新增登录后 `/invoices`，在侧边栏、充值账单和卡网充值页提示入口；在线订单与管理员核验实付的已用卡网兑换记录可跨页混选，继续按合计严格大于 ¥100、最多 100 笔、预览并确认费用的规则申请。管理员可按 `#记录编号` 搜索并核验/撤销实付；到账额度不作票面金额，在线支付生成的内部兑换码排除，数据库防止重复占用并在明确拒绝后释放。新增迁移 275 和回归用例；通过差异、Go 格式/语法、ESLint、Vue/TypeScript 语法及文案键检查，未编译、构建、运行测试或联调 | `frontend/src/views/user/InvoiceView.vue`<br>`frontend/src/views/admin/RedeemView.vue`<br>`frontend/src/components/payment/InvoiceApplicationPanel.vue`<br>`backend/internal/service/invoice_{application,redeem}.go`<br>`backend/migrations/275_invoice_redeem_payments.sql` | 见本次提交 |
| 2026-12-26 | 充值页全宽与账单开票入口修正 | 充值页填满侧栏右侧内容区；已完成、未退款且未被开票申请占用的人民币账单，实付严格超过 ¥100 时在操作列显示「开票」，保留小额账单跨页合并，单笔开票不清空勾选。按需加载开票选项，失败可重试；查到申请被拒后刷新账单操作。已补回归用例，通过差异、ESLint、Vue/TypeScript 语法和中英文文案键静态检查，未编译、构建、运行测试或联调 | `frontend/src/views/user/PaymentView.vue`<br>`frontend/src/components/payment/{UserOrdersPanel,InvoiceApplicationPanel}.vue` | 见本次提交 |
| 2026-12-26 | 移除登录后的服务状态入口 | 登录后的侧边菜单和顶栏不再显示「服务状态」，保留公开首页入口和 `/status` 页面，不影响「渠道状态」 | `frontend/src/components/layout/{AppHeader,AppSidebar}.vue` | 见本次提交 |
| 2026-12-26 | 支付设置配置 Agent-QQ 开票 | 管理端支付设置可保存开票 API 地址、Key-Id、API Secret 和可选出票回调密钥，新请求即时读取数据库配置，保留环境变量/YAML 兜底；密钥不回显、不写入审计请求体，可显式清除回调密钥。已补回归用例，通过差异、Go 格式/语法、ESLint、Vue/TypeScript 语法和中英文文案键静态检查；未编译、构建、运行测试或联调 | `frontend/src/components/admin/settings/InvoiceSettingsCard.vue`<br>`backend/internal/service/invoice_settings.go`<br>`backend/internal/handler/admin/payment_handler.go` | 见本次提交 |
| 2026-12-26 | 充值账单快捷合并开票 | 充值页账单列表加入单笔快速开票、跨页多选与合并开票，复用现有开票表单与费用预览确认流程，合计票面金额严格大于 100 元，最多合并 100 笔；账单接口查询实际开票占用状态，历史已申请账单同步禁选。手续费沿用站内余额预留、按上游实际费用 1:1 结算、明确拒绝退回预留费用的流程，补充金额门槛、跨页合并、费用确认、余额不足、重复结算与拒单释放回归用例。通过差异、Go 格式/语法、ESLint、Vue/TypeScript 语法与中英文文案键静态检查，未编译、构建、执行测试或真实接口联调 | `frontend/src/components/payment/{UserOrdersPanel,OrderTable,InvoiceApplicationPanel}.vue`<br>`frontend/src/views/user/PaymentView.vue`<br>`backend/internal/handler/payment_handler.go`<br>`backend/internal/service/invoice_application.go`<br>`backend/internal/service/invoice_billing_test.go` | 见本次提交 |
| 2026-12-26 | 开票 API v1 扩展接入 | 复用现有 Agent-QQ 开票流程，支持最多 50 条规格明细、历史资料回显、分票 PDF 下载及张数、工商核验 422 提示与标准资料采用；新增出票回调原始体验签、独立密钥、事件持久化去重和乱序保护，查询与下载继续核对当前订单；兼容完整 API 基址，提交前校验 128 KiB 上限，中文备注按字符计数。回调地址为本站 `/api/v1/payment/webhook/invoice`，可配置 `INVOICE_WEBHOOK_SECRET`，新增迁移 274。已补回归用例，通过差异、Go 格式/语法、ESLint、Vue/TypeScript 语法、中英文开票文案键及 YAML 静态检查，未编译、构建、执行测试或真实接口联调 | `backend/internal/invoice/{client,webhook}.go`<br>`backend/internal/service/invoice_{application,specs,webhook}.go`<br>`backend/migrations/274_invoice_webhook_events.sql`<br>`frontend/src/components/payment/InvoiceApplicationPanel.vue`<br>`deploy/.env.example` | 见本次提交 |
| 2026-12-25 | 上下文虚增检测支持 Claude 和 Gemini | 上下文虚增检测扩展到 Anthropic Claude 与 Gemini 账号：按平台生成探测请求并估算完整输入 tokens；Claude 汇总 `input_tokens`、`cache_creation_input_tokens` 与 `cache_read_input_tokens`，Gemini 读取 `promptTokenCount`；本地沿用 o200k 估算 16K/64K/128K/275K 样本，保持 10% 容差；前端账号测试弹窗为 Claude 和 Gemini 提供测试模式与检测档位。已补入口、估算、流用量解析与前端用例，仅静态检查，未编译、构建或运行测试 | `backend/internal/service/account_context_probe.go`<br>`backend/internal/service/account_context_probe_test.go`<br>`backend/internal/service/account_test_service.go`<br>`frontend/src/components/admin/account/AccountTestModal.vue`<br>`frontend/src/components/admin/account/__tests__/AccountTestModal.spec.ts`<br>`frontend/src/i18n/locales/{en,zh}/admin/accounts.ts` | 见本次提交 |
| 2026-12-24 | 账号上下文虚增检测 | OpenAI/Codex 文本账号支持单账号与批量检测，复用本地 tokenizer 和账号上游请求链，比较完整请求的估算输入 tokens 与上游 usage；虚增 ≤10% 通过，超过 10% 标记疑似虚增，展示倍率和比例；提供约 16K/64K/128K/275K 四档（默认 16K），批量最多 4 并发，支持取消、进度和逐账号结果，每次 5 分钟超时；缺失 usage 无法判定，缓存 tokens 按输入总量计一次。已补边界、1.7 倍、协议用量和批量结果回归用例，通过差异、Go 格式/语法、ESLint、Vue/TypeScript 语法及中英文文案键静态检查，未编译、构建、运行测试或真实上游验证 | `backend/internal/service/account_context_probe.go`<br>`backend/internal/service/account_test_service.go`<br>`backend/internal/handler/admin/account_handler.go`<br>`frontend/src/components/admin/account/{AccountTestModal,BulkTestAccountModal,AccountContextTestResult}.vue`<br>`frontend/src/views/admin/AccountsView.vue`<br>`frontend/src/api/admin/accounts.ts` | 667eeb273 |
| 2026-12-24 | 智商测试检测失败自动重试 | 糖果与 SVG 的分组手动、定时及指定账号测试在检测失败后追加重试最多 3 次（共 4 次），有效回答立即判分为通过或未通过，整轮保存一条最终结果并统计总耗时。每次尝试超时 15 分钟，整轮最多 60 分钟，取消或整体超时后结束。中英文提示同步说明重试规则。已补重试耗尽、错误回答、失败恢复及取消/超时回归用例，仅静态检查，未编译、构建或运行测试 | `backend/internal/service/intelligence_test_retry.go`<br>`backend/internal/service/intelligence_test_service.go`<br>`backend/internal/service/intelligence_test_account.go`<br>`backend/internal/service/intelligence_test_retry_test.go`<br>`frontend/src/i18n/locales/{zh,en}/intelligenceTest.ts` | 见本次提交 |
| 2026-12-23 | 首页友情链接独立卡片 | 每条友链展示为独立可点击卡片，名称与简介分行，按手机单列、平板双列、桌面三列排列，补充 Logo 占位与加载失败回退、悬停及键盘焦点样式。已通过首页 ESLint、i18n 完整性检查（3 项）、vue-tsc 与 Vite 构建，构建时临时将 Node 堆上限设为 3 GB | `frontend/src/views/HomeView.vue` | 1733e0016 |
| 2026-12-23 | 服务状态页动态分组 | 按 `publicGroupList` 动态渲染全部公开分组与监控项，名称与顺序直接使用接口返回，不再固定四项；总体状态按实际返回的全部服务统计；已通过状态页单测、i18n 校验、vue-tsc 与 Vite 构建 | `frontend/src/utils/statusPage.ts`<br>`frontend/src/views/public/StatusPageView.vue`<br>`frontend/src/utils/__tests__/statusPage.spec.ts`<br>`frontend/src/i18n/locales/{zh,en}/statusPage.ts` | 见本次提交 |
| 2026-12-23 | 服务状态页名称按接口回显 | 监控名称改为路由营销名称后，按关键字匹配失败的项会按接口顺序补齐剩余监控，卡片标题与 ID 始终使用接口返回的 `monitorList[].name/id`；已通过状态页单测、i18n 校验、vue-tsc 与 Vite 构建 | `frontend/src/utils/statusPage.ts`<br>`frontend/src/utils/__tests__/statusPage.spec.ts` | 见本次提交 |
| 2026-12-23 | 服务状态页 | 新增公开 `/status` 页面，读取 Uptime Kuma 公开状态页接口展示 Claude、GPT、Codex、Gemini 当前状态、最近耗时、最后检测时间、探测历史与 24 小时可用率；60 秒自动刷新并支持手动刷新，处理加载/空数据/请求失败/数据过期状态并汇总总体状态；首页导航栏与页脚、应用顶栏及侧边栏补充入口。已通过前端状态页单测、i18n 校验、vue-tsc 与 Vite 构建 | `frontend/src/views/public/StatusPageView.vue`<br>`frontend/src/api/statusPage.ts`<br>`frontend/src/utils/statusPage.ts`<br>`frontend/src/router/index.ts`<br>`frontend/src/views/HomeView.vue`<br>`frontend/src/components/layout/AppHeader.vue`<br>`frontend/src/components/layout/AppSidebar.vue` | 见本次提交 |
| 2026-12-23 | 修复版本徽章多语言文案丢失 | 合并上游 v0.2.32 时 `misc.ts` 的 `version` 文案块被覆盖，导致前端构建 `check:i18n` 失败；从上游恢复中英文 33 个 `version.*` 键。仅静态检查，未编译、构建或运行测试 | `frontend/src/i18n/locales/en/misc.ts`<br>`frontend/src/i18n/locales/zh/misc.ts` | 见本次提交 |
| 2026-12-23 | 合并上游 v0.2.32 | 合并上游 v0.2.32 到 new 分支，解决清理流程重构、定时测试、账号探测、网关调度与前端侧边栏等冲突，保留本地定制功能；已用 Docker 构建镜像验证通过（前端与后端均编译通过） | `backend/cmd/server/wire.go`<br>`backend/internal/service/account_test_service.go`<br>`backend/internal/service/gateway_scheduling.go`<br>`backend/internal/service/openai_gateway_forward.go`<br>`frontend/src/components/layout/AppSidebar.vue` | 见本次提交 |
| 2026-12-23 | 友情链接配置 | 后台系统设置新增友链列表（名称、http(s) 地址、可选简介、可选 Logo、显示语言 all/zh/en，最多 100 条），公开设置与 SSR 注入同步下发；首页页脚上方按当前语言过滤展示友情链接区块，首页兜底内容（中文）由服务端直接输出所有语言/中文友链 `<a>` 标签到 HTML，不依赖 JS 以便收录；提交时校验地址并跳过空白行，审计记录变更。仅静态检查，未编译、构建或运行测试 | `backend/internal/service/setting_public.go`<br>`backend/internal/service/setting_update.go`<br>`backend/internal/web/seo.go`<br>`frontend/src/views/admin/SettingsView.vue`<br>`frontend/src/views/HomeView.vue` | 见本次提交 |
| 2026-12-21 | 开票服务费由申请人支付 | 按人民币服务费 1:1 扣站内余额，提交时预留预计费用，受理后按实结算，明确拒绝后退回，历史申请不补扣 | `backend/internal/service/invoice_balance.go`<br>`backend/migrations/273_invoice_balance_charge.sql`<br>`frontend/src/components/payment/InvoiceApplicationPanel.vue` | 见本次提交 |
| 2026-12-21 | 一键配置接入 WorkBuddy | API Keys 页面“导入到 CCS”改为统一“一键配置”入口，收纳 CC Switch 与 WorkBuddy；WorkBuddy 读取当前分组可用模型并支持多选，生成含多个模型及 `availableModels` 的 `models.json`，自动填入 API Key 与 `/v1/chat/completions` 地址，支持复制和下载。仅静态检查，未编译、构建或运行测试 | `frontend/src/views/user/KeysView.vue`<br>`frontend/src/components/keys/WorkBuddyConfigModal.vue`<br>`frontend/src/utils/workbuddyImport.ts`<br>`frontend/src/api/playground.ts` | 见本次提交 |
| 2026-12-20 | 会员自助开票 | 接入 Agent-QQ 服务端签名 API，用户可合并已完成支付订单申请、预览费用、查询进度和下载 PDF；合计票面金额必须严格大于 100.00 元，申请受理后订单不可退款 | `backend/internal/invoice/client.go`<br>`backend/internal/service/invoice_application.go`<br>`backend/migrations/272_agent_qq_invoices.sql`<br>`frontend/src/components/payment/InvoiceApplicationPanel.vue` | 见本次提交 |
| 2026-12-19 | 公开资料出口 | 新增 `/.well-known/ai-transit.json` 发现接口与 `/api/public/transit/v1/snapshot` 快照接口，展示公开模型价格、分组倍率、缓存用量和渠道监控；系统设置分别控制 API 与可视页面，缓存用量按 24 小时、7 天及累计窗口聚合，隐藏专属分组及内部账号/渠道信息。仅静态检查，未编译、构建或运行测试 | `backend/internal/service/public_transit.go`<br>`backend/internal/repository/usage_log_repo_public_transit.go`<br>`backend/internal/handler/public_transit_handler.go`<br>`frontend/src/views/public/PublicTransitView.vue`<br>`frontend/src/views/admin/SettingsView.vue` | 见本次提交 |
| 2026-12-19 | 公开资料出口响应语义对齐 | 补充分组模型白名单中的公开模型，恢复反向代理域名生成逻辑，移除快照内存缓存以保持缓存统计刷新语义与参考实现一致。仅静态检查，未编译、构建或运行测试 | `backend/internal/service/public_transit.go`<br>`backend/internal/handler/public_transit_handler.go` | 见本次提交 |
| 2026-12-18 | 支付方式切换取消订单拦截 | 停用支付渠道、移除或清空支付方式仅控制新订单入口，不再因未完成或过期待支付订单被拦截；保留旧订单状态及原渠道绑定，微信回调纳入已停用渠道，Stripe 从通知元数据定位原订单渠道；保留密钥、商户身份修改与删除保护；补充回归用例，通过差异静态检查，环境缺少 gofmt，未编译、构建或运行测试 | `backend/internal/service/payment_config_providers.go`<br>`backend/internal/service/payment_webhook_provider.go`<br>`backend/internal/handler/payment_webhook_handler.go`<br>`backend/internal/service/payment_config_providers_test.go`<br>`backend/internal/service/payment_webhook_provider_test.go`<br>`backend/internal/handler/payment_webhook_handler_test.go` | 见本次提交 |
| 2026-12-18 | 批量设置上游 Key 的 IP 白名单 | 在上游管理页输入 IP，批量追加到所有上游（sub2api / NewAPI Dashboard PAT）账号下全部 Key 的 IP 白名单；已有条目保留、已包含则跳过；支持设置并发数（默认上游数量 × 2），按站点轮询交错后分批执行以降低单站点限流；仅静态检查，未编译、构建或运行测试 | `backend/internal/service/upstream_provider_key_ip_whitelist.go`<br>`backend/internal/service/upstream_provider_client.go`<br>`backend/internal/repository/upstream_provider_repo.go`<br>`frontend/src/components/admin/upstream/UpstreamKeyIPWhitelistDialog.vue`<br>`frontend/src/views/admin/UpstreamProvidersView.vue` | 见本次提交 |
| 2026-12-13 | 智商检测仅列出当前账号 Key | Key 选项从登录身份获取用户 ID 并在数据库查询中过滤，拒绝无有效身份的请求；保留启用、未删除及已绑定分组条件；补充账号隔离与身份校验回归用例，仅静态检查，未编译、构建或运行测试 | `backend/internal/handler/admin/intelligence_test_handler.go`<br>`backend/internal/service/intelligence_test_service.go`<br>`backend/internal/repository/intelligence_test_repo.go` | 见本次提交 |
| 2026-12-13 | 上游成本差异汇总邮件 | 手动及定时核对时汇总成功上游的正负差额，合计大于 5 美元才发送一封含各上游明细的邮件；失败上游不计入合计；补充回归用例，仅静态检查，未编译、构建或运行测试 | `backend/internal/service/upstream_cost_reconciliation.go`<br>`frontend/src/components/admin/usage/UpstreamReconciliation.vue` | 见本次提交 |
| 2026-12-13 | 合并上游 v0.2.29 | 合并上游 GPT-6.3、OpenAI 配额自动重置与计费调整，保留现有定制及禁用的工作流；构建 Docker 镜像验证 | `backend/internal/service/openai_gateway_forward.go`<br>`backend/internal/service/openai_quota_auto_reset.go`<br>`frontend/src/components/account/`<br>`Dockerfile` | 见本次提交 |
| 2026-12-13 | 上游请求来源 IP 汇总 | 成本管理查询上游当天用量日志，按上游和跨上游去重汇总来源 IP、请求次数与缺失记录，提示分页不完整及查询错误；支持 Sub2API 与具备日志权限的 NewAPI PAT；仅静态检查，未编译、构建或测试 | `backend/internal/service/upstream_request_ips.go`<br>`frontend/src/components/admin/usage/UpstreamRequestIPs.vue` | 见本次提交 |
| 2026-12-13 | 修复上游成本核对构建 | 查询复用现有单行 SQL 辅助函数，修复仓储接口不支持 QueryRowContext 导致的后端编译错误 | `backend/internal/repository/upstream_cost_reconciliation.go` | 见本次提交 |
| 2026-12-13 | 上游成本核对与邮件提醒 | 成本管理配置告警邮箱并手动核对；按服务器时区 06:00、12:00、18:00 对启用同步的上游比较当天账单和本地逐笔成本，差额为正时发邮件；支持 Sub2API 和具备账单权限的 NewAPI PAT，失败显示原因；仅静态检查，未编译、构建、测试或真实发信 | `backend/internal/service/upstream_cost_reconciliation.go`<br>`backend/internal/repository/upstream_cost_reconciliation.go`<br>`backend/migrations/271_upstream_cost_reconciliation.sql`<br>`frontend/src/components/admin/usage/UpstreamReconciliation.vue` | 见本次提交 |
| 2026-12-12 | 修复多 SMTP 配置重复写入报错 | 配置初始化遇到已存在记录时，改用 Ent Ignore 保留原值并返回记录 ID，避免 DO NOTHING 无返回行导致保存或发信计数报 sql.ErrNoRows；补充首次初始化及重复初始化保留密码、用量、游标和版本的回归用例；仅静态检查，未编译、构建或运行测试 | `backend/internal/repository/setting_smtp_pool_repo.go`<br>`backend/internal/repository/setting_smtp_pool_integration_test.go` | 见本次提交 |
| 2026-12-12 | 多 SMTP 轮询与每日额度 | 邮件设置新增多服务商配置、启停、每日额度、今日用量及连接/发信测试；业务邮件轮询并跳过额度耗尽项，按服务端时区每日重置，发送尝试（含失败及测试邮件）计数；复用配置表事务行锁持久化游标和用量，保存保留密码与实时计数、版本冲突保护，兼容原单 SMTP；补充回归用例，通过格式、语法、文案键及差异静态检查，未编译、构建、运行测试或真实发信 | `backend/internal/service/smtp_pool.go`<br>`backend/internal/repository/setting_smtp_pool_repo.go`<br>`backend/internal/handler/admin/setting_handler_smtp_pool.go`<br>`frontend/src/views/admin/settings/SMTPProviderSettings.vue` | 见本次提交 |
| 2026-12-12 | 测试名称跟随 API Key 分组改名 | 糖果与鹈鹕（SVG）测试名称自动使用绑定 API Key 的当前分组名，保留绑定、历史和计划；历史按原分组 ID 展示当前名称与译文，已删除分组沿用快照；API Key 分组选择器及页面刷新时重读分组，忽略晚返回的旧请求；补充回归用例，仅静态检查，未编译、构建或运行测试 | `backend/internal/repository/intelligence_test_repo.go`<br>`backend/internal/repository/intelligence_test_repo_integration_test.go`<br>`frontend/src/views/admin/IntelligenceTestAdminView.vue`<br>`frontend/src/views/user/KeysView.vue`<br>`frontend/src/views/__tests__/IntelligenceTestAdminView.spec.ts`<br>`frontend/src/views/user/__tests__/KeysView.spec.ts`<br>`frontend/src/i18n/locales/{zh,en}/intelligenceTest.ts` | 见本次提交 |
| 2026-12-11 | 合并上游 v0.2.28 到 new | 合入 Wei-Shaw/sub2api 最新 tag（aa5d53fe8），解决 31 个文件冲突；保留智能路由、IP 白名单、通知、指纹、分组映射、人民币展示与 DeepSeek 峰值计费，适配服务接线、网关准入、上游分组/倍率同步及用量空态；仅静态检查，未编译、构建、运行测试或执行迁移 | `backend/cmd/server/wire_gen.go`<br>`backend/internal/server/routes/gateway.go`<br>`backend/internal/service/gateway_scheduling.go`<br>`backend/internal/service/upstream_provider_service.go`<br>`frontend/src/views/admin/AccountsView.vue`<br>`frontend/src/views/user/KeysView.vue` | 见本次提交 |
| 2026-12-10 | 智能路由流式首字指标 | 复用流式账号探测，记录首个非空文本的耗时用于评分与展示；保留完整答案校验，旧总耗时不混入首字评分；仅静态检查 | `backend/internal/service/account_test_service.go`、`backend/internal/service/smart_routing_service.go`、`frontend/src/components/account/AccountSmartScoreDialog.vue` | 见本次提交 |
| 2026-12-08 | 登录前校验账户 IP 白名单 | 密码、二次验证、Passkey、OAuth 登录和刷新令牌时读取最新规则，未授权 IP 返回 403；已登录浏览器收到白名单拒绝后清除会话并返回登录页。 | `backend/internal/service/auth_service.go`<br>`backend/internal/service/user_jwt_ip_whitelist.go`<br>`frontend/src/api/client.ts`<br>`frontend/src/api/tokenRefresh.ts` | 见本次提交 |
| 2026-12-08 | 账户登录 IP 白名单 | 个人资料新增“登录 IP 白名单”：按账户保存 IP/CIDR 规则，JWT 中间件与管理员 JWT 校验统一拦截非白名单 IP（403 `IP_NOT_ALLOWED`，读取失败 503 fail closed），API Key 网关不受影响；白名单在进程内缓存 10 分钟（保存时失效本实例，多实例最多延迟一个 TTL）；保存时当前 IP 必须被覆盖以防锁死；仅静态检查，未编译/构建/运行测试 | `backend/internal/service/user_jwt_ip_whitelist.go`<br>`backend/internal/server/middleware/jwt_ip_whitelist.go`<br>`backend/internal/handler/user_security_handler.go`<br>`frontend/src/components/user/profile/ProfileIPWhitelistCard.vue` | 见本次提交 |
| 2026-12-08 | 管理员充值/异地登录提醒 | 管理员调整用户余额、管理员从新网络段登录时，可通过全局 webhook（新增 `admin.balance.adjusted`、`admin.login.new_location` 事件，复用签名/重试/SSRF 防护）和独立收件人邮件提醒；异地判定按 IPv4 /24、IPv6 /48 网段比较并带 10 分钟冷却；设置页新增提醒开关与收件人配置；仅静态检查，未编译/构建/运行测试 | `backend/internal/service/admin_notification_service.go`<br>`backend/internal/handler/admin/setting_handler_admin_notification.go`<br>`backend/internal/server/middleware/client_context.go`<br>`frontend/src/views/admin/settings/NotificationWebhookSettings.vue` | 见本次提交 |
| 2026-12-06 | 专属用户返现有效期 | 管理员可按邀请人设置返现有效期，从被邀请用户注册时起算；留空沿用全局，0 为永久 | `backend/internal/service/affiliate_service.go`<br>`backend/migrations/270_affiliate_rebate_duration.sql`<br>`frontend/src/views/admin/SettingsView.vue` | 见本次提交 |
| 2026-12-04 | 智商测试分组名称国际化 | 公开智商测试接口（SVG 与糖果）按 `Accept-Language` 用分组 `i18n` 译文展示分组名，无译文或分组已删除时沿用原名/快照名；译文表不出现在接口 JSON 中；前端切换语言时整页刷新重新拉取，无需改前端 | `backend/internal/service/intelligence_test_service.go`<br>`backend/internal/repository/intelligence_test_repo.go`<br>`backend/internal/handler/admin/intelligence_test_handler.go`<br>`backend/internal/service/intelligence_test_i18n_test.go` | 见本次提交 |
| 2026-12-04 | 法律文档与拉新落地页 | 新增服务条款、隐私政策、退款政策三篇中英文 Markdown，走现有 `/legal/:documentId` 路由并按当前语言渲染（退款政策：仅退余额、7 天、仅 USDT，Polygon/BSC）；新增未登录可访问的 `/invite` 拉新落地页，展示后台配置的返现比例、转余额与 USDT 提现说明；公开设置新增 `affiliate_rebate_rate`；首页页脚补充条款入口；服务端 SEO 与后端模式白名单同步 `/invite`；仅静态检查，未编译/构建/运行测试 | `docs/legal/{terms,privacy,refund}.{zh,en}.md`<br>`frontend/src/views/public/InviteLandingView.vue`<br>`frontend/src/views/public/LegalDocumentView.vue`<br>`backend/internal/service/setting_public.go`<br>`backend/internal/web/seo.go` | 20ac1ab93 |
| 2026-12-02 | 智能路由分组筛选 | 启用分组支持平台下拉与名称模糊搜索组合筛选，保留隐藏分组的勾选状态；仅静态检查，未编译/构建/运行测试 | `frontend/src/views/admin/SmartRoutingView.vue`<br>`frontend/src/i18n/locales/zh/admin/smartRouting.ts`<br>`frontend/src/i18n/locales/en/admin/smartRouting.ts` | c41044cba |
| 2026-12-02 | 优惠码每 IP 限用一次 | 优惠码新增 `ip_once` 开关，开启后同一注册 IP 只能使用一次（注册前校验 + 应用时行锁内复查，取不到 IP 按已使用处理）；使用记录保存并展示注册 IP；新增迁移 269，新列不在 ent schema 中，由仓储原生 SQL 读写；仅静态检查，未编译/构建/运行测试 | `backend/internal/service/promo_service.go`<br>`backend/internal/repository/promo_code_repo.go`<br>`backend/migrations/269_promo_code_ip_once.sql`<br>`frontend/src/views/admin/PromoCodesView.vue` | 7e867f6fb |
| 2026-12-02 | 首页文案与 SEO 国际化 | 更新首页英文标题及中英文落地页内容，增加首页浏览器标题翻译，并适配 API 快速开始文案；仅静态检查，未构建/运行测试 | `frontend/src/views/HomeView.vue`<br>`frontend/src/i18n/index.ts`<br>`frontend/src/i18n/locales/en/landing.ts`<br>`frontend/src/i18n/locales/zh/landing.ts`<br>`frontend/src/router/title.ts` | 待填 |
| 2026-12-01 | 智能路由评分调整 | 成本分改按最低倍率比例并统一 OpenAI OAuth 调度倍率口径；单账号模型的延迟分给中间值；加权分配新增集中度参数，最优优先只看评分；答案按完整词匹配；满载账号跳过探测；仅静态检查，未编译/构建/运行测试 | `backend/internal/service/smart_routing.go`<br>`backend/internal/service/smart_routing_service.go`<br>`frontend/src/views/admin/SmartRoutingView.vue` | fb16bc650 |
| 2026-12-01 | 智能路由前端 | 账号列表新增智能评分列（颜色分级、异常标记），点击查看各项得分、探测记录并可立即探测；新增 `/admin/smart-routing` 设置页配置开关、启用分组、分配方式、各平台探测模型、探测参数与权重；仅静态检查，未构建/运行测试 | `frontend/src/views/admin/SmartRoutingView.vue`<br>`frontend/src/components/account/AccountSmartScoreCell.vue`<br>`frontend/src/components/account/AccountSmartScoreDialog.vue`<br>`frontend/src/api/admin/smartRouting.ts`<br>`frontend/src/views/admin/AccountsView.vue` | 06c17e55e |
| 2026-12-01 | 智能路由审查修复 | 异常账号改在候选过滤后排除并可兜底；探测 503/529 视为临时错误；旧选号路径与 previous_response_id 续接也排除异常账号；手动/定时探测按账号互斥；修正过期探测分、模型冷却时长与 OpenAI 结果上报；仅静态检查，未编译/运行测试 | `backend/internal/service/gateway_scheduling.go`<br>`backend/internal/service/smart_routing_service.go`<br>`backend/internal/service/openai_account_scheduler.go`<br>`backend/internal/service/openai_ws_forwarder_support.go` | 9dc837461 |
| 2026-11-30 | 智能路由后端（账号评分） | 全局配置启用分组、加权/最优优先分配、各平台探测模型列表；定时探测按模型顺序回退（仅模型不存在才换下一个并写入模型冷却），连续失败标记异常、期满重测；汇总探测成功率/延迟、真实请求上游错误率/首字延迟与上游成本倍率得出评分；网关与 OpenAI 调度在启用分组内排除异常账号并按评分×空闲度分配；新增迁移 268 与 `/admin/smart-routing/*`；仅静态检查，未编译/运行测试 | `backend/internal/service/smart_routing.go`<br>`backend/internal/service/smart_routing_service.go`<br>`backend/internal/repository/smart_routing_repo.go`<br>`backend/internal/service/gateway_scheduling.go`<br>`backend/internal/service/openai_account_scheduler.go`<br>`backend/migrations/268_smart_routing.sql` | cbb795ce8 |
| 2026-11-30 | 充值快捷金额新增挡位 | 快捷支付在 10/20/50/100/150 基础上新增 200、500、1000、2000 挡位。 | `frontend/src/views/user/PaymentView.vue` | 5c89e79de |
| 2026-11-29 | 注册与全站封禁统一客户端 IP | 注册记录、全站黑名单匹配及防误封校验复用用户操作日志的 IP 解析。 | `backend/internal/server/middleware/global_ip_blacklist.go`、`backend/internal/handler/admin/setting_handler_ip_blacklist.go`、`backend/internal/handler/admin/user_handler.go` | 6519815d3 |
| 2026-11-29 | 智商测试历史色条自适应宽度 | 糖果测试历史按分组压缩在一行，无需横向滚动，保留单次结果详情入口。 | `frontend/src/components/intelligenceTest/CandyHistoryStrip.vue` | 55fdfcc41 |
| 2026-11-29 | 易支付下单 IP 解析 | 易支付订单和 `/mapi.php` 的 `clientip` 使用与使用记录相同的 IP 解析方式，其他渠道不变。 | `backend/internal/handler/payment_handler.go`<br>`backend/internal/service/payment_order.go`<br>`backend/internal/service/payment_service.go` | 79036e445 |
| 2026-11-28 | 上游供应商余额汇总 | 上游管理展示全部供应商最近同步的余额合计，不受搜索、状态筛选或分页影响。 | `backend/internal/repository/upstream_provider_repo.go`<br>`frontend/src/views/admin/UpstreamProvidersView.vue` | fb1ef4118 |
| 2026-11-27 | 分组禁用与恢复 | 禁用分组不在用户可选分组和在售订阅套餐中展示，用户创建/换绑 API Key 时不能绑定；已绑定 Key 的代理请求由现有鉴权拦截，重新启用后恢复可见和使用。 | `backend/internal/service/api_key_service.go`<br>`backend/internal/service/payment_config_plans.go`<br>`backend/internal/service/api_key_group_visibility_test.go` | ffc25c892 |
| 2026-11-25 | 国产模型人民币定价展示与 DeepSeek 峰值计费 | 国产平台渠道/分组价格编辑器和模型广场官方价使用人民币符号，不做汇率换算；DeepSeek 默认价固定按峰值计费，Flash 输入/输出 ¥2/¥8、Pro ¥9/¥27 每百万 token，缓存命中价同样采用峰值；其他平台价格、符号及计费逻辑不变，显式自定义渠道/分组价格保持原配置。 | `backend/internal/service/billing_service.go`<br>`frontend/src/components/admin/channel/PricingEntryCard.vue`<br>`frontend/src/components/admin/channel/IntervalRow.vue`<br>`frontend/src/components/modelPlaza/PlazaModelPricingTable.vue` | eb46887f1 |
| 2026-11-22 | 账号管理按模型筛选 | 手动输入模型 ID，按账号映射和平台内置模型匹配，支持通配映射。分页、全选、批量编辑和导出沿用相同筛选条件。 | `frontend/src/views/admin/AccountsView.vue`<br>`backend/internal/repository/account_repo.go`<br>`backend/internal/service/admin_account_model_filter.go` | f788bf0d1 |
| 2026-11-20 | 用户端 SVG 智商测试按组展示最新作品 | 每组默认只显示最新 SVG，点击可展开或收起历史记录，并放大作品卡片和预览尺寸 | `frontend/src/views/IntelligenceTestView.vue` | 358070a4f |
| 2026-11-20 | 调整充值页兑换码提示位置 | 将获取兑换码提示移到支付方式标题旁，无可用支付方式时仍显示 | `frontend/src/views/user/PaymentView.vue`<br>`frontend/src/components/payment/PaymentMethodSelector.vue` | 45f0726fa |
| 2026-11-20 | 充值页获取兑换码提示 | 在余额卡片下方提示支付宝或微信支付用户获取兑换码，链接在新标签页打开。前端生产构建和后端编译通过 | `frontend/src/views/user/PaymentView.vue` | 6db2cca40 |
| 2026-11-20 | 自定义菜单直接打开外链 | 每个菜单项可选择使用现有页面展示方式，或在当前标签页直接打开配置的 HTTP(S) 链接。前端生产构建和后端编译通过 | `frontend/src/views/admin/SettingsView.vue`<br>`frontend/src/components/layout/AppSidebar.vue`<br>`backend/internal/handler/admin/setting_handler_update.go` | d7e60fc57 |
| 2026-11-19 | 已有 API Key 换组时查看糖果检测 | 列表快捷换组和编辑弹窗均显示对应分组最近 50 条检测色条及历史链接 | `frontend/src/views/user/KeysView.vue` | 6e13fff5b |
| 2026-11-19 | 降低分组糖果检测色条密度 | 创建 API Key 时，每个分组的色条最多展示最近 50 条糖果检测记录 | `frontend/src/views/user/KeysView.vue` | f1b0d3c42 |
| 2026-11-19 | 创建 API Key 按分组倍率排序 | 同一平台类别内按分组基础倍率从小到大排列，相同倍率沿用原顺序 | `frontend/src/views/user/KeysView.vue` | 6cb97522c |
| 2026-11-19 | 分组糖果检测色条自适应 | 创建 API Key 时，分组选项内的色条加高并随可用宽度伸缩，每组最多显示最近 100 条可用记录，间距随记录数和宽度调整。Vue、TypeScript 语法与差异检查通过 | `frontend/src/views/user/KeysView.vue`<br>`frontend/src/components/intelligenceTest/CandyHistoryStrip.vue` | 49d0d91f7 |
| 2026-11-19 | 调整分组选项与智商检测结果布局 | 创建 API Key 时，糖果历史色条与分组名、倍率同排。用户页上下排列糖果与 SVG 结果，各分组糖果历史集中在同一区块，SVG 提示词仍按分组查看。已做语法与差异检查，未构建或运行测试 | `frontend/src/views/user/KeysView.vue`<br>`frontend/src/views/IntelligenceTestView.vue`<br>`frontend/src/components/intelligenceTest/CandyTestResults.vue` | 346cc6d38 |
| 2026-11-19 | 智商测试同页切换与分组提示词 | 用户页通过同一页面的切换项查看糖果和 SVG 测试。SVG 分组的提示词默认收起，支持悬停或点击展开。优先展示历史快照，旧记录可显示明确标注的同分组当前配置。已补回归用例，静态检查通过，未运行构建或测试 | `frontend/src/views/IntelligenceTestView.vue`<br>`frontend/src/components/intelligenceTest/SVGGroupPrompts.vue`<br>`backend/internal/service/intelligence_test_service.go` | 931bf8c73 |
| 2026-11-19 | 创建 API Key 时查看分组糖果检测 | 创建弹窗的分组选项复用糖果检测彩色历史条，最多展示最近 12 次，链接定位到该分组完整历史；已补回归用例，通过差异、语法和国际化静态检查，未构建或运行测试 | `frontend/src/views/user/KeysView.vue`<br>`frontend/src/components/intelligenceTest/CandyHistoryStrip.vue` | 1618e5146 |
| 2026-11-18 | 管理员邀请返现汇总 | 邀请列表顶部汇总所有符合筛选的邀请，展示邀请人数、充值人数与转化率、成功充值笔数与金额、累计返现。日期按邀请时间筛选。已补回归用例，通过差异、格式、语法及国际化静态检查，未构建或运行测试 | `backend/internal/repository/affiliate_repo.go`<br>`frontend/src/views/admin/affiliates/AdminAffiliateRecordsTable.vue` | 57d9c3916 |
| 2026-11-18 | 仪表盘缓存命中率 | 单独展示所选时段的缓存命中率、缓存读取量及含缓存的输入总量；支持切换全部或单个 API 密钥，联动 Token 趋势和模型分布；差异、语法及国际化静态检查通过，已补用例，未构建或运行测试 | `frontend/src/views/user/DashboardView.vue`<br>`frontend/src/components/user/dashboard/UserDashboardCharts.vue` | ea0f6443c |
| 2026-11-18 | API 密钥批量删除 | 支持勾选当前页密钥后二次确认删除，复用单条删除接口及权限检查；部分失败时保留失败项，删除末页后回到最后可用页；已补回归用例，通过差异、语法及国际化静态检查，未编译、构建或运行测试 | `frontend/src/views/user/KeysView.vue`<br>`frontend/src/api/keys.ts` | 9f2719f8a |
| 2026-11-18 | 暂时撤回 CCTest 检测 | 移除管理端和用户端入口、API、回调及后台任务；保留原迁移及历史数据，不删除表 | `backend/internal/server/routes/{admin,user,gateway}.go`<br>`frontend/src/router/index.ts`<br>`backend/migrations/267_cctest.sql`（保留） | 7c6e11c59 |
| 2026-11-18 | 上游创建账号可选平台 | 复用本地账号平台目录，默认跟随各上游分组（NewAPI 保持 OpenAI 默认）；手动选择只覆盖本批本地账号，不改上游 Key 分组；已补回归用例，通过差异、格式、语法及国际化静态检查，未运行构建或测试 | `frontend/src/components/admin/upstream/UpstreamProvisionDialog.vue`<br>`backend/internal/handler/admin/upstream_provider_handler.go`<br>`backend/internal/service/upstream_provider_service.go` | 5e68b9e30 |
| 2026-11-17 | 管理员邀请充值转化统计 | 邀请明细展示每位被邀请用户已完成余额充值笔数与累计金额；用户概览展示充值人数及相对邀请人数的转化率，仅统计 COMPLETED 余额订单；未运行构建或测试 | `backend/internal/repository/affiliate_repo.go`<br>`backend/internal/service/affiliate_service.go`<br>`frontend/src/views/admin/affiliates/AdminAffiliateRecordsTable.vue` | 37c7b184e |
| 2026-11-15 | Docker 前端构建内存修复 | 将主 Dockerfile 前端构建阶段的 Node.js 堆上限提高至 4 GB，避免 `vue-tsc` 在默认约 2 GB 上限下耗尽内存 | `Dockerfile` | 089480d2b |
| 2026-11-15 | CCTest Claude 黑盒检测 | 集成 cctest.ai 官方异步检测 API；管理员批量选择最多 20 个 Claude 账号固定检测，用户可选择自己的 API Key 经常规网关按本人余额/套餐结算；CCTest 密钥加密、限时单模型回调凭证、任务配额/租约/重试保护、结果脱敏与 90 天保留、评分详情与导出；差异、Go 格式/语法、Vue/TypeScript、国际化键及引用静态检查通过，未编译、构建、运行测试或迁移 | `backend/internal/service/cctest.go`<br>`backend/internal/repository/cctest_repo.go`<br>`backend/internal/handler/cctest_handler.go`<br>`backend/migrations/267_cctest.sql`<br>`frontend/src/views/CCTestView.vue`<br>`docs/cctest.md` | 06fe3d5cf |
| 2026-11-15 | 充值完成 Webhook 通知 | 系统设置新增通用 POST JSON 通知、开关、加密地址与签名密钥、测试通知及发送记录；迁移 266 在余额订单完成时原子入队，后台租约投递、失败重试最多 5 次，按事件 ID 去重；公网 HTTPS 与 DNS 防护、配置版本冲突校验，固定加密密钥保障重启恢复；已补回归用例，通过差异、前端脚本语法、国际化、引用路径和接线静态检查，未编译、构建、运行测试、执行迁移或真实通知 | `backend/internal/service/notification_webhook*.go`<br>`backend/internal/repository/notification_webhook_repo.go`<br>`backend/migrations/266_notification_webhooks.sql`<br>`frontend/src/views/admin/settings/NotificationWebhookSettings.vue`<br>`docs/notification-webhooks.md` | df97e455e |
| 2026-11-15 | 工单快捷关闭与回复快捷键 | 管理端列表和详情支持一键关闭，复用状态更新接口，刷新待处理数、筛选结果并处理空页；关闭、保存和回复互斥；共用编辑器支持 Ctrl+Enter / Cmd+Enter 发送，保留 Enter 换行，拦截空内容、输入法组合及重复按键；差异、脚本语法、国际化和引用路径静态检查通过，未编译、构建或运行测试 | `frontend/src/views/admin/TicketsView.vue`<br>`frontend/src/components/tickets/TicketComposer.vue`<br>`frontend/src/i18n/locales/{zh,en}/tickets.ts` | 2f123db89 |
| 2026-11-15 | IP 黑名单并发与旧页面覆盖修复 | 名单写入或刷新期间访问请求使用最近有效策略，无缓存时立即返回 503；保存及联动删除共用可取消锁和 10 秒事务超时；保存携带版本并在数据库锁内校验，旧页面返回 409、保留编辑并提示刷新，防止覆盖自动封禁；补充并发、锁取消、接口及页面回归用例，差异、国际化、组件脚本语法和引用路径静态检查通过，未编译、构建、运行测试或部署 | `backend/internal/service/setting_global_ip_blacklist.go`<br>`backend/internal/repository/setting_global_ip_blacklist_repo.go`<br>`backend/internal/handler/admin/setting_handler_ip_blacklist.go`<br>`frontend/src/views/admin/settings/GlobalIPBlacklistSettings.vue`<br>`docs/global-ip-blacklist.md` | 8f1d9d069 |
| 2026-11-15 | 全站 IP 黑名单与删用户联动 | 安全与认证中管理 IPv4/IPv6/CIDR 名单，可信代理链识别 IP，全站命中返回 403，防止管理员误封自身；删除用户时原子删除账号及 API Key、追加注册 IP 并启用名单，跨实例事务锁合并规则、缓存提交后更新，异常保留原策略；迁移 265 记录后续邮箱/OAuth 新用户注册 IP，历史无记录账号删除后明确提示；已补回归用例，差异、国际化和引用路径静态检查通过，未编译、构建、运行测试或部署 | `backend/internal/service/setting_global_ip_blacklist.go`<br>`backend/internal/service/admin_user.go`<br>`backend/internal/repository/user_registration_ip_repo.go`<br>`backend/migrations/265_user_registration_ips.sql`<br>`frontend/src/views/admin/settings/GlobalIPBlacklistSettings.vue`<br>`docs/global-ip-blacklist.md` | 742e0be94 |
| 2026-11-15 | 工单内用户管理 | 工单详情展示用户资料、余额、并发与 RPM、近 30 天真实用量；复用余额调整、变动记录、调用限制及 API Key 分组弹窗，余额记录自动关联工单号，用量明细按用户与日期筛选；处理切换工单的过期响应，不接入订阅管理；差异、国际化及引用路径静态检查通过，未编译、构建或运行测试 | `frontend/src/components/tickets/TicketUserPanel.vue`<br>`frontend/src/views/admin/TicketsView.vue`<br>`frontend/src/components/admin/user/UserBalanceModal.vue`<br>`frontend/src/components/admin/user/BulkEditUserModal.vue` | 073c38992 |
| 2026-11-12 | 分组账号直接编辑与启停 | 分组账号弹窗复用现有账号编辑表单，支持直接编辑账号并切换启用/停用状态；保存或切换后刷新列表与分组统计 | `frontend/src/components/admin/group/GroupAccountsModal.vue` | 89f3b4ad5 |
| 2026-11-12 | 上游余额邮件触发修复 | 显式指定通知领取 SQL 的时间参数类型，修复 PostgreSQL 将参数推断为 interval 导致低余额邮件无法触发；补充 10 分钟锁到期边界回归用例，实际数据库只读 PREPARE 与差异检查通过，未构建、运行测试、真实发信或部署 | `backend/internal/repository/upstream_provider_automation.go`<br>`backend/internal/repository/upstream_provider_automation_integration_test.go` | 622e32960 |
| 2026-11-12 | 智商测试调度修复与配置复用 | 修复 Cron 修改、重新启用及过期计划的下次执行时间，保留运行期间新改的计划；调度限制并发且各任务独立超时，显示最近/下次执行；复用网关按 Key 获取模型列表和已有提示词模板，糖果结果置于 SVG 上方并移除类型切换；已补回归用例，通过 Go/Vue/TS 语法、国际化及差异静态检查，未构建、运行测试或部署 | `backend/internal/service/intelligence_test_service.go`<br>`backend/internal/repository/intelligence_test_repo.go`<br>`frontend/src/components/intelligenceTest/IntelligenceTestPromptFields.vue`<br>`frontend/src/views/admin/IntelligenceTestAdminView.vue`<br>`frontend/src/views/IntelligenceTestView.vue` | 73c2c6b83 |
| 2026-11-11 | 糖果推理与 SVG 智商检测合并 | 智商检测页新增糖果/SVG 切换；复用 API Key 分组、原生协议调用及定时调度，固定糖果题以独立整数 21 判分，区分未通过与检测失败；展示分组通过率、最近历史和纯文本回答，失败不计入通过率，糖果历史保留最近 100 次；新增迁移 264，旧 SVG 默认兼容；已补用例，语法、国际化与差异静态检查通过，未运行构建、测试或真实上游调用 | `backend/internal/service/intelligence_test_candy.go`<br>`backend/internal/service/intelligence_test_service.go`<br>`backend/migrations/264_intelligence_candy_test.sql`<br>`frontend/src/components/intelligenceTest/CandyTestResults.vue`<br>`frontend/src/views/admin/IntelligenceTestAdminView.vue` | 69c335402 |
| 2026-11-11 | 上游同步计划与余额邮件告警 | 每个上游可配置带时区的 Cron、余额阈值和收件邮箱；复用调度锁与 SMTP，数据库领取计划并去重告警，余额恢复后重置、失败可重试；新增迁移 263，仅静态检查，未构建/运行测试/真实发信 | `backend/internal/service/upstream_provider_automation.go`<br>`backend/internal/repository/upstream_provider_automation.go`<br>`backend/internal/service/upstream_provider_runner.go`<br>`frontend/src/components/admin/upstream/UpstreamProviderFormDialog.vue` | 0c0ea9d04 |
| 2026-11-11 | 邀请返现与 USDT 打款凭证 | 邀请返利统一更名返现，默认 6.8 人民币/USDT、后台及单笔可调整汇率；支持 Polygon/BSC，管理员上传截图和交易哈希后，在同一事务内创建凭证工单并扣减可提现金额，按网络与交易哈希防重复登记；用户可查历史凭证并继续工单沟通。复用工单图片存储，新增迁移 262；语法、国际化和差异静态检查通过，未运行构建与测试 | `backend/internal/service/affiliate_payout.go`<br>`backend/internal/repository/affiliate_repo.go`<br>`backend/migrations/262_affiliate_usdt_payout.sql`<br>`frontend/src/views/user/AffiliateView.vue`<br>`frontend/src/views/admin/affiliates/AffiliateOfflineWithdrawDialog.vue` | 0ee769ddb |
| 2026-11-11 | 上游建号本地分组多平台筛选 | 创建账号弹窗的本地分组支持多平台筛选和全部平台重置，保留跨平台已选分组并显示选中数量，重开弹窗重置筛选；复用平台目录与国际化文案 | `frontend/src/components/admin/upstream/UpstreamProvisionDialog.vue` | 5c7025547 |
| 2026-11-11 | 合并上游 main 到 new | 合入 up/main（530c5e3a4），解决 17 个文件冲突，保留工单、SVG 测试、供应商溯源及人民币展示；修复受限管理查询参数并升级认证缓存版本；静态检查、国际化检查及 dev Compose 镜像构建通过（构建时改用官方 Go 下载源） | `backend/cmd/server/wire_gen.go`<br>`backend/internal/repository/custom_admin_key_scope.go`<br>`backend/internal/service/antigravity_gateway_service.go`<br>`backend/internal/service/api_key_auth_cache_impl.go`<br>`frontend/src/views/admin/SettingsView.vue`<br>`frontend/src/views/user/KeysView.vue` | 1f5ed80e9 |
| 2026-11-10 | SVG 测试提示词模板复用 | 接入现有数据库提示词模板，支持命名保存、跨账号模型选择复用和历史提示词回填；模型选项转换为 SelectOption，修复 TS2322 | `frontend/src/components/admin/account/AccountIntelligenceTestPanel.vue`<br>`frontend/src/components/admin/account/__tests__/AccountIntelligenceTestPanel.spec.ts`<br>`frontend/src/i18n/locales/{zh,en}/admin/accounts.ts` | 8804ea134 |
| 2026-11-10 | 指定账号模型的 SVG 智商测试 | 账号测试弹窗支持选择或输入模型、自定义提示词及推理等级，复用 SVG 生成和安全预览；后台执行，按账号持久化提示词与 SVG 历史，支持预览、复制、下载和翻查，仅管理员可见；新增迁移 261 | `backend/internal/service/intelligence_test_account.go`<br>`backend/internal/repository/intelligence_test_account_repo.go`<br>`backend/migrations/261_account_intelligence_tests.sql`<br>`frontend/src/components/admin/account/AccountIntelligenceTestPanel.vue` | 791001b98 |
| 2026-11-09 | 上游 Key 新旧分组结构兼容用例 | 覆盖 group 缺失、null、字符串、对象及对象附带 groups 数组的创建响应，保留旧结构兼容 | `backend/internal/service/upstream_provider_client_test.go` | 5410de68c |
| 2026-11-09 | 上游创建账号分组解析修复 | 忽略 sub2api 创建 Key 响应中的 group 对象，保留 NewAPI 分组赋值，并补充分组对象响应回归用例 | `backend/internal/service/upstream_provider_client.go`<br>`backend/internal/service/upstream_provider_client_test.go` | 5300c767a |
| 2026-11-06 | 邀请返利推广文案一键复制 | 邀请页新增"推广文案"区块，i18n 模板自动拼站点名、邀请链接和邀请码，一键整段复制分享 | `frontend/src/views/user/AffiliateView.vue`<br>`frontend/src/i18n/locales/zh/dashboard.ts`<br>`frontend/src/i18n/locales/en/dashboard.ts` | 174f3fa64 |
| 2026-11-04 | 工单回复共享限流 | 用户新建工单和回复任意工单共享账号及 IP 每分钟一次的额度，补充新建与回复交叉限流场景测试 | `backend/internal/server/middleware/ticket_rate_limit.go`<br>`backend/internal/server/middleware/ticket_rate_limit_test.go`<br>`backend/internal/server/routes/user.go` | 74eac0bf8 |
| 2026-11-04 | 工单提交限流 | 新建工单按账号和安全客户端 IP 分别限制每分钟一次，任一超限返回 429 和 Retry-After；失败请求计数，Redis 故障时拒绝提交 | `backend/internal/server/middleware/ticket_rate_limit.go`<br>`backend/internal/server/middleware/ticket_rate_limit_test.go`<br>`backend/internal/server/routes/user.go` | 7ec03572f |
| 2026-11-03 | SEO + 国际化优化 | 加 meta description、Open Graph、JSON-LD、sitemap 多语言、llms.txt、@vueuse/head | `frontend/index.html`<br>`frontend/public/sitemap.xml`<br>`frontend/public/llms.txt`<br>`frontend/src/composables/useSeoMeta.ts`<br>`frontend/src/main.ts`<br>`frontend/src/router/title.ts` | 085b9aad7 |
| 2026-11-03 | 智能测试 SVG 提取修复 | `extractSVG` 增加字符串 fallback，解决模型返回非严格 XML（未转义 `&`、HTML 实体）时任务误判为 `svg_missing_or_invalid` 的问题，确保每次定时任务都能正确生成 SVG | `backend/internal/service/intelligence_test_service.go` | 6525e50b7 |
| 2026-11-04 | 账号指纹校对 | 用 LM Fingerpoint Detector 核对上游账号实际回的是不是声称的模型，识别中转商拿便宜模型冒充。按账号 opt-in，三个入口（接入时、每 6 小时抽查、手动触发）；判定四态，只有 mismatch 计入连续计数，连续 2 次才执行动账号的动作；集群级并发闸 + 每日配额 + 消耗记账 | `backend/migrations/260_fingerprint_plans.sql`<br>`backend/internal/service/fingerprint_*.go`<br>`backend/internal/repository/fingerprint_repo.go`<br>`backend/internal/handler/admin/fingerprint_handler.go`<br>`frontend/src/components/admin/account/FingerprintPanel.vue`<br>`frontend/src/api/admin/fingerprint.ts`<br>`frontend/src/views/admin/fingerprintBadge.ts` | (本次提交) |
| 2026-12-02 | SEO/GEO 优化与 Logo 外链 | 服务端按路由注入公开页 title/description/canonical/og 与正文摘要（非 JS 爬虫可读），后台页 noindex，未知路径 404；Logo 支持上传到对象存储（复用图片存储，需 public_base_url）或直接填 URL，不再内联 base64；修正 robots/sitemap/canonical 域名，重写 llms.txt。新增一级前端路由需同步 `seo.go` 的 `seoKnownTopSegments`。未运行构建与测试 | `backend/internal/web/seo.go`<br>`backend/internal/web/embed_on.go`<br>`backend/internal/service/site_image_upload.go`<br>`frontend/src/components/common/ImageUpload.vue`<br>`frontend/public/robots.txt` | 9b04d6a1d |
| 2026-12-02 | 修复 dev 镜像构建失败 | `en/landing.ts` 中 `createAccount` 误插入 `home.tags` 内导致语法错误；补齐 `home.footer.legal`/`contact` 中英文案以通过 i18n 完整性检查。已用 `docker compose -f docker-compose.dev.yml build sub2api` 验证构建通过 | `frontend/src/i18n/locales/en/landing.ts`<br>`frontend/src/i18n/locales/zh/landing.ts` | 96deba963 |
| 2026-12-02 | 修复首页先闪现纯文本再渲染 | SEO 兜底正文注入在 `#app` 内，Vue 挂载前被浏览器直接绘制。现给兜底正文加 `seo-fallback` class，并在 head 注入带 CSP nonce 的脚本给 `<html>` 加 `js-on`，CSS 在首帧前隐藏；爬虫与禁用 JS 访客仍可见。未运行构建与测试 | `backend/internal/web/seo.go` | 见本次提交 |
| 2026-12-02 | 公开配置去除旧品牌图字段 | 旧字段 `site_content_logo`/`site_favicon`（后台表单已不再编辑，前端不使用）在库里存的是约 371KB 的 base64，每页 HTML 被重复内联 3 次（约 1.1MB）。现从公开设置接口与 `__APP_CONFIG__` 注入中移除，服务端 favicon 只用 `site_logo`；后台设置结构保留以兼容。未运行构建与测试 | `backend/internal/service/setting_public.go`<br>`backend/internal/web/embed_on.go`<br>`frontend/src/stores/app.ts` | 见本次提交 |
| 2026-12-03 | 修复定时测试重复加入分组报错 | 定时测试/指纹计划「成功加入分组」每次成功都调用 `AddToGroup`，账号已在分组时触发 `account_groups_pkey` 唯一约束报错。现改为 `ON CONFLICT DO NOTHING` 幂等插入，保留原优先级。未运行构建与测试 | `backend/internal/repository/account_repo.go` | 见本次提交 |
| 2026-12-07 | 兑换码页改为卡网充值 | 用户侧「兑换」菜单与页面标题改名「卡网充值」（路由 path 仍为 `/redeem`）。新增系统设置 `redeem_store_url`（后台站点设置「卡网地址」，后端校验 http(s)），配置后页面左侧 iframe 嵌入卡网、右侧为余额与兑换码输入，下方为服务端分页的兑换记录；该地址自动加入 CSP `frame-src`。未配置时保持原单列布局。未运行构建与测试 | `frontend/src/views/user/RedeemView.vue`<br>`frontend/src/views/admin/SettingsView.vue`<br>`backend/internal/service/setting_public.go`<br>`backend/internal/handler/admin/setting_handler_update.go` | 见本次提交 |
| 2026-12-07 | 我的订单合并到充值页 | 侧边栏去掉「我的订单」，订单列表抽成 `UserOrdersPanel` 组件放在充值页（`/purchase`）底部，保留状态筛选、取消、退款功能，分页默认 10 条；旧 `/orders` 路由重定向到 `/purchase`，支付结果页「查看订单」改跳充值页。未运行构建与测试 | `frontend/src/components/payment/UserOrdersPanel.vue`<br>`frontend/src/views/user/PaymentView.vue`<br>`frontend/src/router/index.ts`<br>`frontend/src/components/layout/AppSidebar.vue` | 见本次提交 |
| 2026-12-07 | 侧边栏去掉个人资料 | 「个人资料」只保留右上角头像下拉入口，侧边栏不再显示，并删除不再使用的 `UserIcon`。`/profile` 路由与页面不变。未运行构建与测试 | `frontend/src/components/layout/AppSidebar.vue` | 见本次提交 |

---

## 常用 API 路由（后端）

| 路由 | 说明 | Handler |
|------|------|---------|
| `POST /api/auth/login` | 登录 | `handler/auth_handler.go` |
| `POST /api/auth/register` | 注册 | `handler/auth_handler.go` |
| `GET /api/user/me` | 当前用户信息 | `handler/user_handler.go` |
| `GET /api/keys` | 用户的 API Keys | `handler/apikey_handler.go` |
| `POST /api/keys` | 创建 API Key | `handler/apikey_handler.go` |
| `GET /api/models` | 可用模型列表 | `handler/model_handler.go` |
| `GET /api/usage` | 使用统计 | `handler/usage_handler.go` |
| `GET /api/subscriptions` | 用户订阅 | `handler/subscription_handler.go` |
| `POST /api/payment/stripe/checkout` | Stripe 支付 | `handler/payment_handler.go` |
| `GET /api/admin/users` | 管理员：用户列表 | `handler/admin/user_handler.go` |
| `GET /api/admin/channels` | 管理员：渠道管理 | `handler/admin/channel_handler.go` |

---

## 常用前端路由

| 路由 | 页面 | 组件 |
|------|------|------|
| `/` | 首页（重定向到 /dashboard 或 /home） | `views/HomeView.vue` |
| `/home` | 公开首页 | `views/HomeView.vue` |
| `/login` | 登录 | `views/auth/LoginView.vue` |
| `/register` | 注册 | `views/auth/RegisterView.vue` |
| `/dashboard` | 用户仪表盘 | `views/DashboardView.vue` |
| `/keys` | API Key 管理 | `views/KeysView.vue` |
| `/usage` | 使用统计 | `views/UsageView.vue` |
| `/purchase` | 订阅/充值 | `views/PurchaseView.vue` |
| `/model-plaza` | 模型广场 | `views/ModelPlazaView.vue` |
| `/playground` | Playground | `views/PlaygroundView.vue` |
| `/admin/dashboard` | 管理后台 | `views/admin/DashboardView.vue` |
| `/admin/users` | 用户管理 | `views/admin/UsersView.vue` |
| `/admin/channels` | 渠道管理 | `views/admin/ChannelsView.vue` |

---

## 数据库 Schema（Ent）

主要表（`backend/ent/schema/`）：

| Schema | 说明 |
|--------|------|
| `account.go` | 用户账户（余额、配额、订阅状态） |
| `account_group.go` | 用户组 |
| `api_key.go` | API Key |
| `auth_identity.go` | 第三方登录身份（GitHub/Google/微信等） |
| `announcement.go` | 公告 |
| `channel.go` | 上游渠道配置 |
| `channel_monitor.go` | 渠道监控 |
| `subscription.go` | 订阅套餐 |
| `order.go` | 订单 |
| `payment_record.go` | 支付记录 |
| `usage.go` | 使用记录 |
| `audit_log.go` | 审计日志 |
| `ticket.go` | 用户工单 |

---

## 可复用的工具和组件

### 后端工具（`backend/internal/pkg/`）

| 包 | 说明 |
|----|------|
| `httputil` | HTTP 响应封装（`Respond`、`RespondError`） |
| `jwtutil` | JWT 生成和验证 |
| `hashutil` | 密码哈希 |
| `validator` | 请求参数校验 |
| `ratelimit` | 限流 |
| `cache` | Redis 缓存封装 |

### 前端工具（`frontend/src/utils/`）

| 文件 | 说明 |
|------|------|
| `request.ts` | axios 封装（自动加 token、错误处理） |
| `format.ts` | 格式化（日期、金额、数字） |
| `validation.ts` | 表单校验 |
| `branding.ts` | 站点品牌（logo、名称） |
| `device.ts` | 设备检测（iOS/Android） |
| `siteBillingMode.ts` | 计费模式（充值/订阅） |

### 前端组件（`frontend/src/components/`）

| 组件 | 说明 |
|------|------|
| `Button.vue` | 按钮 |
| `Input.vue` | 输入框 |
| `Modal.vue` | 弹窗 |
| `Table.vue` | 表格 |
| `Loading.vue` | 加载动画 |
| `Toast.vue` | 消息提示 |
| `Pagination.vue` | 分页 |

---

## 测试

### 后端测试

```bash
# 单元测试
cd backend && go test -tags=unit ./...

# 集成测试
cd backend && go test -tags=integration ./...

# 代码质量检查
cd backend && golangci-lint run ./...
```

### 前端测试

```bash
cd frontend

# 运行测试
pnpm test

# 测试覆盖率
pnpm test:coverage

# 类型检查
pnpm typecheck

# Lint
pnpm lint
```

---

## 环境变量

### 后端（`backend/.env.example`）

| 变量 | 说明 |
|------|------|
| `DATABASE_URL` | PostgreSQL 连接串 |
| `REDIS_ADDR` | Redis 地址 |
| `JWT_SECRET` | JWT 密钥 |
| `STRIPE_SECRET_KEY` | Stripe 密钥 |
| `GITHUB_CLIENT_ID` | GitHub OAuth |
| `GOOGLE_CLIENT_ID` | Google OAuth |

### 前端（运行时从后端 `/api/settings/public` 拉取）

前端配置在运行时从后端获取，不需要环境变量。

---

## 依赖安装

### 后端

```bash
cd backend
go mod download
```

### 前端

```bash
cd frontend
pnpm install  # 必须用 pnpm，不要用 npm
```

---

## 常见问题

### 1. 前端依赖装不上

**原因**：用了 npm 而不是 pnpm。

**解决**：

```bash
cd frontend
rm -rf node_modules
pnpm install
```

### 2. CI 报 pnpm-lock.yaml 不一致

**原因**：修改了 `package.json` 但没提交 `pnpm-lock.yaml`。

**解决**：

```bash
cd frontend
pnpm install
git add pnpm-lock.yaml
git commit -m "chore: update pnpm-lock.yaml"
```

### 3. Go 版本不对

**原因**：CI 要求 Go 1.27.0，但本地或 CI 跑的是其他版本。

**解决**：检查 `backend/go.mod` 的 `go 1.27.x`，确保 CI workflows 里的版本断言一致。

### 4. 后端改了 schema 但代码没生成

**原因**：修改了 `ent/schema/` 但没跑 `go generate`。

**解决**：告诉用户自己跑 `cd backend && go generate ./...`（根据 AGENTS.md 规则，Claude 不编译）。

---

## 编码规范

### 通用

- **优先复用**：先搜索现有代码，不要重复造轮子。
- **命名**：清晰、语义化，不要缩写（除了约定俗成的如 `ID`、`URL`）。
- **注释**：只注释"为什么"，不注释"做什么"（代码本身应该足够清晰）。
- **错误处理**：不要忽略错误，用 `if err != nil` 或 `try-catch`。

### 后端（Go）

- 遵循 [Effective Go](https://golang.org/doc/effective_go)。
- 包命名：小写单数（`handler`、`service`、`repository`）。
- 导出函数首字母大写，内部函数小写。
- 用 `context.Context` 传递请求上下文。

### 前端（Vue 3 + TypeScript）

- 用 Composition API，不要 Options API。
- 组件文件名用 PascalCase（`HomeView.vue`）。
- Props 和 Emits 用 TypeScript 类型。
- 样式优先用 Tailwind class，少用 `<style scoped>`。
- 所有文案用 `$t('key')`，不要写死字符串。

---

## 部署

### 开发环境

```bash
# 后端
cd backend && go run cmd/server/main.go

# 前端
cd frontend && pnpm dev
```

### 生产环境

```bash
# Docker Compose
docker-compose -f deploy/docker-compose.yml up -d

# 或手动构建
cd backend && go build -o sub2api cmd/server/main.go
cd frontend && pnpm build
```

---

## 联系和贡献

- **GitHub**：https://github.com/Wei-Shaw/sub2api
- **文档贡献**：每次完成功能后，更新本文档的"功能清单"章节。

---

## 附录：目录树（精简版）

```
sub2api/
├── CLAUDE_DEV.md          # 本文档（开发前必读）
├── AGENTS.md              # Git 工作流规则
├── DEV_GUIDE.md           # 环境配置
├── README.md              # 项目介绍
├── backend/
│   ├── cmd/server/        # 主服务入口
│   ├── ent/schema/        # 数据库 schema
│   ├── internal/
│   │   ├── handler/       # HTTP handlers
│   │   ├── service/       # 业务逻辑
│   │   ├── repository/    # 数据库访问
│   │   ├── middleware/    # 中间件
│   │   └── pkg/           # 工具包
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── api/           # API 调用
│   │   ├── components/    # 通用组件
│   │   ├── composables/   # 组合式函数
│   │   ├── i18n/          # 国际化
│   │   ├── router/        # 路由
│   │   ├── stores/        # 状态管理
│   │   ├── views/         # 页面
│   │   └── main.ts
│   ├── public/
│   │   ├── robots.txt
│   │   ├── sitemap.xml
│   │   └── llms.txt
│   ├── package.json
│   └── pnpm-lock.yaml
└── deploy/                # 部署配置
```

---

**最后更新**：2026-11-04
**维护者**：Claude Opus 5.5
