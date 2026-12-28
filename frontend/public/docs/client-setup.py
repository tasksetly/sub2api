#!/usr/bin/env python3
"""Tasksetly 客户端配置向导（Python 3.11+，仅标准库）。"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from datetime import datetime, timezone
from getpass import GetPassWarning, getpass
import json
import os
from pathlib import Path
import re
import stat
import sys
import tempfile
import warnings
from urllib.parse import urlsplit, urlunsplit

if sys.version_info < (3, 11):
    sys.exit("请使用 Python 3.11 或更高版本。")

import tomllib

DEFAULT_URL = "https://z.tasksetly.com"
PROVIDER = "tasksetly-quick-setup"
DSH_REF = "TASKSETLY_QUICK_SETUP_API_KEY"
DSH_ROW = f"llm-pi-ai-{PROVIDER}"
DEFAULT_MODEL = "gpt-6.1-sol"
CLIENTS = {
    "codex": ("Codex", "CODEX_HOME", ".codex", ("config.toml",)),
    "pi": ("Pi", "PI_CODING_AGENT_DIR", ".pi/agent", ("models.json", "auth.json", "settings.json")),
    "claude": ("Claude Code", "CLAUDE_CONFIG_DIR", ".claude", ("settings.json",)),
    "dsh": ("DeepSeek Harness", "DSH_HOME", ".dsh", ("cordis.patch.yml", ".env")),
    "workbuddy": ("WorkBuddy", None, ".workbuddy-ai", ("models.json",)),
}
BACKUP_ID = re.compile(r"[0-9]{8}T[0-9]{12}Z-[a-z0-9_]+")


class SetupError(Exception):
    pass


@dataclass(frozen=True)
class File:
    data: bytes
    mode: int = 0o600


def config_paths(client, workbuddy_config=None):
    _, env, default, names = CLIENTS[client]
    override = os.environ.get(env) if env else None
    directory = Path(override).expanduser() if override else Path.home() / default
    paths = [Path(workbuddy_config).expanduser()] if workbuddy_config else [directory / name for name in names]
    if workbuddy_config and paths[0].name.lower() != "models.json":
        raise SetupError("--workbuddy-config 必须指向 WorkBuddy 模型设置中的 models.json。")
    # Resolve directory aliases, but don't follow a config file that's a symlink.
    return tuple(path.parent.resolve() / path.name for path in paths)


def read_file(path):
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None
    if not stat.S_ISREG(info.st_mode):
        raise SetupError(f"不是普通文件，不会修改：{path}")
    return File(path.read_bytes(), 0o600 if os.name == "nt" else stat.S_IMODE(info.st_mode))


def write_file(path, file):
    if file is None:
        path.unlink(missing_ok=True)
        return
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, temp = tempfile.mkstemp(prefix=".tasksetly-", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as stream:
            if os.name != "nt":
                os.fchmod(stream.fileno(), file.mode)
            stream.write(file.data)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temp, path)
    finally:
        Path(temp).unlink(missing_ok=True)


def json_bytes(value):
    return (json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False) + "\n").encode("utf-8")


def object_value(value):
    if not isinstance(value, dict):
        raise SetupError("预期为 JSON 对象，未覆盖现有配置。")
    return value


def json_object(text):
    def unique_pairs(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise SetupError("现有 JSON 含重复字段，未覆盖配置。")
            result[key] = value
        return result

    return object_value(json.loads(text, object_pairs_hook=unique_pairs))


def gateway_root(raw):
    if any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in raw) or any(c in raw for c in "\\?#"):
        raise SetupError("地址不能包含空白、反斜杠、查询参数或片段。")
    try:
        url = urlsplit(raw)
        if url.scheme not in ("https", "http") or not url.hostname or url.username is not None or url.port == 0:
            raise ValueError
    except ValueError:
        raise SetupError("请输入有效的 HTTP(S) 网关地址，不要在地址里附带用户名或密码。") from None
    path = url.path.rstrip("/")
    path = re.sub(r"/v1(?:/(?:chat/completions|responses|messages))?$", "", path)
    return urlunsplit((url.scheme, url.netloc, path, "", ""))


def managed_text(text, label, body):
    start = f"# BEGIN TASKSETLY QUICK SETUP ({label})"
    end = f"# END TASKSETLY QUICK SETUP ({label})"
    markers = re.findall(rf"^(?:{re.escape(start)}|{re.escape(end)})$", text, re.M)
    if markers and markers != [start, end]:
        raise SetupError("托管配置标记不完整或重复，未覆盖现有配置。")
    original = re.sub(rf"^{re.escape(start)}\n.*?^{re.escape(end)}(?:\n|$)", "", text, flags=re.M | re.S)
    block = f"{start}\n{body}\n{end}\n"
    return original, block, bool(markers)


def append_block(text, block):
    return text + ("\n" if text and not text.endswith("\n") else "") + block


def codex_config(text, api_base, key, model):
    existing = tomllib.loads(text)
    provider = {
        "name": "Tasksetly",
        "base_url": api_base,
        "wire_api": "responses",
        "supports_websockets": False,
        "requires_openai_auth": False,
        "experimental_bearer_token": key,
    }
    rows = "\n".join(f"{name} = {json.dumps(value, ensure_ascii=False)}" for name, value in provider.items())
    text, block, managed = managed_text(text, "Codex", f"[model_providers.{PROVIDER}]\n{rows}")
    providers = existing.setdefault("model_providers", {})
    if not isinstance(providers, dict) or (PROVIDER in providers and not managed):
        raise SetupError("Codex 的模型提供商配置与向导冲突，未覆盖现有配置。")
    providers[PROVIDER] = provider
    existing.update(model_provider=PROVIDER, model=model)

    # TOML 的根字段不能追加到表之后。只编辑常见的单行根字段；再校验整个文档的语义。
    header = re.search(r"^[ \t]*\[", text, re.M)
    split_at = header.start() if header else len(text)
    root, tables = text[:split_at], text[split_at:]
    root = re.sub(r"^[ \t]*(model_provider|model|\"model_provider\"|\"model\"|'model_provider'|'model')[ \t]*=.*(?:\n|$)", "", root, flags=re.M)
    candidate = append_block(f'model_provider = "{PROVIDER}"\nmodel = {json.dumps(model, ensure_ascii=False)}\n' + root + tables, block)
    if tomllib.loads(candidate) != existing:
        raise SetupError("无法安全合并现有 Codex TOML 布局，未覆盖配置。")
    return candidate


def dsh_patch(text, api_base, model):
    body = f"""- insert:
    - id: {DSH_ROW}
      name: '@deepseek-ai/dsh-llm-pi-ai/provider'
      config:
        provider: {PROVIDER}
        displayName: Tasksetly
        apiKeyEnv: {DSH_REF}
        api: openai-completions
        baseURL: {json.dumps(api_base, ensure_ascii=False)}
        models:
          - id: {json.dumps(model, ensure_ascii=False)}"""
    text, block, _ = managed_text(text, "dsh", body)
    if DSH_ROW in text:
        raise SetupError("dsh 的提供商 ID 与向导冲突，未覆盖现有配置。")
    # The home patch is a single YAML sequence. Append a new row without parsing or
    # reserializing other providers, and refuse layouts we cannot safely extend.
    significant = [line for line in text.split("\n") if line.strip() and not line.lstrip().startswith("#")]
    if len(significant) == 1 and re.fullmatch(r"[ \t]*\[\][ \t]*(?:#.*)?", significant[0]):
        text = re.sub(r"^[ \t]*\[\][ \t]*(#.*)?$", r"\1", text, flags=re.M)
    elif significant and (not re.match(r"^-(?:[ \t]|$)", significant[0]) or any(
        not (line.startswith(" ") or re.match(r"^-(?:[ \t]|$)", line)) for line in significant
    )):
        raise SetupError("dsh 的现有 home patch 不是可直接追加的 YAML 列表，未覆盖配置。")
    return append_block(text, block)


def dsh_env(text, key):
    text, block, _ = managed_text(text, "dsh key", f"{DSH_REF}={key}")
    if re.search(rf"^[ \t]*(?:export[ \t]+)?{DSH_REF}[ \t]*=", text, re.M):
        raise SetupError("dsh 的 .env 中已有同名的自定义凭据，未覆盖配置。")
    return append_block(text, block)


def workbuddy_models(settings, api_base, key, model):
    # Mirrors frontend/src/utils/workbuddyImport.ts (WorkBuddy expects the full URL).
    models = settings.setdefault("models", [])
    available = settings.setdefault("availableModels", [])
    if (not isinstance(models, list) or not all(isinstance(item, dict) for item in models)
            or not isinstance(available, list) or not all(isinstance(item, str) for item in available)):
        raise SetupError("WorkBuddy 的 models 或 availableModels 格式不正确，未覆盖配置。")
    entry = {"id": model, "name": model, "vendor": "Tasksetly", "apiKey": key,
             "url": f"{api_base}/chat/completions", "supportsToolCall": True}
    matches = [item for item in models if item.get("id") == model]
    if len(matches) > 1:
        raise SetupError("WorkBuddy 中该模型 ID 重复，未覆盖配置。")
    if matches:
        matches[0].update(entry)
    else:
        models.append(entry)
    if model not in available:
        available.append(model)
    return settings


def configured_files(client, paths, before, root, key, model):
    api_base = root + "/v1"

    def update(path, transform, use_json=True):
        try:
            current = before[path]
            raw = current.data if current else b""
            text = raw.decode("utf-8-sig").replace("\r\n", "\n")
            if use_json:
                return File(json_bytes(transform(json_object(text) if current else {})))
            result = transform(text)
            if b"\r\n" in raw:
                result = result.replace("\n", "\r\n")
            return File(result.encode("utf-8"))
        except (ValueError, SetupError) as error:
            reason = str(error) if isinstance(error, SetupError) else "无法安全读取或合并配置格式。"
            raise SetupError(f"{path}：{reason}") from None

    path = paths[0]
    if client == "codex":
        return {path: update(path, lambda text: codex_config(text, api_base, key, model), False)}
    if client == "claude":
        def claude_settings(settings):
            env = object_value(settings.setdefault("env", {}))
            env.pop("ANTHROPIC_API_KEY", None)
            env.update(ANTHROPIC_BASE_URL=root, ANTHROPIC_AUTH_TOKEN=key, ANTHROPIC_MODEL=model,
                       CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1")
            return settings
        return {path: update(path, claude_settings)}
    if client == "pi":
        def pi_models(settings):
            object_value(settings.setdefault("providers", {}))[PROVIDER] = {
                "baseUrl": api_base, "api": "openai-completions", "authHeader": True,
                "models": [{"id": model, "name": model}],
            }
            return settings
        return {
            path: update(path, pi_models),
            paths[1]: update(paths[1], lambda cfg: {**cfg, PROVIDER: {"type": "api_key", "key": key}}),
            paths[2]: update(paths[2], lambda cfg: {**cfg, "defaultProvider": PROVIDER, "defaultModel": model}),
        }
    if client == "dsh":
        return {paths[1]: update(paths[1], lambda text: dsh_env(text, key), False),
                path: update(path, lambda text: dsh_patch(text, api_base, model), False)}
    return {path: update(path, lambda cfg: workbuddy_models(cfg, api_base, key, model))}


def save_backup(directory, files, action):
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    prefix = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S%fZ-")
    backup = Path(tempfile.mkdtemp(prefix=prefix, dir=directory))
    entries = []
    for index, (path, file) in enumerate(files.items()):
        entries.append({"path": str(path), "mode": file.mode if file is not None else None})
        if file is not None:
            write_file(backup / f"{index}.bak", File(file.data))
    # A manifest is the completion marker; never list half-written backups.
    write_file(backup / "manifest.json", File(json_bytes({"action": action, "files": entries})))
    return backup


def backups_for(directory):
    if not directory.is_dir():
        return []
    return sorted((p for p in directory.iterdir() if BACKUP_ID.fullmatch(p.name)
                   and not p.is_symlink() and (p / "manifest.json").is_file()), reverse=True)


def backup_manifest(backup):
    try:
        manifest = read_file(backup / "manifest.json")
        data = json.loads(manifest.data if manifest else b"")
        files = data["files"]
        if (data["action"] not in ("apply", "restore") or not isinstance(files, list) or not files
                or not all(isinstance(item["path"], str) and (item["mode"] is None or
                    type(item["mode"]) is int and 0 <= item["mode"] <= 0o7777) for item in files)):
            raise ValueError
        if len({item["path"] for item in files}) != len(files):
            raise ValueError
        return data
    except (KeyError, TypeError, ValueError):
        raise SetupError(f"备份清单无效：{backup}") from None


def restore_files(backup, paths):
    allowed = {str(path): path for path in paths}
    result = {}
    for index, item in enumerate(backup_manifest(backup)["files"]):
        path = allowed.get(item["path"])
        if path is None:
            raise SetupError("备份使用的配置路径与当前路径不一致。请使用备份时的工具目录或 --workbuddy-config。")
        mode = item["mode"]
        if mode is None:
            result[path] = None
        else:
            file = read_file(backup / f"{index}.bak")
            if file is None:
                raise SetupError(f"备份缺少配置文件：{backup} / {index}.bak")
            result[path] = File(file.data, mode)
    return result


def apply_changes(directory, before, desired, action):
    changed = {path: file for path, file in desired.items() if before[path] != file}
    if not changed:
        print("配置没有变化。")
        return
    backup = save_backup(directory, {path: before[path] for path in changed}, action)
    print(f"已创建备份：{backup}", flush=True)
    written = []
    try:
        for path, file in changed.items():
            if read_file(path) != before[path]:
                raise SetupError(f"配置在操作期间被修改，请关闭客户端后重试：{path}")
            write_file(path, file)
            written.append(path)
    except (OSError, SetupError, KeyboardInterrupt):
        for path in reversed(written):
            try:
                if read_file(path) != changed[path]:
                    raise SetupError("配置已被其他程序修改。")
                write_file(path, before[path])
            except (OSError, SetupError):
                print(f"未能自动撤销 {path}，请从上述备份恢复。", file=sys.stderr)
        raise
    print("已配置，请重新启动客户端。" if action == "apply" else "已恢复，请重新启动客户端。")


def read_key():
    if not sys.stdin.isatty():
        raise SetupError("请在交互式终端中输入 API Key；不支持命令行传参或重定向输入。")
    with warnings.catch_warnings():
        warnings.simplefilter("error", GetPassWarning)
        try:
            key = getpass("API Key（输入不回显）：").strip()
        except GetPassWarning:
            raise SetupError("当前终端无法隐藏输入，已取消读取 API Key。") from None
    if not re.fullmatch(r"[a-zA-Z0-9._~+/\-]+=*", key):
        raise SetupError("请输入有效的 API Key（Bearer token），不要附带引号或 Bearer 前缀。")
    return key


def menu():
    clients = list(CLIENTS)
    print("选择客户端（输入 0 退出）：")
    for number, client in enumerate(clients, start=1):
        print(f"  {number}. {CLIENTS[client][0]}")
    choice = input("客户端编号：").strip()
    if choice == "0":
        return []
    if choice not in [str(i) for i in range(1, len(clients) + 1)]:
        raise SetupError("无效的客户端编号。")
    client = clients[int(choice) - 1]
    action = input("1. 配置（默认）  2. 恢复  3. 查看备份：").strip()
    if action not in ("", "1", "2", "3"):
        raise SetupError("无效的操作编号。")
    return [{"": "apply", "1": "apply", "2": "restore", "3": "backups"}[action], client]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    for action, help_text in (("apply", "备份并配置"), ("restore", "恢复备份"), ("backups", "查看备份")):
        command = commands.add_parser(action, help=help_text)
        command.add_argument("client", choices=CLIENTS)
        command.add_argument("--workbuddy-config", metavar="PATH", help="指定 WorkBuddy 的 models.json 路径")
        if action == "apply":
            command.add_argument("--base-url", help=f"网关地址，默认 {DEFAULT_URL}")
            command.add_argument("--model", help="从控制台复制的精确模型 ID")
        elif action == "restore":
            command.add_argument("--backup", metavar="ID", help="指定备份；默认使用最近一次")
    argv = sys.argv[1:] or menu()
    if not argv:
        return 0
    args = parser.parse_args(argv)
    if args.workbuddy_config and args.client != "workbuddy":
        parser.error("--workbuddy-config 仅可用于 workbuddy。")
    paths = config_paths(args.client, args.workbuddy_config)
    directory = Path.home() / ".tasksetly" / "client-setup-backups" / args.client
    if args.action == "apply":
        raw_url = args.base_url if args.base_url is not None else input(f"Base URL [{DEFAULT_URL}]：").strip() or DEFAULT_URL
        root = gateway_root(raw_url)
        default_model = "claude-sonnet-4-6" if args.client == "claude" else DEFAULT_MODEL
        model = args.model if args.model is not None else input(f"模型 ID [{default_model}]：").strip() or default_model
        if not model or any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in model):
            raise SetupError("模型 ID 不能为空，也不能包含空白或控制字符。")
        print(f"将为 {CLIENTS[args.client][0]} 配置 {model}，网关：{root}")
        if root.startswith("http://"):
            print("警告：HTTP 不加密，请确认是你信任的本地或私有网关。")
        print("请完全退出客户端。将检查并更新以下用户配置：")
        for path in paths:
            print(f"  {path}")
        if input("确认备份并配置？[y/N]：").strip().lower() != "y":
            return 0
        before = {path: read_file(path) for path in paths}
        desired = configured_files(args.client, paths, before, root, read_key(), model)
        apply_changes(directory, before, desired, "apply")
        if args.client in ("dsh", "workbuddy"):
            print(f"重启后在模型选择器中选择 Tasksetly 的 {model}。")
        return 0

    backups = backups_for(directory)
    if args.action == "backups":
        for backup in backups:
            manifest = backup_manifest(backup)
            print(f"{backup.name} · {'配置前' if manifest['action'] == 'apply' else '恢复前'}")
            for item in manifest["files"]:
                print(f"  {item['path']}{'（当时不存在）' if item['mode'] is None else ''}")
        if not backups:
            print("没有备份。")
        return 0
    if args.backup is not None:
        backup = next((p for p in backups if p.name == args.backup), None)
    else:
        current_paths = {str(path) for path in paths}
        backup = next((p for p in backups if all(item["path"] in current_paths
                                                 for item in backup_manifest(p)["files"])), None)
    if backup is None:
        raise SetupError("找不到对应的备份，请使用 backups 查看可用编号和配置路径。")
    desired = restore_files(backup, paths)
    print(f"备份编号：{backup.name}。请先完全退出客户端，恢复前也会保存当前配置。")
    for path, file in desired.items():
        print(f"  {'删除（备份时不存在）' if file is None else '恢复'}：{path}")
    if input("确认恢复？[y/N]：").strip().lower() == "y":
        apply_changes(directory, {path: read_file(path) for path in desired}, desired, "restore")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (KeyboardInterrupt, EOFError):
        sys.exit("\n操作已取消。")
    except (SetupError, OSError) as error:
        sys.exit(f"操作未完成：{error}")
