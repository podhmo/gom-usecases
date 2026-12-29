#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
. "$ROOT/scripts/lib-latest-gom.sh"
prepare_latest_gom "$ROOT" 1

cd "$ROOT/mygo"
go mod tidy
"$GOM_BIN" fmt -w counter todo
"$GOM_BIN" check -format text counter todo
"$GOM_BIN" build counter todo
GOPROXY=direct go get github.com/podhmo/gom@"$GOM_MODULE_REF"
go mod tidy
go test ./...
