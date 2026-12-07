#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "boot"
npm run start:ci > server.log 2>&1 &
server_pid=$!
trap 'kill "$server_pid"' EXIT

step "wait"
npx wait-on http://127.0.0.1:3000/health

step "playwright"
npx playwright test --reporter=line

step "traces"
mkdir -p reports/e2e
cp -R playwright-report/. reports/e2e/ || true

step "teardown"
kill "$server_pid"
wait "$server_pid" || true

step "workspace"
pwd
find . -maxdepth 2 -type d -print

step "lockfile"
test -f package-lock.json

step "timing"
start_s=$(date +%s)
end_s=$(date +%s)
printf 'elapsed=%s\n' "$((end_s - start_s))"

step "artifacts"
mkdir -p reports
printf '%s\n' ok > reports/step.txt
step "summary"
printf "finished %s\n" "e2e"
