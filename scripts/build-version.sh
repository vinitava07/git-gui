#!/usr/bin/env bash
set -euo pipefail

base=$(tr -d '\r\n' < cmd/ramo/VERSION)
if [[ ! "$base" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  printf 'Expected major.minor in cmd/ramo/VERSION, got %s\n' "$base" >&2
  exit 1
fi

if [[ "${GITHUB_REF_TYPE:-}" == tag && "${GITHUB_REF_NAME:-}" != "v$base" ]]; then
  printf 'Build tag %s must match v%s\n' "${GITHUB_REF_NAME:-}" "$base" >&2
  exit 1
fi

printf '%s\n' "$base"
