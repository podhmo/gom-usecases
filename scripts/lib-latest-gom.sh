# Shared latest-podhmo/gom toolchain preparation for repository scripts.
# This file is meant to be sourced from POSIX sh scripts.

prepare_latest_gom() {
  root=$1
  use_env_gom_bin=${2:-1}

  GOM_MODULE_REF=${GOM_MODULE_REF:-main}
  if [ "$use_env_gom_bin" = 1 ] && [ -n "${GOM_BIN:-}" ]; then
    export GOM_BIN GOM_MODULE_REF
    return 0
  fi

  TMP_ROOT=${GOM_BUILD_ROOT:-"$root/.tmp-latest-gom"}
  GOM_SRC="$TMP_ROOT/gom-src"
  mkdir -p "$TMP_ROOT"

  if [ -d "$GOM_SRC/.git" ]; then
    if ! (git -C "$GOM_SRC" fetch --depth 1 origin main && git -C "$GOM_SRC" checkout --detach FETCH_HEAD); then
      rm -rf "$GOM_SRC"
    fi
  else
    rm -rf "$GOM_SRC"
  fi
  if [ ! -d "$GOM_SRC/.git" ]; then
    git clone --depth 1 https://github.com/podhmo/gom "$GOM_SRC"
  fi

  GOM_MODULE_REF=$(git -C "$GOM_SRC" rev-parse HEAD)
  (cd "$TMP_ROOT/gom-src" && go build -o "$TMP_ROOT/gom" ./cmd/gom)
  GOM_BIN="$TMP_ROOT/gom"
  export GOM_BIN GOM_MODULE_REF
}
