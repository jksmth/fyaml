#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund

step "clean"
rm -rf dist

step "compile"
npm run build

step "bundle"
npx esbuild src/index.ts --bundle --outfile=dist/index.js --platform=node

step "assets"
mkdir -p dist/public
cp -R public/. dist/public/

step "sourcemaps"
test -s dist/index.js.map

step "size"
wc -c dist/index.js

step "package"
tar -C dist -czf dist.tar.gz .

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
printf "finished %s\n" "build"
