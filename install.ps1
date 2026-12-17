# Run from an unpacked Windows release or a source checkout.
[CmdletBinding()]
param([string]$Python, [switch]$AndroidOnly)

$ErrorActionPreference = 'Stop'
# Handle each native exit code explicitly, including failed interpreter probes.
$PSNativeCommandUseErrorActionPreference = $false

function New-TVPilotEnvironment {
    $candidates = if ($Python) { $Python } else { 'python.exe', 'py.exe', 'python3.exe' }
    $oldAutomatic = $env:PYTHON_MANAGER_AUTOMATIC_INSTALL
    try {
        # A probe must never ask the Python install manager to fetch a runtime.
        $env:PYTHON_MANAGER_AUTOMATIC_INSTALL = 'false'
        foreach ($candidate in $candidates) {
            if ([IO.Path]::IsPathRooted($candidate)) {
                $base = $candidate
            } else {
                $base = (Get-Command $candidate -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
            }
            if (-not $base) { continue }
            $selector = @()
            if ([IO.Path]::GetFileName($base) -eq 'py.exe') { $selector = @('-3') }
            try {
                & $base @selector -I -c 'import sys, venv, ensurepip; sys.exit(sys.version_info < (3, 12))'
            } catch {
                continue
            }
            if ($LASTEXITCODE -ne 0) { continue }
            & $base @selector -I -m venv .venv
            if ($LASTEXITCODE -ne 0) { throw 'Could not create .venv. Use a writable folder and Python with venv support.' }
            return
        }
        throw 'Install Python 3.12+ with venv, or specify -Python with its path. Android TV only? Use -AndroidOnly.'
    } finally {
        $env:PYTHON_MANAGER_AUTOMATIC_INSTALL = $oldAutomatic
    }
}

if (-not $AndroidOnly -and $Python -and ($Python.Contains('\') -or $Python.Contains('/'))) {
    $Python = (Get-Item -LiteralPath $Python -ErrorAction Stop).FullName
}
Push-Location -LiteralPath $PSScriptRoot
try {
    if (-not (Test-Path -LiteralPath '.\tv-pilot.exe' -PathType Leaf)) {
        if (-not ((Test-Path -LiteralPath 'go.mod') -and (Test-Path -LiteralPath 'main.go'))) {
            throw 'Missing tv-pilot.exe. Download the Windows release.'
        }
        $go = (Get-Command go.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
        if (-not $go) { throw 'Building from source requires Go 1.25 or newer.' }
        $oldToolchain = $env:GOTOOLCHAIN
        try {
            $env:GOTOOLCHAIN = 'local'
            & $go build '-buildvcs=false' '-mod=readonly' '-trimpath' '-o' '.\tv-pilot.exe' '.'
            if ($LASTEXITCODE -ne 0) { throw 'Go build failed. Check Go 1.25+ and dependencies.' }
        } finally {
            $env:GOTOOLCHAIN = $oldToolchain
        }
    }

    if ($AndroidOnly) {
        if (-not (Get-Command adb.exe -CommandType Application -ErrorAction SilentlyContinue)) {
            Write-Warning 'To run adb in this terminal, add Android SDK Platform-Tools to PATH.'
        }
        Write-Output 'Authorize your TV in adb devices and start .\tv-pilot.exe ui'
        return
    }

    foreach ($file in 'requirements.txt', 'requirements-samsung.txt') {
        if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
            throw "Missing $file. Unpack the complete archive."
        }
    }
    if (-not (Test-Path -LiteralPath '.venv')) {
        New-TVPilotEnvironment
    }

    $venv = Get-Item -LiteralPath '.venv' -Force
    if ($venv.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Use a local .venv directory.' }
    $py = Join-Path $PSScriptRoot '.venv\Scripts\python.exe'
    if (-not (Test-Path -LiteralPath '.venv\pyvenv.cfg' -PathType Leaf) -or
        -not (Test-Path -LiteralPath $py -PathType Leaf)) {
        throw 'Incomplete .venv. Use a fresh directory.'
    }
    & $py -I -c 'import sys; sys.exit(sys.version_info < (3, 12) or sys.prefix == sys.base_prefix)'
    if ($LASTEXITCODE -ne 0) { throw 'Expected a Python 3.12+ virtual environment.' }
    & $py -I -m pip --isolated --require-virtualenv --disable-pip-version-check install --no-input -r requirements.txt -r requirements-samsung.txt
    if ($LASTEXITCODE -ne 0) { throw 'Dependency installation failed. Check pip and network access, then rerun setup.' }
    & $py -I -c 'from aiowebostv import WebOsClient; from samsungtvws import SamsungTVWS'
    if ($LASTEXITCODE -ne 0) { throw 'TV driver import failed.' }
    Write-Output 'Ready. From this folder, open the remote with .\tv-pilot.exe ui'
} finally {
    Pop-Location
}
