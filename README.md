# TV Pilot

Use your computer as a TV remote. The [browser panel](docs/remote.png), terminal and [MCP clients](docs/agents.md) share the same paired TVs. TV Pilot runs locally.

[Download](https://github.com/calinrus-dev/tv-pilot/releases/latest) · [Español](README.es.md) · [Guide](docs/guide.md) · [Agents](docs/agents.md) · [MIT](LICENSE)

## Open the remote

Extract the ZIP for your computer. For LG or Samsung, install Python 3.12+ and run the setup command once. For Android TV, authorize the TV in [ADB](https://developer.android.com/tools/releases/platform-tools) and skip setup.

| Computer | Setup | Start |
| --- | --- | --- |
| Linux | `sh install.sh` | `./tv-pilot` |
| macOS | Open `Install.command` or run `sh install.sh` | `./tv-pilot` |
| Windows | Open `Install.cmd` or run `.\install.ps1` in PowerShell | `.\tv-pilot.exe` |

Choose **Add TV**. Enter the TV’s local IP and approve the prompt on its screen. For Android TV, use the serial from `adb devices`. Use the arrow keys to navigate, Enter to select and Esc to go back.

## Connect an agent

Open **Agents**, pick a TV and copy the settings for [Cursor, Claude Code, Antigravity, Gemini CLI, VS Code, Codex or the OpenAI Agents SDK](docs/agents.md). The panel starts in read-only mode. Choose **Control + images** to allow remote actions and available screenshots.

## What can I control?

| Platform | Controls | What you can check |
| --- | --- | --- |
| LG webOS | Keys, apps, HDMI, audio, pointer and search | Active app, inputs, volume and keyboard focus |
| Android TV / Google TV | Keys and apps | Active app and screenshots |
| Samsung Tizen (experimental) | Keys | Remote connection |

## Send a key to one app

On an LG named `lounge`, check the active app before moving right. Replace the example ID with the one from `status`.

```sh
./tv-pilot lounge status
./tv-pilot lounge press --expect com.limelight.webos RIGHT
```

If the app changes, TV Pilot skips the key. An app ID cannot identify a selected button. On LG, you can [share a single image](docs/guide.md#images) with your agent.

[Build and test](docs/guide.md#development) · [Report a problem](https://github.com/calinrus-dev/tv-pilot/issues)
