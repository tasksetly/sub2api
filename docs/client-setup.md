# 客户端快捷配置（Windows、macOS、Linux）

下载 [client-setup.py](../frontend/public/docs/client-setup.py)（网站的「[快速开始](https://tasksetly.com/docs/quickstart.html)」也提供下载）。先安装要配置的客户端和 **Python 3.11 或更高版本**，不需要 `pip`。用自己的系统账号运行，不要用管理员或 `sudo`。请先退出要配置的客户端，避免后台进程覆盖设置。

在脚本所在目录打开终端：

| 系统 | 启动向导 |
|---|---|
| Windows PowerShell / CMD | `py -3 client-setup.py`（没有 `py` 时可用 `python client-setup.py`） |
| macOS / Linux | `python3 client-setup.py` |

选择 Codex、Pi、Claude Code、DeepSeek Harness（dsh）或 WorkBuddy，再选择「配置」。Base URL 默认 `https://z.tasksetly.com`，可以改成自己的网关；如果输入的地址已带 `/v1`，不会重复追加。模型 ID 请从控制台复制，并确认 API Key 的分组支持客户端所用的协议。确认后，在终端输入 API Key，输入不会显示，也不作为命令行参数。向导不发送网络请求，不修改系统环境变量、项目配置或客户端的登录会话。

## 配置文件与协议

`~` 表示当前用户主目录，在 Windows 通常是 `%USERPROFILE%`。

| 客户端 / 命令名 | 修改的用户文件 | 协议与设置 |
|---|---|---|
| Codex / `codex` | `~/.codex/config.toml`（支持 `CODEX_HOME`） | Responses；添加 `tasksetly-quick-setup` 并设为默认，使用该提供商自己的 Bearer Key。不会改 `auth.json`。 |
| Pi / `pi` | `~/.pi/agent/{models,auth,settings}.json`（支持 `PI_CODING_AGENT_DIR`） | Chat Completions；添加自定义提供商并设为默认，保留其他提供商和登录凭据。也可在 `/model` 中选用。 |
| Claude Code / `claude` | `~/.claude/settings.json`（支持 `CLAUDE_CONFIG_DIR`） | Anthropic Messages；合并网关、模型及 Bearer Token 环境配置，移除**此文件**里冲突的 `ANTHROPIC_API_KEY`，不退出现有登录。打开 `/status` 检查网关与凭据来源。 |
| DeepSeek Harness / `dsh` | `~/.dsh/cordis.patch.yml`、`~/.dsh/.env`（支持 `DSH_HOME`） | Chat Completions；在用户级 home patch 中新增独立提供商（依据 [dsh v0.3.0-rc.2](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.3.0-rc.2/docs/user/guide/providers.zh.md) 与 [v0.4.0-rc.1](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.1/docs/user/guide/providers.zh.md) 的配置格式）。重启 dsh，例如用 `dsh web`，再选择 Tasksetly 模型。 |
| WorkBuddy / `workbuddy` | `~/.workbuddy-ai/models.json`（实际路径以 WorkBuddy 模型设置为准，可用 `--workbuddy-config` 指定） | Chat Completions；按模型 ID 添加或更新一条配置，保留其他模型。完全退出并重启后选择该模型；要添加其他模型可再次运行。 |

如果已有配置无法安全合并（例如 JSON 含注释、Codex 的模型字段用了无法合并的 TOML 布局、dsh 的 YAML 不是常见的顶层块列表），脚本会报错退出，不用新配置覆盖。若启动后未切到新模型，检查是否有项目级设置或外部环境变量覆盖用户设置。dsh 中同名 `TASKSETLY_QUICK_SETUP_API_KEY` 的客户端凭据、进程变量或项目 `.env` 也会优先于脚本写入的用户级 `.env`。

## 恢复与指定参数

每次实际写入前，脚本都会在 `~/.tasksetly/client-setup-backups/<客户端>/` 保存即将变更文件的原始内容和存在状态。恢复按原文件内容还原；如果文件原本不存在，确认恢复时会删除该文件。**恢复前也会备份当下配置**，所以可以撤销刚才的恢复。配置和备份可能含明文 Key，请勿分享或提交到 Git；在 macOS/Linux 上新写入的配置和备份文件为 `0600`，在 Windows 上依赖当前用户目录的访问权限。

以下以 macOS/Linux 为例；Windows 将 `python3` 换成 `py -3`。

```sh
# 使用自定义网关和模型 ID，Key 仍在终端输入
python3 client-setup.py apply codex --base-url https://gateway.example.com --model gpt-6.1-sol

# 查看某客户端的历史备份，再恢复最近一次（无需输入 Key）
python3 client-setup.py backups codex
python3 client-setup.py restore codex

# 将 BACKUP_ID 替换为列表中显示的备份编号
python3 client-setup.py restore codex --backup BACKUP_ID

# WorkBuddy 配置不在默认路径时，配置和恢复请使用相同路径
python3 client-setup.py apply workbuddy --workbuddy-config '/path/to/models.json'
python3 client-setup.py restore workbuddy --workbuddy-config '/path/to/models.json'
```
