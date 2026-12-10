# Task ci-lint-goos's shell, kept out of Taskfile.yml, whose lint refuses it.
set -eo pipefail
lint=$(CGO_ENABLED=0 go tool -modfile=tools/golangci-lint.mod -n golangci-lint)
cfg=$(pwd -P)/.golangci.yml
red=0
for os in linux darwin windows; do
  echo "== lint, GOOS=$os"
  CGO_ENABLED=0 GOOS=$os "$lint" run --allow-parallel-runners --show-stats ./... || red=1
  echo "== gate-lint, GOOS=$os"
  (cd tools/gate && CGO_ENABLED=0 GOOS=$os "$lint" run --allow-parallel-runners --show-stats --config "$cfg" ./...) || red=1
done
if [ "$red" != 0 ]; then echo "the lint found what it lists above"; exit 1; fi
