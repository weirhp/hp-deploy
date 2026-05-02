param(
  [string]$Version = $(if ($env:GO_VERSION) { $env:GO_VERSION } else { "1.22.12" }),
  [string]$BaseUrl = $(if ($env:GO_DOWNLOAD_BASE_URL) { $env:GO_DOWNLOAD_BASE_URL } else { "https://go.dev/dl" })
)

$ErrorActionPreference = "Stop"

$RootDir = Resolve-Path (Join-Path $PSScriptRoot "..")
$ToolsDir = Join-Path $RootDir ".tools"
$GoRoot = Join-Path $ToolsDir "go"
$GoExe = Join-Path $GoRoot "bin\go.exe"

if (Test-Path $GoExe) {
  & $GoExe version
  Write-Host "Go is ready: $GoRoot"
  exit 0
}

New-Item -ItemType Directory -Force $ToolsDir | Out-Null

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  "ARM64" { "arm64" }
  default { "amd64" }
}

$FileName = "go$Version.windows-$Arch.zip"
$Archive = Join-Path $ToolsDir $FileName
$Url = "$BaseUrl/$FileName"

if (!(Test-Path $Archive)) {
  Write-Host "Downloading $Url"
  Invoke-WebRequest -Uri $Url -OutFile $Archive
}

$TempDir = Join-Path $ToolsDir "go-extract"
if (Test-Path $TempDir) {
  Remove-Item -LiteralPath $TempDir -Recurse -Force
}
New-Item -ItemType Directory -Force $TempDir | Out-Null

Write-Host "Extracting $Archive"
Expand-Archive -LiteralPath $Archive -DestinationPath $TempDir -Force

if (Test-Path $GoRoot) {
  Remove-Item -LiteralPath $GoRoot -Recurse -Force
}
Move-Item -LiteralPath (Join-Path $TempDir "go") -Destination $GoRoot
Remove-Item -LiteralPath $TempDir -Recurse -Force

& $GoExe version
Write-Host "Go is ready: $GoRoot"
Write-Host 'PowerShell usage:'
Write-Host '  $env:GOROOT = (Resolve-Path .\.tools\go)'
Write-Host '  $env:PATH = "$env:GOROOT\bin;$env:PATH"'
