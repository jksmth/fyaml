#!/usr/bin/env bash
set -euo pipefail

step() { printf '\n==> %s\n' "$1"; }

step "versions"
node --version
npm --version

step "install"
npm ci --no-audit --no-fund
npm test -- --ci --reporter=dot
