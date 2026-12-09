#!/usr/bin/env bash
# internal/contract compares the tree with its last tag and refuses a shallow clone, and the shared test jobs check out
# one commit. go-lib.yml runs this before each job that runs the tests.
set -euo pipefail
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  git fetch --quiet --unshallow --tags origin "$(git rev-parse HEAD)"
fi
