import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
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
    def test_stdio(self):
        with tempfile.TemporaryDirectory() as root:
            directory = Path(root) / "tv-pilot"
            directory.mkdir()
            (directory / "demo.json").write_text(json.dumps({"driver":"lg","address":"192.168.10.8"}))
            env = dict(os.environ, XDG_CONFIG_HOME=root, TV_PILOT_PYTHON=sys.executable)
            with subprocess.Popen([os.environ.get("PILOT_BIN", "./tv-pilot"), "mcp"],
                                  text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                  env=env) as proc:
                def query(method, params, number=None):
                    msg = dict(jsonrpc="2.0", method=method, params=params)
                    if number is not None:
                        msg["id"] = number
                    proc.stdin.write(json.dumps(msg)+"\n")
                    proc.stdin.flush()
                    if number is not None:
                        result = json.loads(proc.stdout.readline())
                        self.assertEqual(result["id"], number)
                        return result["result"]
                start = query("initialize", {"protocolVersion":"2025-06-18", "capabilities":{},
                              "clientInfo":{"name":"check", "version":"1"}}, 1)
                self.assertEqual(start["serverInfo"]["name"], "tv-pilot")
                query("notifications/initialized", {})
                names = {t["name"] for t in query("tools/list", {}, 2)["tools"]}
                self.assertEqual(names, {"tv_devices","tv_status","tv_apps","tv_inputs","tv_focus","tv_screen","tv_act"})
                reply = query("tools/call", {"name":"tv_devices","arguments":{}}, 3)
                self.assertIn("demo", str(reply))
                self.assertNotIn("192.168", str(reply))
                bad = query("tools/call", {"name":"tv_act","arguments":{"tv":"demo","op":"pair"}}, 4)
                self.assertTrue(bad["isError"])
                # No key file. The real embedded worker must fail before contacting any host.
                missing = query("tools/call", {"name":"tv_status","arguments":{"tv":"demo"}}, 5)
                self.assertTrue(missing["isError"])
                self.assertIn("FileNotFoundError", str(missing))
                proc.stdin.close()
                self.assertEqual(proc.wait(timeout=5),0)


if __name__ == "__main__":
    unittest.main()
