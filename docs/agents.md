# Connect an agent

[Pair your TV](../README.md) · [Español](agentes.md)

In the remote, open **Agents** and copy your client's configuration. Or run a command below from TV Pilot's permanent folder. In PowerShell, replace `./tv-pilot` with `.\tv-pilot.exe`.

The bare CLI commands grant control of all paired TVs. Add `--read-only` to exclude actions and images. The panel defaults to read-only access.

| Local client | Print configuration | Destination |
| --- | --- | --- |
| [Cursor](https://cursor.com/docs/mcp) | `./tv-pilot config cursor` | `~/.cursor/mcp.json` |
| [Claude Code](https://code.claude.com/docs/en/mcp) | `./tv-pilot config claude` | Project root `.mcp.json` |
| [Antigravity IDE, App or CLI](https://antigravity.google/docs/mcp/) | `./tv-pilot config antigravity` | `~/.gemini/config/mcp_config.json` |
| [Gemini CLI](https://geminicli.com/docs/tools/mcp-server/) | `./tv-pilot config gemini` | `~/.gemini/settings.json` |
| [VS Code](https://code.visualstudio.com/docs/agents/reference/mcp-configuration) | `./tv-pilot config vscode` | Workspace `.vscode/mcp.json` |
| [OpenAI Codex](https://developers.openai.com/codex/mcp/) | `./tv-pilot config codex` | `~/.codex/config.toml` |
| [OpenAI Agents SDK for Python](https://openai.github.io/openai-agents-python/mcp/) | `./tv-pilot config openai` | `params` for `MCPServerStdio` |
| Other local MCP clients | `./tv-pilot config stdio` | Server command and arguments |

`~` is your home folder. In existing JSON files, merge the `tv-pilot` entry under `mcpServers` or `servers` for VS Code. Keep one `[mcp_servers.tv-pilot]` section in Codex. Keep local paths out of shared repositories.

## Try one TV

`./tv-pilot config cursor --read-only --tv lounge` limits the server to five read-only tools for `lounge`. It excludes actions and images. Replace `lounge` with a name from `./tv-pilot devices`. The same flags work with `./tv-pilot mcp`.

Start a new session and ask “Use `tv_devices` to list my TVs.” The client starts TV Pilot locally. Check what it sends to the model before sharing images.

For the Python example, install `openai-agents` and run `python examples/openai_agent.py` from the extracted folder.
