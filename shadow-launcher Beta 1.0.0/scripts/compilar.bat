@echo off
rem Recompila el launcher. Requiere Go 1.22 o superior: https://go.dev/dl/
cd /d "%~dp0.."
go test ./... || goto error
go build -trimpath -ldflags "-H windowsgui -s -w" -o ShadowLauncher.exe .\cmd\shadowlauncher || goto error
echo Listo: ShadowLauncher.exe
pause
exit /b 0
:error
echo La compilacion o las pruebas fallaron.
pause
exit /b 1
