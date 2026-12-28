# 客户端快捷配置（Windows、macOS、Linux）

下载 [client-setup.mjs](../frontend/public/docs/client-setup/client-setup.mjs)（网站的「[快速开始](https://tasksetly.com/docs/quickstart.html)」也提供下载）。先安装要配置的客户端和 **Node.js 22 或更新版本**。不需要 Python，也不用运行 `npm install`。先退出要配置的客户端，再用自己的系统账号运行，不要用管理员或 `sudo`。

在脚本所在目录打开终端，Windows、macOS 和 Linux 使用同一条命令：

```sh
node client-setup.mjs
```

选择 Codex、Pi、Claude Code、DeepSeek Harness（dsh）或 WorkBuddy，再选择「配置」。Base URL 默认 `https://z.tasksetly.com`，可以改成自己的网关；如果输入的地址已带 `/v1`，不会重复追加。模型 ID 请从控制台复制，并确认 API Key 所在分组支持客户端所用的协议。确认后在终端输入 API Key；它不会回显，也不作为命令行参数。配置向导本身不发送网络请求，不修改系统环境变量、项目配置或客户端的登录会话。

## 配置文件与协议

`~` 表示当前用户主目录，在 Windows 通常是 `%USERPROFILE%`。

| 客户端 / 命令名 | 修改的用户文件 | 协议与启动方式 |
|---|---|---|
| Codex / `codex` | `~/.codex/tasksetly.config.toml`（支持 `CODEX_HOME`） | Responses。需要 Codex CLI 0.134.0 或更新版本。使用 `codex --profile tasksetly` 启动；直接运行 `codex` 仍沿用日常配置。脚本不修改 `config.toml` 或 `auth.json`。 |
| Pi / `pi` | `~/.pi/agent/{models,auth,settings}.json`（支持 `PI_CODING_AGENT_DIR`） | Chat Completions；添加自定义提供商并设为默认，保留其他提供商和登录凭据。也可在 `/model` 中选用。 |
| Claude Code / `claude` | `~/.claude/settings.json`（支持 `CLAUDE_CONFIG_DIR`） | Anthropic Messages；合并网关、模型及 Bearer Token 环境配置，移除**此文件**里冲突的 `ANTHROPIC_API_KEY`，不退出现有登录。打开 `/status` 检查网关与凭据来源。 |
| DeepSeek Harness / `dsh` | `~/.dsh/cordis.patch.yml`、`~/.dsh/.env`（支持 `DSH_HOME`） | Chat Completions；在用户级 home patch 中新增独立提供商（依据 [dsh v0.3.0-rc.2](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.3.0-rc.2/docs/user/guide/providers.zh.md) 与 [v0.4.0-rc.1](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.1/docs/user/guide/providers.zh.md) 的配置格式）。重启 dsh，例如用 `dsh web`，再选择 Tasksetly 模型。 |
| WorkBuddy / `workbuddy` | `~/.workbuddy-ai/models.json`（实际路径以 WorkBuddy 模型设置为准，可用 `--workbuddy-config` 指定） | Chat Completions；按模型 ID 添加或更新一条配置，保留其他模型。完全退出并重启后选择该模型；要添加其他模型可再次运行。 |

如果已有配置无法安全合并（例如 JSON 含注释、重复字段，已有手工维护的 Codex `tasksetly` profile，或 dsh 的 YAML 不是常见的顶层块列表），脚本会报错退出，不覆盖原配置。若启动后未切到新模型，检查项目级设置或外部环境变量。dsh 中同名 `TASKSETLY_QUICK_SETUP_API_KEY` 的客户端凭据、进程变量或项目 `.env` 会优先于脚本写入的用户级 `.env`。

## 恢复与指定参数

每次实际写入前，脚本都会在 `~/.tasksetly/client-setup-backups/<客户端>/` 保存即将变更文件的原始内容和存在状态。重新运行向导选择「恢复」，可选择最近一次备份或输入历史编号。原本不存在的文件会被删除；**恢复前也会备份当下配置**，因此可以撤销恢复。配置和备份可能含明文 Key，请勿分享或提交到 Git；macOS/Linux 上新写入的配置和备份文件为 `0600`，Windows 上依赖当前用户目录的访问权限。

```sh
# 自定义网关与模型，Key 仍在终端输入
node client-setup.mjs apply codex --base-url https://gateway.example.com --model gpt-6.1-sol

# 查看历史备份、恢复最近一次或使用指定编号（无需输入 Key）
node client-setup.mjs backups codex
node client-setup.mjs restore codex
node client-setup.mjs restore codex --backup BACKUP_ID

# WorkBuddy 配置不在默认位置时，配置和恢复请使用相同路径
node client-setup.mjs apply workbuddy --workbuddy-config "/path/to/models.json"
node client-setup.mjs restore workbuddy --workbuddy-config "/path/to/models.json"
```

旧版 Python 向导的备份仍可恢复。如需撤回旧版对 Codex `config.toml` 的修改，请用 `backups codex` 找到对应记录，再明确指定该备份编号。默认恢复仅选择当前 `tasksetly.config.toml` 的最近一次备份。

## npm 分发

[CLI 源码与包配置](../frontend/public/docs/client-setup/) 位于同一目录，没有第三方依赖。npm 包计划以 `@tasksetly/client-setup` 公布；**在发布前请使用上面的下载版**。包发布后可不下载文件，直接运行：

```sh
npx @tasksetly/client-setup@1.0.0
npx @tasksetly/client-setup@1.0.0 restore codex
```

维护者可从仓库根目录执行 `npm publish ./frontend/public/docs/client-setup`（需要相应 npm scope 的发布权限）。离线回归用例位于 `tools/client-setup.test.mjs`，可用 `node --test tools/client-setup.test.mjs` 运行。
