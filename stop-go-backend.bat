@echo off
setlocal
cd /d %~dp0

set PID_FILE=.run\backend-go.pid
if exist "%PID_FILE%" (
  for /f %%p in (%PID_FILE%) do (
    echo Stopping Go backend PID %%p...
    taskkill /PID %%p /T /F >nul 2>nul
  )
  del "%PID_FILE%" >nul 2>nul
  echo Done.
  exit /b 0
)

echo PID file not found. Trying to stop process listening on port 8000...
for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":8000" ^| findstr "LISTENING"') do (
  echo Found process PID: %%a
  taskkill /PID %%a /T /F
)
echo Done.
