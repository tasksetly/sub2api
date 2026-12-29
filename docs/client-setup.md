# 客户端快捷配置（Windows、macOS、Linux）

下载 [client-setup.mjs](../frontend/public/docs/client-setup/client-setup.mjs)（网站的「[快速开始](https://tasksetly.com/docs/quickstart.html)」也提供下载）。先安装要配置的客户端和 **Node.js 22 或更新版本**。不需要 Python，也不用运行 `npm install`。先退出要配置的客户端，再用自己的系统账号运行，不要用管理员或 `sudo`。

在脚本所在目录打开终端，Windows、macOS 和 Linux 都可以运行 `node client-setup.mjs`。也可以把 [client-setup.sh](../frontend/public/docs/client-setup/client-setup.sh) 与 `.mjs` 放在同一目录，用 `sh client-setup.sh` 启动（适用于 macOS、Linux、Git Bash 或 WSL；仍需要 Node.js）。

在仓库根目录可直接运行：

```sh
sh frontend/public/docs/client-setup/client-setup.sh apply codex
```

选择 Codex、Pi、Claude Code、DeepSeek Harness（dsh）或 WorkBuddy，再选择「配置」。Base URL 默认 `https://z.tasksetly.com`，可以改成自己的网关；如果输入的地址已带 `/v1`，不会重复追加。WorkBuddy 固定使用原生 Chat Completions（`/v1/chat/completions`），不启用「自定义协议」或「使用 OpenAI Responses API」。

1. 在终端输入或粘贴 API Key。输入时显示星号和已输入位数；按回车后，较长的 Key 只显示首尾，中间用 `*` 隐藏，短 Key 则完全掩码。不能通过命令行传入 Key。向导只会把 Key 用于向你选择的网关请求 `GET /v1/models`，不会跟随重定向，也不会调用生成接口。仅对可信网关输入 Key；使用明文 HTTP 时，发送前需要额外确认。
2. 用 **↑ / ↓** 选择模型，按 **Enter** 确认，按 **Esc** 取消。可用 **Page Up / Page Down** 翻页。不需要输入模型 ID；列出的模型取自当前 Key 的目录，请选择支持对应客户端协议的模型。
3. 选完模型后核对配置路径，再用方向键选择推理等级。默认选中 **`medium`**，回车即可接受；也可以选 `low`、`high`、`xhigh`、`max`，或选择「不指定推理等级」。不同模型支持的等级可能不同；如果不确定，请选「不指定推理等级」。
4. 按 **Enter** 确定推理等级后，向导自动备份并写入，不再询问。WorkBuddy 会合并模型并保留其他模型，将所选模型设为「仅思考模式」，因此请选支持思考的模型。选择「不指定推理等级」会保留该模型原有的默认档位，不会关闭思考。其他客户端会覆盖各自的主配置。拉取失败、模型为空或按 **Esc** 取消时不会修改配置；向导不会修改系统环境变量或项目配置。

## 配置文件与协议

`~` 表示当前用户主目录，在 Windows 通常是 `%USERPROFILE%`。

| 客户端 / 命令名 | 修改的用户文件 | 协议与启动方式 |
|---|---|---|
| Codex / `codex` | `~/.codex/config.toml`（支持 `CODEX_HOME`） | Responses；覆盖用户主配置，直接运行 `codex`。不会创建命名 profile，也不会改 `auth.json`。 |
| Pi / `pi` | `~/.pi/agent/{models,auth,settings}.json`（支持 `PI_CODING_AGENT_DIR`） | Chat Completions；覆盖 `models.json` 和 `settings.json` 并设置默认模型；`auth.json` 只更新 Tasksetly 凭据。 |
| Claude Code / `claude` | `~/.claude/settings.json`（支持 `CLAUDE_CONFIG_DIR`） | Anthropic Messages；覆盖用户设置为新的网关、模型和 Bearer Token，不会注销登录。打开 `/status` 检查网关与凭据来源。 |
| DeepSeek Harness / `dsh` | `~/.dsh/cordis.patch.yml`、`~/.dsh/.env`（支持 `DSH_HOME`） | Chat Completions；覆盖 home patch；`.env` 只更新 Tasksetly 的变量。重启 dsh，例如用 `dsh web`，然后选择 Tasksetly 模型。 |
| WorkBuddy / `workbuddy` | `~/.workbuddy-ai/models.json`（实际路径以 WorkBuddy 模型设置为准，可用 `--workbuddy-config` 指定） | 固定使用原生 Chat Completions：URL 为 Base URL 加 `/v1/chat/completions`，不启用「自定义协议」或「使用 OpenAI Responses API」。兼容模型数组和对象格式；追加模型时保留原格式、已有模型和启用状态。显示名加 ` (tasksetly)`，实际请求的模型 ID 不变。重选同 ID 的 Tasksetly 模型会更新地址、Key 和选定的默认推理等级；遇到其他供应商占用同一 ID 或重复条目则不写入。 |

WorkBuddy 的「自定义协议」和「使用 OpenAI Responses API」均保持关闭，由客户端按原生 Chat Completions 格式请求。向导通过 `supportsReasoning: true` 和 `onlyReasoning: true` 开启所选模型的思考模式；此时模型选择器不显示关闭思考的开关，推理档位仍可调整（取决于模型支持的档位）。向导不修改 WorkBuddy 的全局或会话设置；更新后请完全退出并重启 WorkBuddy，再新建任务重选该模型。若想在会话中手动开关思考，可在模型设置中取消「仅思考模式」。

整份覆盖主配置不要求旧文件可解析。对于需要合并的文件，如果 WorkBuddy 的 `models.json` 或 Pi 的 `auth.json` 无法安全解析，或 dsh 的 `.env` 已手工设置同名变量，向导会退出，不覆盖任何文件。若启动后未切到新模型，检查项目级设置、启动参数或外部环境变量。dsh 中同名 `TASKSETLY_QUICK_SETUP_API_KEY` 的客户端凭据、进程变量或项目 `.env` 会优先于脚本写入的用户级 `.env`。

## 查看、恢复与删除备份

每次实际写入前，脚本都会在 `~/.tasksetly/client-setup-backups/<客户端>/` 自动保存即将变更文件的原始内容和存在状态；如果备份失败，不会写入配置。菜单可查看备份、按编号恢复或删除。恢复时仍需确认，确认后也会先备份当下配置；如果原本不存在该文件，恢复会把它删除。**删除备份必须选择编号并确认，只删除该快照，不影响当前配置，但删除后无法再从它恢复。** 配置和备份可能含明文 Key，请勿分享或提交到 Git；macOS/Linux 上新写入的配置和备份文件为 `0600`，Windows 上依赖当前用户目录的访问权限。

```sh
# 指定网关，Key、模型和推理等级都走交互流程
node client-setup.mjs apply codex --base-url https://gateway.example.com

# 查看历史备份、恢复最近一次或使用指定编号（无需输入 Key）
node client-setup.mjs backups codex
node client-setup.mjs restore codex
node client-setup.mjs restore codex --backup BACKUP_ID
node client-setup.mjs delete-backup codex --backup BACKUP_ID

# WorkBuddy 配置不在默认位置时，配置和恢复请使用相同路径
node client-setup.mjs apply workbuddy --workbuddy-config "/path/to/models.json"
node client-setup.mjs restore workbuddy --workbuddy-config "/path/to/models.json"
```

旧版备份仍可恢复。Codex 默认选择 `config.toml` 对应的最近一次备份；旧的 `tasksetly.config.toml` 不会被新版配置操作改动，如需恢复该命名 profile，请用 `backups codex` 找到对应记录，再明确指定备份编号。

## 给用户：用 npx 配置

先安装 Node.js 22 或更新版本（npm 和 npx 随 Node.js 提供），并安装、完全退出要配置的客户端。不会安装？先看网站的[Node.js/npm 和客户端安装教程](https://tasksetly.com/docs/install-tools.html)。然后在 PowerShell、macOS/Linux 终端中复制并运行：

```sh
npx @tasksetly/client-setup apply workbuddy
```

第一次运行如果询问是否安装，输入 `y` 并回车。向导里：

1. Base URL 直接按回车，使用 `https://z.tasksetly.com`。
2. 粘贴 Tasksetly API Key 并回车。输入时不显示 Key 是正常的。
3. 用方向键选择模型并按 Enter；用方向键选推理等级，默认 `medium`，再按 Enter。
4. 配置完成后重启 WorkBuddy，新建任务，选择名称带 `(tasksetly)` 的模型。

WorkBuddy 会固定使用 `https://z.tasksetly.com/v1/chat/completions`（原生 Chat Completions）；不要启用「自定义协议」或「使用 OpenAI Responses API」。向导会合并并保留已有模型，同时自动备份原配置。

不想指定客户端时，运行 `npx @tasksetly/client-setup`，再按菜单选择客户端和「配置」。其他客户端的命令分别是 `npx @tasksetly/client-setup apply codex`、`... apply pi`、`... apply claude` 和 `... apply dsh`。不写版本号时使用 npm 的 `latest`；要固定版本可写 `npx @tasksetly/client-setup@2.0.2 apply workbuddy`。

如果配置错了，运行 `npx @tasksetly/client-setup`，选择同一客户端及「恢复」，再按提示选择备份。详细用户教程见网站[客户端配置教程](https://tasksetly.com/docs/quickstart.html)；Node.js/npm 与客户端的安装步骤见[安装准备教程](https://tasksetly.com/docs/install-tools.html)。

## 维护者说明

[CLI 源码与包配置](../frontend/public/docs/client-setup/) 位于同一目录，没有第三方依赖。回归用例位于 `tools/client-setup.test.mjs`，可用 `node --test tools/client-setup.test.mjs` 运行。
