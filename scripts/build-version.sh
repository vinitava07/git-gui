#!/usr/bin/env bash
set -euo pipefail

base=$(tr -d '\r\n' < cmd/ramo/VERSION)
if [[ ! "$base" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  printf 'Expected major.minor in cmd/ramo/VERSION, got %s\n' "$base" >&2
  exit 1
fi

if [[ $# == 0 ]]; then
  printf '%s\n' "$base"
  exit 0
fi

if [[ ! "$1" =~ ^[1-9][0-9]*$ ]]; then
  printf 'Expected a positive workflow run number, got %s\n' "$1" >&2
  exit 1
fi

major=${base%.*}
minor=${base#*.}
# GitHub keeps numbering runs across major releases.
first_run=21
if (( $1 < first_run )); then
  printf 'Expected a run number of at least %d\n' "$first_run" >&2
  exit 1
fi
printf '%s.%d\n' "$major" "$((minor + $1 - first_run))"
