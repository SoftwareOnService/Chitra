#!/usr/bin/env bash
# Chitra Full Stack Test Runner
# Runs the complete Chitra stack test suite using Docker Compose.

set -euo pipefail

COMPOSE_FILES="-f compose.yaml -f compose.test.yaml"
PROFILES="--profile test --profile idp --profile frontend"

usage() {
    cat <<EOF
Usage: $0 [SUITE] [OPTIONS]

SUITES:
    infra       Test infrastructure (Floci, SpiceDB)
    zitadel     Test Zitadel OIDC endpoints
    api         Test API health, security headers, rate limits
    auth        Test OIDC integration (API + Zitadel)
    media       Test media pipeline (workers, queues, S3, DynamoDB)
    web         Test frontend (nginx, SPA, API proxy)
    e2e         End-to-end flow (requires TOKEN env var)
    all         Run all test suites in sequence (default)

OPTIONS:
    --no-build      Skip building images (use existing)
    --detach        Run services in background (don't auto-cleanup)
    --no-cleanup    Don't tear down on exit
    -h, --help      Show this help

EXAMPLES:
    $0 infra
    $0 api
    $0 all
    TOKEN=<access_token> $0 e2e
    $0 all --no-build
EOF
}

SUITE="all"
BUILD=true
DETACH=false
CLEANUP=true

while [[ $# -gt 0 ]]; do
    case $1 in
        infra|zitadel|api|auth|media|web|e2e|all)
            SUITE="$1"
            shift
            ;;
        --no-build)
            BUILD=false
            shift
            ;;
        --detach)
            DETACH=true
            shift
            ;;
        --no-cleanup)
            CLEANUP=false
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage
            exit 1
            ;;
    esac
done

run_compose() {
    local cmd="$1"
    echo ">> docker compose $COMPOSE_FILES $PROFILES $cmd"
    docker compose $COMPOSE_FILES $PROFILES $cmd
}

check_prereqs() {
    echo "=== Checking prerequisites ==="
    command -v docker >/dev/null || { echo "Docker not found"; exit 1; }
    command -v docker compose >/dev/null || { echo "Docker Compose not found"; exit 1; }
    [[ -f compose.yaml && -f compose.test.yaml ]] || { echo "Compose files not found"; exit 1; }
    [[ -f .env ]] || echo "WARNING: .env not found. Copy .env.example to .env and configure."
    echo "Prerequisites: OK"
}

start_infra() {
    echo "=== Starting infrastructure ==="
    local svcs="floci spicedb zitadel-db zitadel"
    if [[ "$DETACH" == true ]]; then
        run_compose "up -d $svcs"
    else
        run_compose "up --build $svcs"
    fi
}

stop_all() {
    if [[ "$CLEANUP" == true ]]; then
        echo "=== Cleaning up ==="
        run_compose "down -v --remove-orphans"
    fi
}

# Main
check_prereqs

case "$SUITE" in
    infra)
        start_infra
        run_compose "up --build --abort-on-container-exit test-infra"
        ;;
    zitadel)
        start_infra
        run_compose "up --build --abort-on-container-exit test-zitadel"
        ;;
    api)
        start_infra
        run_compose "up -d api"
        sleep 5
        run_compose "up --build --abort-on-container-exit test-api"
        ;;
    auth)
        start_infra
        run_compose "up -d api"
        sleep 5
        run_compose "up --build --abort-on-container-exit test-auth"
        ;;
    media)
        start_infra
        run_compose "up -d api worker-image worker-video"
        sleep 10
        run_compose "up --build --abort-on-container-exit test-media"
        ;;
    web)
        start_infra
        run_compose "up -d api web"
        sleep 10
        run_compose "up --build --abort-on-container-exit test-web"
        ;;
    e2e)
        if [[ -z "${TOKEN:-}" ]]; then
            echo "ERROR: E2E test requires TOKEN environment variable"
            echo "Get token from browser after signing in at http://localhost:5173"
            echo "Usage: TOKEN=<access_token> $0 e2e"
            exit 1
        fi
        start_infra
        run_compose "up -d api worker-image web"
        sleep 10
        run_compose "run --rm test-e2e-run"
        ;;
    all)
        echo "=== Running FULL test suite ==="
        start_infra
        
        echo -e "\n--- Test: Infrastructure ---"
        run_compose "up --build --abort-on-container-exit test-infra"
        
        echo -e "\n--- Test: Zitadel OIDC ---"
        run_compose "up --build --abort-on-container-exit test-zitadel"
        
        echo -e "\n--- Starting API & Workers ---"
        run_compose "up -d api worker-image worker-video authz-sync"
        sleep 10
        
        echo -e "\n--- Test: API ---"
        run_compose "up --build --abort-on-container-exit test-api"
        
        echo -e "\n--- Test: Media Pipeline ---"
        run_compose "up --build --abort-on-container-exit test-media"
        
        echo -e "\n--- Starting Web Frontend ---"
        run_compose "up -d web"
        sleep 10
        
        echo -e "\n--- Test: Web Frontend ---"
        run_compose "up --build --abort-on-container-exit test-web"
        
        echo -e "\n=== ALL TESTS PASSED ==="
        ;;
esac

# Cleanup on exit (unless detached or 'all' suite which cleans up at end)
if [[ "$SUITE" != "all" && "$DETACH" != true ]]; then
    stop_all
fi