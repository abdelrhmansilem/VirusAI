@echo off
title VirusAI Desktop
setlocal
cd /d "%~dp0desktop"

rem The engine brings its own PostgreSQL cluster (pgkit, port 8792) and serves
rem the UI from its embedded bundle. Nothing here sets VIRUSAI_PG_DSN: doing so
rem forces an external server and defeats the zero-config start.
rem Pass --dev-ui when a Next dev server is actually running on :3000.

set NODE_OPTIONS=--max-old-space-size=1024
set VIRUSAI_BACKEND=%~dp0virusai.exe
if /i "%~1"=="--dev-ui" (
    set VIRUSAI_DEV_UI=http://127.0.0.1:3000
    echo [dev] window will load the Next dev server on :3000
) else (
    echo [prod] window will load embedded UI from engine on :8790
)

if not exist "%VIRUSAI_BACKEND%" (
    echo Engine not found: %VIRUSAI_BACKEND%
    echo Build it first:  go build -tags embedui -o virusai.exe .\cmd\virusai
    pause
    exit /b 1
)

rem Fast launch: skip recompiling desktop shell if dist already exists
if /i "%~1"=="--build" goto :dobuild
if /i "%~2"=="--build" goto :dobuild
if /i "%~1"=="--rebuild" goto :dobuild
if /i "%~2"=="--rebuild" goto :dobuild
if not exist "dist\main\index.js" goto :dobuild
goto :skipbuild

:dobuild
echo [build] compiling the desktop shell...
call ".\node_modules\.bin\tsc.cmd" -p tsconfig.json
if errorlevel 1 goto :buildfail

:skipbuild
echo ==========================================
echo       Starting VirusAI Desktop App...
echo ==========================================
call ".\node_modules\.bin\electron.cmd" . --dev --js-flags="--max-old-space-size=512"
if errorlevel 1 (
    echo.
    echo Electron exited with code %errorlevel%
    pause
)
endlocal
exit /b 0

:buildfail
echo.
echo TypeScript build failed - the window would run stale code, so it was not started.
pause
exit /b 1
