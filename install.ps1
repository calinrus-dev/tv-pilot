# Run from an unpacked Windows release or a source checkout.
param([string]$Python = 'python.exe')

$ErrorActionPreference = 'Stop'
Push-Location -LiteralPath $PSScriptRoot
try {
    foreach ($file in 'requirements.txt', 'requirements-samsung.txt') {
        if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
            throw "Missing $file. Unpack the complete archive."
        }
    }

    if (-not (Test-Path -LiteralPath '.\tv-pilot.exe' -PathType Leaf)) {
        if (-not ((Test-Path -LiteralPath 'go.mod') -and (Test-Path -LiteralPath 'main.go'))) {
            throw 'Missing tv-pilot.exe. Download the Windows release.'
        }
        $go = (Get-Command go.exe -CommandType Application -ErrorAction Stop).Source
        $oldToolchain = $env:GOTOOLCHAIN
        try {
            $env:GOTOOLCHAIN = 'local'
            & $go build '-buildvcs=false' '-mod=readonly' '-trimpath' '-o' '.\tv-pilot.exe' '.'
            if ($LASTEXITCODE -ne 0) { throw 'Go build failed. Check Go 1.25+ and dependencies.' }
        } finally {
            $env:GOTOOLCHAIN = $oldToolchain
        }
    }

    if (-not (Test-Path -LiteralPath '.venv')) {
        $base = (Get-Command $Python -CommandType Application -ErrorAction Stop).Source
        & $base -I -c 'import sys; sys.exit(sys.version_info < (3, 12))'
        if ($LASTEXITCODE -ne 0) { throw 'Use -Python with a Python 3.12+ interpreter path.' }
        & $base -I -m venv .venv
        if ($LASTEXITCODE -ne 0) { throw 'Virtual environment creation failed.' }
    }

    $venv = Get-Item -LiteralPath '.venv' -Force
    if ($venv.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Use a local .venv directory.' }
    $py = Join-Path $PSScriptRoot '.venv\Scripts\python.exe'
    if (-not (Test-Path -LiteralPath '.venv\pyvenv.cfg' -PathType Leaf)) {
        throw 'Incomplete .venv. Use a fresh directory.'
    }
    & $py -I -c 'import sys; sys.exit(sys.version_info < (3, 12) or sys.prefix == sys.base_prefix)'
    if ($LASTEXITCODE -ne 0) { throw 'Expected a Python 3.12+ virtual environment.' }
    & $py -I -m pip --isolated --require-virtualenv --disable-pip-version-check install --no-input -r requirements.txt -r requirements-samsung.txt
    if ($LASTEXITCODE -ne 0) { throw 'Dependency installation failed.' }
    & $py -I -c 'from aiowebostv import WebOsClient; from samsungtvws import SamsungTVWS'
    if ($LASTEXITCODE -ne 0) { throw 'TV driver import failed.' }
    Write-Output 'Ready. From this folder, open the remote with .\tv-pilot.exe ui'
} finally {
    Pop-Location
}
