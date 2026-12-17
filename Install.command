#!/bin/sh
# Finder launcher for the macOS release.
set -eu
CDPATH='' cd -P -- "$(dirname "$0")"
sh ./install.sh
printf '%s\n' 'Opening TV Pilot in your browser. Open tv-pilot directly next time. Press Ctrl+C here to stop.'
exec ./tv-pilot ui
