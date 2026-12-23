@echo off
rem Requiere JDK 25 y Gradle 9.8+ instalados.
cd /d "%~dp0.."
for %%L in (fabric neoforge) do (
  pushd companion\%%L
  call gradle build
  if errorlevel 1 ( popd & echo Fallo al compilar %%L & pause & exit /b 1 )
  copy /y build\libs\shadow-companion-%%L-26.4.jar ..\dist\ >nul
  popd
)
echo Listo: companion\dist
pause
