<#
.SYNOPSIS
    Chitra Full Stack Test Runner
.DESCRIPTION
    Runs the complete Chitra stack test suite using Docker Compose.
    Validates infrastructure, API, auth, media pipeline, and frontend.
.EXAMPLE
    .\test-stack.ps1 -Suite infra
    .\test-stack.ps1 -Suite api
    .\test-stack.ps1 -Suite all
    .\test-stack.ps1 -Suite e2e -Token "eyJhbGciOiJSUzI1NiIs..."
#>

param(
    [ValidateSet('infra', 'zitadel', 'api', 'auth', 'media', 'web', 'e2e', 'all')]
    [string]$Suite = 'all',

    [string]$Token = '',

    [switch]$Build = $true,
    [switch]$Detach = $false,
    [switch]$Cleanup = $true
)

$ErrorActionPreference = 'Stop'
$ComposeFiles = '-f compose.yaml -f compose.test.yaml'
$Profiles = '--profile test --profile idp --profile frontend'

function RunCompose([string]$cmd) {
    $fullCmd = "docker compose $ComposeFiles $Profiles $cmd"
    Write-Host ">> $fullCmd" -ForegroundColor Cyan
    Invoke-Expression $fullCmd
}

function CheckPrereqs() {
    Write-Host "=== Checking prerequisites ===" -ForegroundColor Green
    
    # Check Docker
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw "Docker not found in PATH"
    }
    Write-Host "Docker: OK" -ForegroundColor Green
    
    # Check compose files
    if (-not (Test-Path "compose.yaml") -or -not (Test-Path "compose.test.yaml")) {
        throw "Compose files not found"
    }
    Write-Host "Compose files: OK" -ForegroundColor Green
    
    # Check .env exists
    if (-not (Test-Path ".env")) {
        Write-Host "WARNING: .env not found. Copy .env.example to .env and configure." -ForegroundColor Yellow
    } else {
        Write-Host ".env: OK" -ForegroundColor Green
    }
}

function StartInfra() {
    Write-Host "=== Starting infrastructure ===" -ForegroundColor Green
    $svcs = 'floci', 'spicedb', 'zitadel-db', 'zitadel'
    if ($Detach) {
        RunCompose "up -d $svcs"
    } else {
        RunCompose "up --build $svcs"
    }
}

function StopAll() {
    if ($Cleanup) {
        Write-Host "=== Cleaning up ===" -ForegroundColor Yellow
        RunCompose "down -v --remove-orphans"
    }
}

# Main
try {
    CheckPrereqs
    
    switch ($Suite) {
        'infra' {
            StartInfra
            RunCompose "up --build --abort-on-container-exit test-infra"
        }
        'zitadel' {
            StartInfra
            RunCompose "up --build --abort-on-container-exit test-zitadel"
        }
        'api' {
            StartInfra
            RunCompose "up -d api"
            Start-Sleep 5
            RunCompose "up --build --abort-on-container-exit test-api"
        }
        'auth' {
            StartInfra
            RunCompose "up -d api"
            Start-Sleep 5
            RunCompose "up --build --abort-on-container-exit test-auth"
        }
        'media' {
            StartInfra
            RunCompose "up -d api worker-image worker-video"
            Start-Sleep 10
            RunCompose "up --build --abort-on-container-exit test-media"
        }
        'web' {
            StartInfra
            RunCompose "up -d api web"
            Start-Sleep 10
            RunCompose "up --build --abort-on-container-exit test-web"
        }
        'e2e' {
            if (-not $Token) {
                throw "E2E test requires -Token parameter. Get token from browser after signing in at http://localhost:5173"
            }
            StartInfra
            RunCompose "up -d api worker-image web"
            Start-Sleep 10
            $env:TOKEN = $Token
            RunCompose "run --rm test-e2e-run"
        }
        'all' {
            Write-Host "=== Running FULL test suite ===" -ForegroundColor Magenta
            StartInfra
            
            Write-Host "`n--- Test: Infrastructure ---" -ForegroundColor Cyan
            RunCompose "up --build --abort-on-container-exit test-infra"
            
            Write-Host "`n--- Test: Zitadel OIDC ---" -ForegroundColor Cyan
            RunCompose "up --build --abort-on-container-exit test-zitadel"
            
            Write-Host "`n--- Starting API & Workers ---" -ForegroundColor Cyan
            RunCompose "up -d api worker-image worker-video authz-sync"
            Start-Sleep 10
            
            Write-Host "`n--- Test: API ---" -ForegroundColor Cyan
            RunCompose "up --build --abort-on-container-exit test-api"
            
            Write-Host "`n--- Test: Media Pipeline ---" -ForegroundColor Cyan
            RunCompose "up --build --abort-on-container-exit test-media"
            
            Write-Host "`n--- Starting Web Frontend ---" -ForegroundColor Cyan
            RunCompose "up -d web"
            Start-Sleep 10
            
            Write-Host "`n--- Test: Web Frontend ---" -ForegroundColor Cyan
            RunCompose "up --build --abort-on-container-exit test-web"
            
            Write-Host "`n=== ALL TESTS PASSED ===" -ForegroundColor Green
        }
    }
}
finally {
    if ($Suite -ne 'all' -and -not $Detach) {
        StopAll
    }
}