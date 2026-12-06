#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
. "$ROOT/scripts/lib-latest-gom.sh"
prepare_latest_gom "$ROOT" 1

cd "$ROOT/goparser"
GOPROXY=direct go get github.com/podhmo/gom@"$GOM_MODULE_REF"
go mod tidy
"$GOM_BIN" guide -o "$ROOT/.devin/skills"
"$GOM_BIN" fmt -w ast scanner parser
"$GOM_BIN" check -format text parser
"$GOM_BIN" test ast scanner parser
go test ./...
