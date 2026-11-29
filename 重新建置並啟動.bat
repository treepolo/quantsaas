@echo off
chcp 65001 >nul
cd /d "%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\dev\run-native.ps1" -Rebuild %*
if errorlevel 1 pause
