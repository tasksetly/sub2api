"""Offline regression cases; run with: python3 -m unittest discover -s tools -p test_client_setup.py"""

from contextlib import redirect_stdout
from importlib.util import module_from_spec, spec_from_file_location
import io
import json
import os
from pathlib import Path
import sys
import tempfile
import tomllib
import unittest
from unittest.mock import patch

SOURCE = Path(__file__).resolve().parents[1] / "frontend/public/docs/client-setup.py"
SPEC = spec_from_file_location("client_setup", SOURCE)
setup = module_from_spec(SPEC)
sys.modules[SPEC.name] = setup
SPEC.loader.exec_module(setup)

ROOT = "https://gateway.example/prefix"
KEY = "sk-placeholder-only"
MODEL = "test-model-1"


class ClientSetupTests(unittest.TestCase):
    def test_gateway_variants(self):
        for suffix in ("", "/", "/v1", "/v1/chat/completions/", "/v1/messages", "/v1/responses"):
            self.assertEqual(setup.gateway_root(ROOT + suffix), ROOT)
        for bad in ("gateway.example", "file:///tmp/x", "https://user:pass@example.com", ROOT + "?token=x"):
            with self.assertRaises(setup.SetupError):
                setup.gateway_root(bad)

    def test_codex_reapply_preserves_other_fields(self):
        raw = '# comment\n"model" = "old"\nmodel_provider="previous"\n[profiles.existing]\nmodel = "profile-model"\n[model_providers.previous]\nname = "Previous"\n'
        configured = setup.codex_config(raw, ROOT + "/v1", KEY, MODEL)
        self.assertEqual(configured, setup.codex_config(configured, ROOT + "/v1", KEY, MODEL))
        self.assertIn("# comment", configured)
        result = tomllib.loads(configured)
        self.assertEqual(result["model_provider"], setup.PROVIDER)
        self.assertEqual(result["profiles"]["existing"], {"model": "profile-model"})
        self.assertEqual(result["model_providers"]["previous"]["name"], "Previous")
        self.assertEqual(result["model_providers"][setup.PROVIDER]["base_url"], ROOT + "/v1")
        self.assertEqual(result["model_providers"][setup.PROVIDER]["experimental_bearer_token"], KEY)

    def test_claude_uses_messages_root_and_keeps_permissions(self):
        path = Path("settings.json")
        raw = b'{"permissions":{"deny":["Read(.env)"]},"env":{"ANTHROPIC_API_KEY":"previous", "UNRELATED":"keep"}}'
        result = setup.configured_files("claude", (path,), {path: setup.File(raw)}, ROOT, KEY, MODEL)
        cfg = json.loads(result[path].data)
        self.assertEqual(cfg["permissions"], {"deny": ["Read(.env)"]})
        self.assertEqual(cfg["env"]["ANTHROPIC_BASE_URL"], ROOT)
        self.assertEqual(cfg["env"]["ANTHROPIC_AUTH_TOKEN"], KEY)
        self.assertEqual(cfg["env"]["UNRELATED"], "keep")
        self.assertNotIn("ANTHROPIC_API_KEY", cfg["env"])

    def test_pi_keeps_existing_provider_and_credentials(self):
        models, auth, settings = map(Path, setup.CLIENTS["pi"][3])
        before = {
            models: setup.File(b'{"providers":{"other":{"baseUrl":"https://example.com/v1"}}}'),
            auth: setup.File(b'{"other":{"type":"api_key","key":"placeholder"}}'),
            settings: setup.File(b'{"theme":"dark"}'),
        }
        result = setup.configured_files("pi", (models, auth, settings), before, ROOT, KEY, MODEL)
        self.assertIn("other", json.loads(result[models].data)["providers"])
        self.assertIn("other", json.loads(result[auth].data))
        self.assertEqual(json.loads(result[auth].data)[setup.PROVIDER]["key"], KEY)
        self.assertEqual(json.loads(result[settings].data), {
            "theme": "dark", "defaultProvider": setup.PROVIDER, "defaultModel": MODEL,
        })

    def test_dsh_adds_one_provider_and_keeps_existing_yaml(self):
        yaml = "# original\n- id: existing\n  config:\n    value: keep\n"
        configured = setup.dsh_patch(yaml, ROOT + "/v1", MODEL)
        self.assertTrue(configured.startswith(yaml))
        self.assertEqual(configured, setup.dsh_patch(configured, ROOT + "/v1", MODEL))
        self.assertIn("'@deepseek-ai/dsh-llm-pi-ai/provider'", configured)
        self.assertIn(setup.DSH_REF, configured)
        self.assertNotIn(KEY, configured)
        self.assertIn(f"{setup.DSH_REF}={KEY}", setup.dsh_env("UNRELATED=keep\n", KEY))
        with self.assertRaises(setup.SetupError):
            setup.dsh_patch("providers: {}\n", ROOT + "/v1", MODEL)

    def test_workbuddy_keeps_unrelated_models(self):
        original = {"id": "unrelated", "vendor": "Other"}
        first = {"models": [original], "availableModels": ["unrelated"], "custom": True}
        result = setup.workbuddy_models(first, ROOT + "/v1", KEY, MODEL)
        setup.workbuddy_models(result, ROOT + "/v1", KEY, MODEL)
        self.assertEqual(result["models"][0], original)
        self.assertTrue(result["custom"])
        self.assertEqual(result["availableModels"], ["unrelated", MODEL])
        self.assertEqual(result["models"][1]["url"], ROOT + "/v1/chat/completions")

    def test_invalid_json_does_not_replace_a_config(self):
        path = Path("settings.json")
        for raw in (b"{ definitely not json", b'{"env":{},"env":{}}'):
            with self.assertRaises(setup.SetupError):
                setup.configured_files("claude", (path,), {path: setup.File(raw)}, ROOT, KEY, MODEL)

    def test_restore_recovers_original_bytes_and_deletes_new_files(self):
        with tempfile.TemporaryDirectory() as folder, redirect_stdout(io.StringIO()):
            root = Path(folder)
            existing, new, backups = (root / name for name in ("existing", "new", "backups"))
            old = setup.File(b"original contents\r\n", 0o640 if os.name != "nt" else 0o600)
            setup.write_file(existing, old)
            changed = {existing: setup.File(b"updated"), new: setup.File(b"created")}
            setup.apply_changes(backups, {existing: old, new: None}, changed, "apply")
            configure_backup, = setup.backups_for(backups)
            snapshot = setup.restore_files(configure_backup, (existing, new))
            setup.apply_changes(backups, changed, snapshot, "restore")
            self.assertEqual(setup.read_file(existing), old)
            self.assertIsNone(setup.read_file(new))
            self.assertEqual(len(setup.backups_for(backups)), 2)
            with self.assertRaises(setup.SetupError):
                setup.restore_files(configure_backup, ())

    def test_partial_write_rolls_back(self):
        with tempfile.TemporaryDirectory() as folder, redirect_stdout(io.StringIO()):
            root = Path(folder)
            first, second = root / "first", root / "second"
            write = setup.write_file

            def fail_second(path, file):
                if path == second:
                    raise PermissionError("simulated lock")
                write(path, file)

            with patch.object(setup, "write_file", side_effect=fail_second), self.assertRaises(PermissionError):
                setup.apply_changes(root / "backups", {first: None, second: None},
                                    {first: setup.File(b"one"), second: setup.File(b"two")}, "apply")
            self.assertFalse(first.exists())
            self.assertEqual(len(setup.backups_for(root / "backups")), 1)
