import io
import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import samsung


class SamsungRemote(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "demo.key"
        # Run the real SDK's handshake and key serialization over a simulated wire.
        wire = patch("samsungtvws.connection.websocket.create_connection")
        self.connect = wire.start()
        self.addCleanup(wire.stop)
        self.socket = self.connect.return_value
        self.socket.recv.return_value = json.dumps({
            "event": "ms.channel.connect", "data": {"token": "demo"}
        })
        self.remote = samsung.Samsung("tv.invalid", self.path)
        self.addCleanup(self.remote.close)

    def test_pair_and_press(self):
        result = self.remote.execute({"op": "pair"})
        self.assertTrue(result["connected"])
        self.assertNotIn("demo", str(result))
        self.assertTrue(self.path.is_file())
        if os.name == "posix":
            self.assertEqual(self.path.stat().st_mode & 0o777, 0o600)
        self.assertTrue(self.connect.call_args.args[0].startswith("wss://tv.invalid:8002/"))
        for key, wire_key in [("OK", "KEY_ENTER"), ("BACK", "KEY_RETURN"), ("EXIT", "KEY_EXIT")]:
            result = self.remote.execute({"op": "press", "value": key})
            self.assertEqual(result, {"sent": True})
            data = json.loads(self.socket.send.call_args.args[0])
            self.assertEqual(data["params"]["DataOfCmd"], wire_key)
        self.connect.assert_called_once()
        self.remote.close()
        self.assertTrue(self.remote.execute({"op": "status"})["connected"])
        self.assertEqual(self.connect.call_count, 2)

    def test_reject_unsafe_requests_before_connecting(self):
        for req in [{"op": "press", "value": "OK", "expect_app": "demo"},
                    {"op": "press", "value": "POWER"}, {"op": "launch"}]:
            self.assertIn("error", self.remote.execute(req))
        with self.assertRaises(FileNotFoundError):
            self.remote.execute({"op": "status"})
        self.connect.assert_not_called()

    def test_denial_is_private(self):
        self.socket.recv.return_value = json.dumps({
            "event": "ms.channel.unauthorized", "data": {"detail": "private"}
        })
        with patch("sys.argv", ["worker", "tv.invalid", str(self.path)]), \
                patch("sys.stdin", io.StringIO('{"op":"pair"}\n')), \
                patch("sys.stdout", new_callable=io.StringIO) as stdout:
            samsung.main()
            result = json.loads(stdout.getvalue())
        self.assertIn("error", result)
        self.assertNotIn("private", str(result))
        self.assertFalse(self.path.exists())
        self.socket.send.assert_not_called()


if __name__ == "__main__":
    unittest.main()
