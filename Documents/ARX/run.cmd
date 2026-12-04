@echo off
rem Double-clickable wrapper for run.ps1; bypasses the default script execution policy.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1"
pause
