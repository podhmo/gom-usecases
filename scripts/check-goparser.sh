#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
. "$ROOT/scripts/lib-latest-gom.sh"
prepare_latest_gom "$ROOT" 1

cd "$ROOT/goparser"
GOPROXY=direct go get github.com/podhmo/gom@"$GOM_MODULE_REF"
go mod tidy

# `gom guide -o` intentionally refuses to overwrite differing files.
# The embedded guides are generated copies here, so replace those two
# directories through a temporary extraction instead of disabling the guard.
GUIDE_TMP=$(mktemp -d "${TMPDIR:-/tmp}/gom-guide.XXXXXX")
trap 'rm -rf "$GUIDE_TMP"' EXIT HUP INT TERM
"$GOM_BIN" guide -o "$GUIDE_TMP/guide" >/dev/null
guides_match() {
  diff -qr "$ROOT/.devin/skills/gom-agent-guide" "$GUIDE_TMP/guide/gom-agent-guide" >/dev/null 2>&1 || return 1
  diff -qr "$ROOT/.devin/skills/idiomatic-gom" "$GUIDE_TMP/guide/idiomatic-gom" >/dev/null 2>&1
}

if ! guides_match; then
  GUIDE_DIRS=".devin/skills/gom-agent-guide .devin/skills/idiomatic-gom"
  if [ -n "$(git -C "$ROOT" status --porcelain --ignored -- $GUIDE_DIRS)" ]; then
    printf 'embedded guide directories have uncommitted, untracked, or ignored files; refusing to replace them\n' >&2
    git -C "$ROOT" status --short --ignored -- $GUIDE_DIRS >&2
    exit 1
  fi
  rm -rf "$ROOT/.devin/skills/gom-agent-guide" "$ROOT/.devin/skills/idiomatic-gom"
  cp -R "$GUIDE_TMP/guide/gom-agent-guide" "$GUIDE_TMP/guide/idiomatic-gom" "$ROOT/.devin/skills/"
fi

"$GOM_BIN" fmt -w ast scanner parser
"$GOM_BIN" check -format text parser
"$GOM_BIN" test ast scanner parser
go test ./...
