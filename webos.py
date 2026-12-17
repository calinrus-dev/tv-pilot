"""Private JSON-lines adapter. The parent exposes only validated operations."""
import asyncio
import hashlib
import ipaddress
import json
import logging
import os
import re
import subprocess
import sys
from pathlib import Path

logging.disable(logging.CRITICAL)
try:
    from aiowebostv import WebOsClient
except ImportError:
    print('{"error":"Install aiowebostv in TV_PILOT_PYTHON"}')
    sys.exit(1)

HOST, KEY = sys.argv[1:] if __name__ == "__main__" else ("", "")
PATH = Path(KEY)
MEDIA = {"PLAY": "play", "PAUSE": "pause", "STOP": "stop",
         "VOLUP": "volume_up", "VOLDOWN": "volume_down"}
IME = "com.webos.service.ime/"
LAN = tuple(map(ipaddress.IPv4Network, ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")))


def resolve_cast(fingerprint):
    """Resolve a saved Cast ID digest on trusted LANs. Never fall back to a stale IP."""
    if not isinstance(fingerprint, str) or not re.fullmatch(r"[a-fA-F0-9]{64}", fingerprint):
        raise ValueError
    result = subprocess.run(
        ["avahi-browse", "-rtp", "_googlecast._tcp"], timeout=6,
        capture_output=True, text=True, check=True,
    )
    matches = set()
    for line in result.stdout.splitlines():
        fields = line.split(";", 9)
        if len(fields) != 10 or fields[0] != "=" or fields[2] != "IPv4" or fields[4] != "_googlecast._tcp":
            continue
        ids = re.findall(r'(?:^|\s)"id=([a-fA-F0-9-]{16,64})"(?=\s|$)', fields[9])
        if len(ids) != 1 or hashlib.sha256(ids[0].encode()).hexdigest() != fingerprint.lower():
            continue
        try:
            ip = ipaddress.IPv4Address(fields[7])
        except ipaddress.AddressValueError:
            continue
        if any(ip in network for network in LAN):
            matches.add(str(ip))
    if len(matches) != 1:
        raise LookupError
    return matches.pop()


async def connect(pair):
    key = None
    host = HOST
    if PATH.exists():
        with PATH.open() as f:
            if os.name == "posix" and os.fstat(f.fileno()).st_mode & 0o077:
                raise PermissionError
            saved = json.load(f)
        key = saved["key"]
        if not isinstance(key, str) or not key:
            raise ValueError
        if "tv" in saved:
            host = await asyncio.to_thread(resolve_cast, saved["tv"])
    elif not pair:
        raise FileNotFoundError
    tv = WebOsClient(host, key, connect_timeout=7)
    if not await tv.connect() or not tv.client_key:
        raise ConnectionError
    if not key:
        fd = os.open(PATH, os.O_CREAT | os.O_WRONLY | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w") as f:
            json.dump({"key": tv.client_key}, f)
    return tv


async def keyboard(tv, op, text, expected):
    focus = {}
    uri = IME + "registerRemoteKeyboard"

    async def update(info):
        focus.clear()
        widget = info.get("currentWidget") or {}
        focus.update(focused=widget.get("focus") is True,
                     plain=widget.get("hiddenText") is False)

    await asyncio.wait_for(tv.subscribe(update, uri), 4)
    try:
        if op == "focus":
            return focus.copy()
        if not expected or await tv.get_current_app() != expected:
            return {"error": "Foreground app changed; observe again"}
        if not (focus.get("focused") and focus.get("plain")):
            return {"error": "Select a non-password text field first"}
        result = await tv.request(IME + "insertText", {"text": text, "replace": False})
        if not result.get("returnValue"):
            return {"error": "Text entry refused"}
        return {"sent": True}
    finally:
        await tv.unsubscribe(uri)


async def visible_apps(tv):
    # webOS updates launch points by subscription. Some models need an initial fetch.
    cached = tv.tv_state.apps
    apps = cached.values() if cached else await tv.get_apps() or []
    return {a["id"]: a.get("title", "") for a in apps if a.get("id") and a.get("visible", True)}


async def execute(tv, request):
    op, value = request["op"], request.get("value", "")
    if op == "pair":
        return {"connected": True}
    state = tv.tv_state
    expected = request.get("expect_app")
    if op != "text" and expected and await tv.get_current_app() != expected:
        return {"error": "Foreground app changed; observe again"}
    if op == "status":
        app = await tv.get_current_app()
        return {"app": app, "title": state.apps.get(app, {}).get("title"),
                "volume": state.volume, "muted": state.muted,
                "sound_output": state.sound_output,
                "observation": "Foreground app only. Overlays and selected buttons are unknown."}
    if op == "apps":
        apps = await visible_apps(tv)
        return {"apps": [{"id": app, "title": apps[app]} for app in sorted(apps)]}
    if op == "inputs":
        return {"inputs": [{k: d.get(k) for k in ("id", "label", "connected")}
                           for d in state.inputs.values()]}
    if op == "press":
        if value in MEDIA:
            await getattr(tv, MEDIA[value])()
        else:
            await tv.button("ENTER" if value == "OK" else value)
    elif op == "input":
        if not any(d.get("id") == value for d in state.inputs.values()):
            return {"error": "Unknown input; check inputs"}
        await tv.set_input(value)
    elif op == "launch":
        if value not in await visible_apps(tv):
            return {"error": "Unknown application; check apps"}
        await tv.launch_app(value)
    elif op == "volume":
        await tv.set_volume(int(value))
    elif op == "mute":
        await tv.set_mute(value == "on")
    elif op == "click":
        await tv.click()
    elif op == "move":
        await tv.move(request.get("x", 0), request.get("y", 0))
    elif op == "scroll":
        await tv.scroll(0, request["y"])
    elif op in ("focus", "text"):
        return await keyboard(tv, op, value, expected)
    else:
        return {"error": "Unsupported webOS action"}
    return {"sent": True}


async def main():
    tv = None
    try:
        while line := await asyncio.to_thread(sys.stdin.readline):
            try:
                request = json.loads(line)
                if not tv or not tv.is_connected():
                    if tv:
                        await tv.disconnect()
                    tv = await connect(request["op"] == "pair")
                result = await execute(tv, request)
            except Exception as exc:
                # Responses and credentials must never be copied into error messages.
                result = {"error": "webOS " + type(exc).__name__ + ". Check pairing, network or TV permissions."}
            print(json.dumps(result, ensure_ascii=True), flush=True)
    finally:
        if tv:
            await tv.disconnect()


if __name__ == "__main__":
    asyncio.run(main())
