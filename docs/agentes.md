# Conecta un agente

[Vincula la tele](../README.es.md) · [English](agents.md)

Abre **Agentes** en el mando y copia la configuración de tu cliente. También puedes ejecutar una orden desde la carpeta definitiva de TV Pilot. En PowerShell, sustituye `./tv-pilot` por `.\tv-pilot.exe`.

Las órdenes de la tabla dan control sobre todas las teles vinculadas. Añade `--read-only` para excluir órdenes e imágenes. El panel empieza en modo de solo lectura.

| Cliente local | Mostrar configuración | Destino |
| --- | --- | --- |
| [Cursor](https://cursor.com/docs/mcp) | `./tv-pilot config cursor` | `~/.cursor/mcp.json` |
| [Claude Code](https://code.claude.com/docs/en/mcp) | `./tv-pilot config claude` | `.mcp.json` en la raíz del proyecto |
| [Antigravity IDE, App o CLI](https://antigravity.google/docs/mcp/) | `./tv-pilot config antigravity` | `~/.gemini/config/mcp_config.json` |
| [Gemini CLI](https://geminicli.com/docs/tools/mcp-server/) | `./tv-pilot config gemini` | `~/.gemini/settings.json` |
| [VS Code](https://code.visualstudio.com/docs/agents/reference/mcp-configuration) | `./tv-pilot config vscode` | `.vscode/mcp.json` del proyecto |
| [OpenAI Codex](https://developers.openai.com/codex/mcp/) | `./tv-pilot config codex` | `~/.codex/config.toml` |
| [OpenAI Agents SDK para Python](https://openai.github.io/openai-agents-python/mcp/) | `./tv-pilot config openai` | `params` de `MCPServerStdio` |
| Otros clientes MCP locales | `./tv-pilot config stdio` | Comando y argumentos del servidor |

`~` es tu carpeta de usuario. Si el JSON ya existe, añade la entrada `tv-pilot` dentro de `mcpServers` o de `servers` en VS Code. En Codex, conserva una sola sección `[mcp_servers.tv-pilot]`. Evita subir rutas de tu equipo a repositorios compartidos.

## Prueba con una tele

`./tv-pilot config cursor --read-only --tv salon` limita el servidor a cinco herramientas de consulta para `salon`. Excluye acciones e imágenes. Sustituye `salon` por un nombre de `./tv-pilot devices`. Las mismas opciones funcionan con `./tv-pilot mcp`.

Abre otra sesión y pide «Usa `tv_devices` para listar mis teles». El cliente inicia TV Pilot en tu equipo. Antes de compartir imágenes, revisa qué envía al modelo.

Para probar el ejemplo de Python, instala `openai-agents` y ejecuta `python examples/openai_agent.py` desde la carpeta descomprimida.
