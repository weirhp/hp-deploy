@echo off
setlocal
set ENV_NAME=%1
if "%ENV_NAME%"=="" set ENV_NAME=production
set ENV_FILE=.env.%ENV_NAME%
if not exist "%ENV_FILE%" set ENV_FILE=.env
if exist "%ENV_FILE%" (
  docker compose --env-file "%ENV_FILE%" down
) else (
  docker compose down
)
