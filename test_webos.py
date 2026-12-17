import hashlib
import json
import os
import subprocess
import sys
import tempfile
import tomllib
import unittest
from contextlib import contextmanager
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

import webos


class Identity(unittest.IsolatedAsyncioTestCase):
    cast_id = "0123456789abcdef0123456789abcdef"
    digest = hashlib.sha256(cast_id.encode()).hexdigest()

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        key = Path(tmp.name) / "demo.key"
        key.touch(mode=0o600)
        self.key = key
        self.enterContext(patch.object(webos, "PATH", key))
        self.enterContext(patch.object(webos, "HOST", "192.168.10.8"))
        self.client = self.enterContext(patch.object(webos, "WebOsClient"))
        self.client.return_value = AsyncMock()
        self.run = self.enterContext(patch("subprocess.run"))

    def record(self, addr, ident=None):
        return f'=;eth0;IPv4;Demo;_googlecast._tcp;local;demo.local;{addr};8009;"id={ident or self.cast_id}"'

    async def test_plain_key_uses_configured_host(self):
        self.key.write_text(json.dumps({"key": "fixture"}))
        await webos.connect(False)
        self.client.assert_called_once_with("192.168.10.8", "fixture", connect_timeout=7)
        self.run.assert_not_called()

    async def test_cast_follows_private_ip_change(self):
        self.key.write_text(json.dumps({"key": "fixture", "tv": self.digest}))
        records = [self.record("192.168.10.8", "a" * 32), self.record("10.0.1.3")]
        self.run.return_value.stdout = "\n".join(records + records)
        await webos.connect(False)
        self.client.assert_called_once_with("10.0.1.3", "fixture", connect_timeout=7)

    async def test_missing_or_ambiguous_match_never_uses_old_ip(self):
        self.key.write_text(json.dumps({"key": "fixture", "tv": self.digest}))
        for output in ("", "broken", self.record("192.168.10.8", "a" * 32),
                       self.record("8.8.8.8"), self.record("169.254.1.2"),
                       self.record("127.0.0.1"), self.record("::1"),
                       self.record("10.0.0.2") + "\n" + self.record("10.0.0.3")):
            with self.subTest(output=output), self.assertRaises(LookupError):
                self.run.return_value.stdout = output
                await webos.connect(False)
        self.client.assert_not_called()

    async def test_invalid_fingerprint_fails_before_discovery(self):
        self.key.write_text(json.dumps({"key": "fixture", "tv": None}))
        with self.assertRaises(ValueError):
            await webos.connect(False)
        self.client.assert_not_called()
        self.run.assert_not_called()


