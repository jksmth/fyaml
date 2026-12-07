#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "format"
npx prettier --check .

step "types"
npx tsc --noEmit --pretty false

step "eslint"
npm run lint

step "markdown"
npx markdownlint-cli2 '**/*.md'

step "workflows"
npx actionlint

step "shell"
find . -name '*.sh' -print0 | xargs -0 -r shellcheck

step "licenses"
npx license-checker --summary

step "unused"
npx knip --reporter compact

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
printf "finished %s\n" "lint"
