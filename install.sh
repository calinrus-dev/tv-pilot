#!/bin/sh
# Run from an unpacked release or a source checkout.
set -eu
CDPATH='' cd -P -- "$(dirname -- "$0")"

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

for file in requirements.txt requirements-samsung.txt; do
    [ -f "$file" ] || fail "Missing $file. Unpack the complete archive."
done
if [ ! -f ./tv-pilot ]; then
    [ -f go.mod ] && [ -f main.go ] || fail 'Missing tv-pilot. Download the release for this platform.'
    command -v go >/dev/null 2>&1 || fail 'Building from source requires Go 1.25 or newer.'
    GOTOOLCHAIN=local go build -buildvcs=false -mod=readonly -trimpath -o ./tv-pilot .
fi
[ ! -L ./tv-pilot ] || fail 'Expected a local tv-pilot executable.'
[ -x ./tv-pilot ] || chmod u+x ./tv-pilot

[ ! -L .venv ] || fail 'Use a local .venv directory.'
if [ ! -e .venv ]; then
    base=${PYTHON:-python3}
    "$base" -I -c 'import sys; sys.exit(sys.version_info < (3, 12))' ||
        fail 'Python 3.12+ is required. Set PYTHON to your interpreter path.'
    "$base" -I -m venv .venv
fi

py=./.venv/bin/python
[ -f .venv/pyvenv.cfg ] && [ -x "$py" ] || fail 'Incomplete .venv. Use a fresh directory.'
"$py" -I -c 'import sys; sys.exit(sys.version_info < (3, 12) or sys.prefix == sys.base_prefix)' ||
    fail 'Expected a Python 3.12+ virtual environment.'
"$py" -I -m pip --isolated --require-virtualenv --disable-pip-version-check install \
    --no-input -r requirements.txt -r requirements-samsung.txt
"$py" -I -c 'from aiowebostv import WebOsClient; from samsungtvws import SamsungTVWS'
printf '%s\n' 'Ready. From this folder, open the remote with ./tv-pilot ui'
