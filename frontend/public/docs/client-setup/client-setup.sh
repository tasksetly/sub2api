#!/bin/sh
# Keep this file next to client-setup.mjs. The Node CLI owns all config writes.
set -eu

script_dir=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
if ! command -v node >/dev/null 2>&1; then
  printf '%s\n' '找不到 node。请先安装 Node.js 22 或更新版本。' >&2
  exit 1
fi
if [ ! -f "$script_dir/client-setup.mjs" ]; then
  printf '%s\n' '请把 client-setup.sh 和 client-setup.mjs 放在同一目录。' >&2
  exit 1
fi

exec node "$script_dir/client-setup.mjs" "$@"
