# Guía de TV Pilot

[Primeros pasos](../README.es.md) · [English](guide.md)

Elige `darwin` para macOS. Usa `arm64` para Apple Silicon o equipos ARM64 y `amd64` para Intel o AMD de 64 bits. Conserva juntos los archivos del ZIP y abre una terminal en esa carpeta. El mando se ejecuta en 127.0.0.1 hasta que pulses Ctrl+C.

## Diagnóstico

Ejecuta `./tv-pilot doctor` o `.\tv-pilot.exe doctor` en PowerShell. Para LG y Samsung comprueba que `python` y el adaptador elegido indiquen `true`. Para Android TV basta con `adb`. La prueba es local y no comprueba la conexión con la tele.

El instalador admite `PYTHON` en Linux y macOS y `-Python` en Windows. Para compilar solo para Android TV usa `sh install.sh --android-only` o `.\install.ps1 -AndroidOnly`. Puedes aislar los perfiles con una ruta absoluta en `TV_PILOT_CONFIG_DIR` y elegir el intérprete con `TV_PILOT_PYTHON`.

## Terminal

Los ejemplos de terminal usan Linux o macOS. En Windows, usa el panel para escribir y el Símbolo del sistema para redirigir imágenes, por ejemplo `tv-pilot.exe salon share < menu.jpg`.

Si ya vinculaste la tele en el navegador, ejecuta `./tv-pilot devices`. Si es la primera vez, elige una de las tres primeras órdenes y usa la IPv4 privada de la tele o su identificador autorizado de ADB.

```sh
./tv-pilot pair-lg salon 192.168.1.40
./tv-pilot pair-samsung cuarto 192.168.1.41
./tv-pilot add-android estudio SERIAL

./tv-pilot salon apps
./tv-pilot salon launch APP_ID
./tv-pilot salon inputs
./tv-pilot salon input HDMI1
./tv-pilot --help
```

Usa los identificadores de `apps` e `inputs`. Si la tele no responde, comprueba la IP, la red y el permiso de vinculación. Si cambió la IP, vincúlala con otro nombre. Usa una red de confianza y mantén privada la carpeta de configuración de usuario `tv-pilot`. Contiene las claves de vinculación.

## Codex

[Configurar otros agentes y limitar permisos](agentes.md)

Registra el ejecutable desde su ubicación definitiva. Abre otra sesión de Codex y prueba «¿Qué app está abierta en salon? Dime qué entradas HDMI tiene».

```sh
codex mcp add tv-pilot -- "$PWD/tv-pilot" mcp
```

En PowerShell usa `codex mcp add tv-pilot -- "$PWD\tv-pilot.exe" mcp`. El [servidor MCP](https://github.com/calinrus-dev/tv-pilot/blob/main/mcp.go) ofrece `tv_devices`, `tv_status`, `tv_apps`, `tv_inputs`, `tv_focus`, `tv_screen` y `tv_act`. Vincula desde el navegador o la terminal.

Para buscar en LG, selecciona un campo de texto visible y ejecuta `printf '%s' 'documentales' | ./tv-pilot salon text --expect APP_ID`. Evita contraseñas y códigos.

## Imágenes

- Android TV permite capturar un fotograma con `./tv-pilot estudio screen > frame.png`. El vídeo protegido puede salir en negro.
- En LG aportas tú la imagen. Recorta los datos privados y ejecuta `./tv-pilot salon share < menu.jpg`. La siguiente llamada a `screen` o `tv_screen` puede leerla una sola vez durante dos minutos. El archivo sin leer permanece en disco hasta que lo sustituyas o lo solicites. Revisa qué comparte tu cliente MCP con el proveedor del modelo.

## Desarrollo

En una copia limpia del repositorio en Linux con Go 1.25 y Python 3.12 o posteriores, ejecuta las [pruebas](https://github.com/calinrus-dev/tv-pilot/actions).

```sh
sh install.sh
go vet ./...
go test -race ./...
go build -buildvcs=false -o tv-pilot .
.venv/bin/python -m unittest -v
```

Las pruebas usan televisores simulados y un proceso MCP local. Para comunicar un fallo, incluye modelo, firmware, orden y resultado esperado. Omite las IP y las credenciales.
