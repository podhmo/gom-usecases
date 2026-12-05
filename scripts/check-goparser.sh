#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
GOM_BIN=${GOM_BIN:-}

if [ -z "$GOM_BIN" ]; then
  TMP_ROOT=${GOM_BUILD_ROOT:-"$ROOT/.tmp-latest-gom"}
  mkdir -p "$TMP_ROOT"
  rm -rf "$TMP_ROOT/gom-src"
  git clone --depth 1 https://github.com/podhmo/gom "$TMP_ROOT/gom-src"
  (cd "$TMP_ROOT/gom-src" && go build -o "$TMP_ROOT/gom" ./cmd/gom)
  GOM_BIN="$TMP_ROOT/gom"
fi

cd "$ROOT/goparser"
go get github.com/podhmo/gom@main
go mod tidy
"$GOM_BIN" guide -o "$ROOT/.devin/skills"
"$GOM_BIN" fmt -w ast scanner parser
"$GOM_BIN" check -format text parser
"$GOM_BIN" test ast scanner parser
go test ./...
