@echo off
setlocal
cd /d %~dp0

set GO_ADDR=%HP_DEPLOY_GO_ADDR%
if "%GO_ADDR%"=="" set GO_ADDR=:8000

set HP_DEPLOY_GO_ADDR=%GO_ADDR%
if "%HP_DEPLOY_GO_DATA_DIR%"=="" set HP_DEPLOY_GO_DATA_DIR=%CD%\data
if "%HP_DEPLOY_GO_DATABASE_PATH%"=="" set HP_DEPLOY_GO_DATABASE_PATH=%CD%\data\hp-deploy-go.sqlite3
if "%HP_DEPLOY_EXEC_LOG_DIR%"=="" set HP_DEPLOY_EXEC_LOG_DIR=%CD%\data\logs
if "%HP_DEPLOY_SECRET_KEY_FILE%"=="" set HP_DEPLOY_SECRET_KEY_FILE=%CD%\data\secret.key
if "%HP_DEPLOY_JWT_SECRET%"=="" set HP_DEPLOY_JWT_SECRET=dev-go-change-me
if "%HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME%"=="" set HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME=xadmin
if "%HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD%"=="" set HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD=admin123
if "%GOPROXY%"=="" set GOPROXY=https://goproxy.cn,direct

if not exist ".run" mkdir ".run"
if not exist "data" mkdir "data"
if not exist "data\logs" mkdir "data\logs"

call powershell -ExecutionPolicy Bypass -File scripts\setup-go.ps1
if errorlevel 1 exit /b 1

set GOROOT=%CD%\.tools\go
set PATH=%GOROOT%\bin;%PATH%

if exist ".run\backend-go.pid" (
  for /f %%p in (.run\backend-go.pid) do (
    tasklist /FI "PID eq %%p" | findstr "%%p" >nul
    if not errorlevel 1 (
      echo Go backend already running. PID: %%p
      exit /b 0
    )
  )
)

for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":8000" ^| findstr "LISTENING"') do (
  echo Port 8000 is already in use by PID %%a.
  echo Stop the existing backend first, or set HP_DEPLOY_GO_ADDR to another port, for example:
  echo   set HP_DEPLOY_GO_ADDR=:8001
  exit /b 1
)

echo Starting Go backend on %HP_DEPLOY_GO_ADDR%...
powershell -NoProfile -ExecutionPolicy Bypass -Command "$env:HP_DEPLOY_GO_ADDR='%HP_DEPLOY_GO_ADDR%'; $env:HP_DEPLOY_GO_DATA_DIR='%HP_DEPLOY_GO_DATA_DIR%'; $env:HP_DEPLOY_GO_DATABASE_PATH='%HP_DEPLOY_GO_DATABASE_PATH%'; $env:HP_DEPLOY_EXEC_LOG_DIR='%HP_DEPLOY_EXEC_LOG_DIR%'; $env:HP_DEPLOY_SECRET_KEY_FILE='%HP_DEPLOY_SECRET_KEY_FILE%'; $env:HP_DEPLOY_JWT_SECRET='%HP_DEPLOY_JWT_SECRET%'; $env:HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME='%HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME%'; $env:HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD='%HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD%'; $env:GOROOT='%CD%\.tools\go'; $env:PATH=$env:GOROOT + '\bin;' + $env:PATH; $env:GOPROXY='%GOPROXY%'; $p = Start-Process -FilePath (Join-Path $env:GOROOT 'bin\go.exe') -ArgumentList 'run','./cmd/server' -WorkingDirectory '%CD%\backend-go' -RedirectStandardOutput '%CD%\.run\backend-go.out.log' -RedirectStandardError '%CD%\.run\backend-go.err.log' -WindowStyle Hidden -PassThru; $p.Id | Set-Content '%CD%\.run\backend-go.pid'; Write-Host ('Go backend started. PID: ' + $p.Id)"

echo Logs:
echo   .run\backend-go.out.log
echo   .run\backend-go.err.log
