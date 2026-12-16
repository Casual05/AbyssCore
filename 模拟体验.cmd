@echo off
cd /d "%~dp0"
"%~dp0AbyssCore.exe" -demo
if errorlevel 1 pause
