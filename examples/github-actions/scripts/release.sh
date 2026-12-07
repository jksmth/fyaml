#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "guard"
test "${GITHUB_REF:-}" = "refs/heads/main"

step "version"
node -p "require('./package.json').version"

step "changelog"
npx conventional-changelog -p angular -u

step "publish"
npx semantic-release

step "attest"
npm run attest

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
printf "finished %s\n" "release"