class WebOS(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.tv = AsyncMock()
        self.tv.tv_state = SimpleNamespace(
            current_app_id="tv.demo", apps={"tv.demo": {"id": "tv.demo", "title": "Player"}},
            volume=9, muted=False, sound_output="speaker",
            inputs={"ext": {"id": "HDMI1", "label": "Console", "connected": True}},
        )
        self.tv.get_current_app.return_value = "tv.demo"

    async def call(self, op, **args):
        return await webos.execute(self.tv, {"op": op, **args})

    async def test_pair_and_subscribed_apps(self):
        self.assertEqual(await self.call("pair"), {"connected": True})
        self.tv.get_current_app.assert_not_called()
        app = {"id": "tv.demo", "title": "Player"}
        self.tv.tv_state.apps = {"tv.demo": app, "tv.hidden": {"id": "tv.hidden", "visible": False}}
        self.assertEqual(await self.call("apps"), {"apps": [app]})
        self.tv.get_apps.assert_not_called()
        self.tv.tv_state.apps.clear()
        self.tv.get_apps.return_value = [app]
        self.assertEqual(await self.call("apps"), {"apps": [app]})
        self.tv.get_apps.assert_awaited_once()
        self.assertEqual(await self.call("launch", value="tv.demo"), {"sent": True})
        self.tv.launch_app.assert_awaited_once_with("tv.demo")

    async def test_observe_then_act(self):
        self.assertEqual((await self.call("status"))["title"], "Player")
        self.assertIn("error", await self.call("press", value="OK", expect_app="other"))
        self.tv.button.assert_not_called()
        await self.call("press", value="OK", expect_app="tv.demo")
        self.tv.button.assert_awaited_once_with("ENTER")
        self.assertIn("error", await self.call("launch", value="unknown"))
        self.tv.launch_app.assert_not_called()
        await self.call("launch", value="tv.demo")
        self.tv.launch_app.assert_awaited_once_with("tv.demo")

    async def test_keys_and_inputs(self):
        await self.call("move", x=8, y=-10)
        self.tv.move.assert_awaited_once_with(8, -10)
        await self.call("input", value="HDMI1")
        self.tv.set_input.assert_awaited_once_with("HDMI1")
        self.assertIn("error", await self.call("input", value="HDMI2"))
        await self.call("mute", value="off")
        self.tv.set_mute.assert_awaited_once_with(False)

    async def test_focus_does_not_read_text(self):
        widget = {"focus": True, "hiddenText": True, "text": "never return this"}
        async def subscribe(update, _uri):
            await update({"currentWidget": widget})
        self.tv.subscribe.side_effect = subscribe
        self.assertEqual(await self.call("focus"), {"focused": True, "plain": False})
        self.assertIn("error", await self.call("text", value="demo", expect_app="tv.demo"))
        del widget["hiddenText"]
        self.assertIn("error", await self.call("text", value="demo", expect_app="tv.demo"))
        widget["hiddenText"] = False
        self.assertIn("error", await self.call("text", value="demo", expect_app="other"))
        self.tv.request.assert_not_called()
        self.tv.request.return_value = {"returnValue": True}
        self.assertEqual(await self.call("text", value="demo", expect_app="tv.demo"), {"sent": True})
        self.assertEqual(self.tv.unsubscribe.await_count, 5)


class MCP(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        name = "tv-pilot.exe" if os.name == "nt" else "tv-pilot"
        self.binary = Path(os.environ.get("PILOT_BIN", name)).resolve()
        # Isolate all platform defaults, even if a config override is ignored.
        self.env = dict(os.environ, HOME=tmp.name, APPDATA=tmp.name,
                        USERPROFILE=tmp.name, XDG_CONFIG_HOME=tmp.name)
        self.env.pop("TV_PILOT_CONFIG_DIR", None)
        self.env.pop("TV_PILOT_PYTHON", None)
        # Installed binaries must discover the adjacent virtual environment.
        if not (self.binary.parent / ".venv").is_dir():
            self.env["TV_PILOT_PYTHON"] = sys.executable

    def profile(self, directory):
        directory.mkdir(parents=True)
        (directory / "demo.json").write_text(json.dumps({"driver":"lg","address":"192.168.10.8"}))

    def test_platform_config(self):
        base = self.root
        if sys.platform == "darwin":
            base = base / "Library" / "Application Support"
        self.profile(base / "tv-pilot")
        out = subprocess.run([self.binary, "devices"], cwd=self.root, env=self.env,
                             capture_output=True, check=True, timeout=10)
        self.assertEqual([d["tv"] for d in json.loads(out.stdout)["devices"]], ["demo"])
        check = subprocess.run([self.binary, "doctor"], cwd=self.root, env=self.env,
                               capture_output=True, check=True, timeout=20)
        report = json.loads(check.stdout)
        self.assertEqual(report["profiles"], 1)
        for field in ("python", "lg", "samsung"):
            self.assertTrue(report[field], field)
        self.assertNotIn(b"demo", check.stdout)
        self.assertNotIn(b"192.168", check.stdout)

    def test_agent_configs(self):
        for client in ("codex", "claude", "cursor", "antigravity", "gemini", "vscode", "openai", "stdio"):
            with self.subTest(client=client):
                result = subprocess.run(
                    [self.binary, "config", client, "--read-only", "--tv", "demo"],
                    cwd=self.root, env=self.env, capture_output=True, check=True, timeout=10,
                )
                if client == "codex":
                    entry = tomllib.loads(result.stdout.decode())["mcp_servers"]["tv-pilot"]
                else:
                    entry = json.loads(result.stdout)
                    if client == "vscode":
                        entry = entry["servers"]["tv-pilot"]
                    elif client not in ("openai", "stdio"):
                        entry = entry["mcpServers"]["tv-pilot"]
                command = Path(entry["command"])
                self.assertTrue(command.is_absolute())
                self.assertTrue(command.samefile(self.binary))
                self.assertEqual(entry["args"], ["mcp", "--read-only", "--tv", "demo"])

    @contextmanager
    def server(self, *args):
        directory = self.root / "Perfiles de salón"
        self.profile(directory)
        (directory / "other.json").write_bytes((directory / "demo.json").read_bytes())
        self.env["TV_PILOT_CONFIG_DIR"] = str(directory)
        with subprocess.Popen([self.binary, "mcp", *args], cwd=self.root, env=self.env,
                              encoding="utf-8", stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
            def query(method, params, number=None):
                msg = dict(jsonrpc="2.0", method=method, params=params)
                if number is not None:
                    msg["id"] = number
                proc.stdin.write(json.dumps(msg) + "\n")
                proc.stdin.flush()
                if number is not None:
                    result = json.loads(proc.stdout.readline())
                    self.assertEqual(result["id"], number)
                    return result["result"]

            start = query("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                          "clientInfo": {"name": "check", "version": "1"}}, 1)
            self.assertEqual(start["serverInfo"]["name"], "tv-pilot")
            query("notifications/initialized", {})
            yield query
            proc.stdin.close()
            self.assertEqual(proc.wait(timeout=10), 0)

    def test_read_only(self):
        with self.server("--read-only", "--tv", "demo") as query:
            names = {t["name"] for t in query("tools/list", {}, 2)["tools"]}
            self.assertEqual(names, {"tv_devices", "tv_status", "tv_apps", "tv_inputs", "tv_focus"})
            reply = query("tools/call", {"name": "tv_devices", "arguments": {}}, 3)
            devices = json.loads(reply["content"][0]["text"])["devices"]
            self.assertEqual([d["tv"] for d in devices], ["demo"])
            self.assertEqual(set(devices[0]["actions"]), {"status", "apps", "inputs", "focus"})
            other = query("tools/call", {"name": "tv_status", "arguments": {"tv": "other"}}, 4)
            self.assertTrue(other["isError"])
            self.assertIn("not allowed", str(other))

    def test_stdio(self):
        with self.server() as query:
            names = {t["name"] for t in query("tools/list", {}, 2)["tools"]}
            self.assertEqual(names, {"tv_devices", "tv_status", "tv_apps", "tv_inputs",
                                     "tv_focus", "tv_screen", "tv_act"})
            reply = query("tools/call", {"name": "tv_devices", "arguments": {}}, 3)
            self.assertIn("demo", str(reply))
            self.assertNotIn("192.168", str(reply))
            bad = query("tools/call", {"name": "tv_act", "arguments": {"tv": "demo", "op": "pair"}}, 4)
            self.assertTrue(bad["isError"])
            # No key file. The real embedded worker must fail before contacting any host.
            missing = query("tools/call", {"name": "tv_status", "arguments": {"tv": "demo"}}, 5)
            self.assertTrue(missing["isError"])
            self.assertIn("FileNotFoundError", str(missing))


if __name__ == "__main__":
    unittest.main()
