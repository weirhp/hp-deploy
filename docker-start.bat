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
docker compose -f docker-compose.yml --env-file "%ENV_FILE%" -p "%COMPOSE_PROJECT%" up -d --build
