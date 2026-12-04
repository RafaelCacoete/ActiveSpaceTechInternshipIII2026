# Run ARX on Windows with nothing but Docker Desktop installed. Ctrl+C stops it.
#
#   .\run.ps1        (or double-click run.cmd)
#
# Docker Desktop on Windows can't pass COM ports into containers, so the backend
# can't run in one. Docker compiles it to a Windows .exe instead, which runs on
# the host and opens the board directly; the frontend runs in its compose
# container and reaches the backend through host.docker.internal.

$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot

if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    Write-Error 'docker not found - install Docker Desktop and open a new terminal.'
}

# The frontend container reaches arx.exe through Docker's virtual adapter, which
# Windows classes as a public network, so the usual "allow on private networks"
# answer to the firewall prompt still blocks it: the page shows a red dot and
# can't unlock. Open 8080 once; that needs admin, so it asks for elevation.
$rule = 'ARX backend'
if (-not (Get-NetFirewallRule -DisplayName $rule -ErrorAction SilentlyContinue)) {
    Write-Host "==> Opening TCP 8080 in Windows Firewall (admin prompt, once)"
    try {
        Start-Process powershell -Verb RunAs -Wait -ArgumentList @(
            '-NoProfile', '-Command',
            "New-NetFirewallRule -DisplayName '$rule' -Direction Inbound -Protocol TCP -LocalPort 8080 -Action Allow"
        )
    }
    catch {
        Write-Warning 'Firewall rule not added - the page will not reach the backend. See README, "Run on Windows".'
    }
}

# The module cache volume makes rebuilds after the first one fast.
Write-Host '==> Building backend (bin\arx.exe)'
docker run --rm `
    -v "${root}\backend:/src" -w /src `
    -v arx-gomod:/go/pkg/mod `
    -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 `
    golang:1.26-alpine go build -o bin/arx.exe .
if ($LASTEXITCODE -ne 0) {
    if (-not (Test-Path "$root\backend\bin\arx.exe")) { exit $LASTEXITCODE }
    Write-Warning 'The build failed (no internet?): starting the backend built last time.'
}

Write-Host '==> Starting frontend on http://localhost:3000'
$env:BACKEND_URL = 'http://host.docker.internal:8080'
Push-Location $root
# With no internet a changed dependency cannot be fetched: keep the image built last time.
docker compose --profile dev build frontend-dev
if ($LASTEXITCODE -ne 0) { Write-Warning 'The build failed (no internet?): starting the page built last time.' }
docker compose --profile dev up -d -V --wait frontend-dev
$up = $LASTEXITCODE
Pop-Location
if ($up -ne 0) { exit $up }

# Working directory matters: recordings go to backend\log.
Write-Host '==> Starting backend on http://localhost:8080 (Ctrl+C to stop)'
Write-Host '==> ARX is at http://localhost:3000'
Start-Process 'http://localhost:3000'
Push-Location "$root\backend"
try {
    & "$root\backend\bin\arx.exe"
}
finally {
    Pop-Location
    Write-Host '==> Stopping frontend'
    Push-Location $root
    docker compose --profile dev stop frontend-dev
    Pop-Location
}
