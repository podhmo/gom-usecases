#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
. "$ROOT/scripts/lib-latest-gom.sh"

update_guides=0
while [ $# -gt 0 ]; do
  case $1 in
    --update-guides)
      update_guides=1
      ;;
    -h|--help)
      printf 'usage: sh scripts/check-goparser-sync.sh [--update-guides]\n'
      exit 0
      ;;
    *)
      printf 'usage: sh scripts/check-goparser-sync.sh [--update-guides]\n' >&2
      exit 2
      ;;
  esac
  shift
done

sync_guide_dir() {
  src=$1
  dst=$2
  tmp="$dst.sync-new"
  rm -rf "$tmp"
  cp -R "$src" "$tmp"
  rm -rf "$dst"
  mv "$tmp" "$dst"
}

# The sync checker always inspects current upstream main. GOM_BIN may be used by
# check-goparser.sh for local iteration, but it is not authoritative here.
prepare_latest_gom "$ROOT" 0

status=0
upstream_commit=$GOM_MODULE_REF
runtime_version=$(awk '$1 == "github.com/podhmo/gom" { print $2; exit }' "$ROOT/goparser/go.mod")

printf 'upstream main: %s\n' "$upstream_commit"

if [ -z "$runtime_version" ]; then
  printf 'runtime version: missing github.com/podhmo/gom requirement (stale)\n'
  status=1
elif git -C "$TMP_ROOT/gom-src" tag --points-at "$upstream_commit" | grep -qx "$runtime_version"; then
  printf 'runtime version: %s (current release tag)\n' "$runtime_version"
else
  runtime_suffix=${runtime_version##*-}
  runtime_shape_ok=1
  if [ "${#runtime_suffix}" -ne 12 ]; then
    runtime_shape_ok=0
  fi
  case $runtime_suffix in
    *[!0-9a-f]*) runtime_shape_ok=0 ;;
  esac

  if [ "$runtime_shape_ok" != 1 ]; then
    printf 'runtime version: %s (unrecognized; stale)\n' "$runtime_version"
    status=1
  else
    case $upstream_commit in
      "$runtime_suffix"*)
        printf 'runtime version: %s (current pseudo-version)\n' "$runtime_version"
        ;;
      *)
        printf 'runtime version: %s (stale; upstream is %s)\n' "$runtime_version" "$upstream_commit"
        status=1
        ;;
    esac
  fi
fi

TMPDIR_CHECK=$(mktemp -d "${TMPDIR:-/tmp}/goparser-sync-check.XXXXXX")
trap 'rm -rf "$TMPDIR_CHECK"' EXIT HUP INT TERM

if ! "$GOM_BIN" guide -o "$TMPDIR_CHECK/guide" >"$TMPDIR_CHECK/guide.log" 2>&1; then
  printf 'embedded guides: error while running gom guide\n'
  cat "$TMPDIR_CHECK/guide.log"
  exit 2
fi

: >"$TMPDIR_CHECK/guide.diff"
diff -qr "$ROOT/.devin/skills/gom-agent-guide" "$TMPDIR_CHECK/guide/gom-agent-guide" >>"$TMPDIR_CHECK/guide.diff" 2>&1 || true
diff -qr "$ROOT/.devin/skills/idiomatic-gom" "$TMPDIR_CHECK/guide/idiomatic-gom" >>"$TMPDIR_CHECK/guide.diff" 2>&1 || true

if [ -s "$TMPDIR_CHECK/guide.diff" ]; then
  if [ "$update_guides" = 1 ]; then
    printf 'embedded guides: updating\n'
    sed -n '1,20p' "$TMPDIR_CHECK/guide.diff"
    GUIDE_DIRS=".devin/skills/gom-agent-guide .devin/skills/idiomatic-gom"
    if [ -n "$(git -C "$ROOT" status --porcelain --ignored -- $GUIDE_DIRS)" ]; then
      printf 'embedded guide directories have uncommitted, untracked, or ignored files; refusing to replace them\n' >&2
      git -C "$ROOT" status --short --ignored -- $GUIDE_DIRS >&2
      exit 1
    fi
    sync_guide_dir "$TMPDIR_CHECK/guide/gom-agent-guide" "$ROOT/.devin/skills/gom-agent-guide"
    sync_guide_dir "$TMPDIR_CHECK/guide/idiomatic-gom" "$ROOT/.devin/skills/idiomatic-gom"

    : >"$TMPDIR_CHECK/guide.diff"
    diff -qr "$ROOT/.devin/skills/gom-agent-guide" "$TMPDIR_CHECK/guide/gom-agent-guide" >>"$TMPDIR_CHECK/guide.diff" 2>&1 || true
    diff -qr "$ROOT/.devin/skills/idiomatic-gom" "$TMPDIR_CHECK/guide/idiomatic-gom" >>"$TMPDIR_CHECK/guide.diff" 2>&1 || true
    if [ -s "$TMPDIR_CHECK/guide.diff" ]; then
      printf 'embedded guides: update incomplete\n'
      sed -n '1,20p' "$TMPDIR_CHECK/guide.diff"
      status=1
    else
      printf 'embedded guides: updated\n'
    fi
  else
    printf 'embedded guides: stale\n'
    sed -n '1,20p' "$TMPDIR_CHECK/guide.diff"
    status=1
  fi
else
  printf 'embedded guides: current\n'
fi

if [ "$status" -eq 0 ]; then
  printf 'sync status: current\n'
else
  printf 'sync status: stale\n'
fi
exit "$status"
