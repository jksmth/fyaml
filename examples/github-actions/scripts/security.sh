#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "audit"
npm audit --audit-level=high

step "osv"
npx osv-scanner --lockfile=package-lock.json

step "secrets"
npx gitleaks detect --no-git --source .

step "headers"
node scripts/check-headers.js

step "sbom"
npx @cyclonedx/cyclonedx-npm --output-file sbom.json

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
printf "finished %s\n" "security"
