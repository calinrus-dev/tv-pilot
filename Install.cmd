@echo off
setlocal
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoLogo -NoProfile -File "%~dp0install.ps1"
if errorlevel 1 goto failed
echo Opening TV Pilot in your browser. Open tv-pilot.exe directly next time. Press Ctrl+C here to stop.
"%~dp0tv-pilot.exe" ui
if not errorlevel 1 exit /b 0
:failed
echo Check the message above. For Android TV only, open tv-pilot.exe directly.
pause
exit /b 1
