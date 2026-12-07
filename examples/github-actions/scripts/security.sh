#!/usr/bin/env bash
set -euo pipefail
npm ci
npm audit --audit-level=high
