#!/bin/sh
# Run from an unpacked release or a source checkout.
set -eu

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

python_ready() {
    command -v "$1" >/dev/null 2>&1 &&
        "$1" -I -c 'import sys, venv, ensurepip; sys.exit(sys.version_info < (3, 12))' 2>/dev/null
}

find_python() {
    if [ -n "${PYTHON:-}" ]; then
        python_ready "$PYTHON" || fail 'Check PYTHON. Use Python 3.12+ with venv and ensurepip.'
        printf '%s\n' "$PYTHON"
        return
    fi
    for candidate in python3 python3.15 python3.14 python3.13 python3.12 python \
            /opt/homebrew/bin/python3 /usr/local/bin/python3; do
        if python_ready "$candidate"; then
            printf '%s\n' "$candidate"
            return
        fi
    done
    fail 'Install Python 3.12+ with venv and ensurepip, or set PYTHON to its path. Android TV only? Use --android-only.'
}

if [ "$#" -gt 1 ] || { [ "$#" -eq 1 ] && [ "$1" != "--android-only" ]; }; then
    fail 'Usage: sh install.sh [--android-only]'
fi
# Resolve a user-supplied relative path from the invoking directory.
case ${PYTHON:-} in
    /*) ;;
    */*) PYTHON="$PWD/$PYTHON" ;;
esac
CDPATH='' cd -P -- "$(dirname "$0")"
[ ! -L ./tv-pilot ] || fail 'Expected a local tv-pilot executable.'
if [ ! -f ./tv-pilot ]; then
    [ -f go.mod ] && [ -f main.go ] || fail 'Missing tv-pilot. Download the release for this platform.'
    command -v go >/dev/null 2>&1 || fail 'Building from source requires Go 1.25 or newer.'
    GOTOOLCHAIN=local go build -buildvcs=false -mod=readonly -trimpath -o ./tv-pilot . ||
        fail 'Go build failed. Check Go 1.25+ and dependencies.'
fi
[ -x ./tv-pilot ] || chmod u+x ./tv-pilot

if [ "${1:-}" = "--android-only" ]; then
    command -v adb >/dev/null 2>&1 || printf '%s\n' 'To run adb in this terminal, add Android SDK Platform-Tools to PATH.' >&2
    printf '%s\n' 'Authorize your TV in adb devices and start ./tv-pilot ui'
    exit 0
fi

for file in requirements.txt requirements-samsung.txt; do
    [ -f "$file" ] || fail "Missing $file. Unpack the complete archive."
done
[ ! -L .venv ] || fail 'Use a local .venv directory.'
if [ ! -e .venv ]; then
    base=$(find_python)
    "$base" -I -m venv .venv || fail 'Could not create .venv. Use a writable folder and Python with venv support.'
fi

py=./.venv/bin/python
[ -f .venv/pyvenv.cfg ] && [ -x "$py" ] || fail 'Incomplete .venv. Use a fresh directory.'
"$py" -I -c 'import sys; sys.exit(sys.version_info < (3, 12) or sys.prefix == sys.base_prefix)' ||
    fail 'Expected a Python 3.12+ virtual environment.'
"$py" -I -m pip --isolated --require-virtualenv --disable-pip-version-check install \
    --no-input -r requirements.txt -r requirements-samsung.txt ||
    fail 'Dependency installation failed. Check pip and network access, then rerun setup.'
"$py" -I -c 'from aiowebostv import WebOsClient; from samsungtvws import SamsungTVWS' ||
    fail 'Could not load the LG and Samsung adapters.'
printf '%s\n' 'Ready. From this folder, open the remote with ./tv-pilot ui'
