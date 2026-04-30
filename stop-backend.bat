@echo off
setlocal
set PORT=8000

echo Stopping backend service on port %PORT%...

for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":%PORT%" ^| findstr "LISTENING"') do (
    echo Found backend process PID: %%a
    taskkill /PID %%a /F
)

echo Done.
pause
