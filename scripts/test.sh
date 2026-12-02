#!/usr/bin/env bash
# Every check a build runs, without building: gofmt, vet, the Go tests (the
# plan, the manifest, the app against plugintest's fake filex) and the
# page's tests (Node's own test runner, no dependencies).
#
#   bash scripts/test.sh            everything
#   bash scripts/test.sh -run Build   arguments go to `go test`
set -euo pipefail
cd "$(dirname "$0")/.."
export GOTOOLCHAIN="$(sed -n 's/^toolchain //p' go.mod)"
replaced="$(sed -n 's#^replace github.com/brf-tech/filex/backend => \(\./[^ ]*\)$#\1#p' go.mod)"
if [ -n "$replaced" ] && [ ! -f "$replaced/go.mod" ]; then
  echo "go.mod reads the filex SDK from $replaced, which is not there: run filex's" >&2
  echo "  bash scripts/pluginkit-devmodule.sh $(pwd)/${replaced#./}" >&2
  exit 1
fi
unformatted="$(find . -name '*.go' -not -path './.sdk-dev/*' -not -path './.claude/*' -not -path './node_modules/*' -exec gofmt -l {} + || true)"
if [ -n "$unformatted" ]; then
  echo "not gofmt-clean:" >&2
  echo "$unformatted" >&2
  exit 1
fi
go vet ./...
go test -count=1 ./... "$@"
node --test ui/test/*.test.js
