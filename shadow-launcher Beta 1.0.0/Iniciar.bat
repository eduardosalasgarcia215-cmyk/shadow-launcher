@echo off
cd /d "%~dp0"
if not exist ShadowLauncher.exe (
  echo No se encuentra ShadowLauncher.exe. Extrae TODO el zip antes de ejecutar.
  pause
  exit /b 1
)
start "" ShadowLauncher.exe
