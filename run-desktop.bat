@echo off
title VirusAI Desktop
cd /d "D:\Security\VirusHunt\VirusAI\desktop"

set NODE_OPTIONS=--max-old-space-size=1024
set VIRUSAI_DEV_UI=http://127.0.0.1:3000
set VIRUSAI_BACKEND=D:\Security\VirusHunt\VirusAI\virusai.exe
set ARTEX_PG_DSN=postgres://artex:cNeZoDOfYMl3TpUWwSunrkFP80j7Ey69@127.0.0.1:5433/virusai?sslmode=disable

echo ==========================================
echo       Starting VirusAI Desktop App...
echo ==========================================
call .\node_modules\.bin\electron.cmd . --dev --js-flags="--max-old-space-size=512"
if %errorlevel% neq 0 (
    echo.
    echo Electron exited with code %errorlevel%
    pause
)