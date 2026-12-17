"""Remote keys for TVs supporting Samsung's encrypted v2 remote API."""
import json
import logging
import os
import sys
import time
from contextlib import suppress
from pathlib import Path

logging.disable(logging.CRITICAL)
try:
    from samsungtvws import SamsungTVWS
except ImportError:
    print('{"error":"Install samsungtvws in TV_PILOT_PYTHON"}', flush=True)
    sys.exit(1)

KEYS = {name: "KEY_" + name for name in (
    "UP", "DOWN", "LEFT", "RIGHT", "HOME", "MENU", "EXIT", "PLAY", "PAUSE",
    "STOP", "VOLUP", "VOLDOWN", "MUTE",
)}
KEYS.update(OK="KEY_ENTER", BACK="KEY_RETURN")


class Samsung:
    def __init__(self, host, path):
        self.host = host
        self.path = path
        self.tv = None
        self.last = 0

    def close(self):
        if self.tv is not None:
            with suppress(Exception):
                self.tv.close()
            self.tv = None

    def connect(self, pair):
        key = None
        if self.path.exists():
            if os.name == "posix" and self.path.stat().st_mode & 0o077:
                raise PermissionError
            key = json.loads(self.path.read_text())["key"]
            if not isinstance(key, str) or not key:
                raise ValueError
        elif not pair:
            raise FileNotFoundError
        self.tv = SamsungTVWS(host=self.host, port=8002, token=key, name="TV Pilot",
                              timeout=45 if pair else 7, key_press_delay=0.1)
        self.tv.open()
        if not self.tv.token:
            raise ConnectionError
        if key is None:
            fd = os.open(self.path, os.O_CREAT | os.O_WRONLY | os.O_EXCL, 0o600)
            with os.fdopen(fd, "w") as f:
                json.dump({"key": self.tv.token}, f)

    def execute(self, request):
        op = request.get("op")
        if request.get("expect_app"):
            return {"error": "Samsung cannot verify the foreground app"}
        if op not in ("pair", "press", "status"):
            return {"error": "Unsupported Samsung action"}
        if op == "press" and request.get("value") not in KEYS:
            return {"error": "Unsupported Samsung key"}
        # Refresh idle sockets before use. Never retry a key after sending it.
        if (self.tv is None or not self.tv.connection or not self.tv.connection.connected
                or time.monotonic() - self.last > 20):
            self.close()
            self.connect(op == "pair")
        self.last = time.monotonic()
        if op == "press":
            self.tv.send_key(KEYS[request["value"]])
            return {"sent": True}
        return {"connected": True,
                "observation": "Remote socket only. Foreground app and focus are unknown."}


def main():
    remote = Samsung(sys.argv[1], Path(sys.argv[2]))
    try:
        for line in sys.stdin:
            try:
                reply = remote.execute(json.loads(line))
            except Exception:
                remote.close()
                reply = {"error": "Samsung remote unavailable. Check network and pairing."}
            print(json.dumps(reply), flush=True)
    finally:
        remote.close()


if __name__ == "__main__":
    main()
