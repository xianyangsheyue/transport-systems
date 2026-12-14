# Run from the repository root:
#   powershell -ExecutionPolicy Bypass -File deploy\build.ps1
# Produces deploy\release\ with Linux binaries, web assets, SQL and deploy files.

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$release  = Join-Path $PSScriptRoot "release"

Write-Host "[1/4] clean release"
if (Test-Path $release) {
    Remove-Item -Recurse -Force $release
}
New-Item -ItemType Directory -Force $release | Out-Null

Write-Host "[2/4] cross-compile linux binaries"
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

Push-Location (Join-Path $repoRoot "backend")
go build -trimpath -ldflags "-s -w" -o (Join-Path $release "server") ./cmd/server
if ($LASTEXITCODE -ne 0) { throw "server build failed" }
go build -trimpath -ldflags "-s -w" -o (Join-Path $release "weather") ./cmd/weather
if ($LASTEXITCODE -ne 0) { throw "weather build failed" }
Pop-Location

Write-Host "[3/4] copy web and sql"
Copy-Item -Recurse (Join-Path $repoRoot "backend\web") (Join-Path $release "web")
New-Item -ItemType Directory -Force (Join-Path $release "sql") | Out-Null
Copy-Item (Join-Path $repoRoot "0*_*.sql") (Join-Path $release "sql")

Write-Host "[4/4] copy deploy files"
Copy-Item (Join-Path $PSScriptRoot "install.sh")             $release
Copy-Item (Join-Path $PSScriptRoot "transport-api.service") $release
Copy-Item (Join-Path $PSScriptRoot "weather.service")       $release
Copy-Item (Join-Path $PSScriptRoot "weather.timer")         $release
Copy-Item (Join-Path $PSScriptRoot "backup.service")        $release
Copy-Item (Join-Path $PSScriptRoot "backup.timer")          $release
Copy-Item (Join-Path $PSScriptRoot "backup.sh")             $release
Copy-Item (Join-Path $PSScriptRoot "Caddyfile")             $release

Write-Host ""
Write-Host "release created: $release"
Write-Host "upload with:"
Write-Host "  scp -r deploy/release root@SERVER_IP:/root/transport-release"
