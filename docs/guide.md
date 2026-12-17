# TV Pilot guide

[Start here](../README.md) · [Español](guia.md)

Choose `darwin` for macOS. Use `arm64` for Apple Silicon or Windows/Linux on ARM64, and `amd64` for Intel or AMD x64. Keep the extracted folder together. Open a terminal there. The panel runs on 127.0.0.1 until you press Ctrl+C.

## Diagnostics

Run `./tv-pilot doctor` or `.\tv-pilot.exe doctor` in PowerShell. For LG and Samsung, check that `python` and your adapter show `true`. Android TV only needs `adb`. This checks local dependencies without connecting to a TV.

Setup accepts `PYTHON` on Linux and macOS or `-Python` on Windows. To build for Android TV alone, use `sh install.sh --android-only` or `.\install.ps1 -AndroidOnly`. Set `TV_PILOT_CONFIG_DIR` to an absolute directory for separate profiles and `TV_PILOT_PYTHON` to override the runtime interpreter.

## Terminal

The shell examples use Linux or macOS. On Windows, use the panel for text and Command Prompt for images, for example `tv-pilot.exe lounge share < menu.jpg`.

Already paired in the browser? Run `./tv-pilot devices`. Otherwise, use one of the first three commands with your TV’s private IPv4 address or authorized ADB serial.

```sh
./tv-pilot pair-lg lounge 192.168.1.40
./tv-pilot pair-samsung den 192.168.1.41
./tv-pilot add-android studio SERIAL

./tv-pilot lounge apps
./tv-pilot lounge launch APP_ID
./tv-pilot lounge inputs
./tv-pilot lounge input HDMI1
./tv-pilot --help
```

Use IDs returned by `apps` and `inputs`. If the TV stops responding, check its IP, network and pairing approval. If the IP changed, pair again under a new name. Use a trusted network and keep the user configuration folder named `tv-pilot` private. It contains pairing keys.

## Codex

[Connect other agents and limit access](agents.md)

Register the executable from its permanent location. Start a new Codex session and ask “Which app is open on lounge? List its HDMI inputs.”

```sh
codex mcp add tv-pilot -- "$PWD/tv-pilot" mcp
```

In PowerShell use `codex mcp add tv-pilot -- "$PWD\tv-pilot.exe" mcp`. The [MCP server](https://github.com/calinrus-dev/tv-pilot/blob/main/mcp.go) provides `tv_devices`, `tv_status`, `tv_apps`, `tv_inputs`, `tv_focus`, `tv_screen` and `tv_act`. Pair in the browser or terminal.

For a search on LG, select a visible text field, then use `printf '%s' 'documentaries' | ./tv-pilot lounge text --expect APP_ID`. Never send passwords or codes.

## Images

- Android TV captures one frame with `./tv-pilot studio screen > frame.png`. Protected video may be blank.
- LG requires a photo or screenshot you supply. Crop private details, then run `./tv-pilot lounge share < menu.jpg`. The next `screen` or `tv_screen` call can read it once within two minutes. An unread file stays on disk until replaced or requested. Check what your MCP client sends to its model provider.

## Development

From a clean Linux checkout with Go 1.25+ and Python 3.12+ run the [CI checks](https://github.com/calinrus-dev/tv-pilot/actions).

```sh
sh install.sh
go vet ./...
go test -race ./...
go build -buildvcs=false -o tv-pilot .
.venv/bin/python -m unittest -v
```

Tests use simulated TVs and a local MCP process. When reporting device issues, include model, firmware, command and expected result. Remove IPs and credentials.
