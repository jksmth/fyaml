#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "unit"
npm test -- --ci --reporter=dot

step "coverage"
npm test -- --coverage --coverageReporters=text-summary

step "changed"
npx jest --onlyChanged --passWithNoTests

step "contracts"
npm run test:contracts

step "report"
mkdir -p reports
cp coverage/coverage-summary.json reports/unit.json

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
printf "finished %s\n" "test"
