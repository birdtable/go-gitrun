# Task ci-warm's shell, kept out of Taskfile.yml, whose lint refuses it.
set -eo pipefail
# The lint reports only what a change adds after new-from-rev (.golangci.yml), by a diff against that commit: the
# release tier checks out at depth 1, which lacks it, and golangci-lint then reports every finding from before.
rev=$(sed -n 's/^ *new-from-rev: *\([0-9a-f]\{40\}\).*$/\1/p' .golangci.yml)
if [ -n "$rev" ] && ! git cat-file -e "$rev^{commit}" 2>/dev/null; then
  git fetch --quiet --depth=1 origin "$rev"
fi
go mod download
go -C tools/gate mod download
go tool -modfile=tools/task.mod -n task > /dev/null
if [ "$1" != ci-cross ]; then
  for m in tools/*.mod; do
    go tool -modfile="$m" -n "$(basename "$m" .mod)" > /dev/null
  done
  CGO_ENABLED=0 go tool -modfile=tools/golangci-lint.mod -n golangci-lint > /dev/null
fi
usage() {
  if out=$(CGO_ENABLED=0 "$@" 2>&1); then
    return 0
  fi
  case $out in
    "gate: a step is the first argument"* | "measure takes one word"* | "Usage of apigate:"*) ;;
    *) printf '%s\n' "$out"; return 1 ;;
  esac
}
usage go -C tools/gate run .
mkdir -p "$RUNNER_TEMP/warm"
if [ "$1" != ci-cross ]; then
  usage go run ./internal/cmd/measure
  usage go run github.com/birdtable/go-testkit/cmd/apigate -h
  CGO_ENABLED=0 go test -c -o "$RUNNER_TEMP/warm/" ./internal/example/...
  CGO_ENABLED=0 go -C tools/gate test -c -o "$RUNNER_TEMP/warm/" ./...
fi
if [ "$1" != ci-rest ]; then
  for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
    CGO_ENABLED=0 GOOS=${p%/*} GOARCH=${p#*/} go build std ./...
    CGO_ENABLED=0 GOOS=${p%/*} GOARCH=${p#*/} go -C tools/gate build -o "$RUNNER_TEMP/warm/gate-${p%/*}-${p#*/}" .
  done
  CGO_ENABLED=0 GOOS=linux GOARCH=mips64le go build std
fi
