# TV Pilot

Usa el portátil como mando de la tele. El [panel del navegador](docs/remote.png), la terminal y [los clientes MCP](docs/agentes.md) comparten las teles vinculadas. TV Pilot funciona en tu equipo.

[Descargar](https://github.com/calinrus-dev/tv-pilot/releases/latest) · [English](README.md) · [Guía](docs/guia.md) · [Agentes](docs/agentes.md) · [MIT](LICENSE)

## Abre el mando

Descomprime el ZIP de tu equipo. Para LG o Samsung, instala Python 3.12 o posterior y ejecuta la instalación una vez. Para Android TV, autoriza la tele en [ADB](https://developer.android.com/tools/releases/platform-tools) y pasa directamente al arranque.

| Equipo | Instalación | Arranque |
| --- | --- | --- |
| Linux | `sh install.sh` | `./tv-pilot` |
| macOS | Abre `Install.command` o ejecuta `sh install.sh` | `./tv-pilot` |
| Windows | Abre `Install.cmd` o ejecuta `.\install.ps1` en PowerShell | `.\tv-pilot.exe` |

Pulsa **Añadir TV**. Introduce la IP local y acepta la solicitud en la tele. En Android TV, usa el identificador de `adb devices`. Muévete con las flechas, selecciona con Intro y vuelve con Esc.

## Conecta un agente

Abre **Agentes**, elige una tele y copia los ajustes de [Cursor, Claude Code, Antigravity, Gemini CLI, VS Code, Codex o el SDK de agentes de OpenAI](docs/agentes.md). El panel empieza en modo de solo lectura. Elige **Mando e imágenes** para permitir órdenes y capturas disponibles.

## Qué puedes hacer

| Sistema | Control | Qué puedes consultar |
| --- | --- | --- |
| LG webOS | Teclas, apps, HDMI, sonido, puntero y búsquedas | App activa, entradas, volumen y foco del teclado |
| Android TV / Google TV | Teclas y apps | App activa y capturas |
| Samsung Tizen (experimental) | Teclas | Conexión del mando |

## Envía una tecla a una app concreta

En una LG llamada `salon`, comprueba qué app está abierta antes de moverte a la derecha. Sustituye el identificador del ejemplo por el que devuelva `status`.

```sh
./tv-pilot salon status
./tv-pilot salon press --expect com.limelight.webos RIGHT
```

Si cambia la app, TV Pilot omite la pulsación. El identificador de la app no indica qué botón está seleccionado. En LG puedes [compartir una imagen](docs/guia.md#imágenes) con el agente.

[Compilar y probar](docs/guia.md#desarrollo) · [Comunicar un fallo](https://github.com/calinrus-dev/tv-pilot/issues)
