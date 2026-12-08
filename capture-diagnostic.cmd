@echo off
setlocal
set "root=%~dp0"
set "app=%root%dist\PetitUpload-win-x64\PetitUpload.exe"
if not exist "%app%" (
    echo Petit Upload build not found: "%app%"
    pause
    exit /b 1
)
if not exist "%root%.scratch\" mkdir "%root%.scratch" || exit /b 1
start "" "%app%" -debug-capture "%root%.scratch\hotkey-frame.png"
