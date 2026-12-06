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
  mkdir -p "$TMP_ROOT"
  rm -rf "$TMP_ROOT/gom-src"
  git clone --depth 1 https://github.com/podhmo/gom "$TMP_ROOT/gom-src"
  GOM_MODULE_REF=$(git -C "$TMP_ROOT/gom-src" rev-parse HEAD)
  (cd "$TMP_ROOT/gom-src" && go build -o "$TMP_ROOT/gom" ./cmd/gom)
  GOM_BIN="$TMP_ROOT/gom"
  export GOM_BIN GOM_MODULE_REF
}
