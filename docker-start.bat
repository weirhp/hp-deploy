@echo off
setlocal
set ENV_NAME=%1
if "%ENV_NAME%"=="" set ENV_NAME=production
set COMPOSE_PROJECT=%HP_DEPLOY_COMPOSE_PROJECT%
if "%COMPOSE_PROJECT%"=="" set COMPOSE_PROJECT=hpdeploy
set ENV_FILE=.env.%ENV_NAME%
if not exist "%ENV_FILE%" set ENV_FILE=.env
if not exist "%ENV_FILE%" (
  echo Missing %ENV_FILE%. Copy .env.production.example to .env.production first.
  exit /b 1
)
set COMPOSE_FILES=-f docker-compose.yml
set BACKEND_IMPL=%HP_DEPLOY_BACKEND%
if "%BACKEND_IMPL%"=="" (
  for /f "tokens=1,* delims==" %%A in ('findstr /b "HP_DEPLOY_BACKEND=" "%ENV_FILE%" 2^>nul') do set BACKEND_IMPL=%%B
)
if /i "%BACKEND_IMPL%"=="go" set COMPOSE_FILES=%COMPOSE_FILES% -f docker-compose.backend-go.yml
docker compose %COMPOSE_FILES% --env-file "%ENV_FILE%" -p "%COMPOSE_PROJECT%" up -d --build
